package home_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// task add, row 2b of the task machine, with the acceptance task and the
// rework task (planning/contracts/board.md 7.2, 7.4 and 7.5), and what the
// release of queued tasks and task assign read of a requirement.

var (
	taddReq     = id(120) // the requirement of the tests
	taddOther   = id(121) // another requirement
	taddOld     = id(122) // a brief of taddReq that was confirmed first
	taddPlan    = id(123) // its newest confirmed brief, with pass 85
	taddPending = id(124) // a brief of it that waits for its requester
	taddMeeting = id(125)
	taddGuestAI = id(126) // a working AI of the guest, on the node
	taddNew     = id(127) // the task that a command adds
)

func taddCard(t *testing.T, cardID, kind, status string, pass int) proto.MsgRow {
	t.Helper()
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: cardID}, Group: groupID, By: aiID, Kind: kind,
		Body: briefRaw(t, proto.BriefBody{Pass: pass, Requester: ownerID}), State: &proto.CardState{Status: status},
	}
}

// taddState is the group of tskState with the requirement taddReq at work. Its
// cards are two confirmed briefs, a meeting card between them and a pending
// brief after them. tskA is on the laptop; tskB, tskC and the guest's AI are
// on the node, each in a folder of its own.
func taddState(t *testing.T) (*home.State, tskDisk) {
	t.Helper()
	s := tskState(t)
	guestAI := ai(taddGuestAI, node)
	guestAI.User = guest.ID()
	s.AIs[taddGuestAI] = guestAI
	req := boardReq(taddReq, "working")
	req.Cards = []string{taddOld, taddMeeting, taddPlan, taddPending}
	s.Reqs[taddReq] = req
	s.Reqs[taddOther] = boardReq(taddOther, "working")
	return s, tskDisk{
		msgs: map[string]proto.MsgRow{
			taddOld:     taddCard(t, taddOld, "brief", "confirmed", 60),
			taddMeeting: taddCard(t, taddMeeting, "meeting", "ended", 0),
			taddPlan:    taddCard(t, taddPlan, "brief", "confirmed", 85),
			taddPending: taddCard(t, taddPending, "brief", "pending", 50),
		},
		threads: map[string][]proto.MsgRow{},
	}
}

// taddCmd is a task add of the secretary with nonce n: the task taddNew of
// tskC, which tskB reviews.
func taddCmd(n byte, change func(*proto.TaskAdd)) proto.TaskAdd {
	p := proto.TaskAdd{
		TaskCommand: proto.TaskCommand{
			HomeCommand: proto.HomeCommand{Type: "task", Nonce: proto.ID(id(n)), Timestamp: clock, Group: proto.ID(groupID), As: proto.ID(aiID)},
			Op:          "add", ID: proto.ID(taddNew),
		},
		Req: proto.ID(taddReq), Title: "Fix the event order", Plan: "Order the path events by since.",
		Assignee: proto.ID(tskC), Reviewer: proto.ID(tskB), After: []proto.ID{},
	}
	if change != nil {
		change(&p)
	}
	return p
}

// taddTask is a task of a requirement, of tskB and reviewed by tskC, that a
// brief created.
func taddTask(taskID string, num int, req, state string, change func(*proto.TaskRow)) proto.TaskRow {
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: taskID, Seq: 8}, Group: groupID, Num: num, Title: "Part",
		Origin: "brief", Brief: taddPlan, State: state, Step: "work", Assignee: tskB, Reviewer: tskC, Pass: 90,
		Depends: []string{}, Stats: proto.TaskStats{Started: clock - 5000}, Created: clock - 5000, Req: req,
	}
	if change != nil {
		change(&task)
	}
	return task
}

// taddRejected is an acceptance task that a review which did not pass ended.
func taddRejected(taskID string, num int, req string) proto.TaskRow {
	return taddTask(taskID, num, req, "cancelled", func(t *proto.TaskRow) {
		t.Accept, t.Step = true, "review"
		t.Review = &proto.Review{Round: 1, Failed: 1, Score: 60, By: tskC, Report: "m1", At: clock - 1000}
	})
}

func taddReviewMsg(msgID, taskID string) proto.MsgRow {
	return proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: msgID}, Pos: 5, Thread: &taskID, Kind: "review"}
}

