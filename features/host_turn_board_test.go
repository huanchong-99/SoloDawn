//go:build acceptance

package features

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["host_turn_board"] = hostTurnBoardSteps
}

func hcbID(tag string) string {
	const pad = "_____________________"
	return (tag + pad)[:21] + "Q"
}

var (
	hcbGroup  = hcbID("hcb-group")
	hcbReq3   = hcbID("hcb-req3")
	hcbBrief  = hcbID("hcb-brief")
	hcbReport = hcbID("hcb-report")
	hcbCard   = hcbID("hcb-meeting")
	hcbReview = hcbID("hcb-review")
	hcbAlex   = hcbID("hcb-alex")
	hcbBob    = hcbID("hcb-bob")
	hcbAlexU  = hcbID("hcb-alexUser")
	hcbBobU   = hcbID("hcb-bobUser")
	hcbSec    = hcbID("hcb-secretary")
	hcbCedarH = hcbID("hcb-laptop")
)

// hcbHome is the board home of a scenario: it answers the sync at once and
// a fetch of a message from the messages it holds.
type hcbHome struct {
	done chan struct{}
	mu   sync.Mutex
	msgs map[string]json.RawMessage
}

func (f *hcbHome) Send(any) error               { return nil }
func (f *hcbHome) Path() string                 { return "local" }
func (f *hcbHome) PathChanged() <-chan struct{} { return nil }
func (f *hcbHome) Done() <-chan struct{}        { return f.done }

func (f *hcbHome) Request(_ context.Context, build func(int64) any) (json.RawMessage, error) {
	switch req := build(1).(type) {
	case proto.Sync:
		return json.Marshal(proto.Synced{Type: "synced", Success: proto.Success{Re: 1, OK: true}, Group: req.Group, Seq: 1})
	case proto.FetchRow:
		f.mu.Lock()
		msg, ok := f.msgs[req.RowID]
		f.mu.Unlock()
		rows := []json.RawMessage{}
		if ok {
			rows = append(rows, msg)
		}
		return json.Marshal(proto.Fetched{Type: "fetched", Success: proto.Success{Re: 1, OK: true}, Rows: rows})
	case proto.FetchKind, proto.FetchThread:
		return json.Marshal(proto.Fetched{Type: "fetched", Success: proto.Success{Re: 1, OK: true}, Rows: []json.RawMessage{}})
	}
	return json.RawMessage(`{"re":1,"ok":true}`), nil
}

// hcbRunner is the session runtime of a scenario: it keeps the text of every
// turn it is given.
type hcbRunner struct {
	mu    sync.Mutex
	turns []hcbTurn
}

type hcbTurn struct {
	member string
	text   string
}

func (r *hcbRunner) Turn(_ context.Context, h *host.Host, key host.SessionKey, text string, _ host.Turn) error {
	if s, ok := h.Sessions.Get(key); ok && s.State == host.Dormant {
		h.Sessions.Move(key, host.Dormant, host.Working)
		h.Sessions.Move(key, host.Working, host.Waiting)
	}
	r.mu.Lock()
	r.turns = append(r.turns, hcbTurn{key.Member, text})
	r.mu.Unlock()
	return nil
}

func (r *hcbRunner) Answer(*host.Host, host.SessionKey, string, bool) error { return nil }

func (r *hcbRunner) Close(h *host.Host, key host.SessionKey) {
	if s, ok := h.Sessions.Get(key); ok && s.State != host.Dormant {
		h.Sessions.Move(key, s.State, host.Dormant)
	}
}

func (r *hcbRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.turns)
}

func (r *hcbRunner) last(member string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range slices.Backward(r.turns) {
		if t.member == member {
			return t.text, true
		}
	}
	return "", false
}

type hcbWorld struct {
	f       fixtures
	cleanup func(func())
	db      *store.Store
	h       *host.Host
	hostKey identity.Key
	homeKey identity.Key
	home    *hcbHome
	runner  *hcbRunner
	members map[string]string // name to member id
	tasks   map[int]string    // number to task id
	item    int64
	// reportText is the report of T-12 once it was submitted.
	reportText string
	// topic is the topic of the meeting of REQ-3.
	topic string
	// remarks are the remarks of the review a rework task's assign carries.
	remarks []proto.ReviewItem
	// fill are the labels of the lines of the cut order, by step, oldest first.
	fill map[int][]string
}

