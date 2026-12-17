//go:build acceptance

package features

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["home_task"] = func(sc *godog.ScenarioContext, _ fixtures) { homeTaskSteps(sc) }
}

type homeTaskStore struct {
	msgs     map[string]proto.MsgRow
	pending  []proto.MsgRow
	queued   []store.Item
	outcomes map[string]store.Outcome
}

func (d *homeTaskStore) Msg(id string) (proto.MsgRow, bool) {
	m, ok := d.msgs[id]
	return m, ok
}

func (d *homeTaskStore) Note(string) (proto.NoteRow, bool)         { return proto.NoteRow{}, false }
func (d *homeTaskStore) TypedNotes(string) []proto.NoteRow         { return nil }
func (d *homeTaskStore) Thread(*string, int64, int) []proto.MsgRow { return nil }
func (d *homeTaskStore) Pending() []proto.MsgRow                   { return d.pending }
func (d *homeTaskStore) Asked(int64) []proto.MsgRow                { return nil }
func (d *homeTaskStore) Queued() []store.Item                      { return d.queued }
func (d *homeTaskStore) OtherMember(string) bool                   { return false }
func (d *homeTaskStore) DeviceLog(string) []proto.Envelope         { return nil }

func (d *homeTaskStore) Receipt(signer, nonce string) (store.Outcome, error) {
	out, ok := d.outcomes[signer+" "+nonce]
	if !ok {
		return store.Outcome{}, sql.ErrNoRows
	}
	return out, nil
}

func (d *homeTaskStore) PutReceipt(signer, nonce string, _ int64, out store.Outcome) error {
	d.outcomes[signer+" "+nonce] = out
	return nil
}

type homeTaskWorld struct {
	now     time.Time
	state   *home.State
	store   *homeTaskStore
	members map[string]string
	keys    map[string]identity.Key
	request string
	brief   string
	lastEnv proto.Envelope
	lastBy  identity.Key
	results []home.Result
	items   []home.Item
	retired []int64
	seq     int
}

func homeTaskSteps(sc *godog.ScenarioContext) {
	w := &homeTaskWorld{now: time.UnixMilli(1763600000000)}
	homeTaskGivenSteps(sc, w)
	homeTaskActionSteps(sc, w)
	homeTaskCheckSteps(sc, w)
}

func homeTaskGivenSteps(sc *godog.ScenarioContext, w *homeTaskWorld) {
	sc.Step(`^a group home for task commands$`, w.setup)
	sc.Step(`^task 1 is active for "([^"]*)" from a confirmed brief$`, w.seedActiveTask)
	sc.Step(`^task 1 has a pending approval, a queued assign item and queued dependent task 2$`, w.seedCancelFixture)
	sc.Step(`^"([^"]*)" and "([^"]*)" were added with one folder on one computer$`, w.shareFolder)
	sc.Step(`^task (\d+) was given the model "([^"]*)" and the effort "([^"]*)"$`, w.giveChoice)
	sc.Step(`^"([^"]*)" runs another CLI, which offers the model "([^"]*)" with the efforts "([^"]*)"$`, w.offerModel)
}

func homeTaskActionSteps(sc *godog.ScenarioContext, w *homeTaskWorld) {
	sc.Step(`^"([^"]*)" starts a direct task titled "([^"]*)" for the owner's request$`, w.startDirect)
	sc.Step(`^the host of "([^"]*)" reports a "([^"]*)" failure on task (\d+)$`, w.reportFail)
	sc.Step(`^the host of "([^"]*)" sends the same failure command again$`, w.repeatLast)
	sc.Step(`^the (secretary|owner) (?:tries to resume|resumes) task (\d+)$`, w.resumeBy)
	sc.Step(`^the host of "([^"]*)" resumes task (\d+)$`, w.resumeByHost)
	sc.Step(`^the (secretary|owner) (?:tries to assign|assigns) task (\d+) to "([^"]*)"$`, w.assignBy)
	sc.Step(`^the (secretary|owner) (?:tries to pause|pauses) task (\d+)$`, w.pauseBy)
	sc.Step(`^task (\d+) is done$`, w.done)
	sc.Step(`^the (secretary|owner) (?:tries to cancel|cancels) task (\d+)$`, w.cancelBy)
	sc.Step(`^the host of "([^"]*)" reports task (\d+) pre-empted by the owner's request$`, w.preemptByHost)
}