// taddReportID is the id of the report of the task that a task add with nonce n adds.
func taddReportID(n byte) string {
	h := sha256.Sum256([]byte("SoloDawn added " + id(n)))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

// taddTaskRows are the task rows of a result, by id.
func taddTaskRows(res home.Result) map[string]proto.TaskRow {
	rows := map[string]proto.TaskRow{}
	for _, row := range res.Rows {
		if task, ok := row.Value().(proto.TaskRow); ok {
			rows[task.ID] = task
		}
	}
	return rows
}

// taddSend runs a command and sees that no row of its result holds a null
// its contract does not have. A row of the requirement may come with it: the
// stage that the tasks give.
func taddSend(t *testing.T, s *home.State, d tskDisk, by identity.Key, payload any) home.Result {
	t.Helper()
	res := briefApply(t, s, d, receipts{}, by, briefSign(by, payload))
	for _, row := range res.Rows {
		raw, err := json.Marshal(row.Value())
		equal(t, err, nil)
		equal(t, proto.UnexpectedNulls(raw, "/stats/ended", "/wait", "/re", "/state", "/thread", "/archived", "/meeting"), []string{})
	}
	return res
}

// taddWait is the state of a task and the kind of its wait.
func taddWait(task proto.TaskRow) string {
	if task.Wait == nil {
		return task.State
	}
	return task.State + " " + task.Wait.Kind
}

func TestTaddCreatesATaskOfTheRequirement(t *testing.T) {
	s, d := taddState(t)
	res := taddSend(t, s, d, laptop, taddCmd(130, nil))
	equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
	wantTask := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: taddNew, Seq: 11}, Group: groupID, Num: 5, Title: "Fix the event order",
		Origin: "added", Brief: taddPlan, Plan: "Order the path events by since.", State: "active", Step: "work",
		Assignee: tskC, Reviewer: tskB, Pass: 85, Depends: []string{}, Stats: proto.TaskStats{Started: clock}, Created: clock, Req: taddReq,
	}
	wantMsg := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: taddNew, Seq: 12}, Pos: 12, Group: groupID, By: "system", Kind: "task",
		Timestamp: clock, Mentions: []string{}, Body: briefRaw(t, proto.TaskBody{Task: taddNew}),
	}
	wantReport := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: taddReportID(130), Seq: 13}, Pos: 13, Group: groupID, Main: true, By: "system", Kind: "summary",
		Timestamp: clock, Mentions: []string{}, Body: json.RawMessage(`{"added":"` + taddNew + `","why":""}`),
	}
	rows := briefRows(res)
	equal(t, len(rows), 4)
	gotReq := rows[3].(proto.ReqRow)
	wantReq := s.Reqs[taddReq]
	wantReq.Seq, wantReq.Pos, wantReq.Stage, wantReq.Cost = 14, gotReq.Pos, "working", []proto.ReqCost{{AI: tskC, Work: 1}}
	wantReq.Cards = gotReq.Cards
	equal(t, rows, []any{wantTask, wantMsg, wantReport, wantReq})
	equal(t, res.Items, []home.Item{{AI: tskC, Why: "assign", Task: taddNew, Msg: taddNew}})
}

func TestTaddJudgesTheTaskAsATaskOfABriefIs(t *testing.T) {
	done, active, cancelled := id(70), id(71), id(72)
	for name, tc := range map[string]struct {
		change  func(*proto.TaskAdd)
		state   func(*home.State)
		wait    string
		depends []string
		pass    int
	}{
		"a foundation task gets the foundation pass score of the group": {
			change: func(p *proto.TaskAdd) { p.Foundation = true },
			wait:   "active", depends: []string{}, pass: 70,
		},
		"after a done task it starts": {
			change: func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(done)} },
			wait:   "active", depends: []string{done}, pass: 85,
		},
		"after a task that is not done it waits for it": {
			change: func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(done), proto.ID(active)} },
			wait:   "queued depends", depends: []string{done, active}, pass: 85,
		},
		"behind a started task in the folder of its assignee it waits for the folder": {
			change: func(p *proto.TaskAdd) { p.Assignee, p.Reviewer = proto.ID(tskB), proto.ID(tskC) },
			wait:   "queued busy", depends: []string{}, pass: 85,
		},
		"an acceptance task waits for the other tasks of its requirement and stores no depends": {
			change: func(p *proto.TaskAdd) { p.Accept = true },
			wait:   "queued depends", depends: []string{}, pass: 85,
		},
		"an acceptance task starts when every other task of its requirement is done or cancelled": {
			change: func(p *proto.TaskAdd) { p.Accept = true },
			state:  func(s *home.State) { s.Tasks[active] = taddTask(active, 2, taddOther, "active", nil) },
			wait:   "active", depends: []string{}, pass: 85,
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, d := taddState(t)
			s.Tasks[done] = taddTask(done, 1, taddReq, "done", nil)
			s.Tasks[active] = taddTask(active, 2, taddReq, "active", nil)
			s.Tasks[cancelled] = taddTask(cancelled, 3, taddReq, "cancelled", nil)
			if tc.state != nil {
				tc.state(s)
			}
			p := taddCmd(130, tc.change)
			res := taddSend(t, s, d, laptop, p)
			equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
			got := taddTaskRows(res)[taddNew]
			equal(t, []any{taddWait(got), got.Depends, got.Pass, got.Accept, got.Foundation}, []any{tc.wait, tc.depends, tc.pass, p.Accept, p.Foundation})
			var items []home.Item
			if tc.wait == "active" {
				items = []home.Item{{AI: string(p.Assignee), Why: "assign", Task: taddNew, Msg: taddNew}}
			}
			equal(t, res.Items, items)
		})
	}
}

