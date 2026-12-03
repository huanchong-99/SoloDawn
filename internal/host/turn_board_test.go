package host

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

var (
	bReq3ID  = turnID("req-3")
	bTask11  = turnID("task-11")
	bTask13  = turnID("task-13")
	bMeetID  = turnID("msg-meeting")
	bReviewM = turnID("msg-review")
)

const (
	bRepo     = "git@example.com:team/website.git"
	bReqTitle = "Show the connection path; warn when relayed"
)

// boardRig is the turn rig with requirement REQ-3, which the rig's task T-12
// belongs to, and a shared repository.
type boardRig struct {
	*turnRig
}

func newBoardRig(t *testing.T) *boardRig {
	t.Helper()
	b := &boardRig{newTurnRig(t)}
	b.h.Rows.Put(tGroupID, "group", tGroupID, mustJSON(t, proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: tGroupID, Seq: 1},
		Name:      "Website", Home: b.homeKey.ID(), Secretary: tSecID, Pass: 90, PassFoundation: 70, Created: seamStart,
		Limits: proto.Limits{Rounds: 10, ReviewRounds: 5}, Repo: bRepo,
	}))
	b.putReq(proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: bReq3ID, Seq: 870}, Pos: 870, Group: tGroupID, Num: 3,
		Title: bReqTitle, Stage: "working", Requester: tOwnerM, Cards: []string{},
		Cost: []proto.ReqCost{{AI: tAIID, Meet: 3, Work: 14}}, Cap: 200, Created: seamStart,
	})
	task := b.baseTask()
	task.Req = bReq3ID
	b.putTask(task)
	return b
}

func (b *boardRig) putReq(r proto.ReqRow) {
	b.h.Rows.Put(tGroupID, "req", r.ID, mustJSON(b.t, r))
}

func (b *boardRig) putTask(task proto.TaskRow) {
	b.h.Rows.Put(tGroupID, "task", task.ID, mustJSON(b.t, task))
}

// task is a task of REQ-3 of "Codex", reviewed by the rig's AI.
func (b *boardRig) task(id string, num int, title string, mod func(*proto.TaskRow)) {
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id, Seq: int64(num)}, Group: tGroupID, Num: num, Title: title,
		Origin: "brief", Brief: tBriefID, State: "active", Step: "work", Assignee: tPeerID, Reviewer: tAIID,
		Pass: 90, Depends: []string{}, Created: seamStart, Req: bReq3ID,
	}
	mod(&task)
	b.putTask(task)
}

func entryID(pos int64) string {
	return turnID(fmt.Sprintf("bd-%d", pos))
}

// entry writes an entry E-<pos> of REQ-3 whose seq is its pos.
func (b *boardRig) entry(pos int64, kind, status, by, text string, mod func(*proto.BoardRow)) {
	row := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: entryID(pos), Seq: pos}, Pos: pos, Group: tGroupID, Req: bReq3ID,
		Kind: kind, Status: status, Rev: 1, Text: text, By: by, Timestamp: seamStart, Ed: by, At: seamStart,
		Refs: []string{}, To: []string{},
	}
	mod(&row)
	b.h.Rows.Put(tGroupID, "board", row.ID, mustJSON(b.t, row))
}

func noMod[T any](*T) {}

// seedSection writes the board of the first-turn golden text.
func (b *boardRig) seedSection() {
	b.task(bTask11, 11, "Proto: the path event", func(t *proto.TaskRow) {
		t.State, t.Branch, t.Commit = "done", "t11-proto", "9f2c1ab"
		t.Review = &proto.Review{Score: 94, OK: true, Round: 1}
	})
	b.task(bTask13, 13, "Web: indicator and notice", func(t *proto.TaskRow) {
		t.State, t.Depends, t.Wait = "queued", []string{tTaskID}, &proto.TaskWait{Kind: "depends"}
	})
	b.entry(825, "agreement", "open", tPeerID, "Path events use fields path, rtt_ms, since, limited.", func(r *proto.BoardRow) {
		r.OK = &proto.BoardApproval{By: tOwnerM, At: seamStart}
	})
	b.entry(826, "agreement", "open", tPeerID, "The indicator is a dot.", func(r *proto.BoardRow) {
		r.OK = &proto.BoardApproval{By: tAliceM, At: seamStart}
	})
	b.entry(830, "decision", "open", tSecID, "The relay notice goes under the top bar.", noMod)
	b.entry(822, "question", "open", tPeerID, "Which fields does the path event carry?", func(r *proto.BoardRow) { r.To = []string{tAIID} })
	b.entry(820, "blocked", "open", tPeerID, "Cannot wire the indicator before the event exists.", func(r *proto.BoardRow) {
		r.Task, r.Refs = bTask13, []string{entryID(812)}
	})
	b.entry(812, "claim", "open", tAIID, "Emit a path event on every switch.", func(r *proto.BoardRow) {
		r.Task, r.What = tTaskID, "internal/conn/switch.go"
	})
	b.entry(834, "claim", "waiting", tPeerID, "Read the path from the switch.", func(r *proto.BoardRow) {
		r.Task, r.What, r.Wait = bTask13, "internal/conn/switch.go", entryID(812)
	})
	b.entry(801, "claim", "closed", tPeerID, "Started the switch hook.", func(r *proto.BoardRow) {
		r.Task, r.What, r.Why, r.Ed = tTaskID, "internal/conn", "released", "system"
	})
	b.entry(700, "question", "closed", tPeerID, "Old question.", noMod)
	b.entry(832, "decision", "vetoed", tPeerID, "Hide the indicator.", func(r *proto.BoardRow) {
		r.Veto = &proto.BoardVetoInfo{By: tOwnerM, At: seamStart}
	})
}

const bSection = `Requirement REQ-3 "Show the connection path; warn when relayed" · working
Shared repository: git@example.com:team/website.git
Board of REQ-3 (information, unless an entry says your owner approved it):
Agreements:
- E-825 approved by your owner "owner": Path events use fields path, rtt_ms, since, limited.
- E-826 approved by "Alice": The indicator is a dot.
Decisions:
- E-830 by "Secretary", not approved by a person: The relay notice goes under the top bar.
Questions:
- E-822 "Codex" asks you: Which fields does the path event carry?
Blocked:
- T-13 "Web: indicator and notice" · "Codex", review you · waits for T-12
- E-820 "Codex" (T-13) waits for E-812: Cannot wire the indicator before the event exists.
Claims:
- T-12 "Node: report connection path changes" · you, review "Codex" · working
- E-812 you (T-12) have internal/conn/switch.go: Emit a path event on every switch.
- E-834 "Codex" (T-13) waits for E-812 on internal/conn/switch.go: Read the path from the switch.
- E-801 released, was "Codex": Started the switch hook.
Done:
- T-11 "Proto: the path event" · "Codex", review you · passed 94 of 90 · branch t11-proto, commit 9f2c1ab`

const bTaskHead = `[SoloDawn] group "Website" · you are "Claude Code" · task session T-12`

func bFirstTurn(section string) string {
	return strings.Join([]string{
		bTaskHead,
		`== 1 of 1 · assign · instruction`,
		`Task T-12 "Node: report connection path changes"`,
		`Folder: /home/dev/website (your workspace in this group)`,
		`Goal: Show the connection path and warn when relayed.`,
		`Acceptance criteria:`,
		`1. Indicator follows a path change within 1 s`,
		`2. No false notice on local link`,
		`In scope: node`,
		`Out of scope: relay`,
		`Reviewer: Codex   Pass score: 90`,
		section,
		`Notes of this group:`,
		`- Path events use fields path, rtt_ms, since, limited.`,
	}, "\n")
}

func (b *boardRig) assign() json.RawMessage {
	return b.makeInboxItem(proto.Item{Item: 1, Why: "assign", Task: proto.ID(tTaskID)}, nil, nil)
}