func hostTurnBoardSteps(sc *godog.ScenarioContext, f fixtures) {
	w := &hcbWorld{f: f, cleanup: afterScenario(sc)}
	sc.Step(`^a host of "Alex" with the AIs "Atlas" and "Birch" and the secretary on this computer, "Cedar" on another, and "Bob" on the list of "Atlas"$`, w.setup)
	sc.Step(`^the board home holds REQ-3 "([^"]+)" at stage "([^"]+)" with the shared repository "([^"]+)"$`, w.seedReq)
	sc.Step(`^the board home holds the tasks of REQ-3: T-11 of "Atlas" done with branch "([^"]+)" and commit "([^"]+)", T-12 of "Atlas" working, T-13 of "Birch" waiting for T-12$`, w.seedTasks)
	sc.Step(`^the board home holds the entries of the section example$`, w.seedSection)
	sc.Step(`^"([^"]+)" gets the assign item of T-(\d+)$`, w.assign)
	sc.Step(`^"([^"]+)" got the assign item of T-(\d+)$`, w.assign)
	sc.Step(`^the turn of "([^"]+)" is:$`, w.checkTurn)
	sc.Step(`^the turn of the secretary is:$`, func(want *godog.DocString) error { return w.checkTurn("Secretary", want) })
	sc.Step(`^T-12 was submitted with the report "([^"]+)"$`, w.submit)
	sc.Step(`^"([^"]+)" gets the review item of T-12$`, w.review)
	sc.Step(`^T-12 depends on T-11$`, w.dependOn11)
	sc.Step(`^the board home holds (\d+) lines of about 330 bytes for each of the nine steps of the cut order, besides an entry of "Atlas" and a question to it$`, w.seedFill)
	sc.Step(`^the section of "Atlas" is at most 6144 bytes and leaves out every line of the steps before step (\d+) and the oldest (\d+) of step (\d+), and nothing else$`, w.checkCut)
	sc.Step(`^it keeps T-12, T-11, the entry of "Atlas", the question to "Atlas" and ends with "([^"]+)"$`, w.checkKept)
	sc.Step(`^the board home holds version 3 of E-825 by "Birch", the question E-840 of "Birch" to "Atlas", version 2 of E-812 by "Atlas", T-13 working, and T-11 with a new message in its thread$`, w.changeBoard)
	sc.Step(`^"([^"]+)" gets a mention from "([^"]+)" in T-12 that says "([^"]+)"$`, w.mention)
	sc.Step(`^the board home released the claims E-801 and E-802 of "Birch" for T-12 before T-12 went to "Atlas"$`, w.seedReleased)
	sc.Step(`^the section of "([^"]+)" has the lines:$`, w.checkLines)
	sc.Step(`^the turn of "([^"]+)" has the lines:$`, w.checkLines)
	sc.Step(`^the turn of "([^"]+)" ends with:$`, w.checkEnd)
	sc.Step(`^the board home holds T-14 of "Birch" waiting for the approval of "Alex", REQ-4 "([^"]+)" in round 2 of its meeting with "Birch" speaking, REQ-5 "([^"]+)" offered to "Alex", and the archived REQ-1$`, w.seedDigest)
	sc.Step(`^the secretary gets the notice "([^"]+)" of REQ-3$`, w.notice)
	sc.Step(`^the board home holds version 2 of the agreement E-825 "([^"]+)", written by "([^"]+)" and approved by ("[^"]+"|nobody)$`, w.seedAgreement)
	sc.Step(`^"([^"]+)" gets the board item "([^"]+)" of E-(\d+)$`, w.boardItem)
	sc.Step(`^REQ-3 holds a design meeting of "Atlas" and "Birch" in round 1 on "([^"]+)"$`, w.seedMeeting)
	sc.Step(`^"([^"]+)" gets the meet item of REQ-3$`, w.meet)
	sc.Step(`^the board home holds the question E-840 of "Birch" to "Atlas" and the meeting in round 2$`, w.nextRound)
	sc.Step(`^T-13 is done without a branch, the acceptance T-19 of "Cedar" did not pass with 62 of 90 on branch "([^"]+)" and commit "([^"]+)", and T-20 is the new acceptance task of REQ-3 for "Atlas" with the plan "([^"]+)"$`, w.seedAcceptance)
	sc.Step(`^T-21 of "Atlas" reworks T-11 after the review of the acceptance T-19 with the remarks "([^"]+)" on T-11 and "([^"]+)" on T-13$`, w.seedRework)
	sc.Step(`^"([^"]+)" gets the assign item of T-21 with that review$`, w.assignRework)
}