// A rework task names the task it reworks, and its assign item carries the
// newest failed acceptance review of its requirement: of the acceptance task
// with the highest number among those that did not pass.
func TestTaddGivesAReworkTaskTheFailedAcceptanceReview(t *testing.T) {
	fixed, first, second := id(70), id(71), id(72)
	reworks := func(p *proto.TaskAdd) { p.Fixes = proto.ID(fixed) }
	state := func(t *testing.T) (*home.State, tskDisk) {
		s, d := taddState(t)
		s.Tasks[fixed] = taddTask(fixed, 1, taddReq, "done", nil)
		s.Tasks[first], s.Tasks[second] = taddRejected(first, 2, taddReq), taddRejected(second, 3, taddReq)
		d.threads[first] = []proto.MsgRow{taddReviewMsg(id(81), first)}
		d.threads[second] = []proto.MsgRow{taddReviewMsg(id(82), second)}
		// None of these is a failed acceptance of the requirement, whatever its number.
		elsewhere, passed, part, unreviewed := id(73), id(74), id(75), id(76)
		s.Tasks[elsewhere] = taddRejected(elsewhere, 6, taddOther)
		s.Tasks[passed] = taddTask(passed, 7, taddReq, "done", func(t *proto.TaskRow) {
			t.Accept, t.Review = true, &proto.Review{Round: 1, Score: 95, OK: true}
		})
		s.Tasks[part] = taddTask(part, 8, taddReq, "cancelled", func(t *proto.TaskRow) { t.Review = &proto.Review{Round: 1, Failed: 1, Score: 10} })
		s.Tasks[unreviewed] = taddTask(unreviewed, 9, taddReq, "cancelled", func(t *proto.TaskRow) { t.Accept = true })
		for i, taskID := range []string{elsewhere, passed, part, unreviewed} {
			d.threads[taskID] = []proto.MsgRow{taddReviewMsg(id(90+byte(i)), taskID)}
		}
		s.Num = 9
		return s, d
	}

	// The tasks of a group have no order: the choice is the same in whichever order they are looked at.
	for range 20 {
		s, d := state(t)
		res := taddSend(t, s, d, laptop, taddCmd(130, reworks))
		equal(t, res.Answer, store.Outcome{OK: true, Num: 10})
		got := taddTaskRows(res)[taddNew]
		equal(t, []any{got.Fixes, got.Origin, taddWait(got)}, []any{fixed, "added", "active"})
		equal(t, res.Items, []home.Item{{AI: tskC, Why: "assign", Task: taddNew, Msg: id(82)}})
	}

	// A task that reworks nothing names its task message, as every task that starts.
	s, d := state(t)
	res := taddSend(t, s, d, laptop, taddCmd(130, nil))
	equal(t, res.Items, []home.Item{{AI: tskC, Why: "assign", Task: taddNew, Msg: taddNew}})

	// So does a rework task of a requirement without a failed acceptance.
	s, d = state(t)
	delete(s.Tasks, first)
	delete(s.Tasks, second)
	res = taddSend(t, s, d, laptop, taddCmd(130, reworks))
	equal(t, res.Items, []home.Item{{AI: tskC, Why: "assign", Task: taddNew, Msg: taddNew}})
}