func homeTaskCheckSteps(sc *godog.ScenarioContext, w *homeTaskWorld) {
	sc.Step(`^the home answers ok with task number (\d+)$`, w.checkStartedNum)
	sc.Step(`^the home answers ok to the task command$`, func() error { return w.checkLastCode("") })
	sc.Step(`^the home refuses the task command with "([^"]*)"$`, w.checkLastCode)
	sc.Step(`^both failure commands are answered ok and task (\d+) has (\d+) failure$`, w.checkRepeatedFail)
	sc.Step(`^task (\d+) is "([^"]*)" with no wait$`, func(num int, state string) error {
		return w.checkTask(num, state, "")
	})
	sc.Step(`^task (\d+) is "([^"]*)" waiting for "([^"]*)"$`, w.checkTask)
	sc.Step(`^task (\d+) has the model "([^"]*)" and the effort "([^"]*)"$`, w.checkChoice)
	sc.Step(`^task (\d+) has a task card in the main line$`, w.checkTaskCard)
	sc.Step(`^the home queued "([^"]*)"$`, w.checkQueued)
	sc.Step(`^task (\d+) has (\d+) failures and the home queued "([^"]*)"$`, w.checkForgiven)
	sc.Step(`^the thread of task (\d+) holds a "([^"]*)" system message (mentioning|for) the owner$`, w.checkSystemMsg)
	sc.Step(`^the thread of task (\d+) records that the (secretary|owner) handed it from "([^"]*)" to "([^"]*)"$`, w.checkHandOver)
	sc.Step(`^task (\d+) is "([^"]*)" waiting for "([^"]*)" set by the (secretary|owner)$`, w.checkPausedBy)
	sc.Step(`^the pending approval of task (\d+) is "([^"]*)" and its queued item is retired$`, w.checkCancelledEffects)
}

func (w *homeTaskWorld) nextID() proto.ID {
	w.seq++
	return exampleID("home task " + strconv.Itoa(w.seq))
}

func (w *homeTaskWorld) setup() error {
	browser, node, laptop := exampleKey("ht browser"), exampleKey("ht node"), exampleKey("ht laptop")
	w.keys = map[string]identity.Key{"owner": browser, "ai-one": laptop, "ai-two": node, "ai-three": node, "secretary": laptop}
	w.members = map[string]string{}
	for _, name := range []string{"owner", "secretary", "ai-one", "ai-two", "ai-three"} {
		w.members[name] = string(exampleID("ht member " + name))
	}
	grp := string(exampleID("ht group"))
	w.state = home.NewState(grp, node.ID(), browser.ID())
	log, err := homeLog([]identity.Key{browser, node, laptop})
	if err != nil {
		return err
	}
	w.state.Logs[log.User] = log
	w.state.Group = proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: grp}, Home: node.ID(), Secretary: w.members["secretary"],
		Limits: proto.Limits{Rounds: 10, Failures: 3},
	}
	owner := w.members["owner"]
	w.state.People[owner] = proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: owner}, Group: grp, Kind: "human", User: browser.ID()},
		Role:      "owner",
	}
	for _, name := range []string{"secretary", "ai-one", "ai-two", "ai-three"} {
		id := w.members[name]
		host := w.keys[name]
		w.state.AIs[id] = proto.AIMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id}, Group: grp, Kind: "ai", User: browser.ID(), Name: name},
			Host:      host.ID(), Workspace: "/work/" + name,
		}
	}
	w.state.Seq = 5
	w.request = string(w.nextID())
	w.brief = string(w.nextID())
	w.store = &homeTaskStore{
		msgs: map[string]proto.MsgRow{
			w.request: {RowHeader: proto.RowHeader{Type: "msg", ID: w.request}, By: owner, Kind: "text"},
			w.brief:   {RowHeader: proto.RowHeader{Type: "msg", ID: w.brief}, Kind: "brief", Body: json.RawMessage(`{"requester":"` + owner + `"}`)},
		},
		outcomes: map[string]store.Outcome{},
	}
	w.results, w.items, w.retired = nil, nil, nil
	return nil
}