func (w *hcbWorld) setup() error {
	db, err := store.Open(w.f.t.TempDir() + "/node.db")
	if err != nil {
		return err
	}
	w.db = db
	w.hostKey = identity.Key(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	w.homeKey = identity.Key(ed25519.NewKeyFromSeed([]byte(strings.Repeat("h", ed25519.SeedSize))))
	if err := w.seedSettings(); err != nil {
		return err
	}
	w.h, _, err = host.New(db, w.hostKey, func() time.Time { return time.UnixMilli(accNowMS) })
	if err != nil {
		return err
	}
	w.runner = &hcbRunner{}
	prev := host.Runner
	host.Runner = w.runner
	w.home = &hcbHome{done: make(chan struct{}), msgs: map[string]json.RawMessage{}}
	w.cleanup(func() {
		close(w.home.done)
		w.h.Settle()
		host.Runner = prev
		db.Close()
	})
	w.members, w.tasks, w.fill = map[string]string{"Alex": hcbAlex, "Bob": hcbBob, "Secretary": hcbSec}, map[int]string{}, map[int][]string{}
	w.seedMembers()
	return nil
}

func (w *hcbWorld) seedSettings() error {
	homes := accJSON([]proto.Home{{Group: proto.ID(hcbGroup), Home: w.homeKey.ID(), Name: "Website"}})
	write := func(tx *store.Tx) error {
		if _, err := tx.Exec("INSERT INTO setting(key, value) VALUES('homes', ?)", homes); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO setting(key, value) VALUES('owner', ?)", accJSON(hcbAlexU))
		return err
	}
	return w.db.Write(write)
}

func (w *hcbWorld) put(r, id string, v any) {
	w.h.Rows.Put(hcbGroup, r, id, json.RawMessage(accJSON(v)))
}

func (w *hcbWorld) seedMembers() {
	for name, user := range map[string]string{"Alex": hcbAlexU, "Bob": hcbBobU} {
		w.put("member", w.members[name], proto.HumanMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: w.members[name], Seq: 2}, Group: hcbGroup, Kind: "human", User: user, Name: name, LastSeen: 1},
			Role:      "member", Online: true,
		})
	}
	ais := []struct {
		name, cli, host, hostName, folder, account string
		allow                                      []string
	}{
		{"Atlas", "claude", w.hostKey.ID(), "workstation", "/home/dev/website", "api_key", []string{hcbBobU}},
		{"Birch", "codex", w.hostKey.ID(), "workstation", "/home/dev/review", "personal", []string{}},
		{"Cedar", "claude", hcbCedarH, "laptop", "/home/cedar/website", "personal", []string{}},
		{"Secretary", "claude", w.hostKey.ID(), "workstation", "/home/dev/website", "personal", []string{}},
	}
	for _, ai := range ais {
		id := cmpOr(w.members[ai.name], hcbID("hcb-"+strings.ToLower(ai.name)))
		w.members[ai.name] = id
		w.put("member", id, proto.AIMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id, Seq: 3}, Group: hcbGroup, Kind: "ai", User: hcbAlexU, Name: ai.name, LastSeen: 1},
			CLI:       ai.cli, Host: ai.host, HostName: ai.hostName, Workspace: ai.folder, Secretary: ai.name == "Secretary", Account: ai.account,
			Allow: ai.allow, Approvers: []string{hcbAlexU}, State: "waiting", Path: "local",
		})
		if ai.host == w.hostKey.ID() {
			w.h.Sessions.Create(host.Session{SessionKey: host.SessionKey{Group: hcbGroup, Member: id}, Kind: host.GroupSession, Folder: ai.folder, Agent: ai.cli, Home: w.homeKey.ID(), Name: ai.name, Secretary: ai.name == "Secretary"})
		}
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (w *hcbWorld) seedReq(title, stage, repo string) {
	w.put("group", hcbGroup, proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: hcbGroup, Seq: 1},
		Name:      "Website", Home: w.homeKey.ID(), Secretary: hcbSec, Pass: 90, PassFoundation: 70,
		Limits:  proto.Limits{Rounds: 10, ReviewRounds: 5, WakesPerHour: 100, TurnMinutes: 60, Failures: 3, AskDepth: 4, AskWaitS: 45, ApprovalWaitS: 600, IdleNoticeMinutes: 30},
		Created: 1, Reqs: 5, Repo: repo,
	})
	w.putReq(hcbReq3, 870, 3, title, stage, func(r *proto.ReqRow) {
		r.Cards, r.Cost = []string{hcbBrief}, []proto.ReqCost{{AI: w.members["Atlas"], Meet: 3, Work: 14}}
	})
	w.putMsg(hcbBrief, proto.MessageRow[proto.BriefBody, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: hcbBrief, Seq: 4}, Pos: 4, Group: hcbGroup, Main: true, By: hcbSec, Kind: "brief",
		Timestamp: accNowMS, Mentions: []string{}, State: &proto.CardState{Status: "confirmed"},
		Body: proto.BriefBody{
			Title: "Connection path", Goal: "Show the connection path and warn when relayed.",
			Criteria: []string{"The indicator follows a path change within 1 s"}, Scope: proto.BriefScope{In: []string{}, Out: []string{}},
			Tasks: []proto.BriefTask{{Title: "Node: report path changes", Assignee: w.members["Atlas"], Reviewer: w.members["Birch"], Depends: []int{}}},
			Pass:  90, Requester: hcbAlex, Req: hcbReq3,
		},
	})
}

