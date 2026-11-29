package home_test

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The requirement of these tests, another one, the meeting card that created
// the first, an entry of its section, and a task the group had before the
// brief.
var breqReq, breqOther, breqMeeting, breqHeld, breqEarlier = id(70), id(71), id(72), id(73), id(74)

const (
	breqText  = "Path events use fields path, rtt_ms, since."
	breqRepo  = "this requirement would work on more than one computer and the group has no shared repository: an admin sets it in the group's details"
	breqStage = "planning"
)

// breqRow is a requirement of the owner at that stage, with its meeting card.
func breqRow(id string, num int, stage string) proto.ReqRow {
	return proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: id, Seq: 8}, Pos: 8, Group: groupID, Num: num, Title: "Show the path",
		Stage: stage, Requester: ownerID, Cards: []string{breqMeeting}, Cost: []proto.ReqCost{}, Cap: 200, Created: clock - 9000,
	}
}

// breqState is the group of the brief tests with the requirement breqReq,
// whose meeting has ended.
func breqState(t *testing.T) *home.State {
	t.Helper()
	s := briefState(t)
	s.Group.Reqs = 1
	s.Reqs[breqReq] = breqRow(breqReq, 1, breqStage)
	return s
}

// breqBody is the brief of the brief tests, for the requirement breqReq.
func breqBody() proto.BriefBody {
	body := briefBody()
	body.Req = breqReq
	return body
}

// breqEntry is an entry of the requirement breqReq that "C" wrote and
// changed once, which binds "A".
func breqEntry(kind, status string) proto.BoardRow {
	return proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: breqHeld, Seq: 9}, Pos: 9, Group: groupID, Req: breqReq, Kind: kind,
		Status: status, Rev: 2, Text: "The indicator reads the path from the switch.", By: briefC, Timestamp: clock - 8000,
		Ed: briefC, At: clock - 7000, Refs: []string{}, To: []string{briefA},
	}
}

// breqTask is a task that the group had before the brief, for "C" and
// reviewed by "A".
func breqTask(req, state string, accept bool) proto.TaskRow {
	return proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: breqEarlier}, Group: groupID, Num: 4, Title: "Earlier", Origin: "brief",
		State: state, Step: "work", Assignee: briefC, Reviewer: briefA, Pass: 85, Depends: []string{}, Req: req, Accept: proto.True(accept),
	}
}