func (w *homeTaskWorld) seedActiveTask(aiName string) error {
	taskID := string(w.nextID())
	w.state.Num = 1
	w.state.Tasks[taskID] = proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: taskID, Seq: 5}, Group: w.state.ID, Num: 1,
		Title: "Report path changes", Origin: "brief", Brief: w.brief,
		State: "active", Assignee: w.members[aiName],
		Depends: []string{}, Stats: proto.TaskStats{Started: w.now.UnixMilli() - 2000}, Created: w.now.UnixMilli() - 2000,
	}
	return nil
}

// seedCancelFixture gives task 1 a pending approval card, a queued assign
// item (inbox item 41) and a queued task 2 that depends on it.
func (w *homeTaskWorld) seedCancelFixture() error {
	t1 := w.taskByNum(1)
	t2ID := string(w.nextID())
	w.state.Num = 2
	w.state.Tasks[t2ID] = proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: t2ID, Seq: 6}, Group: w.state.ID, Num: 2,
		Title: "Dependent", Origin: "brief", Brief: w.brief,
		State: "queued", Assignee: w.members["ai-two"],
		Depends: []string{t1.ID}, Wait: &proto.TaskWait{Kind: "depends", Since: w.now.UnixMilli() - 1000},
	}
	cardID := string(w.nextID())
	body, err := json.Marshal(proto.ApprovalBody{
		Task: t1.ID, AI: t1.Assignee, Tool: "Bash", Command: "npm test", Category: "command", Approvers: []string{w.keys["owner"].ID()},
	})
	if err != nil {
		return err
	}
	card := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: cardID, Seq: 7}, Pos: 7, Group: w.state.ID,
		Thread: &t1.ID, Main: true, By: t1.Assignee, Kind: "approval", Timestamp: w.now.UnixMilli() - 500,
		Mentions: []string{w.members["owner"]}, Body: body, State: &proto.CardState{Status: "pending"},
	}
	w.store.msgs[cardID] = card
	w.store.pending = []proto.MsgRow{card}
	w.store.queued = []store.Item{{ID: 41, Group: w.state.ID, AI: t1.Assignee, Why: "assign", Task: &t1.ID}}
	return nil
}

// shareFolder gives the second AI the host and the workspace of the first.
func (w *homeTaskWorld) shareFolder(first, second string) error {
	a, b := w.state.AIs[w.members[first]], w.state.AIs[w.members[second]]
	b.Host, b.Workspace = a.Host, a.Workspace
	w.state.AIs[b.ID] = b
	w.keys[second] = w.keys[first]
	return nil
}

func (w *homeTaskWorld) giveChoice(num int, model, effort string) error {
	t := w.taskByNum(num)
	t.Model, t.Effort = model, effort
	w.state.Tasks[t.ID] = t
	return nil
}

func (w *homeTaskWorld) offerModel(aiName, model, efforts string) error {
	row := w.state.AIs[w.members[aiName]]
	row.CLI, row.Offers = "codex", []proto.ModelOffer{{Model: model, Efforts: strings.Split(efforts, ", ")}}
	w.state.AIs[row.ID] = row
	return nil
}

func (w *homeTaskWorld) checkChoice(num int, model, effort string) error {
	if t := w.taskByNum(num); t.Model != model || t.Effort != effort {
		return fmt.Errorf("task %d has the model %q and the effort %q, want %q and %q", num, t.Model, t.Effort, model, effort)
	}
	return nil
}

func (w *homeTaskWorld) dispatch(by identity.Key, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return w.sendEnv(by, by.Sign(string(raw)))
}

func (w *homeTaskWorld) sendEnv(by identity.Key, env proto.Envelope) error {
	res, err := home.Commands.Apply(w.state, w.store, w.store, env, w.now)
	if err != nil {
		return err
	}
	for _, r := range res.Rows {
		if msg, ok := r.Value().(proto.MsgRow); ok {
			w.store.msgs[msg.ID] = msg
			w.updatePending(msg)
		}
	}
	w.state.Commit(res)
	w.lastEnv, w.lastBy = env, by
	w.results = append(w.results, res)
	w.items = append(w.items, res.Items...)
	w.retired = append(w.retired, res.Retire...)
	return nil
}