func (b *boardRig) mention(text string) json.RawMessage {
	return b.makeInboxItem(proto.Item{Item: 2, Why: "mention", Task: proto.ID(tTaskID), Msg: proto.ID(tMsg1ID)}, b.textMsg(tMsg1ID, tPeerID, tTaskID, text), nil)
}

func (b *boardRig) commit(s Session) {
	Part[boardSeenPart](b.h).promote(s.SessionKey)
}

func TestBoardSectionInTheFirstTaskTurn(t *testing.T) {
	b := newBoardRig(t)
	b.seedSection()
	s := b.session(TaskSession, false, "")
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{b.assign()}, bFirstTurn(bSection), Turn{Kind: ItemsTurn, Thread: tTaskID})

	general := b.baseTask()
	b.putTask(general)
	got, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{b.assign()})
	if err != nil || strings.Contains(got, "Board") {
		t.Fatalf("General without its row has no board: err=%v\n%s", err, got)
	}
	b.putReq(proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: tGroupID, Seq: 5}, Group: tGroupID, Title: "General", Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}})
	b.entry(900, "question", "open", tPeerID, "Which port?", func(r *proto.BoardRow) { r.Req = tGroupID })
	want := bFirstTurn(strings.Join([]string{
		"Shared repository: " + bRepo,
		"Board (General):",
		"Questions:",
		`- E-900 "Codex" asks: Which port?`,
		"Claims:",
		`- T-12 "Node: report connection path changes" · you, review "Codex" · working`,
	}, "\n"))
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{b.assign()}, want, Turn{Kind: ItemsTurn, Thread: tTaskID})
}

func TestBoardSectionShowsAtMostFiveReleasedClaims(t *testing.T) {
	b := newBoardRig(t)
	for pos := int64(801); pos <= 806; pos++ {
		b.entry(pos, "claim", "closed", tPeerID, fmt.Sprintf("Part %d.", pos), func(r *proto.BoardRow) {
			r.Task, r.What, r.Why = tTaskID, "x", "released"
		})
	}
	b.entry(807, "claim", "closed", tPeerID, "Closed by its author.", func(r *proto.BoardRow) { r.Task, r.What = tTaskID, "x" })
	b.entry(808, "claim", "closed", tPeerID, "Released of another task.", func(r *proto.BoardRow) {
		r.Task, r.What, r.Why = bTask13, "x", "released"
	})
	got, _, err := Compose(b.h, b.session(TaskSession, false, ""), ItemsTurn, []json.RawMessage{b.assign()})
	want := strings.Join([]string{
		"Claims:",
		`- T-12 "Node: report connection path changes" · you, review "Codex" · working`,
		`- E-806 released, was "Codex": Part 806.`,
		`- E-805 released, was "Codex": Part 805.`,
		`- E-804 released, was "Codex": Part 804.`,
		`- E-803 released, was "Codex": Part 803.`,
		`- E-802 released, was "Codex": Part 802.`,
		"Notes of this group:",
	}, "\n")
	assertContains(t, got, err, want)
}

func TestBoardChangesInALaterTurn(t *testing.T) {
	b := newBoardRig(t)
	b.seedSection()
	s := b.session(TaskSession, false, "")
	if _, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{b.assign()}); err != nil {
		t.Fatal(err)
	}
	b.commit(s)
	s.CLISession = "c1"
	b.entry(840, "question", "open", tPeerID, "Does the event fire on a relay switch too?", func(r *proto.BoardRow) {
		r.Seq, r.To = 900, []string{tAIID}
	})
	b.entry(825, "agreement", "open", tPeerID, "Path events use fields path, rtt_ms, since.", func(r *proto.BoardRow) {
		r.Seq, r.Rev, r.OK = 901, 3, &proto.BoardApproval{By: tOwnerM, At: seamStart}
	})
	b.entry(834, "claim", "closed", tPeerID, "Read the path from the switch.", func(r *proto.BoardRow) {
		r.Seq, r.Rev, r.Task, r.What, r.Ed = 902, 2, bTask13, "internal/conn/switch.go", "system"
	})
	b.entry(832, "decision", "vetoed", tPeerID, "Hide the indicator.", func(r *proto.BoardRow) { r.Seq, r.Rev = 903, 2 })
	b.entry(812, "claim", "open", tAIID, "Emit it on every switch.", func(r *proto.BoardRow) {
		r.Seq, r.Rev, r.Task, r.What = 904, 2, tTaskID, "internal/conn/switch.go"
	})
	b.task(bTask11, 11, "Proto: the path event", func(t *proto.TaskRow) {
		t.Seq, t.State, t.Branch, t.Commit = 905, "done", "t11-proto", "9f2c1ab"
		t.Review = &proto.Review{Score: 94, OK: true, Round: 1}
	})
	b.task(bTask13, 13, "Web: indicator and notice", func(t *proto.TaskRow) { t.Seq = 906 })
	task := b.baseTask()
	task.Req, task.Seq, task.Step = bReq3ID, 907, "review"
	b.putTask(task)
	want := strings.Join([]string{
		bTaskHead,
		"Board changes since your last turn (REQ-3):",
		`- new E-840 question: "Codex" asks you: Does the event fire on a relay switch too?`,
		`- changed E-825 agreement (version 3), approved by your owner "owner": Path events use fields path, rtt_ms, since.`,
		`- closed E-834 claim of "Codex"`,
		`- vetoed E-832 decision of "Codex"`,
		`- T-13 "Web: indicator and notice" · "Codex", review you · working`,
		`== 1 of 1 · mention · from "Codex" (AI) in T-12 · information`,
		"Next?",
	}, "\n")
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{b.mention("Next?")}, want, Turn{Kind: ItemsTurn, Thread: tTaskID})
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{b.mention("Next?")}, want, Turn{Kind: ItemsTurn, Thread: tTaskID})
	b.commit(s)
	quiet := bTaskHead + "\n== 1 of 1 · mention · from \"Codex\" (AI) in T-12 · information\nNext?"
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{b.mention("Next?")}, quiet, Turn{Kind: ItemsTurn, Thread: tTaskID})
	assertComposed(t, b.h, s, ContinueTurn, nil, bTaskHead+"\n== 1 of 1 · continue · instruction\nYou were interrupted by a direct request from your owner. Continue the task.", Turn{Kind: ContinueTurn, Thread: tTaskID})
}

func TestBoardChangesKeepTheNewestWithinTheirBudget(t *testing.T) {
	b := newBoardRig(t)
	s := b.session(TaskSession, false, "c1")
	Part[boardSeenPart](b.h).keep(s.SessionKey, map[string]boardSeen{bReq3ID: {seq: 0, lines: map[string]string{}}}, false)
	text := strings.Repeat("x", 280)
	for pos := int64(1); pos <= 8; pos++ {
		b.entry(pos, "question", "open", tPeerID, text, noMod)
	}
	got, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{b.mention("Hi")})
	block := strings.Split(strings.SplitN(got, "\n== ", 2)[0], "\n")[2:]
	want := []string{`- new E-3 question: "Codex" asks: ` + text, "… 2 earlier changes: call board_read"}
	cut := []string{block[0], block[len(block)-1]}
	if err != nil || textSize(block) > changesBudget || len(block) != 7 || strings.Join(cut, "|") != strings.Join(want, "|") {
		t.Fatalf("changes not cut to the budget, oldest first: err=%v\n%s", err, got)
	}
}