func (w *hcbWorld) putReq(id string, pos int64, num int, title, stage string, mod func(*proto.ReqRow)) {
	r := proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: id, Seq: pos}, Pos: pos, Group: hcbGroup, Num: num, Title: title, Stage: stage,
		Requester: hcbAlex, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1,
	}
	mod(&r)
	w.put("req", id, r)
}

func (w *hcbWorld) putMsg(id string, v any) {
	w.home.mu.Lock()
	w.home.msgs[id] = json.RawMessage(accJSON(v))
	w.home.mu.Unlock()
}

// task writes T-<num> of REQ-3, a task of the brief, assigned to one AI and
// reviewed by the other of "Atlas" and "Birch".
func (w *hcbWorld) task(num int, title, assignee string, mod func(*proto.TaskRow)) {
	id := cmpOr(w.tasks[num], hcbID("hcb-task-"+strconv.Itoa(num)))
	w.tasks[num] = id
	reviewer := map[string]string{"Atlas": "Birch", "Birch": "Atlas", "Cedar": "Birch"}[assignee]
	t := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id, Seq: int64(100 + num)}, Group: hcbGroup, Num: num, Title: title,
		Origin: "brief", Brief: hcbBrief, State: "active", Step: "work", Assignee: w.members[assignee], Reviewer: w.members[reviewer],
		Pass: 90, Depends: []string{}, Created: 1, Req: hcbReq3,
	}
	mod(&t)
	w.put("task", id, t)
}

func noTaskMod(*proto.TaskRow) {}

func (w *hcbWorld) seedTasks(branch, commit string) {
	w.task(11, "Proto: the path event", "Atlas", func(t *proto.TaskRow) {
		t.State, t.Branch, t.Commit, t.Review = "done", branch, commit, &proto.Review{Round: 1, Score: 94, OK: true}
	})
	w.task(12, "Node: report path changes", "Atlas", noTaskMod)
	w.task(13, "Web: indicator and notice", "Birch", func(t *proto.TaskRow) {
		t.State, t.Depends, t.Wait = "queued", []string{w.tasks[12]}, &proto.TaskWait{Kind: "depends"}
	})
}

func entryRowID(pos int64) string {
	return hcbID("hcb-e" + strconv.FormatInt(pos, 10))
}