// breqEntryID is the id the home gives the entry of an agreement of a brief
// that an act confirmed.
func breqEntryID(act byte, agreement int) string {
	h := sha256.Sum256(fmt.Appendf(nil, "SoloDawn brief agreement %s %d", id(act), agreement))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

func breqAgreement(text string, to ...string) proto.BriefAgreement {
	if to == nil {
		to = []string{}
	}
	return proto.BriefAgreement{Text: text, To: &to}
}

// breqConfirm posts a brief, has the owner confirm it with the nonce 50, and
// returns the card as it was posted, the act and the answer.
func breqConfirm(t *testing.T, s *home.State, body proto.BriefBody) (proto.MsgRow, proto.Envelope, home.Result) {
	t.Helper()
	card, d := briefPosted(t, s, body)
	act := briefAct(browser, 50, "confirm", card.ID, "")
	return card, act, briefApply(t, s, d, receipts{}, browser, act)
}

// breqTasks are the task rows of a result, in its order.
func breqTasks(res home.Result) []proto.TaskRow {
	var tasks []proto.TaskRow
	for _, row := range briefRows(res) {
		if task, ok := row.(proto.TaskRow); ok {
			tasks = append(tasks, task)
		}
	}
	return tasks
}

// A12.26, in the rows: a confirmed brief of a requirement gives its tasks
// the requirement, writes each agreement as an entry in the name of the
// brief's author, approved by who confirmed, approves the entry that an
// agreement names as it stands, and joins the cards of the requirement,
// which is at work from then on. Nobody is told of the entries.
func TestBreqConfirmWritesTheAgreementsAndJoinsTheCards(t *testing.T) {
	s := breqState(t)
	held := breqEntry("agreement", "open")
	s.Board[breqHeld] = held
	listed := s.Reqs[breqReq]
	listed.Cards = append(make([]string, 0, 2), breqMeeting)
	s.Reqs[breqReq] = listed
	body := breqBody()
	body.Agreements = []proto.BriefAgreement{breqAgreement(breqText, briefA), {Entry: breqHeld}}
	card, act, res := breqConfirm(t, s, body)
	equal(t, res.Answer, store.Outcome{OK: true})

	want := briefConfirmedRows(t, card, act, ownerID, 50, 12)
	for i, row := range want {
		if task, ok := row.(proto.TaskRow); ok {
			task.Req = breqReq
			want[i] = task
		}
	}
	ok := &proto.BoardApproval{By: ownerID, At: clock}
	made := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: breqEntryID(50, 0), Seq: 17}, Pos: 17, Group: groupID, Req: breqReq,
		Kind: "agreement", Status: "open", Rev: 1, Text: breqText, By: aiID, Timestamp: clock, Ed: aiID, At: clock,
		Refs: []string{}, To: []string{briefA}, OK: ok,
	}
	madeVersion := proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: made.ID + ":1", Seq: 18}, Pos: 18, Group: groupID, Entry: made.ID, Req: breqReq,
		N: 1, Kind: "agreement", Status: "open", Text: breqText, By: aiID, Timestamp: clock, Refs: []string{}, To: []string{briefA}, OK: ok,
	}
	approved := held
	approved.Seq, approved.Rev, approved.Ed, approved.At, approved.OK = 19, 3, ownerID, clock, ok
	approvedVersion := proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: breqHeld + ":3", Seq: 20}, Pos: 20, Group: groupID, Entry: breqHeld, Req: breqReq,
		N: 3, Kind: "agreement", Status: "open", Text: held.Text, By: ownerID, Timestamp: clock, Refs: []string{}, To: []string{briefA}, OK: ok,
	}
	req := breqRow(breqReq, 1, "working")
	req.Seq, req.Cards = 21, []string{breqMeeting, card.ID}
	req.Cost = []proto.ReqCost{{AI: briefA, Work: 1}, {AI: aiID, Work: 1}} // the foundation task assigned to briefA, and the secretary told of its brief
	equal(t, briefRows(res), append(want, made, madeVersion, approved, approvedVersion, req))

	one := briefTaskID(50, 0)
	equal(t, res.Items, []home.Item{
		{AI: briefA, Why: "assign", Task: one, Msg: one},
		{AI: aiID, Why: "confirmed", Msg: card.ID},
	})
	// The function wrote nothing into the state: the list of cards it holds has room for one more.
	equal(t, s.Reqs[breqReq].Cards[:2], []string{breqMeeting, ""})
}

// A decision is approved as an agreement is, and an agreement that binds
// nobody has an empty to. The second entry of a brief has an id of its own.
func TestBreqConfirmApprovesADecisionAndNumbersTheEntries(t *testing.T) {
	s := breqState(t)
	s.Board[breqHeld] = breqEntry("decision", "open")
	body := breqBody()
	body.Agreements = []proto.BriefAgreement{{Entry: breqHeld}, breqAgreement("Second.")}
	_, _, res := breqConfirm(t, s, body)
	equal(t, res.Answer, store.Outcome{OK: true})
	rows := briefRows(res)
	approved, made := rows[5].(proto.BoardRow), rows[7].(proto.BoardRow)
	equal(t, []any{approved.ID, approved.Kind, approved.Rev, *approved.OK}, []any{breqHeld, "decision", 3, proto.BoardApproval{By: ownerID, At: clock}})
	equal(t, []any{made.ID, made.Text, made.To, made.Rev}, []any{breqEntryID(50, 1), "Second.", []string{}, 1})
}

// A12.27: a brief without req is the brief it was. Its tasks have no
// requirement, also when they come after a task of one; it writes no row of
// the board; and the computers of its AIs are not counted.
func TestBreqABriefWithoutReqWritesNoRowOfTheBoard(t *testing.T) {
	s := breqState(t)
	s.Tasks[breqEarlier] = breqTask(breqReq, "done", false)
	far := s.AIs[briefB]
	far.Host = node.ID()
	s.AIs[briefB] = far
	body := briefBody()
	body.Tasks[0].After = []string{breqEarlier}
	card, act, res := breqConfirm(t, s, body)
	equal(t, res.Answer, store.Outcome{OK: true})
	want := briefConfirmedRows(t, card, act, ownerID, 50, 12)
	first := want[1].(proto.TaskRow)
	first.Depends = []string{breqEarlier}
	want[1] = first
	equal(t, briefRows(res), want)
}