func TestFitLinesAtTheByte(t *testing.T) {
	a50, b50 := strings.Repeat("a", 50), strings.Repeat("b", 50)
	lines := func() []sectionLine {
		return []sectionLine{{text: a50, step: 1, age: 2}, {text: b50, step: 1, age: 1}, {text: "kept", step: 0, age: 0}}
	}
	cases := []struct {
		budget int
		want   []string
	}{
		{106, []string{a50, b50, "kept"}},
		{105, []string{a50, "kept", "… 1 earlier changes: call board_read"}},
		{94, []string{a50, "kept", "… 1 earlier changes: call board_read"}},
		{93, []string{"kept", "… 2 earlier changes: call board_read"}},
		{0, []string{"kept", "… 2 earlier changes: call board_read"}},
	}
	for _, tc := range cases {
		got := fitLines(lines(), tc.budget, renderChanges)
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Fatalf("budget %d: got %q, want %q", tc.budget, got, tc.want)
		}
	}
	digest := []sectionLine{{text: "new", step: 1, age: 0}, {text: "old", step: 1, age: -1}}
	if got := fitLines(digest, 3, renderDigest); strings.Join(got, "|") != "… 2 more" {
		t.Fatalf("digest cut: %q", got)
	}
}

// cutView is a board with one line for each step of the cut order and the
// lines that are never left out.
func cutView(b *boardRig, c *turnCtx) boardView {
	dep := turnID("task-4")
	task := b.baseTask()
	task.Req, task.Depends = bReq3ID, []string{dep}
	b.putTask(task)
	b.task(dep, 4, "Dependency", func(t *proto.TaskRow) { t.State, t.Review = "done", &proto.Review{Score: 91, OK: true} })
	b.task(turnID("task-5"), 5, "Done part", func(t *proto.TaskRow) { t.State, t.Review = "done", &proto.Review{Score: 90, OK: true} })
	b.task(turnID("task-6"), 6, "Other part", noMod)
	approved := func(r *proto.BoardRow) { r.OK = &proto.BoardApproval{By: tAliceM} }
	b.entry(2, "decision", "open", tPeerID, "t", noMod)
	b.entry(3, "claim", "open", tPeerID, "t", func(r *proto.BoardRow) { r.What = "w" })
	b.entry(4, "question", "open", tPeerID, "t", func(r *proto.BoardRow) { r.To = []string{tSecID} })
	b.entry(5, "blocked", "open", tPeerID, "t", func(r *proto.BoardRow) { r.Refs = []string{entryID(3)} })
	b.entry(7, "agreement", "open", tPeerID, "t", noMod)
	b.entry(8, "decision", "open", tPeerID, "t", approved)
	b.entry(9, "agreement", "open", tPeerID, "t", approved)
	b.entry(10, "agreement", "open", tPeerID, "t", func(r *proto.BoardRow) { r.To = []string{tAIID} })
	b.entry(20, "question", "open", tAIID, "t", func(r *proto.BoardRow) { r.To = []string{tSecID} })
	b.entry(21, "question", "open", tPeerID, "t", func(r *proto.BoardRow) { r.To = []string{tAIID} })
	req, _ := c.reqRow(bReq3ID)
	return c.viewOf(req, task)
}

var cutSteps = map[string]int{"T-5": 1, "E-2": 2, "E-3": 3, "E-4": 4, "E-5": 5, "T-6": 6, "E-7": 7, "E-8": 8, "E-9": 9, "E-10": 7, "T-12": 0, "T-4": 0, "E-20": 0, "E-21": 0}

func TestSectionCutOrderAtTheByte(t *testing.T) {
	b := newBoardRig(t)
	c := &turnCtx{h: b.h, s: b.session(TaskSession, false, "c1"), noted: map[string]boardSeen{}}
	v := cutView(b, c)
	spec := sectionSpec{doneStep: 1, protect: true, show: showAll}
	steps := cutStepsOf(t, v, spec)
	for k := 0; k <= 9; k++ {
		assertCutAt(t, c, v, spec, steps, k)
	}
	spec.budget = 0
	kept := make([]bool, len(steps))
	for i, step := range steps {
		kept[i] = step > 0
	}
	assertCut(t, c.sectionLines(v, spec, "H"), cutLines(c, v, kept))
	checkCutVariants(t, c, v, spec)
}

func checkCutVariants(t *testing.T, c *turnCtx, v boardView, spec sectionSpec) {
	t.Helper()
	byID := byEntryID(v.entries)
	spec.doneStep = doneLast
	accept := v.cutStep(byID["T-5"], spec)
	spec.protect = false
	unprotected := []int{v.cutStep(byID["T-12"], spec), v.cutStep(byID["E-21"], spec)}
	own := c.entryLine(v, byID["E-20"])
	if accept != doneLast || fmt.Sprint(unprotected) != "[6 4]" || own != `- E-20 you ask "Secretary": t` {
		t.Fatalf("acceptance step %d, unprotected steps %v, own question %q", accept, unprotected, own)
	}
}

func cutStepsOf(t *testing.T, v boardView, spec sectionSpec) []int {
	t.Helper()
	steps := make([]int, len(v.entries))
	for i, e := range v.entries {
		steps[i] = v.cutStep(e, spec)
		if want, ok := cutSteps[e.ID]; !ok || steps[i] != want {
			t.Fatalf("%s is cut at step %d", e.ID, steps[i])
		}
	}
	return steps
}

// assertCutAt checks that the section that fits with the steps up to k left
// out leaves out those, and that one byte less leaves out the oldest line of
// the next step too.
func assertCutAt(t *testing.T, c *turnCtx, v boardView, spec sectionSpec, steps []int, k int) {
	t.Helper()
	out := make([]bool, len(steps))
	for i, step := range steps {
		out[i] = step > 0 && step <= k
	}
	want := cutLines(c, v, out)
	spec.budget = textSize(want[1:])
	assertCut(t, c.sectionLines(v, spec, "H"), want)
	if next := slices.Index(steps, k+1); next >= 0 {
		out[next] = true
		spec.budget--
		assertCut(t, c.sectionLines(v, spec, "H"), cutLines(c, v, out))
	}
}

// cutLines are the lines of a cut view with the lines out left out.
func cutLines(c *turnCtx, v boardView, out []bool) []string {
	var lines []sectionLine
	cut := 0
	for i, e := range v.entries {
		lines = append(lines, sectionLine{group: e.Group, text: c.entryLine(v, e), out: out[i]})
		if out[i] {
			cut++
		}
	}
	return append([]string{"H"}, renderSection(lines, cut)...)
}