// entry writes E-<pos> of REQ-3, whose seq is its pos unless mod says else.
func (w *hcbWorld) entry(pos int64, kind, status, by, text string, mod func(*proto.BoardRow)) {
	row := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: entryRowID(pos), Seq: pos}, Pos: pos, Group: hcbGroup, Req: hcbReq3,
		Kind: kind, Status: status, Rev: 1, Text: text, By: w.members[by], Timestamp: 1, Ed: w.members[by], At: 1,
		Refs: []string{}, To: []string{},
	}
	mod(&row)
	w.put("board", row.ID, row)
}

func noBoardMod(*proto.BoardRow) {}

func (w *hcbWorld) seedSection() {
	w.entry(825, "agreement", "open", "Birch", "Path events use fields path, rtt_ms, since, limited.", func(r *proto.BoardRow) {
		r.OK = &proto.BoardApproval{By: hcbAlex, At: 1}
	})
	w.entry(830, "decision", "open", "Secretary", "The relay notice goes under the top bar.", noBoardMod)
	w.entry(822, "question", "open", "Birch", "Which fields does the path event carry?", func(r *proto.BoardRow) { r.To = []string{w.members["Atlas"]} })
	w.entry(820, "blocked", "open", "Birch", "Cannot wire the indicator before the event exists.", func(r *proto.BoardRow) {
		r.Task, r.Refs = w.tasks[13], []string{entryRowID(812)}
	})
	w.entry(812, "claim", "open", "Atlas", "Emit a path event on every switch.", func(r *proto.BoardRow) {
		r.Task, r.What = w.tasks[12], "internal/conn/switch.go"
	})
}

// push sends one inbox item to the host and waits for the turn it gives.
func (w *hcbWorld) push(it proto.Item, msg any) error {
	if w.item == 0 {
		w.h.Attach(w.homeKey.ID(), w.home)
	}
	w.item++
	it.Item = w.item
	wire := proto.InboxItem{Item: it}
	if msg != nil {
		wire.Msg = json.RawMessage(accJSON(msg))
	}
	want := w.runner.count() + 1
	w.h.Push(w.homeKey.ID(), json.RawMessage(accJSON(proto.Inbox{Type: "inbox", Group: proto.ID(hcbGroup), Items: []proto.InboxItem{wire}})))
	return waitUntil(5*time.Second, "the turn of item "+strconv.FormatInt(w.item, 10), func() error {
		if w.runner.count() < want {
			return fmt.Errorf("%d turns", w.runner.count())
		}
		return nil
	})
}

func (w *hcbWorld) assign(name string, num int) error {
	return w.push(proto.Item{AI: proto.ID(w.members[name]), Why: "assign", Task: proto.ID(w.tasks[num])}, nil)
}

func (w *hcbWorld) turnOf(name string) (string, error) {
	text, ok := w.runner.last(w.members[name])
	if !ok {
		return "", fmt.Errorf("%s got no turn", name)
	}
	return text, nil
}

func (w *hcbWorld) checkTurn(name string, want *godog.DocString) error {
	got, err := w.turnOf(name)
	if err == nil && got != want.Content {
		err = fmt.Errorf("the turn of %s is:\n%s", name, got)
	}
	return err
}

func (w *hcbWorld) checkLines(name string, want *godog.DocString) error {
	got, err := w.turnOf(name)
	if err == nil && !strings.Contains(got, "\n"+want.Content+"\n") {
		err = fmt.Errorf("the turn of %s has not these lines:\n%s", name, got)
	}
	return err
}

func (w *hcbWorld) checkEnd(name string, want *godog.DocString) error {
	got, err := w.turnOf(name)
	if err == nil && !strings.HasSuffix(got, "\n"+want.Content) {
		err = fmt.Errorf("the turn of %s ends otherwise:\n%s", name, got)
	}
	return err
}

func (w *hcbWorld) submit(report string) {
	w.task(12, "Node: report path changes", "Atlas", func(t *proto.TaskRow) { t.Step, t.Report = "review", hcbReport })
	w.reportText = report
}

func (w *hcbWorld) review(name string) error {
	report := proto.MessageRow[proto.EmptyBody, proto.NoCard]{
		RowHeader: proto.RowHeader{Type: "msg", ID: hcbReport, Seq: 16}, Pos: 16, Group: hcbGroup, Thread: hcbPtr(w.tasks[12]),
		By: w.members["Atlas"], Kind: "report", Timestamp: accNowMS, Mentions: []string{}, Text: w.reportText,
	}
	return w.push(proto.Item{AI: proto.ID(w.members[name]), Why: "review", Task: proto.ID(w.tasks[12]), Msg: proto.ID(hcbReport)}, report)
}