func (w *homeTaskWorld) updatePending(msg proto.MsgRow) {
	for i, p := range w.store.pending {
		if p.ID == msg.ID {
			w.store.pending[i] = msg
		}
	}
}

func (w *homeTaskWorld) taskByNum(num int) proto.TaskRow {
	for _, t := range w.state.Tasks {
		if t.Num == num {
			return t
		}
	}
	return proto.TaskRow{}
}

func (w *homeTaskWorld) actor(who string) (identity.Key, proto.ID) {
	if who == "secretary" {
		return w.keys["secretary"], proto.ID(w.members["secretary"])
	}
	return w.keys["owner"], ""
}

func (w *homeTaskWorld) startDirect(aiName, title string) error {
	re := proto.ID(w.request)
	cmd := proto.TaskStart{
		TaskCommand: proto.TaskCommand{
			HomeCommand: proto.HomeCommand{
				Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID), As: proto.ID(w.members[aiName]),
			},
			Op: "start", ID: w.nextID(),
		},
		Title: title, Plan: "Update the notice.", Re: &re, Origin: "direct",
	}
	return w.dispatch(w.keys[aiName], cmd)
}

func (w *homeTaskWorld) reportFail(aiName, reason string, num int) error {
	w.items = nil
	cmd := proto.TaskFail{
		TaskCommand: proto.TaskCommand{
			HomeCommand: proto.HomeCommand{Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID)},
			Op:          "fail", ID: proto.ID(w.taskByNum(num).ID),
		},
		Reason: reason, Detail: reason + " detail",
	}
	return w.dispatch(w.keys[aiName], cmd)
}

func (w *homeTaskWorld) repeatLast() error { return w.sendEnv(w.lastBy, w.lastEnv) }

func (w *homeTaskWorld) resumeBy(who string, num int) error {
	w.items = nil
	by, as := w.actor(who)
	cmd := proto.TaskCommand{
		HomeCommand: proto.HomeCommand{Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID), As: as},
		Op:          "resume", ID: proto.ID(w.taskByNum(num).ID),
	}
	return w.dispatch(by, cmd)
}

func (w *homeTaskWorld) resumeByHost(aiName string, num int) error {
	w.items = nil
	cmd := proto.TaskCommand{
		HomeCommand: proto.HomeCommand{Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID)},
		Op:          "resume", ID: proto.ID(w.taskByNum(num).ID),
	}
	return w.dispatch(w.keys[aiName], cmd)
}

func (w *homeTaskWorld) assignBy(who string, num int, target string) error {
	w.items = nil
	by, as := w.actor(who)
	cmd := proto.TaskAssign{
		TaskCommand: proto.TaskCommand{
			HomeCommand: proto.HomeCommand{Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID), As: as},
			Op:          "assign", ID: proto.ID(w.taskByNum(num).ID),
		},
		Assignee: proto.ID(w.members[target]),
	}
	return w.dispatch(by, cmd)
}

func (w *homeTaskWorld) pauseBy(who string, num int) error {
	w.items = nil
	by, as := w.actor(who)
	cmd := proto.TaskCommand{
		HomeCommand: proto.HomeCommand{Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID), As: as},
		Op:          "pause", ID: proto.ID(w.taskByNum(num).ID),
	}
	return w.dispatch(by, cmd)
}

func (w *homeTaskWorld) cancelBy(who string, num int) error {
	w.items, w.retired = nil, nil
	by, as := w.actor(who)
	cmd := proto.TaskCommand{
		HomeCommand: proto.HomeCommand{Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID), As: as},
		Op:          "cancel", ID: proto.ID(w.taskByNum(num).ID),
	}
	return w.dispatch(by, cmd)
}

func (w *homeTaskWorld) preemptByHost(aiName string, num int) error {
	w.items = nil
	cmd := proto.TaskPreempted{
		TaskCommand: proto.TaskCommand{
			HomeCommand: proto.HomeCommand{Type: "task", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID)},
			Op:          "preempted", ID: proto.ID(w.taskByNum(num).ID),
		},
		Msg: proto.ID(w.request),
	}
	return w.dispatch(w.keys[aiName], cmd)
}