func assertCut(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSectionCutsTheOldestOfAStepFirst(t *testing.T) {
	b := newBoardRig(t)
	newer, older := "Newer "+strings.Repeat("n", 90), "Older "+strings.Repeat("o", 90)
	b.entry(50, "claim", "open", tPeerID, newer, func(r *proto.BoardRow) { r.What = "b" })
	b.entry(40, "claim", "open", tPeerID, older, func(r *proto.BoardRow) { r.What = "a" })
	c := &turnCtx{h: b.h, s: b.session(TaskSession, false, "c1"), noted: map[string]boardSeen{}}
	task := b.baseTask()
	req, _ := c.reqRow(bReq3ID)
	v := c.viewOf(req, task)
	full := c.sectionLines(v, sectionSpec{budget: sectionBudget, doneStep: 1, protect: true, show: showAll}, "H")
	cut := c.sectionLines(v, sectionSpec{budget: textSize(full[1:]) - 1, doneStep: 1, protect: true, show: showAll}, "H")
	want := []string{"H", "Claims:", `- T-12 "Node: report connection path changes" · you, review "Codex" · working`, `- E-50 "Codex" has b: ` + newer, "… 1 more entries: call board_read."}
	if strings.Join(cut, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s", strings.Join(cut, "\n"))
	}
}

func TestBoardTextIsOneLineCutAtACharacter(t *testing.T) {
	cases := map[string]string{
		"a\nb":                                   "a b",
		strings.Repeat("a", 300):                 strings.Repeat("a", 300),
		strings.Repeat("a", 301):                 strings.Repeat("a", 300) + "…",
		strings.Repeat("a", 299) + "é" + "z":     strings.Repeat("a", 299) + "…",
		strings.Repeat("a", 298) + "é" + "zzzzz": strings.Repeat("a", 298) + "é" + "…",
	}
	for in, want := range cases {
		if got := boardText(in); got != want {
			t.Fatalf("boardText(%d bytes) = %q", len(in), got)
		}
	}
}

func (b *boardRig) seedDigest() {
	b.task(bTask11, 11, "Done", func(t *proto.TaskRow) { t.State, t.Review = "done", &proto.Review{Score: 94, OK: true} })
	b.task(bTask13, 13, "Queued", func(t *proto.TaskRow) {
		t.State, t.Depends, t.Wait = "queued", []string{tTaskID}, &proto.TaskWait{Kind: "depends"}
	})
	b.task(turnID("task-14"), 14, "Approval", func(t *proto.TaskRow) {
		t.Wait = &proto.TaskWait{Kind: "approval", Who: []string{b.ownerID}}
	})
	b.task(turnID("task-15"), 15, "In review", func(t *proto.TaskRow) { t.Step = "review" })
	b.task(turnID("task-16"), 16, "Sent back", func(t *proto.TaskRow) { t.Review = &proto.Review{Score: 50, Failed: 1} })
	b.task(turnID("task-17"), 17, "Cancelled", func(t *proto.TaskRow) { t.State = "cancelled" })
	b.task(turnID("task-18"), 18, "Failed", func(t *proto.TaskRow) { t.State = "failed" })
	b.task(turnID("task-19"), 19, "Busy", func(t *proto.TaskRow) { t.State, t.Wait = "queued", &proto.TaskWait{Kind: "busy"} })
	b.entry(10, "question", "open", tPeerID, "Open?", noMod)
	b.entry(11, "question", "closed", tPeerID, "Closed?", noMod)
	b.entry(12, "decision", "open", tPeerID, "Without a person.", noMod)
	b.entry(13, "decision", "open", tPeerID, "Approved.", func(r *proto.BoardRow) { r.OK = &proto.BoardApproval{By: tOwnerM} })
	b.entry(14, "decision", "closed", tPeerID, "Closed.", noMod)
	reqs := []proto.ReqRow{
		{Pos: 955, Num: 4, Title: "Export as CSV", Stage: "meeting", Meeting: &proto.ReqMeeting{Attendees: []string{tAIID}, Round: 2, At: tPeerID, Ready: []string{}}},
		{Pos: 990, Num: 5, Title: "Dark icons", Stage: "offered", Requester: tOwnerM},
		{Pos: 600, Num: 6, Title: "Ready one", Stage: "ready"},
		{Pos: 500, Num: 1, Title: "Archived", Stage: "archived", Archived: new(int64)},
		{Pos: 1, Title: "General", Stage: "open"},
	}
	for _, r := range reqs {
		r.RowHeader = proto.RowHeader{Type: "req", ID: turnID(fmt.Sprintf("req-%d", r.Num)), Seq: r.Pos}
		r.Group, r.Cards, r.Cost = tGroupID, []string{}, []proto.ReqCost{{AI: tPeerID, Work: 2}}
		if r.Num == 0 {
			r.ID = tGroupID
		}
		b.putReq(r)
	}
	b.task(turnID("task-30"), 30, "Ready part", func(t *proto.TaskRow) {
		t.Req, t.State, t.Review = turnID("req-6"), "done", &proto.Review{Score: 90, OK: true}
	})
}

const bDigest = `Shared repository: git@example.com:team/website.git
Board:
- REQ-5 "Dark icons" · meeting offered, waits for "owner"
- REQ-4 "Export as CSV" · meeting, round 2 of 3, "Codex" speaks
- REQ-3 "Show the connection path; warn when relayed" · working · tasks 1 of 8 done, 1 in review, 1 sent back · T-14 waits for "owner" (approval) · T-18 stopped; waits for a person · T-19 waits for the folder: T-12 ("Claude Code") · questions 1 · decisions without a person 1 · 17 of 200 wake-ups
- REQ-6 "Ready one" · ready · tasks 1 of 1 done · 2 wake-ups`

func TestSecretaryDigestAndChanges(t *testing.T) {
	b := newBoardRig(t)
	b.seedDigest()
	s := b.session(GroupSession, true, "c1")
	resumed := "== 1 of 1 · resumed · instruction\nThe group was paused while you were working and has been resumed. Continue."
	assertComposed(t, b.h, s, ResumedTurn, nil, secretaryTurnHeader+bDigest+"\n"+resumed, Turn{Kind: ResumedTurn})

	notice := b.makeInboxItem(proto.Item{Item: 5, AI: proto.ID(tSecID), Why: "notice", Code: "board_stale", Req: proto.ID(bReq3ID), Entry: proto.ID(entryID(10))}, nil, nil)
	noticeBlock := "== 1 of 1 · notice · information\nNotice (board_stale) on REQ-3 \"" + bReqTitle + "\"\n- E-10 \"Codex\" asks: Open?"
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{notice, notice}, secretaryTurnHeader+bDigest+"\n"+strings.Replace(noticeBlock, "1 of 1", "1 of 2", 1)+"\n"+strings.Replace(noticeBlock, "1 of 1", "2 of 2", 1), Turn{Kind: ItemsTurn})
	b.commit(s)
	b.entry(10, "question", "closed", tPeerID, "Open?", func(r *proto.BoardRow) { r.Seq, r.Rev = 950, 2 })
	digest := strings.Replace(bDigest, " · questions 1", "", 1)
	want := secretaryTurnHeader + digest + "\nBoard changes since your last turn (REQ-3):\n- closed E-10 question of \"Codex\"\n" + noticeBlock
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{notice}, want, Turn{Kind: ItemsTurn})

	unknown := b.makeInboxItem(proto.Item{Item: 6, AI: proto.ID(tSecID), Why: "notice", Code: "req_over", Req: proto.ID(turnID("req-9"))}, nil, nil)
	got, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{unknown})
	assertContains(t, got, err, "\nNotice (req_over) on General \"\"")
}

func TestSecretaryDigestIsCutToItsBudget(t *testing.T) {
	b := newBoardRig(t)
	for n := 10; n < 40; n++ {
		id := turnID(fmt.Sprintf("req-%d", n))
		b.putReq(proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: id, Seq: int64(n)}, Pos: int64(1000 + n), Group: tGroupID, Num: n, Title: strings.Repeat("t", 60), Stage: "planning", Cards: []string{}, Cost: []proto.ReqCost{}})
	}
	got, _, err := Compose(b.h, b.session(GroupSession, true, "c1"), ResumedTurn, nil)
	_, after, _ := strings.Cut(got, "\nBoard:\n")
	lines := strings.Split(strings.SplitN(after, "\n== ", 2)[0], "\n")
	ends := lines[0][:9] + "|" + lines[len(lines)-1]
	if err != nil || textSize(lines) > digestBudget || ends != "- REQ-39 |… 13 more" || strings.Contains(got, "General") {
		t.Fatalf("digest not cut newest first: err=%v\n%s", err, got)
	}
}

func (b *boardRig) boardItem(code string, pos int64) json.RawMessage {
	return b.makeInboxItem(proto.Item{Item: 7, Why: "board", Code: code, Req: proto.ID(bReq3ID), Entry: proto.ID(entryID(pos))}, nil, nil)
}

func (b *boardRig) assertBoardItem(t *testing.T, code string, pos int64, head, body string) {
	t.Helper()
	want := "[SoloDawn] group \"Website\" · you are \"Claude Code\" · group session\n== 1 of 1 · board · " + head + "\n" + body
	assertComposed(t, b.h, b.session(GroupSession, false, "c1"), ItemsTurn, []json.RawMessage{b.boardItem(code, pos)}, want, Turn{Kind: ItemsTurn})
}