func hcbPtr(s string) *string { return &s }

func (w *hcbWorld) dependOn11() {
	w.task(12, "Node: report path changes", "Atlas", func(t *proto.TaskRow) { t.Depends = []string{w.tasks[11]} })
}

// seedFill writes n lines for each step of the cut order (drivers.md 3.1),
// each about 330 bytes long, oldest first, and records their labels.
func (w *hcbWorld) seedFill(n int) {
	long := strings.Repeat("x", 290)
	w.fill[6] = []string{"T-13"}
	for i := range n {
		w.task(100+i, long[:270], "Birch", func(t *proto.TaskRow) { t.State, t.Review = "done", &proto.Review{Score: 90, OK: true} })
		w.task(600+i, long[:270], "Birch", noTaskMod)
		w.fill[1] = append(w.fill[1], "T-"+strconv.Itoa(100+i))
		w.fill[6] = append(w.fill[6], "T-"+strconv.Itoa(600+i))
		for step, kind := range map[int]string{2: "decision", 3: "claim", 4: "question", 5: "blocked", 7: "agreement", 8: "decision", 9: "agreement"} {
			pos := int64(step*100 + i)
			w.entry(pos, kind, "open", "Birch", long, func(r *proto.BoardRow) { w.fillEntry(r, step) })
			w.fill[step] = append(w.fill[step], "E-"+strconv.FormatInt(pos, 10))
		}
	}
	w.entry(50, "claim", "open", "Atlas", "Mine.", func(r *proto.BoardRow) { r.Task, r.What = w.tasks[12], "internal/conn" })
	w.entry(60, "question", "open", "Birch", "For you?", func(r *proto.BoardRow) { r.To = []string{w.members["Atlas"]} })
}

func (w *hcbWorld) fillEntry(r *proto.BoardRow, step int) {
	switch step {
	case 3:
		r.What = "part/" + strconv.FormatInt(r.Pos, 10)
	case 4:
		r.To = []string{w.members["Cedar"]}
	case 5:
		r.Refs = []string{entryRowID(50)}
	case 8, 9:
		r.OK = &proto.BoardApproval{By: hcbAlex, At: 1}
	}
}

// section is the section of the latest turn of "Atlas": the lines after its
// heading.
func (w *hcbWorld) section() ([]string, error) {
	text, err := w.turnOf("Atlas")
	_, after, found := strings.Cut(text, "your owner approved it):\n")
	if err == nil && !found {
		err = fmt.Errorf("no section in:\n%s", text)
	}
	return strings.Split(after, "\n"), err
}

func labels(lines []string) map[string]bool {
	out := map[string]bool{}
	for _, line := range lines {
		if label, _, ok := strings.Cut(strings.TrimPrefix(line, "- "), " "); ok && strings.HasPrefix(line, "- ") {
			out[label] = true
		}
	}
	return out
}

func (w *hcbWorld) checkCut(before, part, step int) error {
	lines, err := w.section()
	if err != nil {
		return err
	}
	if size := len(strings.Join(lines, "\n")); size > 6144 {
		return fmt.Errorf("the section has %d bytes", size)
	}
	shown := labels(lines)
	for s := 1; s <= 9; s++ {
		if err := w.checkStep(shown, s, before, part, step); err != nil {
			return fmt.Errorf("%w:\n%s", err, strings.Join(lines, "\n"))
		}
	}
	return nil
}

// checkStep says whether the lines of step s are left out as the cut order
// says: those of the steps before step, and the oldest part of step.
func (w *hcbWorld) checkStep(shown map[string]bool, s, before, part, step int) error {
	for i, label := range w.fill[s] {
		out := s < before || s == step && i < part
		if shown[label] == out {
			return fmt.Errorf("step %d: %s shown %v", s, label, shown[label])
		}
	}
	return nil
}