// done submits the completion report of the task's assignee.
func (w *homeTaskWorld) done(num int) error {
	w.items = nil
	t := w.taskByNum(num)
	tid, report := proto.ID(t.ID), w.nextID()
	submit := proto.Post[proto.EmptyBody]{
		HomeCommand: w.postHeader(report, t.Assignee), Kind: "report", Thread: &tid, Text: "Done in this folder.", Mentions: []proto.ID{}, Body: proto.EmptyBody{},
	}
	w.items = nil
	if err := w.dispatch(w.keyOf(t.Assignee), submit); err != nil {
		return err
	}
	return w.checkLastCode("")
}

func (w *homeTaskWorld) postHeader(nonce proto.ID, as string) proto.HomeCommand {
	return proto.HomeCommand{Type: "post", Nonce: nonce, Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID), As: proto.ID(as)}
}

// keyOf is the device of the host of an AI member.
func (w *homeTaskWorld) keyOf(member string) identity.Key { return w.keys[w.memberName(member)] }

func (w *homeTaskWorld) checkStartedNum(want int) error {
	last := w.results[len(w.results)-1]
	if !last.Answer.OK || last.Answer.Num != want {
		return fmt.Errorf("got answer %+v, want ok with num %d", last.Answer, want)
	}
	return nil
}

func (w *homeTaskWorld) checkLastCode(code string) error {
	last := w.results[len(w.results)-1]
	if last.Answer.Code != code || last.Answer.OK != (code == "") {
		return fmt.Errorf("got answer %+v (%s), want code %q", last.Answer, last.Msg, code)
	}
	return nil
}

func (w *homeTaskWorld) checkRepeatedFail(num, failures int) error {
	n := len(w.results)
	if !w.results[n-2].Answer.OK || !w.results[n-1].Answer.OK {
		return fmt.Errorf("answers were %+v and %+v", w.results[n-2].Answer, w.results[n-1].Answer)
	}
	if got := w.taskByNum(num).Failures; got != failures {
		return fmt.Errorf("task %d has %d failures, want %d", num, got, failures)
	}
	return nil
}

func (w *homeTaskWorld) checkTask(num int, state, wait string) error {
	t := w.taskByNum(num)
	gotWait := ""
	if t.Wait != nil {
		gotWait = t.Wait.Kind
	}
	if t.State != state || gotWait != wait {
		return fmt.Errorf("task %d is %s waiting %q, want %s waiting %q", num, t.State, gotWait, state, wait)
	}
	return nil
}

func (w *homeTaskWorld) checkPausedBy(num int, state, wait, who string) error {
	if err := w.checkTask(num, state, wait); err != nil {
		return err
	}
	if by := w.taskByNum(num).Wait.By; by != w.members[who] {
		return fmt.Errorf("task %d was paused by %q, want the %s", num, w.memberName(by), who)
	}
	return nil
}

func (w *homeTaskWorld) checkCancelledEffects(num int, cardStatus string) error {
	t := w.taskByNum(num)
	card := w.lastApprovalRow()
	if card.State == nil || card.State.Status != cardStatus {
		return fmt.Errorf("pending card of task %s ended as %+v, want %s", t.ID, card.State, cardStatus)
	}
	if !slices.Equal(w.retired, []int64{41}) {
		return fmt.Errorf("retired %v, want [41]", w.retired)
	}
	return nil
}

// lastApprovalRow is the approval card that the last command wrote.
func (w *homeTaskWorld) lastApprovalRow() proto.MsgRow {
	var card proto.MsgRow
	for _, r := range w.results[len(w.results)-1].Rows {
		if m, ok := r.Value().(proto.MsgRow); ok && m.Kind == "approval" {
			card = m
		}
	}
	return card
}

func (w *homeTaskWorld) checkTaskCard(num int) error {
	t := w.taskByNum(num)
	msg, ok := w.store.msgs[t.ID]
	if !ok || msg.Kind != "task" || msg.Thread != nil {
		return fmt.Errorf("missing main-line task card for %s: %+v", t.ID, msg)
	}
	return nil
}