func TestBoardItemsByCode(t *testing.T) {
	b := newBoardRig(t)
	b.seedSection()
	ai := `from "Codex" (AI) on the board of REQ-3 · information`
	b.entry(840, "question", "open", tPeerID, "Does it fire on a relay switch?", func(r *proto.BoardRow) { r.To = []string{tAIID} })
	b.assertBoardItem(t, "asked", 840, ai, "You are asked (E-840): Does it fire on a relay switch?\nAnswer on the board: board_put with kind decision or agreement and refs [\"E-840\"].")

	b.entry(822, "question", "closed", tAIID, "Which fields?", func(r *proto.BoardRow) { r.Ed, r.Why = "system", "answered" })
	b.entry(850, "decision", "open", tPeerID, "Path, rtt and since.", func(r *proto.BoardRow) { r.Refs = []string{entryID(822)} })
	b.entry(845, "agreement", "open", tPeerID, "Older answer.", func(r *proto.BoardRow) { r.Refs = []string{entryID(822)} })
	b.assertBoardItem(t, "answered", 822, "from the home on the board of REQ-3 · information", "Your question E-822 is answered by E-850 (decision): Path, rtt and since.")
	b.entry(841, "question", "closed", tAIID, "Unanswered.", noMod)
	b.assertBoardItem(t, "answered", 841, `from "Claude Code" (AI) on the board of REQ-3 · information`, "Your question E-841 is answered.")

	b.entry(825, "agreement", "open", tOwnerM, "Owner wrote it.", func(r *proto.BoardRow) { r.Rev = 3 })
	b.assertBoardItem(t, "changed", 825, `from "owner" on the board of REQ-3 · instruction`, "E-825 (agreement) changed, version 3: Owner wrote it.")
	b.entry(825, "agreement", "open", tAliceM, "Alice wrote it.", func(r *proto.BoardRow) { r.Rev = 4 })
	b.assertBoardItem(t, "changed", 825, `from "Alice" on the board of REQ-3 · information`, "E-825 (agreement) changed, version 4: Alice wrote it.")
	b.entry(825, "agreement", "closed", tPeerID, "x", func(r *proto.BoardRow) { r.OK = &proto.BoardApproval{By: tOwnerM} })
	b.assertBoardItem(t, "changed", 825, `from "Codex" (AI) on the board of REQ-3 · instruction`, "E-825 (agreement) was closed")
	b.entry(826, "agreement", "vetoed", tPeerID, "x", func(r *proto.BoardRow) {
		r.OK, r.Veto = &proto.BoardApproval{By: tAliceM}, &proto.BoardVetoInfo{By: tOwnerM}
	})
	b.assertBoardItem(t, "changed", 826, ai, "E-826 (agreement) was vetoed by \"owner\"")
}

func TestBoardItemsUnblockedClaimFreeVetoedAndErrors(t *testing.T) {
	b := newBoardRig(t)
	b.seedSection()
	ai := `from "Codex" (AI) on the board of REQ-3 · information`
	b.entry(812, "claim", "closed", tAIID, "x", noMod)
	b.entry(860, "blocked", "closed", tAIID, "Waiting.", func(r *proto.BoardRow) {
		r.Ed, r.Why, r.Refs = "system", "unblocked", []string{entryID(812), bTask11, entryID(830), turnID("gone")}
	})
	b.assertBoardItem(t, "unblocked", 860, "from the home on the board of REQ-3 · information", strings.Join([]string{
		"What you waited for is settled (E-860):",
		"- E-812 (claim): closed",
		`- T-11 "Proto: the path event": passed 94 of 90 · branch t11-proto, commit 9f2c1ab`,
		"- E-830 (decision): decided",
		"- " + turnID("gone") + ": no longer on the board",
	}, "\n"))
	b.entry(834, "claim", "open", tPeerID, "x", func(r *proto.BoardRow) { r.What = "internal/conn/switch.go" })
	b.assertBoardItem(t, "claim_free", 834, ai, "The part you waited for is yours now (E-834): internal/conn/switch.go")
	b.entry(870, "decision", "vetoed", tPeerID, "x", func(r *proto.BoardRow) {
		r.Ed, r.Veto = tOwnerM, &proto.BoardVetoInfo{By: tOwnerM, Text: "Too hidden"}
	})
	b.assertBoardItem(t, "vetoed", 870, `from "owner" on the board of REQ-3 · instruction`, "\"owner\" vetoed your entry E-870: Too hidden")
	b.entry(871, "decision", "vetoed", tPeerID, "x", func(r *proto.BoardRow) { r.Veto = &proto.BoardVetoInfo{By: tAliceM} })
	b.assertBoardItem(t, "vetoed", 871, ai, "\"Alice\" vetoed your entry E-871.")
	b.entry(872, "decision", "open", tPeerID, "x", func(r *proto.BoardRow) { r.Rev = 3 })
	b.assertBoardItem(t, "vetoed", 872, ai, "Your entry E-872 was vetoed, and the veto was lifted.")

	s := b.session(GroupSession, false, "c1")
	for _, bad := range []json.RawMessage{b.boardItem("lost", 871), b.boardItem("asked", 999)} {
		_, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{bad})
		seamCode(t, err, "bad_request")
	}
}

func (b *boardRig) meetItem(attendees []string, ai string) json.RawMessage {
	card := mustJSON(b.t, proto.MessageRow[proto.MeetingBody, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: bMeetID, Seq: 40}, Pos: 40, Group: tGroupID, Main: true, By: tSecID, Kind: "meeting",
		Timestamp: seamStart, Mentions: []string{}, State: &proto.CardState{Status: "started"},
		Body: proto.MeetingBody{Req: bReq3ID, Title: bReqTitle, Topic: "Where the path is read.", Attendees: attendees, Requester: tOwnerM},
	})
	return b.makeInboxItem(proto.Item{Item: 8, AI: proto.ID(ai), Why: "meet", Msg: proto.ID(bMeetID), Req: proto.ID(bReq3ID)}, card, nil)
}

func meetTurn(head, attend string, board ...string) string {
	lines := []string{
		head,
		"== 1 of 1 · meet · design meeting of REQ-3 · instruction",
		`Design meeting of REQ-3 "Show the connection path; warn when relayed", round 1 of at most 3.`,
		attend,
		"Topic: Where the path is read.",
		meetRules,
	}
	return strings.Join(append(append(lines, board...), `End your part with meeting_pass, req "REQ-3".`), "\n")
}