func (w *hcbWorld) checkKept(last string) error {
	lines, err := w.section()
	shown := labels(lines)
	for _, label := range []string{"T-12", "T-11", "E-50", "E-60"} {
		if err == nil && !shown[label] {
			err = fmt.Errorf("%s is left out", label)
		}
	}
	if err == nil && lines[len(lines)-1] != last {
		err = fmt.Errorf("the section ends with %q", lines[len(lines)-1])
	}
	return err
}

func (w *hcbWorld) changeBoard() {
	w.entry(825, "agreement", "open", "Birch", "Path events use fields path, rtt_ms, since.", func(r *proto.BoardRow) {
		r.Seq, r.Rev, r.OK = 901, 3, &proto.BoardApproval{By: hcbAlex, At: 1}
	})
	w.entry(840, "question", "open", "Birch", "Does the event fire on a relay switch too?", func(r *proto.BoardRow) {
		r.Seq, r.To = 902, []string{w.members["Atlas"]}
	})
	w.entry(812, "claim", "open", "Atlas", "Emit a path event on every switch, also back to direct.", func(r *proto.BoardRow) {
		r.Seq, r.Rev, r.Task, r.What = 903, 2, w.tasks[12], "internal/conn/switch.go"
	})
	w.task(13, "Web: indicator and notice", "Birch", func(t *proto.TaskRow) { t.Seq = 904 })
	w.task(11, "Proto: the path event", "Atlas", func(t *proto.TaskRow) {
		t.Seq, t.State, t.Branch, t.Commit, t.Review = 905, "done", "t11-proto", "9f2c1ab", &proto.Review{Round: 1, Score: 94, OK: true}
		t.Thread = proto.ThreadSummary{Count: 4}
	})
}

func (w *hcbWorld) mention(name, from, text string) error {
	id := hcbID("hcb-m" + strconv.FormatInt(w.item, 10))
	msg := proto.MessageRow[proto.EmptyBody, proto.NoCard]{
		RowHeader: proto.RowHeader{Type: "msg", ID: id, Seq: 20}, Pos: 20, Group: hcbGroup, Thread: hcbPtr(w.tasks[12]),
		By: w.members[from], Kind: "text", Timestamp: accNowMS, Mentions: []string{w.members[name]}, Text: text,
	}
	return w.push(proto.Item{AI: proto.ID(w.members[name]), Why: "mention", Task: proto.ID(w.tasks[12]), Msg: proto.ID(id)}, msg)
}

func (w *hcbWorld) seedReleased() {
	for pos, text := range map[int64]string{801: "Add the path field.", 802: "Wire the switch hook."} {
		w.entry(pos, "claim", "closed", "Birch", text, func(r *proto.BoardRow) {
			r.Rev, r.Ed, r.Why, r.Task, r.What = 2, "system", "released", w.tasks[12], "internal/conn"
		})
	}
}

func (w *hcbWorld) seedDigest(csv, icons string) {
	w.task(14, "Docs: describe the indicator", "Birch", func(t *proto.TaskRow) {
		t.Wait = &proto.TaskWait{Kind: "approval", Who: []string{hcbAlexU}, Since: 1}
	})
	w.putReq(hcbID("hcb-req4"), 955, 4, csv, "meeting", func(r *proto.ReqRow) {
		r.Meeting = &proto.ReqMeeting{Card: hcbCard, Attendees: []string{w.members["Atlas"], w.members["Birch"]}, Round: 2, At: w.members["Birch"], Ready: []string{}, Since: 1}
	})
	w.putReq(hcbID("hcb-req5"), 990, 5, icons, "offered", func(*proto.ReqRow) {})
	w.putReq(hcbID("hcb-req1"), 500, 1, "Old work", "archived", func(r *proto.ReqRow) { r.Archived = new(int64) })
}

func (w *hcbWorld) notice(code string) error {
	return w.push(proto.Item{AI: proto.ID(hcbSec), Why: "notice", Code: code, Req: proto.ID(hcbReq3)}, nil)
}

func (w *hcbWorld) seedAgreement(text, writer, approver string) {
	w.entry(825, "agreement", "open", writer, text, func(r *proto.BoardRow) {
		r.Rev = 2
		if approver != "nobody" {
			r.OK = &proto.BoardApproval{By: w.members[strings.Trim(approver, `"`)], At: 1}
		}
	})
}