// A12.28, in row 1: a task waits for the tasks of after as for its
// dependencies in the brief, which its row lists first. It starts at once
// when those of after are done.
func TestBreqATaskComesAfterATaskOfAnotherBrief(t *testing.T) {
	for state, want := range map[string][]string{
		"active": {"queued depends", "queued depends"},
		"queued": {"queued depends", "queued depends"},
		"done":   {"active", "queued depends"},
	} {
		t.Run(state, func(t *testing.T) {
			s := breqState(t)
			s.Tasks[breqEarlier] = breqTask(breqOther, state, false)
			body := breqBody()
			body.Tasks[0].After, body.Tasks[1].After = []string{breqEarlier}, []string{breqEarlier}
			_, _, res := breqConfirm(t, s, body)
			equal(t, res.Answer, store.Outcome{OK: true})
			tasks := breqTasks(res)
			equal(t, []string{mcState(tasks[0]), mcState(tasks[1])}, want)
			equal(t, tasks[0].Depends, []string{breqEarlier})
			equal(t, tasks[1].Depends, []string{briefTaskID(50, 0), breqEarlier})
		})
	}
}

// Row 1 for an acceptance entry: it stores no depends and waits while
// another task of its requirement is neither done nor cancelled, which a
// task of another requirement never holds. A part beside it waits for its
// own dependencies only.
func TestBreqAnAcceptanceEntryWaitsForTheOtherTasksOfItsRequirement(t *testing.T) {
	accept := proto.BriefTask{Title: "Accept the whole", Assignee: briefB, Reviewer: briefA, Depends: []int{}, Accept: true}
	t.Run("behind the parts of its brief", func(t *testing.T) {
		s := breqState(t)
		body := breqBody()
		body.Tasks = []proto.BriefTask{body.Tasks[0], accept}
		_, _, res := breqConfirm(t, s, body)
		equal(t, res.Answer, store.Outcome{OK: true})
		tasks := breqTasks(res)
		equal(t, []string{mcState(tasks[0]), mcState(tasks[1])}, []string{"active", "queued depends"})
		equal(t, []any{tasks[0].Accept, tasks[1].Accept, tasks[1].Depends, tasks[1].Req}, []any{proto.True(false), proto.True(true), []string{}, breqReq})
	})
	for name, c := range map[string]struct {
		earlier proto.TaskRow
		want    string
	}{
		"behind a task its requirement already has":   {breqTask(breqReq, "active", false), "queued depends"},
		"not behind a done task of its requirement":   {breqTask(breqReq, "done", false), "active"},
		"not behind a cancelled one":                  {breqTask(breqReq, "cancelled", false), "active"},
		"not behind a task of another requirement":    {breqTask(breqOther, "active", false), "active"},
		"not behind a task that has no requirement":   {breqTask("", "active", false), "active"},
		"not behind an acceptance task that is final": {breqTask(breqReq, "cancelled", true), "active"},
	} {
		t.Run(name, func(t *testing.T) {
			s := breqState(t)
			s.Tasks[breqEarlier] = c.earlier
			body := breqBody()
			body.Tasks = []proto.BriefTask{accept}
			_, _, res := breqConfirm(t, s, body)
			equal(t, res.Answer, store.Outcome{OK: true})
			equal(t, mcState(breqTasks(res)[0]), c.want)
		})
	}
	t.Run("a part does not wait for the other tasks", func(t *testing.T) {
		s := breqState(t)
		s.Tasks[breqEarlier] = breqTask(breqReq, "active", false)
		_, _, res := breqConfirm(t, s, breqBody())
		equal(t, mcState(breqTasks(res)[0]), "active")
	})
}