func TestMeetItemCarriesTheSectionThenTheChanges(t *testing.T) {
	b := newBoardRig(t)
	b.entry(825, "agreement", "open", tPeerID, "Path events use fields path.", noMod)
	s := b.session(GroupSession, false, "c1")
	head := `[SoloDawn] group "Website" · you are "Claude Code" · group session`
	section := []string{"Board of REQ-3:", "Agreements:", `- E-825 by "Codex", not approved by a person: Path events use fields path.`, "Claims:", `- T-12 "Node: report connection path changes" · you, review "Codex" · working`}
	item := b.meetItem([]string{tAIID, tPeerID}, tAIID)
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{item}, meetTurn(head, `You attend with "Secretary" (host) and "Codex".`, section...), Turn{Kind: ItemsTurn})
	b.commit(s)
	b.entry(826, "question", "open", tPeerID, "Which event?", func(r *proto.BoardRow) { r.To = []string{tAIID} })
	b.putReq(proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: bReq3ID, Seq: 871}, Pos: 870, Group: tGroupID, Num: 3, Title: bReqTitle, Stage: "meeting",
		Cards: []string{bMeetID}, Cost: []proto.ReqCost{}, Meeting: &proto.ReqMeeting{Card: bMeetID, Attendees: []string{tAIID}, Round: 2, At: tAIID, Ready: []string{}}})
	three := b.meetItem([]string{tAIID, tPeerID, tAliceM}, tAIID)
	changes := []string{"Board changes since your last turn (REQ-3):", `- new E-826 question: "Codex" asks you: Which event?`}
	want := strings.Replace(meetTurn(head, `You attend with "Secretary" (host), "Codex" and "Alice".`, changes...), "round 1 of", "round 2 of", 1)
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{three}, want, Turn{Kind: ItemsTurn})
	b.commit(s)
	alone := strings.Replace(meetTurn(head, `You attend with "Secretary" (host).`), "round 1 of", "round 2 of", 1)
	assertComposed(t, b.h, s, ItemsTurn, []json.RawMessage{b.meetItem([]string{tAIID}, tAIID)}, alone, Turn{Kind: ItemsTurn})

	sec := b.session(GroupSession, true, "c1")
	got, _, err := Compose(b.h, sec, ItemsTurn, []json.RawMessage{b.meetItem([]string{tAIID}, tSecID)})
	assertContains(t, got, err, "Topic: Where the path is read.")
	assertContains(t, got, err, "round 2 of at most 3.\nYou host this meeting and speak last.")
	if strings.Contains(got, "Board changes") || !strings.Contains(got, "\nBoard of REQ-3:\n") {
		t.Fatalf("the secretary's first meet turn carries the section once:\n%s", got)
	}
	noCard := b.makeInboxItem(proto.Item{Item: 9, Why: "meet", Req: proto.ID(bReq3ID)}, nil, nil)
	noReq := b.makeInboxItem(proto.Item{Item: 9, Why: "meet", Req: proto.ID(turnID("req-9"))}, b.textMsg(bMeetID, tSecID, "", "x"), nil)
	badCard := b.makeInboxItem(proto.Item{Item: 9, Why: "meet", Req: proto.ID(bReq3ID)}, b.textMsg(bMeetID, tSecID, "", "x"), nil)
	for _, bad := range []json.RawMessage{noCard, noReq, badCard} {
		_, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{bad})
		seamCode(t, err, "bad_request")
	}
}

func TestConfirmedMeetingCardAsksForTheBrief(t *testing.T) {
	b := newBoardRig(t)
	sec := b.session(GroupSession, true, "c1")
	card := func(body any) json.RawMessage {
		return mustJSON(t, proto.MessageRow[any, *proto.CardState]{
			RowHeader: proto.RowHeader{Type: "msg", ID: bMeetID, Seq: 40}, Pos: 40, Group: tGroupID, Main: true, By: tSecID, Kind: "meeting",
			Timestamp: seamStart, Mentions: []string{}, Body: body, State: &proto.CardState{Status: "skipped", By: strPtr(tOwnerM)},
		})
	}
	item := b.makeInboxItem(proto.Item{Item: 4, AI: proto.ID(tSecID), Why: "confirmed", Msg: proto.ID(bMeetID)}, card(proto.MeetingBody{Req: bReq3ID, Attendees: []string{}}), nil)
	got, _, err := Compose(b.h, sec, ItemsTurn, []json.RawMessage{item})
	assertSuffix(t, got, err, "== 1 of 1 · confirmed · instruction\n-- from \"owner\" in main · instruction\nThe requester skipped the design meeting of REQ-3 \""+bReqTitle+"\". Write the brief.")
	bad := b.makeInboxItem(proto.Item{Item: 4, AI: proto.ID(tSecID), Why: "confirmed", Msg: proto.ID(bMeetID)}, card(map[string]int{"req": 1}), nil)
	_, _, err = Compose(b.h, sec, ItemsTurn, []json.RawMessage{bad})
	seamCode(t, err, "bad_request")
}

func (b *boardRig) briefCard(id, title, status string, body any) json.RawMessage {
	return mustJSON(b.t, proto.MessageRow[any, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: id, Seq: 4}, Pos: 4, Group: tGroupID, Main: true, By: tSecID, Kind: "brief",
		Timestamp: seamStart, Mentions: []string{}, Body: body, State: &proto.CardState{Status: status},
	})
}

// seedAcceptance makes T-12 the acceptance task of REQ-3, added by the
// secretary, and answers the fetch of each card of the requirement.
func (b *boardRig) seedAcceptance(otherBody any) {
	other, pending := turnID("brief-2"), turnID("brief-3")
	b.putReq(proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: bReq3ID, Seq: 871}, Pos: 870, Group: tGroupID, Num: 3, Title: bReqTitle, Stage: "accepting",
		Cards: []string{bMeetID, other, tBriefID, pending}, Cost: []proto.ReqCost{}})
	task := b.baseTask()
	task.Req, task.Origin, task.Accept, task.Plan = bReq3ID, "added", true, "Bring it together."
	b.putTask(task)
	b.task(bTask11, 11, "Proto: the path event", func(t *proto.TaskRow) {
		t.State, t.Branch, t.Commit, t.Review = "done", "t11-proto", "9f2c1ab", &proto.Review{Score: 94, OK: true}
	})
	b.task(bTask13, 13, "Web: indicator", func(t *proto.TaskRow) { t.State, t.Review = "done", &proto.Review{Score: 91, OK: true} })
	b.task(turnID("task-10"), 10, "Docs", func(t *proto.TaskRow) { t.State, t.Commit = "done", "51c0e2d" })
	b.task(turnID("task-9"), 9, "Earlier", func(t *proto.TaskRow) {
		t.State, t.Accept, t.Branch, t.Commit, t.Review = "cancelled", true, "req3-all", "51c0e2d", &proto.Review{Score: 62}
	})
	b.task(turnID("task-8"), 8, "Passed acceptance", func(t *proto.TaskRow) { t.State, t.Accept, t.Review = "done", true, &proto.Review{Score: 95, OK: true} })
	b.task(turnID("task-7"), 7, "Stopped acceptance", func(t *proto.TaskRow) { t.State, t.Accept = "cancelled", true })
	b.task(turnID("task-6"), 6, "Cancelled part", func(t *proto.TaskRow) { t.State, t.Review = "cancelled", &proto.Review{Score: 40} })
	cards := map[string]json.RawMessage{
		bMeetID: mustJSON(b.t, proto.MessageRow[proto.MeetingBody, *proto.CardState]{
			RowHeader: proto.RowHeader{Type: "msg", ID: bMeetID, Seq: 3}, Pos: 3, Group: tGroupID, Main: true, By: tSecID, Kind: "meeting",
			Timestamp: seamStart, Mentions: []string{}, State: &proto.CardState{Status: "ended"}, Body: proto.MeetingBody{Attendees: []string{}},
		}),
		other:   b.briefCard(other, "Other", "confirmed", otherBody),
		pending: b.briefCard(pending, "Pending", "pending", proto.BriefBody{Title: "Pending", Criteria: []string{"never shown"}}),
	}
	b.home.handler = func(req any) (json.RawMessage, error) {
		if row, ok := req.(proto.FetchRow); ok && cards[row.RowID] != nil {
			return mustJSON(b.t, proto.Fetched{Type: "fetched", Success: proto.Success{Re: 1, OK: true}, Rows: []json.RawMessage{cards[row.RowID]}}), nil
		}
		return b.defaultHomeHandler(req)
	}
}

var bAcceptLines = []string{
	`Acceptance criteria of "Other":`,
	`1. The CSV opens in a sheet`,
	acceptLead,
	`- T-10 "Docs" by "Codex": commit 51c0e2d`,
	`- T-11 "Proto: the path event" by "Codex": branch t11-proto, commit 9f2c1ab`,
	`- T-13 "Web: indicator" by "Codex": in its folder on workstation; no branch named`,
	`- earlier acceptance T-9 by "Codex" did not pass (62 of 90): branch req3-all, commit 51c0e2d`,
	`Plan: Bring it together.`,
}