func (w *hcbWorld) boardItem(name, code string, pos int64) error {
	return w.push(proto.Item{AI: proto.ID(w.members[name]), Why: "board", Code: code, Req: proto.ID(hcbReq3), Entry: proto.ID(entryRowID(pos))}, nil)
}

func (w *hcbWorld) seedMeeting(topic string) {
	w.topic = topic
	w.meetingRound(1)
}

func (w *hcbWorld) meetingRound(round int) {
	w.putReq(hcbReq3, 870, 3, "Show the connection path; warn when relayed", "working", func(r *proto.ReqRow) {
		r.Seq, r.Cards = int64(880+round), []string{hcbBrief, hcbCard}
		r.Cost = []proto.ReqCost{{AI: w.members["Atlas"], Meet: 3, Work: 14}}
		r.Meeting = &proto.ReqMeeting{Card: hcbCard, Attendees: []string{w.members["Atlas"], w.members["Birch"]}, Round: round, At: w.members["Atlas"], Ready: []string{}, Since: 1}
	})
}

func (w *hcbWorld) meet(name string) error {
	card := proto.MessageRow[proto.MeetingBody, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: hcbCard, Seq: 30}, Pos: 30, Group: hcbGroup, Main: true, By: hcbSec, Kind: "meeting",
		Timestamp: accNowMS, Mentions: []string{}, State: &proto.CardState{Status: "started"},
		Body: proto.MeetingBody{Req: hcbReq3, Title: "Show the connection path; warn when relayed", Topic: w.topic,
			Attendees: []string{w.members["Atlas"], w.members["Birch"]}, Requester: hcbAlex},
	}
	return w.push(proto.Item{AI: proto.ID(w.members[name]), Why: "meet", Msg: proto.ID(hcbCard), Req: proto.ID(hcbReq3)}, card)
}

func (w *hcbWorld) nextRound() {
	w.entry(840, "question", "open", "Birch", "Does the event fire on a relay switch too?", func(r *proto.BoardRow) {
		r.Seq, r.To = 902, []string{w.members["Atlas"]}
	})
	w.meetingRound(2)
}

func (w *hcbWorld) seedAcceptance(branch, commit, plan string) {
	w.task(12, "Node: report path changes", "Atlas", func(t *proto.TaskRow) { t.State = "cancelled" })
	w.task(13, "Web: indicator and notice", "Birch", func(t *proto.TaskRow) { t.State, t.Review = "done", &proto.Review{Score: 91, OK: true} })
	w.task(19, "Accept REQ-3", "Cedar", func(t *proto.TaskRow) {
		t.State, t.Accept, t.Branch, t.Commit, t.Review = "cancelled", true, branch, commit, &proto.Review{Round: 1, Score: 62}
	})
	w.task(20, "Accept REQ-3 again", "Atlas", func(t *proto.TaskRow) { t.Origin, t.Accept, t.Plan = "added", true, plan })
}

func (w *hcbWorld) seedRework(fixed, other string) {
	w.task(19, "Accept REQ-3", "Cedar", func(t *proto.TaskRow) {
		t.State, t.Accept, t.Review = "cancelled", true, &proto.Review{Round: 1, Score: 62}
	})
	w.task(21, "Rework the path event", "Atlas", func(t *proto.TaskRow) { t.Origin, t.Fixes = "added", w.tasks[11] })
	w.remarks = []proto.ReviewItem{{Text: fixed, Task: w.tasks[11]}, {Text: other, Task: w.tasks[13]}}
}

func (w *hcbWorld) assignRework(name string) error {
	review := proto.MessageRow[proto.ReviewBody, proto.NoCard]{
		RowHeader: proto.RowHeader{Type: "msg", ID: hcbReview, Seq: 60}, Pos: 60, Group: hcbGroup, Thread: hcbPtr(w.tasks[19]),
		By: w.members["Birch"], Kind: "review", Timestamp: accNowMS, Mentions: []string{},
		Body: proto.ReviewBody{Task: w.tasks[19], Num: 19, Title: "Accept REQ-3", Report: hcbReport, Round: 1, Score: 62, Pass: 90, Items: w.remarks},
	}
	return w.push(proto.Item{AI: proto.ID(w.members[name]), Why: "assign", Task: proto.ID(w.tasks[21]), Msg: proto.ID(hcbReview)}, review)
}