// board.md 7.2: the task row gets the secretary's model, effort and check,
// and the report of the added task, in the same result, its model, effort
// and why; it queues no item of its own.
func TestTaddWritesTheChoiceAndTheReport(t *testing.T) {
	s, d := taddState(t)
	why := strings.Repeat("é", 200)
	res := taddSend(t, s, d, laptop, taddCmd(130, func(p *proto.TaskAdd) {
		p.Model, p.Effort, p.Check, p.Why = strings.Repeat("é", 100), strings.Repeat("é", 32), "browser", why
	}))
	equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
	task := res.Rows[0].Value().(proto.TaskRow)
	equal(t, []string{task.Model, task.Effort, task.Check}, []string{strings.Repeat("é", 100), strings.Repeat("é", 32), "browser"})
	report := res.Rows[2].Value().(proto.MsgRow)
	equal(t, []any{report.ID, report.Kind, report.Main, report.By, report.Thread, report.Env, report.State},
		[]any{taddReportID(130), "summary", true, "system", (*string)(nil), (*proto.Envelope)(nil), (*proto.CardState)(nil)})
	equal(t, report.Body, briefRaw(t, proto.AddedSummaryBody{Added: taddNew, Model: strings.Repeat("é", 100), Effort: strings.Repeat("é", 32), Why: why}))
	equal(t, res.Items, []home.Item{{AI: tskC, Why: "assign", Task: taddNew, Msg: taddNew}})
}

// A role of another person's AI asks its owner by a card whose request is
// the brief of the task, and the work waits for it.
func TestTaddAsksTheOwnerOfAnotherPersonsAI(t *testing.T) {
	s, d := taddState(t)
	res := taddSend(t, s, d, laptop, taddCmd(130, func(p *proto.TaskAdd) { p.Assignee = proto.ID(taddGuestAI) }))
	equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
	equal(t, len(res.Rows), 4)
	card := res.Rows[3].Value().(proto.MsgRow)
	equal(t, []any{card.Kind, *card.Re, card.State.Status}, []any{"confirm", taddPlan, "pending"})
	equal(t, card.Body, briefRaw(t, proto.ConfirmBody{What: "direct", AI: taddGuestAI, To: []string{guest.ID()}}))
	got := taddTaskRows(res)[taddNew]
	equal(t, []any{got.State, got.Asked, got.Wait.Kind, got.Wait.Msg}, []any{"active", []string{taddGuestAI}, "confirm", card.ID})
	equal(t, len(res.Items), 0)
}

// A rework task whose role waited for the word of its AI's owner gets the
// failed acceptance review as well, when the owner confirms.
func TestTaddGivesAReworkTaskTheFailedReviewAfterItsOwnersWord(t *testing.T) {
	fixed, rejected := id(70), id(71)
	s, d := taddState(t)
	s.Tasks[fixed] = taddTask(fixed, 1, taddReq, "done", nil)
	s.Tasks[rejected] = taddRejected(rejected, 2, taddReq)
	d.threads[rejected] = []proto.MsgRow{taddReviewMsg(id(81), rejected)}
	res := taddSend(t, s, d, laptop, taddCmd(130, func(p *proto.TaskAdd) { p.Assignee, p.Fixes = proto.ID(taddGuestAI), proto.ID(fixed) }))
	equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
	equal(t, len(res.Items), 0)
	card := res.Rows[3].Value().(proto.MsgRow)
	d.msgs[card.ID] = card
	s.Commit(res)

	res = briefApply(t, s, d, receipts{}, guest, cfmAct(guest, 131, card.ID, "confirm", ""))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, res.Items, []home.Item{{AI: taddGuestAI, Why: "assign", Task: taddNew, Msg: id(81)}})
}