// rc.8 F-14, row 1: the parts of a confirmed brief come into a requirement
// whose acceptance task has started. That task would check the whole without
// them: it ends as row 15 ends a task, and a new acceptance task with its
// title, plan, roles and pass takes its place, waiting for the other tasks.
func TestBreqConfirmPutsANewAcceptanceTaskInThePlaceOfOneThatStarted(t *testing.T) {
	s := breqState(t)
	s.Tasks[breqEarlier] = breqTask(breqReq, "active", true)
	_, _, res := breqConfirm(t, s, breqBody())
	equal(t, res.Answer, store.Outcome{OK: true})
	tasks := breqTasks(res)
	equal(t, len(tasks), 4)
	again := tasks[3]
	equal(t, []string{mcState(tasks[0]), mcState(tasks[1]), mcState(tasks[2]), mcState(again)},
		[]string{"active", "queued depends", "cancelled", "queued depends"})
	equal(t, tasks[2].ID, breqEarlier)
	sum := sha256.Sum256([]byte("SoloDawn acceptance again " + id(50)))
	equal(t, []any{again.ID, again.Num, again.Title, again.Assignee, again.Reviewer, again.Pass, again.Req, again.Accept, again.Origin, again.Brief, again.Depends},
		[]any{base64.RawURLEncoding.EncodeToString(sum[:16]), 7, "Earlier", briefC, briefA, 85, breqReq, proto.True(true), "added", id(40), []string{}})
	kinds := map[string]string{}
	for _, row := range briefRows(res) {
		if m, ok := row.(proto.MsgRow); ok {
			kinds[m.ID] = m.Kind
		}
	}
	equal(t, kinds[again.ID], "task")
}

// breqMany are n AIs that the state gains, and their ids.
func breqMany(s *home.State, n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = id(byte(100 + i))
		s.AIs[ids[i]] = ai(ids[i], laptop)
	}
	return ids
}

// What a brief of a requirement may say, each at its bound.
func TestBreqPostTakesABriefOfARequirement(t *testing.T) {
	lines := strings.Repeat("a\n", 5) + strings.Repeat("a", 1190) // 1,200 bytes in 6 lines
	for name, c := range map[string]struct {
		state func(*home.State)
		body  func(*home.State, *proto.BriefBody)
	}{
		"an agreement of 1,200 bytes in 6 lines": {body: func(_ *home.State, b *proto.BriefBody) {
			b.Agreements = []proto.BriefAgreement{breqAgreement(lines)}
		}},
		"an agreement that binds 8 AIs, the secretary among them": {body: func(s *home.State, b *proto.BriefBody) {
			b.Agreements = []proto.BriefAgreement{breqAgreement(breqText, append(breqMany(s, 7), aiID)...)}
		}},
		"an open decision to approve": {
			state: func(s *home.State) { s.Board[breqHeld] = breqEntry("decision", "open") },
			body:  func(_ *home.State, b *proto.BriefBody) { b.Agreements = []proto.BriefAgreement{{Entry: breqHeld}} },
		},
		"a requirement at work":       {state: func(s *home.State) { s.Reqs[breqReq] = breqRow(breqReq, 1, "working") }},
		"a requirement that is ready": {state: func(s *home.State) { s.Reqs[breqReq] = breqRow(breqReq, 1, "ready") }},
		"an accepted requirement":     {state: func(s *home.State) { s.Reqs[breqReq] = breqRow(breqReq, 1, "accepted") }},
		"a task after a task that is queued": {
			state: func(s *home.State) { s.Tasks[breqEarlier] = breqTask(breqOther, "queued", false) },
			body:  func(_ *home.State, b *proto.BriefBody) { b.Tasks[1].After = []string{breqEarlier} },
		},
		"an acceptance task after one that is final": {
			state: func(s *home.State) { s.Tasks[breqEarlier] = breqTask(breqReq, "done", true) },
			body:  func(_ *home.State, b *proto.BriefBody) { b.Tasks[1].Depends, b.Tasks[1].Accept = []int{}, true },
		},
		"an acceptance task beside that of another requirement": {
			state: func(s *home.State) { s.Tasks[breqEarlier] = breqTask(breqOther, "queued", true) },
			body:  func(_ *home.State, b *proto.BriefBody) { b.Tasks[1].Depends, b.Tasks[1].Accept = []int{}, true },
		},
		"an acceptance task beside a part of its requirement": {
			state: func(s *home.State) { s.Tasks[breqEarlier] = breqTask(breqReq, "active", false) },
			body:  func(_ *home.State, b *proto.BriefBody) { b.Tasks[1].Depends, b.Tasks[1].Accept = []int{}, true },
		},
		"parts for a requirement whose acceptance task waits": {
			state: func(s *home.State) { s.Tasks[breqEarlier] = breqTask(breqReq, "queued", true) },
		},
		"two computers with a shared repository": {state: func(s *home.State) {
			far := s.AIs[briefB]
			far.Host = node.ID()
			s.AIs[briefB], s.Group.Repo = far, "git@example.com:team/website.git"
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s := breqState(t)
			if c.state != nil {
				c.state(s)
			}
			body := breqBody()
			if c.body != nil {
				c.body(s, &body)
			}
			res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, body)))
			if !res.Answer.OK {
				t.Fatalf("answered %+v (%s)", res.Answer, res.Msg)
			}
			equal(t, len(res.Rows), 1)
		})
	}
}