func (w *homeTaskWorld) memberName(id string) string {
	for name, mid := range w.members {
		if mid == id {
			return name
		}
	}
	return id
}

func (w *homeTaskWorld) formatItem(it home.Item) string {
	parts := []string{it.Why, w.memberName(it.AI)}
	if with := w.assignMsg(it); with != "" {
		parts = append(parts, with)
	}
	if it.Code != "" {
		parts = append(parts, it.Code)
	}
	return strings.Join(parts, " ")
}

// assignMsg names the message an assign item carries: the request, the
// task's own message, or the hand-over that gave the task to its AI.
func (w *homeTaskWorld) assignMsg(it home.Item) string {
	switch {
	case it.Why != "assign" || it.Msg == "":
		return ""
	case it.Msg == w.request:
		return "with request"
	case it.Msg == it.Task:
		return "with its task message"
	case w.handsOver(it):
		return "with the hand-over"
	}
	return ""
}

// handsOver says whether an assign item names the system message reassigned
// that gave its task to its AI.
func (w *homeTaskWorld) handsOver(it home.Item) bool {
	m := w.store.msgs[it.Msg]
	var b proto.ReassignedBody
	json.Unmarshal(m.Body, &b)
	return m.Kind == "system" && b.Code == "reassigned" && b.Task == it.Task && b.To == it.AI
}

func (w *homeTaskWorld) checkQueued(want string) error {
	if want == "nothing" {
		if len(w.items) != 0 {
			return fmt.Errorf("expected no items, got %+v", w.items)
		}
		return nil
	}
	var got []string
	for _, it := range w.items {
		got = append(got, w.formatItem(it))
	}
	if strings.Join(got, ", ") != want {
		return fmt.Errorf("queued %q, want %q", strings.Join(got, ", "), want)
	}
	w.items = nil
	return nil
}

func (w *homeTaskWorld) checkForgiven(num, failures int, wantItems string) error {
	if got := w.taskByNum(num).Failures; got != failures {
		return fmt.Errorf("task %d has %d failures, want %d", num, got, failures)
	}
	return w.checkQueued(wantItems)
}

func (w *homeTaskWorld) checkSystemMsg(num int, code, mode string) error {
	t := w.taskByNum(num)
	owner := w.members["owner"]
	for _, m := range w.store.msgs {
		if homeTaskMatchesSys(m, t.ID, code, mode, owner) {
			return nil
		}
	}
	return fmt.Errorf("no %s system message (%s owner) in thread of task %d", code, mode, num)
}

// checkHandOver finds the system message of a hand-over in the task's thread,
// and sees that a notice of it names it.
func (w *homeTaskWorld) checkHandOver(num int, who, from, to string) error {
	t := w.taskByNum(num)
	want := proto.ReassignedBody{SystemCode: proto.SystemCode{Code: "reassigned"}, Task: t.ID, By: w.members[who], From: w.members[from], To: w.members[to]}
	for _, m := range w.store.msgs {
		var b proto.ReassignedBody
		json.Unmarshal(m.Body, &b)
		if m.Kind == "system" && m.Thread != nil && *m.Thread == t.ID && b == want {
			return w.noticeNames(m.ID)
		}
	}
	return fmt.Errorf("no system message in the thread of task %d says the %s handed it from %s to %s", num, who, from, to)
}

func (w *homeTaskWorld) noticeNames(record string) error {
	for _, it := range w.items {
		if it.Code == "reassigned" && it.Msg != record {
			return fmt.Errorf("the notice names %q, not the hand-over %q", it.Msg, record)
		}
	}
	return nil
}

func homeTaskMatchesSys(m proto.MsgRow, taskID, code, mode, owner string) bool {
	if m.Kind != "system" || m.Thread == nil || *m.Thread != taskID {
		return false
	}
	var b struct {
		Code string `json:"code"`
		By   string `json:"by"`
	}
	json.Unmarshal(m.Body, &b)
	if b.Code != code {
		return false
	}
	if mode == "mentioning" {
		return slices.Equal(m.Mentions, []string{owner})
	}
	return b.By == owner
}
