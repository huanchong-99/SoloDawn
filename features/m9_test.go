//go:build acceptance

package features

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/node"
	"github.com/huanchong-99/SoloDawn/internal/node/nodetest"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["m9"] = m9Steps
}

type m9BoardEntry struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Text     string `json:"text"`
	Approved string `json:"approved"`
	Branch   string `json:"branch"`
	Commit   string `json:"commit"`
}

type m9BoardReadPayload struct {
	Req struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Stage string `json:"stage"`
	} `json:"req"`
	Entries []m9BoardEntry `json:"entries"`
}

// m9ToolGate holds one tool call until it is opened or the scenario settles.
type m9ToolGate struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (g *m9ToolGate) open() {
	g.once.Do(func() { close(g.release) })
}

// m9World is the M5 world with the AIs "Atlas" and "Birch", a second node
// for A12.64, and the gates the scenarios hold tool calls with.
type m9World struct {
	*m5World
	remoteLink *node.LocalLink
	atlasID    string
	birchID    string

	t1SubmitGate *m9ToolGate
	t2SubmitGate *m9ToolGate
	t3SubmitGate *m9ToolGate
	archiveGate  *m9ToolGate
	addTaskGate  *m9ToolGate
	t4SubmitGate *m9ToolGate
	t5SubmitGate *m9ToolGate
}

func newM9World(sc *godog.ScenarioContext, f fixtures) *m9World {
	w := &m9World{m5World: newM5World(sc, f)}
	w.rewriteMCP = w.substitutePlaceholders
	return w
}

// m9Placeholders name, in the scripts, the entry that Atlas's first
// board_put in a session of that kind returned.
var m9Placeholders = map[string]host.Kind{"$M9_AGREEMENT": host.GroupSession, "$M9_CLAIM": host.TaskSession}

func (w *m9World) substitutePlaceholders(line []byte) []byte {
	for key, kind := range m9Placeholders {
		if !bytes.Contains(line, []byte(key)) {
			continue
		}
		if entry := w.atlasEntry(kind); entry != "" {
			line = bytes.ReplaceAll(line, []byte(key), []byte(entry))
		}
	}
	return line
}

func (w *m9World) atlasEntry(kind host.Kind) string {
	calls := w.calls(w.atlasID, kind, "board_put", false)
	if len(calls) == 0 {
		return ""
	}
	var res struct {
		Entry string `json:"entry"`
	}
	if json.Unmarshal([]byte(calls[0].Text), &res) != nil {
		return ""
	}
	return res.Entry
}

// calls are the recorded calls of tool by member in a session of that kind
// whose result was an error or not, in order.
func (w *m9World) calls(member string, kind host.Kind, tool string, isErr bool) []m5ToolRecord {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []m5ToolRecord
	for _, r := range w.tools {
		if r.Session.Member == member && r.Kind == kind && r.Tool == tool && r.IsError == isErr {
			out = append(out, r)
		}
	}
	return out
}

// secCall is the secretary's last call of tool in its group session.
func (w *m9World) secCall(tool string, isErr bool) (m5ToolRecord, bool) {
	calls := w.calls(w.secID, host.GroupSession, tool, isErr)
	if len(calls) == 0 {
		return m5ToolRecord{}, false
	}
	return calls[len(calls)-1], true
}

// gateTool holds the next call of tool by member, or by anyone when member
// is empty.
func (w *m9World) gateTool(member, tool string) *m9ToolGate {
	g := &m9ToolGate{entered: make(chan struct{}), release: make(chan struct{})}
	w.addMemberBeforeHook(member, tool, func(host.Caller) error {
		close(g.entered)
		select {
		case <-g.release:
		case <-w.settling:
		}
		return nil
	})
	return g
}

func (w *m9World) waitGateEntered(desc string, g *m9ToolGate) error {
	return w.waitFor("gate entered: "+desc, func() bool {
		select {
		case <-g.entered:
			return true
		default:
			return false
		}
	})
}

func (w *m9World) setScript(vendor, filename string) error {
	path, err := filepath.Abs(filepath.Join("..", "internal", "host", "fakecli", "testdata", filename))
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return setScenarioEnv(w.cleanup, "SOLODAWN_FAKE_"+strings.ToUpper(vendor)+"_SCRIPT", path)
}

func (w *m9World) setScripts(claude, codex string) error {
	if err := w.setScript("claude", claude); err != nil {
		return err
	}
	return w.setScript("codex", codex)
}

// startStory starts the nodes, creates the group on the first and joins the
// secretary and Atlas there, and Birch on the last node.
func (w *m9World) startStory(nodes int) error {
	if err := w.startCluster(nodes); err != nil {
		return err
	}
	if err := w.configureStores(); err != nil {
		return err
	}
	if nodes > 1 {
		n0, n1 := w.cluster.Nodes[0], w.cluster.Nodes[1]
		w.remoteLink = node.AttachLocalAs(n1.Host, n0.Key.ID(), n0.Home, func(l *node.LocalLink) host.Home { return l })
		w.cleanup(func() { w.remoteLink.Close() })
	}
	if err := w.createGroup(); err != nil {
		return err
	}
	if err := w.configureLevels(true); err != nil {
		return err
	}
	return w.joinStoryAIs()
}