// breqCase is a brief that the home refuses: what the group holds, what the
// body says, and the code of the answer.
type breqCase struct {
	state func(*home.State)
	body  func(*proto.BriefBody)
	code  string
}

func breqAgreements(list ...proto.BriefAgreement) func(*proto.BriefBody) {
	return func(b *proto.BriefBody) { b.Agreements = list }
}

func breqAccepting(change func(*proto.BriefBody)) func(*proto.BriefBody) {
	return func(b *proto.BriefBody) {
		b.Tasks[1].Depends, b.Tasks[1].Accept = []int{}, true
		if change != nil {
			change(b)
		}
	}
}

func breqHolding(row any) func(*home.State) {
	return func(s *home.State) {
		switch r := row.(type) {
		case proto.BoardRow:
			s.Board[r.ID] = r
		case proto.TaskRow:
			s.Tasks[r.ID] = r
		case proto.ReqRow:
			s.Reqs[r.ID] = r
		}
	}
}

func breqApart(s *home.State) {
	far := s.AIs[briefB]
	far.Host = node.ID()
	s.AIs[briefB] = far
}

// breqShapes are the briefs whose body is wrong by itself.
func breqShapes() map[string]breqCase {
	text := []string{breqText}
	return map[string]breqCase{
		"with accept and no req":             {body: breqAccepting(func(b *proto.BriefBody) { b.Req = "" })},
		"with accept on an earlier task":     {body: func(b *proto.BriefBody) { b.Tasks[0].Accept = true }},
		"with accept on a task with depends": {body: func(b *proto.BriefBody) { b.Tasks[1].Accept = true }},
		"with accept on a task with after": {
			state: breqHolding(breqTask(breqReq, "done", false)),
			body:  breqAccepting(func(b *proto.BriefBody) { b.Tasks[1].After = []string{breqEarlier} }),
		},
		"with agreements and no req": {body: func(b *proto.BriefBody) {
			b.Req, b.Agreements = "", []proto.BriefAgreement{breqAgreement(breqText)}
		}},
		"with an agreement that has a text and no to": {body: breqAgreements(proto.BriefAgreement{Text: breqText})},
		"with an agreement that has no text":          {body: breqAgreements(breqAgreement(""))},
		"with an agreement of 1,201 bytes":            {body: breqAgreements(breqAgreement(strings.Repeat("a", 1201)))},
		"with an agreement of 7 lines":                {body: breqAgreements(breqAgreement(strings.Repeat("a\n", 6) + "a"))},
		"with an agreement that binds 9": {body: breqAgreements(breqAgreement(breqText,
			id(100), id(101), id(102), id(103), id(104), id(105), id(106), id(107), id(108)))},
		"with an agreement that binds a member twice": {body: breqAgreements(breqAgreement(breqText, briefA, briefB, briefA))},
		"with an agreement that is an entry and a text": {
			state: breqHolding(breqEntry("agreement", "open")),
			body:  breqAgreements(proto.BriefAgreement{Entry: breqHeld, Text: breqText}),
		},
		"with an agreement that is an entry and a to": {
			state: breqHolding(breqEntry("agreement", "open")),
			body:  breqAgreements(proto.BriefAgreement{Entry: breqHeld, To: &text}),
		},
	}
}