func TestTaddLimitsTheTasksBetweenTwoConfirmations(t *testing.T) {
	added := func(n byte, change func(*proto.TaskRow)) proto.TaskRow {
		return taddTask(id(n), int(n), taddReq, "done", func(t *proto.TaskRow) {
			t.Origin = "added"
			if change != nil {
				change(t)
			}
		})
	}
	// Two tasks count: one that is done and one that a person cancelled.
	two := func(t *testing.T) (*home.State, tskDisk) {
		s, d := taddState(t)
		s.Tasks[id(70)] = added(70, nil)
		s.Tasks[id(71)] = added(71, func(t *proto.TaskRow) { t.State = "cancelled" })
		// These do not: an acceptance task, a rework task, a task added under the brief before, and a task of the brief itself.
		s.Tasks[id(72)] = added(72, func(t *proto.TaskRow) { t.Accept = true })
		s.Tasks[id(73)] = added(73, func(t *proto.TaskRow) { t.Fixes = id(70) })
		s.Tasks[id(74)] = added(74, func(t *proto.TaskRow) { t.Brief = taddOld })
		s.Tasks[id(75)] = added(75, func(t *proto.TaskRow) { t.Origin = "brief" })
		s.Num = 80
		return s, d
	}

	s, d := two(t)
	res := taddSend(t, s, d, laptop, taddCmd(130, nil))
	equal(t, res.Answer, store.Outcome{OK: true, Num: 81})

	// With the third counted task the next one needs a brief.
	s, d = two(t)
	s.Tasks[id(76)] = added(76, nil)
	res = taddSend(t, s, d, laptop, taddCmd(130, nil))
	briefRefused(t, res, "limit")
	equal(t, res.Msg, "3 tasks were added to this requirement since a person confirmed a brief of it: post a brief for more work")

	// An acceptance task and a rework task are added all the same.
	for _, change := range []func(*proto.TaskAdd){
		func(p *proto.TaskAdd) { p.Accept = true },
		func(p *proto.TaskAdd) { p.Fixes = proto.ID(id(70)) },
	} {
		res = taddSend(t, s, d, laptop, taddCmd(130, change))
		equal(t, res.Answer, store.Outcome{OK: true, Num: 81})
	}
}

func TestTaddRefusals(t *testing.T) {
	done, active, cancelled, elsewhere := id(70), id(71), id(72), id(73)
	for name, tc := range map[string]struct {
		by     func(*proto.TaskAdd)
		state  func(*home.State, tskDisk)
		signer identity.Key
		code   string
		msg    string
	}{
		"by a person": {by: func(p *proto.TaskAdd) { p.As = "" }, signer: browser, code: "forbidden"},
		"by a working AI": {
			by:   func(p *proto.TaskAdd) { p.As = proto.ID(tskA) },
			code: "forbidden",
		},
		"an acceptance task that names a task in after": {
			by:   func(p *proto.TaskAdd) { p.Accept, p.After = true, []proto.ID{proto.ID(done)} },
			code: "bad_request",
		},
		"a model over 100 code points": {
			by:   func(p *proto.TaskAdd) { p.Model = strings.Repeat("é", 101) },
			code: "bad_request",
		},
		"an effort over 32 code points": {
			by:   func(p *proto.TaskAdd) { p.Effort = strings.Repeat("é", 33) },
			code: "bad_request",
		},
		"a check of another kind": {
			by:   func(p *proto.TaskAdd) { p.Check = "look" },
			code: "bad_request",
		},
		"a why of two lines": {
			by:   func(p *proto.TaskAdd) { p.Why = "One.\nTwo." },
			code: "bad_request",
		},
		"a requirement the group does not have": {
			by:   func(p *proto.TaskAdd) { p.Req = proto.ID(id(99)) },
			code: "not_found",
		},
		"an archived requirement": {
			state: func(s *home.State, _ tskDisk) {
				req := boardArchived(taddReq)
				req.Cards = s.Reqs[taddReq].Cards
				s.Reqs[taddReq] = req
			},
			by:   func(*proto.TaskAdd) {},
			code: "conflict",
		},
		"a requirement whose only brief waits for its requester": {
			state: func(s *home.State, _ tskDisk) {
				req := s.Reqs[taddReq]
				req.Cards = []string{taddMeeting, taddPending}
				s.Reqs[taddReq] = req
			},
			by:   func(*proto.TaskAdd) {},
			code: "conflict",
		},
		"an id that a task has": {by: func(p *proto.TaskAdd) { p.ID = proto.ID(done) }, code: "conflict", msg: "the id of the task is taken"},
		"an id that a message has": {
			by:   func(p *proto.TaskAdd) { p.ID = proto.ID(taddMeeting) },
			code: "conflict", msg: "the id of the task is taken",
		},
		"the secretary as assignee": {by: func(p *proto.TaskAdd) { p.Assignee = proto.ID(aiID) }, code: "conflict"},
		"a person as reviewer":      {by: func(p *proto.TaskAdd) { p.Reviewer = proto.ID(ownerID) }, code: "conflict"},
		"one AI in both roles": {
			by:   func(p *proto.TaskAdd) { p.Reviewer = p.Assignee },
			code: "conflict", msg: "the assignee of the task is also its reviewer",
		},
		"after a task the group does not have": {
			by:   func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(done), proto.ID(id(99))} },
			code: "conflict",
		},
		"after a cancelled task": {
			by:   func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(cancelled)} },
			code: "conflict",
		},
		"after an acceptance task": {
			state: func(s *home.State, _ tskDisk) {
				s.Tasks[active] = taddTask(active, 2, taddReq, "queued", func(t *proto.TaskRow) { t.Accept = true })
			},
			by:   func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(done), proto.ID(active)} },
			code: "bad_request", msg: "after names an acceptance task",
		},
		"a second acceptance task that is not final": {
			state: func(s *home.State, _ tskDisk) {
				s.Tasks[active] = taddTask(active, 2, taddReq, "failed", func(t *proto.TaskRow) { t.Accept = true })
			},
			by:   func(p *proto.TaskAdd) { p.Accept = true },
			code: "conflict", msg: "the requirement has an acceptance task that is not final",
		},
		"fixes of a task that is not done": {
			by:   func(p *proto.TaskAdd) { p.Fixes = proto.ID(active) },
			code: "conflict", msg: "fixes names no done task of the requirement",
		},
		"fixes of a task of another requirement": {
			by:   func(p *proto.TaskAdd) { p.Fixes = proto.ID(elsewhere) },
			code: "conflict", msg: "fixes names no done task of the requirement",
		},
		"fixes of a task the group does not have": {
			by:   func(p *proto.TaskAdd) { p.Fixes = proto.ID(id(99)) },
			code: "conflict", msg: "fixes names no done task of the requirement",
		},
		"work on a second computer in a group without a shared repository": {
			by:   func(p *proto.TaskAdd) { p.Assignee = proto.ID(tskA) },
			code: "conflict",
			msg:  "this requirement would work on more than one computer and the group has no shared repository: an admin sets it in the group's details",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, d := taddState(t)
			s.Tasks[done] = taddTask(done, 1, taddReq, "done", nil)
			s.Tasks[active] = taddTask(active, 2, taddReq, "active", nil)
			s.Tasks[cancelled] = taddTask(cancelled, 3, taddReq, "cancelled", nil)
			s.Tasks[elsewhere] = taddTask(elsewhere, 4, taddOther, "done", nil)
			if tc.state != nil {
				tc.state(s, d)
			}
			by := laptop
			if tc.signer != nil {
				by = tc.signer
			}
			res := taddSend(t, s, d, by, taddCmd(130, tc.by))
			briefRefused(t, res, tc.code)
			if tc.msg != "" {
				equal(t, res.Msg, tc.msg)
			}
		})
	}

	t.Run("a payload without its fields", func(t *testing.T) {
		s, d := taddState(t)
		raw := fmt.Sprintf(`{"t":"task","n":%q,"ts":%d,"g":%q,"as":%q,"op":"add","id":%q}`, id(130), clock, groupID, aiID, taddNew)
		briefRefused(t, tskRawSend(t, s, d, laptop, raw), "bad_request")
	})
}