func (w *m9World) configureStores() error {
	for _, n := range w.cluster.Nodes {
		err := n.Store.Write(func(tx *store.Tx) error {
			if _, err := tx.Exec(`INSERT OR REPLACE INTO setting(key, value) VALUES('max_open', '16')`); err != nil {
				return err
			}
			_, err := tx.Exec(`INSERT OR REPLACE INTO setting(key, value) VALUES('default_level', '2')`)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *m9World) joinStoryAIs() error {
	n0 := w.cluster.Nodes[0]
	if err := w.declareAgents(n0, n0.Link, "claude", "codex"); err != nil {
		return err
	}
	birchNode, birchLink := n0, host.Owner(n0.Link)
	if w.remoteLink != nil {
		birchNode, birchLink = w.cluster.Nodes[1], w.remoteLink
		if err := w.declareAgents(birchNode, birchLink, "codex"); err != nil {
			return err
		}
	}
	if err := s3Run(
		func() error { return w.joinAI("claude", "Secretary", true) },
		func() error { return w.joinAI("claude", "Atlas", false) },
		func() error { return w.joinAIOn(birchNode, birchLink, "codex", "Birch", false) },
	); err != nil {
		return err
	}
	return w.waitFor("members synced to hosts", func() bool {
		w.secID = w.findMemberByName("Secretary")
		w.atlasID = w.findMemberByName("Atlas")
		w.birchID = w.findMemberByName("Birch")
		return w.memberLoaded(n0.Host, w.secID) && w.memberLoaded(n0.Host, w.atlasID) && w.memberLoaded(birchNode.Host, w.birchID)
	})
}

func (w *m9World) memberLoaded(h *host.Host, id string) bool {
	if id == "" {
		return false
	}
	_, ok := h.Rows.Get(w.groupID, "member", id)
	return ok
}

func m9Rows[T any](b *m5Browser, kind string) []T {
	b.mu.Lock()
	defer b.mu.Unlock()
	var list []T
	for _, raw := range b.rows[kind] {
		var row T
		if json.Unmarshal(raw, &row) == nil {
			list = append(list, row)
		}
	}
	return list
}

func (w *m9World) browserGroup() (proto.GroupRow, bool) {
	rows := m9Rows[proto.GroupRow](w.browser, "group")
	if len(rows) == 0 {
		return proto.GroupRow{}, false
	}
	return rows[0], true
}

func (w *m9World) browserReqs() []proto.ReqRow {
	list := m9Rows[proto.ReqRow](w.browser, "req")
	slices.SortFunc(list, func(a, b proto.ReqRow) int { return cmp.Compare(a.Num, b.Num) })
	return list
}

func (w *m9World) browserBoards() []proto.BoardRow {
	list := m9Rows[proto.BoardRow](w.browser, "board")
	slices.SortFunc(list, func(a, b proto.BoardRow) int { return cmp.Compare(a.Pos, b.Pos) })
	return list
}

func (w *m9World) browserNotes() []proto.NoteRow {
	list := m9Rows[proto.NoteRow](w.browser, "note")
	slices.SortFunc(list, func(a, b proto.NoteRow) int { return cmp.Compare(a.Pos, b.Pos) })
	return list
}

func (w *m9World) reqByNum(num int) (proto.ReqRow, bool) {
	for _, r := range w.browserReqs() {
		if r.Num == num {
			return r, true
		}
	}
	return proto.ReqRow{}, false
}

func (w *m9World) cardByStatus(kind, status string) (proto.MsgRow, bool) {
	for _, m := range w.browserMessages() {
		if m.Kind == kind && m.State != nil && m.State.Status == status {
			return m, true
		}
	}
	return proto.MsgRow{}, false
}

func (w *m9World) sessionIs(n *nodetest.Node, match func(host.Session) bool, want host.State) bool {
	for _, s := range n.Host.Sessions.All() {
		if match(s) {
			return s.State == want
		}
	}
	return false
}

func (w *m9World) secretarySettled() bool {
	n0 := w.cluster.Nodes[0]
	if !w.groupSessionDormantOrWaiting(n0, w.secID) || n0.Host.QueuedCount(w.groupID, w.secID) != 0 {
		return false
	}
	var pending int
	err := n0.Store.Write(func(tx *store.Tx) error {
		return tx.QueryRow(`SELECT count(*) FROM inbox WHERE g = ? AND ai = ?`, w.groupID, w.secID).Scan(&pending)
	})
	return err == nil && pending == 0
}

func (w *m9World) groupSessionDormantOrWaiting(n *nodetest.Node, member string) bool {
	match := func(s host.Session) bool { return s.Member == member && s.Kind == host.GroupSession }
	return w.sessionIs(n, match, host.Waiting) || w.sessionIs(n, match, host.Dormant)
}

func (w *m9World) sessionDormantOrGone(n *nodetest.Node, kind host.Kind, taskID string) bool {
	for _, s := range n.Host.Sessions.All() {
		if s.Kind == kind && s.Task == taskID {
			return s.State == host.Dormant
		}
	}
	return true
}

func (w *m9World) turns() []m5TurnTrace {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.turnTrace)
}

func (w *m9World) findTurn(fn func(m5TurnTrace) bool) (m5TurnTrace, bool) {
	for _, tr := range w.turns() {
		if fn(tr) {
			return tr, true
		}
	}
	return m5TurnTrace{}, false
}

// firstTaskTurn is the first turn of the task session of that task.
func (w *m9World) firstTaskTurn(task string) (m5TurnTrace, bool) {
	return w.findTurn(func(tr m5TurnTrace) bool { return tr.SessionKind == host.TaskSession && tr.Key.Task == task })
}

func m9Steps(sc *godog.ScenarioContext, f fixtures) {
	w := newM9World(sc, f)
	m9RegisterA1263Steps(sc, w)
	m9RegisterA1264Steps(sc, w)
	m9RegisterA1265Steps(sc, w)
}

func m9RegisterA1263Steps(sc *godog.ScenarioContext, w *m9World) {
	sc.Step(`^one node with a group, the secretary and joined AIs "Atlas" and "Birch" on two CLIs$`, func() error {
		return w.startStory(1)
	})
	sc.Step(`^the owner writes "Show the connection path" in the main line$`, w.stepOwnerWritesRequestA1263)
	sc.Step(`^the secretary's turn calls offer_meeting and the main line holds a pending meeting card for REQ-1$`, w.stepVerifyPendingMeetingA1263)
	sc.Step(`^the owner starts the meeting$`, w.stepOwnerStartsMeetingA1263)
	sc.Step(`^"Atlas", "Birch" and the secretary each get a turn marked "meet" in that order, each writes one entry and passes ready, and the meeting ends in round 1$`, w.stepVerifyMeetingDoneA1263)
	sc.Step(`^the secretary's next turn calls propose_brief with req "REQ-1", one agreement, tasks for "Atlas" and "Birch" and a last task with accept true$`, w.stepVerifyPendingBriefA1263)
	sc.Step(`^the owner confirms the brief of REQ-1$`, w.stepOwnerConfirmsBriefA1263)
	sc.Step(`^the board of REQ-1 holds the agreement approved by the owner, and T-1 and T-2 under Claims and T-3 under Blocked in board_read$`, w.stepVerifyBoardAfterConfirmA1263)
	sc.Step(`^"Atlas" claims "path\.go", "Birch" writes a blocked entry that waits for that claim, and "Birch" gets a turn marked "board" with "unblocked" when "Atlas" closes it$`, w.stepClaimBlockUnblockA1263)
	sc.Step(`^both submit with branch and commit and both reviews pass$`, w.stepSubmitAndPassBothA1263)
	sc.Step(`^T-3 starts by itself, its first turn lists T-1 and T-2 with their branches and commits, and its review passes$`, w.stepVerifyAcceptTaskA1263)
	sc.Step(`^REQ-1 is at stage "accepted" and the secretary's turn carries the notice "req_accepted"$`, w.stepVerifyReqAcceptedA1263)
	sc.Step(`^the secretary's turn calls archive_requirement keeping the agreement$`, w.stepSecretaryArchivesA1263)
	sc.Step(`^REQ-1 is archived, the group has a note that starts with "REQ-1:", and the first turn of the next task of that group carries that note$`, w.stepVerifyArchivedAndNoteA1263)
	sc.Step(`^the cost of REQ-1 names "Atlas", "Birch" and the secretary, each with "meet" 1$`, m5FinalStep(w.m5World, w.stepVerifyReqCostA1263))
}

func m9RegisterA1264Steps(sc *godog.ScenarioContext, w *m9World) {
	sc.Step(`^two nodes of one owner with a group on the first, the secretary and "Atlas" on the first and "Birch" on the second, and requirement REQ-1 at stage "planning"$`, w.stepGivenTwoNodesPlanningA1264)
	sc.Step(`^the secretary's turn calls propose_brief with req "REQ-1" and a task for "Atlas" reviewed by "Birch"$`, w.stepProposeBriefRefusedA1264)
	sc.Step(`^the tool fails with "conflict" and its text says that an admin sets the shared repository in the group's details$`, w.stepVerifyBriefRefusedA1264)
	sc.Step(`^the owner sets the group's shared repository to "([^"]*)"$`, w.stepOwnerSetsRepoA1264)
	sc.Step(`^the secretary's turn calls propose_brief again$`, w.stepProposeBriefAgainA1264)
	sc.Step(`^the brief is pending$`, w.stepVerifyBriefPendingA1264)
	sc.Step(`^after the owner confirms it, submit_task of "Atlas" without branch fails with "bad_request", and with branch and commit the task goes to review$`, m5FinalStep(w.m5World, w.stepConfirmAndSubmitRepoA1264))
}

func m9RegisterA1265Steps(sc *godog.ScenarioContext, w *m9World) {
	sc.Step(`^one node with requirement REQ-1 whose tasks T-1 of "Atlas" and T-2 of "Birch" are done and whose acceptance task T-3 of "Atlas", reviewed by "Birch", is at review$`, w.stepGivenFailedAcceptSetupA1265)
	sc.Step(`^"Birch" submits a review of T-3 with score 60 and an item that names T-2$`, w.stepBirchFailsAcceptA1265)
	sc.Step(`^T-3 is cancelled with "not passed, 60 of 90" in board_read and the secretary's turn carries the notice "accept_failed" with that review$`, w.stepVerifyAcceptFailedA1265)
	sc.Step(`^the secretary's turn calls add_task with fixes "T-2" for "Birch" reviewed by "Atlas", and add_task with accept true for "Atlas" reviewed by "Birch"$`, w.stepAddReworkAndAcceptA1265)
	sc.Step(`^T-4 is active and its first turn lists the remark that names T-2$`, w.stepVerifyReworkTurnA1265)
	sc.Step(`^T-5 is queued and starts when T-4 is done$`, w.stepRunReworkStartsAcceptA1265)
	sc.Step(`^when the review of T-5 passes REQ-1 is at stage "accepted"$`, m5FinalStep(w.m5World, w.stepPassSecondAcceptA1265))
}

// --- A12.63 ---

func (w *m9World) stepOwnerWritesRequestA1263() error {
	if err := w.setScript("claude", "m9-a1263-secretary.json"); err != nil {
		return err
	}
	if err := w.ownerPostMain("Show the connection path", nil); err != nil {
		return err
	}
	return w.waitFor("secretary offer_meeting turn finished", func() bool {
		_, ok := w.secCall("offer_meeting", false)
		_, cardOK := w.cardByStatus("meeting", "pending")
		return ok && cardOK && w.secretarySettled()
	})
}

func (w *m9World) stepVerifyPendingMeetingA1263() error {
	if _, ok := w.secCall("offer_meeting", false); !ok {
		return errors.New("expected offer_meeting call by secretary")
	}
	card, ok := w.cardByStatus("meeting", "pending")
	if !ok || card.Thread != nil {
		return fmt.Errorf("expected pending main-line meeting card, got %+v ok=%t", card, ok)
	}
	req, ok := w.reqByNum(1)
	if !ok || req.Stage != "offered" {
		return fmt.Errorf("expected REQ-1 offered, got %+v ok=%t", req, ok)
	}
	return nil
}

func (w *m9World) stepOwnerStartsMeetingA1263() error {
	if err := w.setScript("claude", "m9-a1263-atlas-group.json"); err != nil {
		return err
	}
	if err := w.setScript("codex", "m9-a1263-birch-group.json"); err != nil {
		return err
	}
	card, ok := w.cardByStatus("meeting", "pending")
	if !ok {
		return errors.New("no pending meeting card")
	}
	if err := w.ownerAct(card.ID, "start"); err != nil {
		return err
	}
	return w.waitFor("meeting ended and brief proposed", func() bool {
		_, ended := w.cardByStatus("meeting", "ended")
		_, briefPending := w.cardByStatus("brief", "pending")
		return ended && briefPending && w.secretarySettled()
	})
}

func (w *m9World) stepVerifyMeetingDoneA1263() error {
	if err := w.checkMeetOrder(w.atlasID, w.birchID, w.secID); err != nil {
		return err
	}
	card, ok := w.cardByStatus("meeting", "ended")
	if !ok || !m9MeetingEndedRound1(card.State) {
		return fmt.Errorf("meeting card state = %+v", card.State)
	}
	return w.checkOneEntryEach(w.atlasID, w.birchID, w.secID)
}

// checkOneEntryEach checks that the board holds one entry of each writer and
// no other.
func (w *m9World) checkOneEntryEach(writers ...string) error {
	var by []string
	for _, b := range w.browserBoards() {
		by = append(by, b.By)
	}
	slices.Sort(by)
	want := slices.Sorted(slices.Values(writers))
	if !slices.Equal(by, want) {
		return fmt.Errorf("board entries were written by %q, want one each by %q", by, want)
	}
	return nil
}

func (w *m9World) checkMeetOrder(wantOrder ...string) error {
	var meetMembers []string
	for _, tr := range w.turns() {
		if slices.ContainsFunc(tr.Items, func(it m5ItemTrace) bool { return it.Why == "meet" }) {
			meetMembers = append(meetMembers, tr.Key.Member)
		}
	}
	if !slices.Equal(meetMembers, wantOrder) {
		return fmt.Errorf("meet turn order = %v, want %v", meetMembers, wantOrder)
	}
	return nil
}

func m9MeetingEndedRound1(st *proto.CardState) bool {
	return st != nil && st.End != nil && *st.End == "ready" && st.Rounds != nil && *st.Rounds == 1
}

func (w *m9World) stepVerifyPendingBriefA1263() error {
	if _, ok := w.secCall("propose_brief", false); !ok {
		return errors.New("expected secretary propose_brief call")
	}
	card, ok := w.cardByStatus("brief", "pending")
	if !ok {
		return errors.New("expected pending brief card")
	}
	var body proto.BriefBody
	if err := json.Unmarshal(card.Body, &body); err != nil {
		return err
	}
	return w.checkStoryBrief(body)
}

// checkStoryBrief checks for REQ-1, one agreement, a task of Atlas, one of
// Birch and a last task with accept.
func (w *m9World) checkStoryBrief(b proto.BriefBody) error {
	req, ok := w.reqByNum(1)
	if !ok {
		return errors.New("no REQ-1")
	}
	var tasks []string
	for _, t := range b.Tasks {
		tasks = append(tasks, fmt.Sprintf("%s accept=%t", t.Assignee, bool(t.Accept)))
	}
	want := []string{w.atlasID + " accept=false", w.birchID + " accept=false", w.atlasID + " accept=true"}
	if b.Req != req.ID || len(b.Agreements) != 1 || !slices.Equal(tasks, want) {
		return fmt.Errorf("brief req=%q agreements=%d tasks=%q; want req %q, one agreement and tasks %q", b.Req, len(b.Agreements), tasks, req.ID, want)
	}
	return nil
}

func (w *m9World) stepOwnerConfirmsBriefA1263() error {
	brief, ok := w.cardByStatus("brief", "pending")
	if !ok {
		return errors.New("no pending brief card")
	}
	w.setMemberHeld(w.atlasID, true)
	w.setMemberHeld(w.birchID, true)
	if err := w.ownerAct(brief.ID, "confirm"); err != nil {
		return err
	}
	return w.waitFor("secretary board_read after brief confirm", func() bool {
		_, readOK := w.secCall("board_read", false)
		return readOK && len(w.browserTasks()) >= 3 && w.secretarySettled()
	})
}

func (w *m9World) stepVerifyBoardAfterConfirmA1263() error {
	res, err := w.lastBoardRead()
	if err != nil {
		return err
	}
	ag := w.atlasEntry(host.GroupSession)
	if ag == "" {
		return errors.New("no entry of Atlas in the meeting")
	}
	for _, want := range [][3]string{
		{ag, "agreement", "Owner"},
		{"T-1", "claim", ""},
		{"T-2", "claim", ""},
		{"T-3", "blocked", ""},
	} {
		if err := m9CheckBoardEntry(&res, want[0], want[1], want[2]); err != nil {
			return err
		}
	}
	return nil
}

func m9CheckBoardEntry(res *m9BoardReadPayload, id, kind, approved string) error {
	for _, e := range res.Entries {
		if e.ID != id {
			continue
		}
		if e.Kind != kind || (approved != "" && e.Approved != approved) {
			return fmt.Errorf("%s = %+v; want kind=%q approved=%q", id, e, kind, approved)
		}
		return nil
	}
	return fmt.Errorf("board_read missing %s in %+v", id, res.Entries)
}

func (w *m9World) stepClaimBlockUnblockA1263() error {
	if err := w.setScripts("m9-a1263-atlas-t1.json", "m9-a1263-birch-t2.json"); err != nil {
		return err
	}
	// Atlas's claim goes through; the gate after it holds Atlas's close.
	w.addMemberBeforeHook(w.atlasID, "board_put", func(host.Caller) error { return nil })
	closeGate := w.gateTool(w.atlasID, "board_put")
	w.t1SubmitGate = w.gateTool(w.atlasID, "submit_task")
	w.t2SubmitGate = w.gateTool(w.birchID, "submit_task")
	if err := w.driveClaimBeforeCloseA1263(closeGate); err != nil {
		return err
	}
	return w.waitUnblockedTurnA1263()
}

func (w *m9World) driveClaimBeforeCloseA1263(closeGate *m9ToolGate) error {
	n0 := w.cluster.Nodes[0]
	w.release(w.atlasID)
	if err := w.waitFor("Atlas E-4 claim created", func() bool { return w.hasBoard("claim", "path.go", "open") }); err != nil {
		return err
	}
	w.release(w.birchID)
	if err := w.waitFor("Birch blocked entry waiting on claim", func() bool {
		return w.hasBoard("blocked", "", "open") && w.taskSessionWaiting(n0, w.birchID)
	}); err != nil {
		return err
	}
	closeGate.open()
	return nil
}

func (w *m9World) waitUnblockedTurnA1263() error {
	if err := w.waitGateEntered("T-1 submit_task", w.t1SubmitGate); err != nil {
		return err
	}
	if err := w.waitGateEntered("T-2 submit_task", w.t2SubmitGate); err != nil {
		return err
	}
	return w.waitFor("Birch unblocked board turn", func() bool {
		_, ok := w.findTurn(m9IsBirchUnblockedTurn(w.birchID))
		return ok
	})
}

func (w *m9World) taskSessionWaiting(n *nodetest.Node, member string) bool {
	return w.sessionIs(n, func(s host.Session) bool { return s.Member == member && s.Kind == host.TaskSession }, host.Waiting)
}

func m9IsBirchUnblockedTurn(birchID string) func(m5TurnTrace) bool {
	return func(tr m5TurnTrace) bool {
		if tr.Key.Member != birchID || tr.Kind != host.ItemsTurn {
			return false
		}
		return slices.ContainsFunc(tr.Items, func(it m5ItemTrace) bool {
			return it.Why == "board" && it.Code == "unblocked"
		})
	}
}

func (w *m9World) hasBoard(kind, what, status string) bool {
	return slices.ContainsFunc(w.browserBoards(), func(b proto.BoardRow) bool {
		return b.Kind == kind && (what == "" || b.What == what) && b.Status == status
	})
}

func (w *m9World) taskAtStep(num int, state, step string) bool {
	t, ok := w.taskByNum(num)
	return ok && t.State == state && (step == "" || t.Step == step)
}

// lastBoardRead is the result of the secretary's last board_read.
func (w *m9World) lastBoardRead() (m9BoardReadPayload, error) {
	rec, ok := w.secCall("board_read", false)
	if !ok {
		return m9BoardReadPayload{}, errors.New("missing board_read record")
	}
	var res m9BoardReadPayload
	return res, json.Unmarshal([]byte(rec.Text), &res)
}

func m9CheckContainsAll(what, got string, wants ...string) error {
	for _, want := range wants {
		if !strings.Contains(got, want) {
			return fmt.Errorf("%s missing %q:\n%s", what, want, got)
		}
	}
	return nil
}

func m9CheckExcludesAll(what, got string, unwanted ...string) error {
	for _, bad := range unwanted {
		if strings.Contains(got, bad) {
			return fmt.Errorf("%s unexpectedly contained %q:\n%s", what, bad, got)
		}
	}
	return nil
}

func (w *m9World) stepSubmitAndPassBothA1263() error {
	n0 := w.cluster.Nodes[0]
	w.setMemberHeld(w.atlasID, true)
	w.setMemberHeld(w.birchID, true)
	w.t1SubmitGate.open()
	w.t2SubmitGate.open()
	if err := w.waitFor("both T-1 and T-2 submitted and task sessions dormant", func() bool {
		t1, ok1 := w.taskByNum(1)
		t2, ok2 := w.taskByNum(2)
		return ok1 && ok2 && t1.Step == "review" && t2.Step == "review" &&
			w.sessionDormantOrGone(n0, host.TaskSession, t1.ID) && w.sessionDormantOrGone(n0, host.TaskSession, t2.ID)
	}); err != nil {
		return err
	}
	return w.runPartReviewsA1263(n0)
}

func (w *m9World) runPartReviewsA1263(n0 *nodetest.Node) error {
	if err := w.setScript("codex", "m9-a1263-birch-rev-t1.json"); err != nil {
		return err
	}
	w.release(w.birchID)
	t1, _ := w.taskByNum(1)
	if err := w.waitFor("T-1 done and review session gone", func() bool {
		cur, ok := w.taskByNum(1)
		return ok && cur.State == "done" && w.sessionDormantOrGone(n0, host.ReviewSession, t1.ID) && w.secretarySettled()
	}); err != nil {
		return err
	}
	if err := w.setScript("claude", "m9-a1263-atlas-rev-t2.json"); err != nil {
		return err
	}
	if err := w.setScript("codex", "m9-a1263-birch-rev-t3.json"); err != nil {
		return err
	}
	w.addBeforeHook("submit_review", func(host.Caller) error {
		return w.setScript("claude", "m9-a1263-atlas-t3.json")
	})
	w.t3SubmitGate = w.gateTool("", "submit_task")
	w.release(w.atlasID)
	return w.waitFor("T-2 done and T-3 started", func() bool {
		t2, ok2 := w.taskByNum(2)
		t3, ok3 := w.taskByNum(3)
		return ok2 && ok3 && t2.State == "done" && t3.State == "active" && w.secretarySettled()
	})
}

func (w *m9World) stepVerifyAcceptTaskA1263() error {
	if err := w.waitGateEntered("T-3 submit_task", w.t3SubmitGate); err != nil {
		return err
	}
	t3, _ := w.taskByNum(3)
	tr, ok := w.firstTaskTurn(t3.ID)
	if !ok {
		return errors.New("T-3 first turn not recorded")
	}
	for _, want := range []string{"T-1", "feat/atlas-path", "1111111", "T-2", "feat/birch-view", "2222222"} {
		if !strings.Contains(tr.Text, want) {
			return fmt.Errorf("T-3 first turn missing %q:\n%s", want, tr.Text)
		}
	}
	w.archiveGate = w.gateTool("", "archive_requirement")
	w.t3SubmitGate.open()
	return w.waitFor("T-3 review passed", func() bool {
		cur, ok := w.taskByNum(3)
		return ok && cur.State == "done"
	})
}

func (w *m9World) stepVerifyReqAcceptedA1263() error {
	if err := w.waitFor("REQ-1 accepted and req_accepted notice", func() bool {
		req, ok := w.reqByNum(1)
		_, noticeOK := w.findTurn(m9HasNotice(w.secID, "req_accepted"))
		return ok && req.Stage == "accepted" && noticeOK
	}); err != nil {
		return err
	}
	return w.waitGateEntered("archive_requirement", w.archiveGate)
}

func m9HasNotice(member, code string) func(m5TurnTrace) bool {
	return func(tr m5TurnTrace) bool {
		if tr.Key.Member != member {
			return false
		}
		return slices.ContainsFunc(tr.Items, func(it m5ItemTrace) bool {
			return it.Why == "notice" && it.Code == code
		})
	}
}

func (w *m9World) stepSecretaryArchivesA1263() error {
	n0 := w.cluster.Nodes[0]
	w.archiveGate.open()
	return w.waitFor("REQ-1 archived and secretary settled", func() bool {
		req, ok := w.reqByNum(1)
		return ok && req.Stage == "archived" && req.Archived != nil && w.groupSessionDormantOrWaiting(n0, w.secID)
	})
}

func (w *m9World) stepVerifyArchivedAndNoteA1263() error {
	req, ok := w.reqByNum(1)
	if !ok || req.Stage != "archived" {
		return fmt.Errorf("REQ-1 stage = %q, want archived", req.Stage)
	}
	var matchingNote string
	for _, n := range w.browserNotes() {
		if strings.HasPrefix(n.Text, "REQ-1:") {
			matchingNote = n.Text
			break
		}
	}
	if matchingNote == "" {
		return fmt.Errorf("expected note starting with REQ-1:, got %+v", w.browserNotes())
	}
	return w.runNextGroupTaskWithNoteA1263(matchingNote)
}

func (w *m9World) runNextGroupTaskWithNoteA1263(note string) error {
	if err := w.setScript("claude", "m9-a1263-atlas-t4.json"); err != nil {
		return err
	}
	if err := w.ownerPostMain("@Atlas please start the next task.", []string{w.atlasID}); err != nil {
		return err
	}
	// The secretary's last turn takes the notice of T-4's start.
	var t4Turn m5TurnTrace
	if err := w.waitFor("T-4 first turn ended and the secretary settled", func() bool {
		t4, ok := w.taskByNum(4)
		if !ok {
			return false
		}
		tr, has := w.firstTaskTurn(t4.ID)
		t4Turn = tr
		return has && w.sessionDormantOrGone(w.cluster.Nodes[0], host.TaskSession, t4.ID) && w.secretarySettled()
	}); err != nil {
		return err
	}
	if !strings.Contains(t4Turn.Text, note) {
		return fmt.Errorf("T-4 first turn missing note %q:\n%s", note, t4Turn.Text)
	}
	return nil
}

func (w *m9World) stepVerifyReqCostA1263() error {
	req, ok := w.reqByNum(1)
	if !ok {
		return errors.New("missing REQ-1")
	}
	meet := map[string]int{}
	for _, c := range req.Cost {
		meet[c.AI] = c.Meet
	}
	for _, who := range []struct{ name, id string }{
		{"Atlas", w.atlasID}, {"Birch", w.birchID}, {"Secretary", w.secID},
	} {
		if meet[who.id] != 1 {
			return fmt.Errorf("REQ-1 cost meet for %s = %d, want 1 (full cost: %+v)", who.name, meet[who.id], req.Cost)
		}
	}
	return nil
}

// --- A12.64 ---

func (w *m9World) stepGivenTwoNodesPlanningA1264() error {
	if err := w.startStory(2); err != nil {
		return err
	}
	if err := w.setScript("claude", "m9-a1264-secretary.json"); err != nil {
		return err
	}
	if err := w.ownerPostMain("Cross-node deployment", nil); err != nil {
		return err
	}
	if err := w.waitFor("A12.64 pending meeting card", func() bool {
		_, ok := w.cardByStatus("meeting", "pending")
		return ok && w.secretarySettled()
	}); err != nil {
		return err
	}
	w.setMemberHeld(w.secID, true)
	card, _ := w.cardByStatus("meeting", "pending")
	if err := w.ownerAct(card.ID, "skip"); err != nil {
		return err
	}
	return w.waitFor("REQ-1 at planning", func() bool {
		req, ok := w.reqByNum(1)
		return ok && req.Stage == "planning"
	})
}

func (w *m9World) stepProposeBriefRefusedA1264() error {
	w.release(w.secID)
	return w.waitFor("propose_brief error recorded", func() bool {
		_, ok := w.secCall("propose_brief", true)
		return ok && w.secretarySettled()
	})
}

func (w *m9World) stepVerifyBriefRefusedA1264() error {
	rec, ok := w.secCall("propose_brief", true)
	if !ok {
		return errors.New("expected failing propose_brief tool record")
	}
	if !strings.HasPrefix(rec.Text, "conflict: ") {
		return fmt.Errorf("propose_brief error = %q, want conflict prefix", rec.Text)
	}
	for _, want := range []string{"shared repository", "an admin sets", "in the group's details"} {
		if !strings.Contains(rec.Text, want) {
			return fmt.Errorf("propose_brief error %q missing %q", rec.Text, want)
		}
	}
	return nil
}

func (w *m9World) stepOwnerSetsRepoA1264(repo string) error {
	n0 := w.cluster.Nodes[0]
	if _, err := w.ownerCmd(map[string]any{
		"t": "group", "op": "set", "n": w.nextID(), "ts": n0.Host.Now().UnixMilli(),
		"g": w.groupID, "repo": repo,
	}); err != nil {
		return err
	}
	return w.waitFor("group repo updated", func() bool {
		grp, ok := w.browserGroup()
		return ok && grp.Repo == repo
	})
}

// stepProposeBriefAgainA1264 wakes the secretary with an owner post in the
// main line; its next scripted turn proposes the brief again.
func (w *m9World) stepProposeBriefAgainA1264() error {
	if err := w.ownerPostMain("Shared repo set, propose brief again.", nil); err != nil {
		return err
	}
	return w.waitFor("propose_brief succeeded", func() bool {
		_, ok := w.secCall("propose_brief", false)
		return ok && w.secretarySettled()
	})
}

func (w *m9World) stepVerifyBriefPendingA1264() error {
	if _, ok := w.cardByStatus("brief", "pending"); !ok {
		return errors.New("expected pending brief card")
	}
	return nil
}

func (w *m9World) stepConfirmAndSubmitRepoA1264() error {
	w.setMemberHeld(w.birchID, true)
	if err := w.setScript("claude", "m9-a1264-atlas-t1.json"); err != nil {
		return err
	}
	brief, ok := w.cardByStatus("brief", "pending")
	if !ok {
		return errors.New("no pending brief card")
	}
	if err := w.ownerAct(brief.ID, "confirm"); err != nil {
		return err
	}
	if err := w.waitFor("T-1 in review after two submit_task attempts", func() bool {
		t1, ok := w.taskByNum(1)
		return ok && t1.Step == "review" && t1.Branch == "feat/site" && t1.Commit == "4444444" &&
			w.sessionDormantOrGone(w.cluster.Nodes[0], host.TaskSession, t1.ID) && w.secretarySettled()
	}); err != nil {
		return err
	}
	return w.checkSubmitRepoToolsA1264()
}

func (w *m9World) checkSubmitRepoToolsA1264() error {
	failed := slices.ContainsFunc(w.calls(w.atlasID, host.TaskSession, "submit_task", true), func(r m5ToolRecord) bool {
		return strings.HasPrefix(r.Text, "bad_request: ")
	})
	passed := len(w.calls(w.atlasID, host.TaskSession, "submit_task", false)) > 0
	if !failed || !passed {
		return fmt.Errorf("submit_task records failed=%t passed=%t", failed, passed)
	}
	return nil
}

// --- A12.65 ---

func (w *m9World) stepGivenFailedAcceptSetupA1265() error {
	if err := w.startStory(1); err != nil {
		return err
	}
	if err := w.setScript("claude", "m9-a1265-secretary.json"); err != nil {
		return err
	}
	if err := w.proposeAndConfirmA1265(); err != nil {
		return err
	}
	return w.advanceToT3ReviewA1265()
}

func (w *m9World) proposeAndConfirmA1265() error {
	if err := w.ownerPostMain("Stabilize connection path", nil); err != nil {
		return err
	}
	if err := w.waitFor("A12.65 pending meeting", func() bool {
		_, ok := w.cardByStatus("meeting", "pending")
		return ok && w.secretarySettled()
	}); err != nil {
		return err
	}
	card, _ := w.cardByStatus("meeting", "pending")
	if err := w.ownerAct(card.ID, "skip"); err != nil {
		return err
	}
	return w.waitFor("A12.65 pending brief", func() bool {
		_, ok := w.cardByStatus("brief", "pending")
		return ok && w.secretarySettled()
	})
}

func (w *m9World) advanceToT3ReviewA1265() error {
	n0 := w.cluster.Nodes[0]
	w.setMemberHeld(w.atlasID, true)
	w.setMemberHeld(w.birchID, true)
	brief, _ := w.cardByStatus("brief", "pending")
	if err := w.ownerAct(brief.ID, "confirm"); err != nil {
		return err
	}
	if err := w.waitFor("A12.65 brief confirmed and secretary settled", func() bool {
		return len(w.browserTasks()) >= 3 && w.secretarySettled()
	}); err != nil {
		return err
	}
	if err := w.setScripts("m9-a1265-atlas-t1.json", "m9-a1265-birch-t2.json"); err != nil {
		return err
	}
	if err := w.submitPartsBeforeReviewA1265(n0); err != nil {
		return err
	}
	return w.finishPartsAndSubmitT3A1265(n0)
}

func (w *m9World) submitPartsBeforeReviewA1265(n0 *nodetest.Node) error {
	g1 := w.gateTool(w.atlasID, "submit_task")
	g2 := w.gateTool(w.birchID, "submit_task")
	w.release(w.atlasID)
	w.release(w.birchID)
	if err := w.waitGateEntered("A12.65 T-1 submit_task", g1); err != nil {
		return err
	}
	if err := w.waitGateEntered("A12.65 T-2 submit_task", g2); err != nil {
		return err
	}
	w.setMemberHeld(w.atlasID, true)
	w.setMemberHeld(w.birchID, true)
	g1.open()
	g2.open()
	return w.waitFor("A12.65 T-1 and T-2 at review", func() bool {
		t1, _ := w.taskByNum(1)
		t2, _ := w.taskByNum(2)
		return w.taskAtStep(1, "active", "review") && w.taskAtStep(2, "active", "review") &&
			w.sessionDormantOrGone(n0, host.TaskSession, t1.ID) && w.sessionDormantOrGone(n0, host.TaskSession, t2.ID)
	})
}

func (w *m9World) finishPartsAndSubmitT3A1265(n0 *nodetest.Node) error {
	w.setMemberHeld(w.atlasID, true)
	w.setMemberHeld(w.birchID, true)
	if err := w.setScript("codex", "m9-a1265-birch-rev-t1.json"); err != nil {
		return err
	}
	w.release(w.birchID)
	t1, _ := w.taskByNum(1)
	if err := w.waitFor("A12.65 T-1 done", func() bool {
		return w.taskAtStep(1, "done", "") && w.sessionDormantOrGone(n0, host.ReviewSession, t1.ID) && w.secretarySettled()
	}); err != nil {
		return err
	}
	w.setMemberHeld(w.birchID, true)
	if err := w.setScript("claude", "m9-a1265-atlas-rev-t2.json"); err != nil {
		return err
	}
	w.addBeforeHook("submit_review", func(host.Caller) error {
		return w.setScript("claude", "m9-a1265-atlas-t3.json")
	})
	w.release(w.atlasID)
	return w.waitFor("A12.65 T-3 at review", func() bool {
		t3, _ := w.taskByNum(3)
		return w.taskAtStep(2, "done", "") && w.taskAtStep(3, "active", "review") &&
			w.sessionDormantOrGone(n0, host.TaskSession, t3.ID) && w.secretarySettled()
	})
}

func (w *m9World) stepBirchFailsAcceptA1265() error {
	if err := w.setScript("codex", "m9-a1265-birch-rev-t3.json"); err != nil {
		return err
	}
	w.addTaskGate = w.gateTool("", "add_task")
	w.release(w.birchID)
	if err := w.waitFor("T-3 cancelled and secretary board_read ran", func() bool {
		_, readOK := w.secCall("board_read", false)
		return w.taskAtStep(3, "cancelled", "") && readOK
	}); err != nil {
		return err
	}
	return w.waitGateEntered("secretary add_task", w.addTaskGate)
}

func (w *m9World) stepVerifyAcceptFailedA1265() error {
	res, err := w.lastBoardRead()
	if err != nil {
		return err
	}
	if !m9BoardHasText(&res, "T-3", "not passed, 60 of 90") {
		return fmt.Errorf("T-3 not passed text missing in board_read: %+v", res.Entries)
	}
	tr, ok := w.findTurn(m9HasNotice(w.secID, "accept_failed"))
	if !ok || !strings.Contains(tr.Text, "T-2 drops rtt_ms on reconnect.") {
		return fmt.Errorf("secretary accept_failed turn ok=%t text=%q", ok, tr.Text)
	}
	return nil
}

func m9BoardHasText(res *m9BoardReadPayload, id, substr string) bool {
	return slices.ContainsFunc(res.Entries, func(e m9BoardEntry) bool {
		return e.ID == id && strings.Contains(e.Text, substr)
	})
}

func (w *m9World) stepAddReworkAndAcceptA1265() error {
	if err := w.setScript("codex", "m9-a1265-birch-t4.json"); err != nil {
		return err
	}
	w.t4SubmitGate = w.gateTool("", "submit_task")
	w.addTaskGate.open()
	if err := w.waitFor("T-4 active, T-5 queued, secretary settled", func() bool {
		return w.taskAtStep(4, "active", "") && w.taskAtStep(5, "queued", "") && w.secretarySettled()
	}); err != nil {
		return err
	}
	return w.waitGateEntered("T-4 submit_task", w.t4SubmitGate)
}

func (w *m9World) stepVerifyReworkTurnA1265() error {
	if !w.taskAtStep(4, "active", "") {
		return fmt.Errorf("expected T-4 active, got %s", w.tasksBrief())
	}
	t4, _ := w.taskByNum(4)
	tr, ok := w.firstTaskTurn(t4.ID)
	if !ok {
		return errors.New("T-4 first turn not recorded")
	}
	if err := m9CheckContainsAll("T-4 turn", tr.Text, "T-2 drops rtt_ms on reconnect.", "This task reworks T-2"); err != nil {
		return err
	}
	return m9CheckExcludesAll("T-4 turn", tr.Text, "General acceptance note.")
}

func (w *m9World) stepRunReworkStartsAcceptA1265() error {
	t5, ok := w.taskByNum(5)
	if !ok || t5.State != "queued" {
		return fmt.Errorf("expected T-5 queued before T-4 finishes, got %+v ok=%t", t5, ok)
	}
	if err := w.setScript("claude", "m9-a1265-atlas-rev-t4.json"); err != nil {
		return err
	}
	w.addBeforeHook("submit_review", func(host.Caller) error {
		return w.setScript("claude", "m9-a1265-atlas-t5.json")
	})
	w.t5SubmitGate = w.gateTool("", "submit_task")
	w.t4SubmitGate.open()
	if err := w.waitFor("T-4 done and T-5 active", func() bool {
		t4, ok4 := w.taskByNum(4)
		cur5, ok5 := w.taskByNum(5)
		return ok4 && ok5 && t4.State == "done" && cur5.State == "active" && w.secretarySettled()
	}); err != nil {
		return err
	}
	return w.waitGateEntered("T-5 submit_task", w.t5SubmitGate)
}

func (w *m9World) stepPassSecondAcceptA1265() error {
	if err := w.setScript("codex", "m9-a1265-birch-rev-t5.json"); err != nil {
		return err
	}
	w.t5SubmitGate.open()
	return w.waitFor("T-5 done and REQ-1 accepted", func() bool {
		t5, ok5 := w.taskByNum(5)
		req, okR := w.reqByNum(1)
		return ok5 && okR && t5.State == "done" && req.Stage == "accepted" && w.secretarySettled()
	})
}