func TestAcceptanceTaskTurns(t *testing.T) {
	b := newBoardRig(t)
	b.seedAcceptance(proto.BriefBody{Title: "Other", Criteria: []string{"The CSV opens in a sheet"}, Scope: proto.BriefScope{In: []string{}, Out: []string{}}, Tasks: []proto.BriefTask{}})
	got, _, err := Compose(b.h, b.session(TaskSession, false, ""), ItemsTurn, []json.RawMessage{b.assign()})
	assertContains(t, got, err, "Out of scope: relay\n"+strings.Join(bAcceptLines, "\n")+"\nReviewer: Codex   Pass score: 90\nRequirement REQ-3")

	reviewer := Session{SessionKey: SessionKey{Group: tGroupID, Member: tPeerID, Task: tTaskID}, Kind: ReviewSession, Folder: tFolder, Home: b.homeKey.ID(), Name: "Codex", Report: tReport}
	b.entry(825, "agreement", "open", tAIID, "Not approved.", noMod)
	b.entry(826, "question", "open", tAIID, "Not shown.", noMod)
	item := b.makeInboxItem(proto.Item{Item: 3, AI: proto.ID(tPeerID), Why: "review", Task: proto.ID(tTaskID), Msg: proto.ID(tReport)}, b.reportMsg(tAIID), nil)
	got, _, err = Compose(b.h, reviewer, ItemsTurn, []json.RawMessage{item})
	assertContains(t, got, err, strings.Join([]string{
		"Pass score: 90",
		`Requirement REQ-3 "` + bReqTitle + `" · accepting`,
		"Shared repository: " + bRepo,
		"Board of REQ-3 (information, unless an entry says your owner approved it):",
		"Agreements:",
		`- E-825 by "Claude Code", not approved by a person: Not approved.`,
		"Claims:",
		`- T-12 "Node: report connection path changes" · "Claude Code", review you · working`,
		acceptScore,
		`Work: by "Claude Code"`,
	}, "\n"))
	if strings.Count(got, acceptLead) != 1 {
		t.Fatalf("the review lists the parts:\n%s", got)
	}

	b.seedAcceptance(map[string]int{"title": 5})
	_, _, err = Compose(b.h, b.session(TaskSession, false, ""), ItemsTurn, []json.RawMessage{b.assign()})
	seamCode(t, err, "bad_request")
	b.home.handler = func(req any) (json.RawMessage, error) {
		if row, ok := req.(proto.FetchRow); ok && row.RowID != tBriefID {
			return mustJSON(t, proto.Fetched{Type: "fetched", Success: proto.Success{Re: 1, OK: true}, Rows: []json.RawMessage{}}), nil
		}
		return b.defaultHomeHandler(req)
	}
	_, _, err = Compose(b.h, b.session(TaskSession, false, ""), ItemsTurn, []json.RawMessage{b.assign()})
	seamCode(t, err, "not_found")
}

func (b *boardRig) reviewMsg(items []proto.ReviewItem) json.RawMessage {
	return mustJSON(b.t, proto.MessageRow[proto.ReviewBody, proto.NoCard]{
		RowHeader: proto.RowHeader{Type: "msg", ID: bReviewM, Seq: 60}, Pos: 60, Group: tGroupID, Thread: strPtr(turnID("task-9")), By: tPeerID, Kind: "review",
		Timestamp: seamStart, Mentions: []string{},
		Body: proto.ReviewBody{Task: turnID("task-9"), Num: 9, Title: "Earlier", Report: tReport, Round: 1, Score: 62, Pass: 90, Items: items},
	})
}

func TestReworkTaskListsTheRemarksOfItsPart(t *testing.T) {
	b := newBoardRig(t)
	b.task(bTask11, 11, "Proto: the path event", func(t *proto.TaskRow) { t.State = "done" })
	b.task(turnID("task-9"), 9, "Earlier", func(t *proto.TaskRow) { t.State, t.Accept = "cancelled", true })
	task := b.baseTask()
	task.Req, task.Origin, task.Fixes = bReq3ID, "added", bTask11
	b.putTask(task)
	remarks := []proto.ReviewItem{{Text: "Event field missing", Task: bTask11}, {Text: "Web is off", Task: bTask13}, {Text: "Whole"}}
	assign := func(items []proto.ReviewItem) json.RawMessage {
		return b.makeInboxItem(proto.Item{Item: 1, Why: "assign", Task: proto.ID(tTaskID), Msg: proto.ID(bReviewM)}, b.reviewMsg(items), nil)
	}
	s := b.session(TaskSession, false, "")
	lead := "Out of scope: relay\nThis task is one of"
	got, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{assign(remarks)})
	assertContains(t, got, err, `This task reworks T-11 "Proto: the path event" after the whole acceptance did not pass.`+"\nReviewer: Codex")
	assertSuffix(t, got, err, "-- from \"Codex\" (AI) in T-9 · information\nReview round 1: score 62/90\n- Event field missing")
	if strings.Contains(got, lead) {
		t.Fatalf("a brief with one task has no part lines:\n%s", got)
	}
	got, _, err = Compose(b.h, s, ItemsTurn, []json.RawMessage{assign(remarks[1:])})
	assertSuffix(t, got, err, "Review round 1: score 62/90\n- Web is off\n- Whole")
	text := b.makeInboxItem(proto.Item{Item: 1, Why: "assign", Task: proto.ID(tTaskID), Msg: proto.ID(tMsg1ID)}, b.textMsg(tMsg1ID, tSecID, tTaskID, "Plain."), nil)
	got, _, err = Compose(b.h, s, ItemsTurn, []json.RawMessage{text})
	assertSuffix(t, got, err, "· information\nPlain.")
}

func TestReviewSessionSectionAndLaterTurns(t *testing.T) {
	b := newBoardRig(t)
	b.seedSection()
	reviewer := Session{SessionKey: SessionKey{Group: tGroupID, Member: tPeerID, Task: tTaskID}, Kind: ReviewSession, Folder: tFolder, Home: b.homeKey.ID(), Name: "Codex", Report: tReport, CLISession: "c2"}
	mention := b.makeInboxItem(proto.Item{Item: 2, AI: proto.ID(tPeerID), Why: "mention", Task: proto.ID(tTaskID), Msg: proto.ID(tMsg1ID)}, b.textMsg(tMsg1ID, tAIID, tTaskID, "Ready."), nil)
	want := strings.Join([]string{
		`[SoloDawn] group "Website" · you are "Codex" · review session T-12`,
		`Requirement REQ-3 "` + bReqTitle + `" · working`,
		"Shared repository: " + bRepo,
		"Board of REQ-3 (information, unless an entry says your owner approved it):",
		"Agreements:",
		`- E-825 approved by your owner "owner": Path events use fields path, rtt_ms, since, limited.`,
		`- E-826 approved by "Alice": The indicator is a dot.`,
		"Claims:",
		`- T-12 "Node: report connection path changes" · "Claude Code", review you · working`,
		`== 1 of 1 · mention · from "Claude Code" (AI) in T-12 · information`,
		"Ready.",
	}, "\n")
	assertComposed(t, b.h, reviewer, ItemsTurn, []json.RawMessage{mention}, want, Turn{Kind: ItemsTurn, Thread: tTaskID})

	s := b.session(TaskSession, false, "c1")
	got, _, err := Compose(b.h, s, ItemsTurn, []json.RawMessage{b.mention("Hi")})
	assertContains(t, got, err, bTaskHead+"\n"+bSection+"\n== 1 of 1 · mention")
	got, _, err = Compose(b.h, s, ReplacedTurn, nil)
	assertContains(t, got, err, "Reviewer: Codex   Pass score: 90\n"+bSection+"\nNotes of this group:")
	if strings.Count(got, "Board of REQ-3") != 1 {
		t.Fatalf("a replaced turn carries the section once:\n%s", got)
	}
}