// breqFaults are the briefs that the group as it is does not take.
func breqFaults() map[string]breqCase {
	elsewhere := breqEntry("agreement", "open")
	elsewhere.Req = breqOther
	stage := func(stage string) func(*home.State) { return breqHolding(breqRow(breqReq, 1, stage)) }
	approving := breqAgreements(proto.BriefAgreement{Entry: breqHeld})
	after := func(b *proto.BriefBody) { b.Tasks[1].After = []string{breqEarlier} }
	return map[string]breqCase{
		"for a requirement the group does not have": {body: func(b *proto.BriefBody) { b.Req = breqOther }, code: "not_found"},
		"for a requirement that is offered":         {state: stage("offered"), code: "conflict"},
		"for a requirement in its meeting":          {state: stage("meeting"), code: "conflict"},
		"for an archived requirement":               {state: stage("archived"), code: "conflict"},
		"for General": {
			state: breqHolding(proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: groupID}, Group: groupID, Title: "General", Stage: "open"}),
			body:  func(b *proto.BriefBody) { b.Req = groupID }, code: "conflict",
		},
		"after a task the group does not have":       {body: after, code: "conflict"},
		"after a cancelled task":                     {state: breqHolding(breqTask(breqOther, "cancelled", false)), body: after, code: "conflict"},
		"after an acceptance task":                   {state: breqHolding(breqTask(breqOther, "queued", true)), body: after, code: "bad_request"},
		"after a cancelled acceptance task":          {state: breqHolding(breqTask(breqOther, "cancelled", true)), body: after, code: "bad_request"},
		"with a second acceptance task":              {state: breqHolding(breqTask(breqReq, "queued", true)), body: breqAccepting(nil), code: "conflict"},
		"approving an entry the board does not hold": {body: approving, code: "conflict"},
		"approving an entry of another requirement":  {state: breqHolding(elsewhere), body: approving, code: "conflict"},
		"approving a closed entry":                   {state: breqHolding(breqEntry("agreement", "closed")), body: approving, code: "conflict"},
		"approving a vetoed entry":                   {state: breqHolding(breqEntry("decision", "vetoed")), body: approving, code: "conflict"},
		"approving a question":                       {state: breqHolding(breqEntry("question", "open")), body: approving, code: "conflict"},
		"binding a person":                           {body: breqAgreements(breqAgreement(breqText, briefA, ownerID)), code: "conflict"},
		"on two computers without a repository":      {state: breqApart, code: "conflict"},
	}
}

func TestBreqPostRefusals(t *testing.T) {
	cases := breqFaults()
	for name, c := range breqShapes() {
		c.code = "bad_request"
		cases[name] = c
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := breqState(t)
			if c.state != nil {
				c.state(s)
			}
			body := breqBody()
			if c.body != nil {
				c.body(&body)
			}
			briefRefused(t, briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, body))), c.code)
		})
	}
}

// The checks of the post are made again when the brief is confirmed, on the
// group as it is then; a body that is wrong by itself is a conflict there.
func TestBreqConfirmMakesTheChecksAgain(t *testing.T) {
	cases := breqFaults()
	for name, c := range breqShapes() {
		c.code = "conflict"
		cases[name] = c
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := breqState(t)
			card, d := briefPosted(t, s, breqBody())
			if c.state != nil {
				c.state(s)
			}
			if c.body != nil {
				body := breqBody()
				c.body(&body)
				card.Body = briefRaw(t, body)
				d[card.ID] = card
			}
			briefRefused(t, briefApply(t, s, d, receipts{}, browser, briefAct(browser, 50, "confirm", card.ID, "")), c.code)
		})
	}
}

// A12.29: the refusal for two computers says what an admin does about it,
// and the computer of an assignee counts as that of a reviewer does.
func TestBreqTwoComputersNeedASharedRepository(t *testing.T) {
	s := breqState(t)
	breqApart(s)
	res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, breqBody())))
	equal(t, res.Msg, breqRepo)
	for role, give := range map[string]func(*proto.BriefTask){
		"assignee": func(e *proto.BriefTask) { e.Assignee = briefC },
		"reviewer": func(e *proto.BriefTask) { e.Reviewer = briefC },
	} {
		s = breqState(t)
		s.AIs[briefC] = ai(briefC, node)
		body := breqBody()
		give(&body.Tasks[1])
		res = briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, body)))
		if res.Answer.Code != "conflict" || res.Msg != breqRepo {
			t.Fatalf("a brief whose only %s on another computer is \"C\" was answered %+v (%s)", role, res.Answer, res.Msg)
		}
	}
	// The computers of the tasks the requirement has count with those of the brief.
	s = breqState(t)
	far := ai(id(100), node)
	s.AIs[far.ID] = far
	earlier := breqTask(breqReq, "active", false)
	earlier.Reviewer = far.ID
	s.Tasks[breqEarlier] = earlier
	res = briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, breqBody())))
	equal(t, res.Msg, breqRepo)
}