// What the refusals above leave out is accepted: a second acceptance task
// when the first is final or belongs to another requirement, a rework of a
// done task, and work on two computers in a group with a shared repository.
func TestTaddTakesWhatItsChecksAllow(t *testing.T) {
	done, ended, elsewhere := id(70), id(71), id(72)
	for name, tc := range map[string]struct {
		by    func(*proto.TaskAdd)
		state func(*home.State)
		repo  string
	}{
		"an acceptance task beside one that ended and one of another requirement": {by: func(p *proto.TaskAdd) { p.Accept = true }},
		"a rework of a done task of the requirement":                              {by: func(p *proto.TaskAdd) { p.Fixes = proto.ID(done) }},
		"a part beside an acceptance task that is not final": {
			by: func(*proto.TaskAdd) {},
			state: func(s *home.State) {
				s.Tasks[ended] = taddTask(ended, 2, taddReq, "queued", func(t *proto.TaskRow) { t.Accept = true })
			},
		},
		"work on a second computer with a shared repository": {
			by:   func(p *proto.TaskAdd) { p.Assignee = proto.ID(tskA) },
			repo: "git@example.com:team/website.git",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, d := taddState(t)
			s.Group.Repo = tc.repo
			s.Tasks[done] = taddTask(done, 1, taddReq, "done", nil)
			s.Tasks[ended] = taddRejected(ended, 2, taddReq)
			s.Tasks[elsewhere] = taddTask(elsewhere, 3, taddOther, "active", func(t *proto.TaskRow) { t.Accept = true })
			if tc.state != nil {
				tc.state(s)
			}
			res := taddSend(t, s, d, laptop, taddCmd(130, tc.by))
			equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
		})
	}
}