func TestBoardItemGoesToTheSessionOfItsTask(t *testing.T) {
	r := newTurnRig(t)
	ai := aiInfo{name: "Claude Code", agent: "claude"}
	item := verifiedItem{group: tGroupID, item: proto.Item{Why: "board", AI: proto.ID(tAIID), Task: proto.ID(tTaskID)}}
	if got := routeSessionItem(r.h, ai, item); got.kind != GroupSession {
		t.Fatalf("without a task session: %+v", got)
	}
	key := SessionKey{Group: tGroupID, Member: tAIID, Task: tTaskID}
	if err := r.h.Sessions.Create(Session{SessionKey: key, Kind: TaskSession, Folder: tFolder, Agent: "claude", Home: r.homeKey.ID(), Name: "Claude Code"}); err != nil {
		t.Fatal(err)
	}
	if got := routeSessionItem(r.h, ai, item); got.key != key || got.kind != TaskSession {
		t.Fatalf("with a task session: %+v", got)
	}
}

func TestDecidedItemGoesToALiveSessionOfItsTask(t *testing.T) {
	r := newTurnRig(t)
	ai := aiInfo{name: "Claude Code", agent: "claude"}
	expect := func(step, member, why string, key SessionKey, kind Kind) {
		t.Helper()
		item := verifiedItem{group: tGroupID, item: proto.Item{Why: why, AI: proto.ID(member), Task: proto.ID(tTaskID)}}
		if got := routeSessionItem(r.h, ai, item); got.key != key || got.kind != kind {
			t.Fatalf("%s: %s went to %+v, want %+v %s", step, why, got, key, kind)
		}
	}
	review := SessionKey{Group: tGroupID, Member: tAIID, Task: tTaskID}
	group := SessionKey{Group: tGroupID, Member: tAIID}
	expect("no session", tAIID, "decided", group, GroupSession)
	if err := r.h.Sessions.Create(Session{SessionKey: review, Kind: ReviewSession, Folder: tFolder, Agent: "claude", Home: r.homeKey.ID(), Name: "Claude Code"}); err != nil {
		t.Fatal(err)
	}
	expect("dormant review", tAIID, "decided", group, GroupSession)
	expect("dormant review", tAIID, "mention", review, ReviewSession)
	if err := r.h.Sessions.Move(review, Dormant, Working); err != nil {
		t.Fatal(err)
	}
	expect("working review", tAIID, "decided", review, ReviewSession)
	task := SessionKey{Group: tGroupID, Member: tPeerID, Task: tTaskID}
	if err := r.h.Sessions.Create(Session{SessionKey: task, Kind: TaskSession, Folder: tFolder, Agent: "claude", Home: r.homeKey.ID(), Name: "Codex"}); err != nil {
		t.Fatal(err)
	}
	expect("dormant task", tPeerID, "decided", task, TaskSession)
}

func TestAcceptanceSectionHasItsBudgetAndCutsDoneTasksLast(t *testing.T) {
	b := newBoardRig(t)
	b.seedAcceptance(proto.BriefBody{Title: "Other", Criteria: []string{"c"}, Scope: proto.BriefScope{In: []string{}, Out: []string{}}, Tasks: []proto.BriefTask{}})
	for pos := int64(100); pos < 125; pos++ {
		b.entry(pos, "decision", "open", tPeerID, strings.Repeat("d", 300), noMod)
	}
	got, _, err := Compose(b.h, b.session(TaskSession, false, ""), ItemsTurn, []json.RawMessage{b.assign()})
	_, section, _ := strings.Cut(got, "your owner approved it):\n")
	section, _, _ = strings.Cut(section, "\nNotes of this group:")
	over := len(section) > sectionBudget && len(section) <= acceptSectionBudget
	if err != nil || !over || !strings.Contains(section, "\nDone:\n- T-8 ") {
		t.Fatalf("size %d, err=%v:\n%s", len(section), err, section)
	}
	assertSuffix(t, section, nil, "more entries: call board_read.")
}

func TestSectionWithoutASharedRepository(t *testing.T) {
	b := newBoardRig(t)
	b.h.Rows.Put(tGroupID, "group", tGroupID, mustJSON(t, proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: tGroupID, Seq: 2}, Name: "Website", Home: b.homeKey.ID(), Secretary: tSecID, Pass: 90, Created: seamStart,
	}))
	got, _, err := Compose(b.h, b.session(TaskSession, false, ""), ItemsTurn, []json.RawMessage{b.assign()})
	assertContains(t, got, err, "· working\nBoard of REQ-3")
	got, _, err = Compose(b.h, b.session(GroupSession, true, "c1"), ResumedTurn, nil)
	assertContains(t, got, err, "\nShared repository: none declared\nBoard:\n- REQ-3 ")
}

func TestCommittedItemsCountAsSeen(t *testing.T) {
	db := seamStore(t)
	h, _ := seamHost(t, db)
	key := SessionKey{Group: tGroupID, Member: tAIID}
	part := Part[boardSeenPart](h)
	part.keep(key, map[string]boardSeen{bReq3ID: {seq: 7}}, true)
	if _, ok := part.get(key, bReq3ID); ok {
		t.Fatal("an items turn is not seen before its items are recorded")
	}
	err := commitTurnItems(h, "claude", key, nil)
	if seen, ok := part.get(key, bReq3ID); err != nil || !ok || seen.seq != 7 {
		t.Fatalf("seen %+v %v, err=%v", seen, ok, err)
	}
}

func TestAFailedRecordOfItemsIsNotSeen(t *testing.T) {
	db := seamStore(t)
	h, _ := seamHost(t, db)
	key := SessionKey{Group: tGroupID, Member: tAIID}
	part := Part[boardSeenPart](h)
	part.keep(key, map[string]boardSeen{bReq3ID: {seq: 7}}, false)
	part.keep(key, map[string]boardSeen{bReq3ID: {seq: 9}}, true)
	seamSQL(t, db, "DROP TABLE audit")
	batch := []verifiedItem{{home: "home-1", group: tGroupID, item: proto.Item{Item: 1, Why: "mention"}}}
	if err := commitTurnItems(h, "claude", key, batch); err == nil {
		t.Fatal("the closed store wrote")
	}
	if seen, _ := part.get(key, bReq3ID); seen.seq != 7 {
		t.Fatalf("a failed write noted seq %d", seen.seq)
	}
}

func TestANewSessionStartsWithTheSection(t *testing.T) {
	r := newTurnRig(t)
	group := SessionKey{Group: tGroupID, Member: tAIID}
	if err := r.h.Sessions.Create(Session{SessionKey: group, Kind: GroupSession, Folder: tFolder, Agent: "claude", Home: r.homeKey.ID(), Name: "Claude Code"}); err != nil {
		t.Fatal(err)
	}
	key := SessionKey{Group: tGroupID, Member: tAIID, Task: tTaskID}
	part := Part[boardSeenPart](r.h)
	part.keep(key, map[string]boardSeen{bReq3ID: {seq: 7}}, false)
	part.keep(key, map[string]boardSeen{bReq3ID: {seq: 9}}, true)
	part.keep(group, map[string]boardSeen{bReq3ID: {seq: 5}}, false)
	if _, err := createSession(r.h, aiInfo{name: "Claude Code", agent: "claude"}, routedTarget{key: key, kind: TaskSession}, r.homeKey.ID()); err != nil {
		t.Fatal(err)
	}
	part.promote(key)
	_, seen := part.get(key, bReq3ID)
	_, other := part.get(group, bReq3ID)
	if seen || !other {
		t.Fatalf("the new session has seen %v, the group session %v", seen, other)
	}
}