func taddCancel(n byte, taskID string) proto.TaskCommand {
	return proto.TaskCommand{
		HomeCommand: proto.HomeCommand{Type: "task", Nonce: proto.ID(id(n)), Timestamp: clock, Group: proto.ID(groupID), As: proto.ID(aiID)},
		Op:          "cancel", ID: proto.ID(taskID),
	}
}

// Starting a queued task: an acceptance task, which stores no depends,
// starts when the last other task of its requirement is done or cancelled.
func TestTaddReleaseStartsAnAcceptanceTaskAfterTheOtherTasksOfItsRequirement(t *testing.T) {
	part, other, accept := id(70), id(71), id(72)
	state := func(t *testing.T) *home.State {
		s, _ := taddState(t)
		s.Tasks[part] = taddTask(part, 1, taddReq, "active", nil)
		s.Tasks[accept] = taddTask(accept, 3, taddReq, "queued", func(t *proto.TaskRow) {
			t.Accept, t.Assignee, t.Reviewer = true, tskC, tskB
			t.Wait = &proto.TaskWait{Kind: "depends", Since: clock - 100}
		})
		return s
	}

	s := state(t)
	res := taddSend(t, s, tskDisk{}, laptop, taddCancel(26, part))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, taddWait(taddTaskRows(res)[accept]), "active")
	equal(t, res.Items, []home.Item{{AI: tskC, Why: "assign", Task: accept, Msg: accept}})

	// Another part of the requirement that is not final holds it.
	s = state(t)
	s.Tasks[other] = taddTask(other, 2, taddReq, "paused", func(t *proto.TaskRow) { t.Assignee, t.Reviewer = taddGuestAI, tskB })
	res = taddSend(t, s, tskDisk{}, laptop, taddCancel(26, part))
	equal(t, res.Answer, store.Outcome{OK: true})
	_, moved := taddTaskRows(res)[accept]
	equal(t, []any{moved, len(res.Items)}, []any{false, 0})

	// A task of another requirement does not.
	s = state(t)
	s.Tasks[other] = taddTask(other, 2, taddOther, "paused", func(t *proto.TaskRow) { t.Assignee, t.Reviewer = taddGuestAI, tskB })
	res = taddSend(t, s, tskDisk{}, laptop, taddCancel(26, part))
	equal(t, taddWait(taddTaskRows(res)[accept]), "active")
}

// rc.8 F-14, row 2b: a part added to a requirement whose acceptance task has
// started, and not failed. That task ends as row 15 ends a task: its queued
// items are retired and its folder is free, so the part starts there. A new
// acceptance task with its title, plan, roles and pass takes its place under
// the newest confirmed brief and waits for the other tasks.
func TestTaddPutsANewAcceptanceTaskInThePlaceOfOneThatStarted(t *testing.T) {
	part, accept := id(70), id(72)
	sum := sha256.Sum256([]byte("SoloDawn acceptance again " + id(130)))
	again := base64.RawURLEncoding.EncodeToString(sum[:16])
	for _, state := range []string{"active", "paused"} {
		t.Run(state, func(t *testing.T) {
			s, d := taddState(t)
			s.Tasks[part] = taddTask(part, 1, taddReq, "done", nil)
			s.Tasks[accept] = taddTask(accept, 3, taddReq, state, func(t *proto.TaskRow) {
				t.Accept, t.Assignee, t.Reviewer, t.Title, t.Plan, t.Pass, t.Brief = true, tskC, tskB, "Accept the whole", "Check it all.", 60, taddOld
			})
			held := accept
			d.queued = []store.Item{{ID: 9, AI: tskC, Why: "assign", Task: &held}}
			res := taddSend(t, s, d, laptop, taddCmd(130, nil))
			equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
			rows := taddTaskRows(res)
			got := rows[again]
			equal(t, []string{taddWait(rows[accept]), taddWait(rows[taddNew]), taddWait(got)}, []string{"cancelled", "active", "queued depends"})
			equal(t, []any{got.Num, got.Title, got.Plan, got.Assignee, got.Reviewer, got.Pass, got.Req, got.Accept, got.Origin, got.Brief, got.Depends},
				[]any{6, "Accept the whole", "Check it all.", tskC, tskB, 60, taddReq, proto.True(true), "added", taddPlan, []string{}})
			equal(t, res.Items, []home.Item{{AI: tskC, Why: "assign", Task: taddNew, Msg: taddNew}})
			equal(t, res.Retire, []int64{9})
		})
	}
}

// A part added while the acceptance task waits for the folder: the
// acceptance task waits for the part now, and says so. One that failed
// waits for a person and keeps its folder, and a done one is left alone.
func TestTaddAddedPartHoldsAnAcceptanceTaskThatHasNotStarted(t *testing.T) {
	accept, holder := id(72), id(73)
	for state, want := range map[string]string{"queued": "queued depends", "failed": "", "done": ""} {
		t.Run(state, func(t *testing.T) {
			s, d := taddState(t)
			s.Tasks[holder] = taddTask(holder, 4, "", "active", func(t *proto.TaskRow) { t.Assignee, t.Reviewer = tskC, tskB })
			s.Tasks[accept] = taddTask(accept, 3, taddReq, state, func(t *proto.TaskRow) {
				t.Accept, t.Assignee, t.Reviewer = true, tskC, tskB
				t.Wait = map[bool]*proto.TaskWait{true: {Kind: "busy", Since: clock - 100}}[state == "queued"]
			})
			res := taddSend(t, s, d, laptop, taddCmd(130, nil))
			equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
			rows := taddTaskRows(res)
			moved := ""
			if task, ok := rows[accept]; ok {
				moved = taddWait(task)
			}
			equal(t, []any{moved, taddWait(rows[taddNew]), len(rows)}, []any{want, "queued busy", map[bool]int{true: 2, false: 1}[want != ""]})
		})
	}
}

// A rework task that starts later gets the failed acceptance review as well.
func TestTaddReleaseGivesAReworkTaskTheFailedAcceptanceReview(t *testing.T) {
	holder, rework, rejected := id(70), id(71), id(72)
	s, d := taddState(t)
	s.Tasks[holder] = taddTask(holder, 1, "", "active", nil)
	s.Tasks[rejected] = taddRejected(rejected, 2, taddReq)
	s.Tasks[rework] = taddTask(rework, 3, taddReq, "queued", func(t *proto.TaskRow) {
		t.Origin, t.Fixes, t.Wait = "added", id(73), &proto.TaskWait{Kind: "busy", Since: clock - 100}
	})
	d.threads[rejected] = []proto.MsgRow{taddReviewMsg(id(81), rejected)}
	res := taddSend(t, s, d, laptop, taddCancel(26, holder))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, taddWait(taddTaskRows(res)[rework]), "active")
	equal(t, res.Items, []home.Item{{AI: tskB, Why: "assign", Task: rework, Msg: id(81)}})
}

// Row 11: the roles as a task assign leaves them keep the work of a
// requirement on one computer, unless the group has a shared repository.
func TestTaddAssignKeepsARequirementOnOneComputerWithoutARepository(t *testing.T) {
	taskID := id(70)
	sentence := "this requirement would work on more than one computer and the group has no shared repository: an admin sets it in the group's details"

	s, d := taddState(t)
	s.Tasks[taskID] = taddTask(taskID, 1, taddReq, "active", nil)
	res := taddSend(t, s, d, laptop, tskAssignCmd(26, aiID, taskID, "", tskA))
	briefRefused(t, res, "conflict")
	equal(t, res.Msg, sentence)

	s.Group.Repo = "git@example.com:team/website.git"
	res = taddSend(t, s, d, laptop, tskAssignCmd(27, aiID, taskID, "", tskA))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, taddTaskRows(res)[taskID].Reviewer, tskA)

	// A task without a requirement is not checked.
	s, d = taddState(t)
	s.Tasks[taskID] = taddTask(taskID, 1, "", "active", nil)
	res = taddSend(t, s, d, laptop, tskAssignCmd(26, aiID, taskID, "", tskA))
	equal(t, res.Answer, store.Outcome{OK: true})

	// The roles are judged as the command leaves them: one that brings the work back to one computer is taken.
	s, d = taddState(t)
	s.Tasks[taskID] = taddTask(taskID, 1, taddReq, "active", func(t *proto.TaskRow) { t.Reviewer = tskA })
	res = taddSend(t, s, d, laptop, tskAssignCmd(26, aiID, taskID, "", tskC))
	equal(t, res.Answer, store.Outcome{OK: true})
}
