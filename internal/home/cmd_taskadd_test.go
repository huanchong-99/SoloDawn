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

func taddCard(t *testing.T, cardID, kind, status string) proto.MsgRow {
	t.Helper()
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: cardID}, Group: groupID, By: aiID, Kind: kind,
		Body: briefRaw(t, proto.BriefBody{Requester: ownerID}), State: &proto.CardState{Status: status},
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
			taddOld:     taddCard(t, taddOld, "brief", "confirmed"),
			taddMeeting: taddCard(t, taddMeeting, "meeting", "ended"),
			taddPlan:    taddCard(t, taddPlan, "brief", "confirmed"),
			taddPending: taddCard(t, taddPending, "brief", "pending"),
		},
		threads: map[string][]proto.MsgRow{},
	}
}

// taddCmd is a task add of the secretary with nonce n: the task taddNew of
// tskC.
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

// taddTask is a task of a requirement, of tskB, that a brief created.
func taddTask(taskID string, num int, req, state string, change func(*proto.TaskRow)) proto.TaskRow {
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: taskID, Seq: 8}, Group: groupID, Num: num, Title: "Part",
		Origin: "brief", Brief: taddPlan, State: state, Assignee: tskB,
		Depends: []string{}, Stats: proto.TaskStats{Started: clock - 5000}, Created: clock - 5000, Req: req,
	}
	if change != nil {
		change(&task)
	}
	return task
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
		Origin: "added", Brief: taddPlan, Plan: "Order the path events by since.", State: "active",
		Assignee: tskC, Depends: []string{}, Stats: proto.TaskStats{Started: clock}, Created: clock, Req: taddReq,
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
	}{
		"after a done task it starts": {
			change: func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(done)} },
			wait:   "active", depends: []string{done},
		},
		"after a task that is not done it waits for it": {
			change: func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(done), proto.ID(active)} },
			wait:   "queued depends", depends: []string{done, active},
		},
		"behind a started task in the folder of its assignee it waits for the folder": {
			change: func(p *proto.TaskAdd) { p.Assignee = proto.ID(tskB) },
			wait:   "queued busy", depends: []string{},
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
			equal(t, []any{taddWait(got), got.Depends}, []any{tc.wait, tc.depends})
			var items []home.Item
			if tc.wait == "active" {
				items = []home.Item{{AI: string(p.Assignee), Why: "assign", Task: taddNew, Msg: taddNew}}
			}
			equal(t, res.Items, items)
		})
	}
}

// board.md 7.2: the task row gets the secretary's model and effort, and the
// report of the added task, in the same result, its model, effort and why;
// it queues no item of its own.
func TestTaddWritesTheChoiceAndTheReport(t *testing.T) {
	s, d := taddState(t)
	why := strings.Repeat("é", 200)
	res := taddSend(t, s, d, laptop, taddCmd(130, func(p *proto.TaskAdd) {
		p.Model, p.Effort, p.Why = strings.Repeat("é", 100), strings.Repeat("é", 32), why
	}))
	equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
	task := res.Rows[0].Value().(proto.TaskRow)
	equal(t, []string{task.Model, task.Effort}, []string{strings.Repeat("é", 100), strings.Repeat("é", 32)})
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
		// These do not: a task added under the brief before, and a task of the brief itself.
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
		"a model over 100 code points": {
			by:   func(p *proto.TaskAdd) { p.Model = strings.Repeat("é", 101) },
			code: "bad_request",
		},
		"an effort over 32 code points": {
			by:   func(p *proto.TaskAdd) { p.Effort = strings.Repeat("é", 33) },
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
		"after a task the group does not have": {
			by:   func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(done), proto.ID(id(99))} },
			code: "conflict",
		},
		"after a cancelled task": {
			by:   func(p *proto.TaskAdd) { p.After = []proto.ID{proto.ID(cancelled)} },
			code: "conflict",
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

// What the refusals above leave out is accepted: work on two computers in a
// group with a shared repository.
func TestTaddTakesWhatItsChecksAllow(t *testing.T) {
	done := id(70)
	s, d := taddState(t)
	s.Group.Repo = "git@example.com:team/website.git"
	s.Tasks[done] = taddTask(done, 1, taddReq, "done", nil)
	res := taddSend(t, s, d, laptop, taddCmd(130, func(p *proto.TaskAdd) { p.Assignee = proto.ID(tskA) }))
	equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
}

// Row 11: the assignee as a task assign leaves it keeps the work of a
// requirement on one computer, unless the group has a shared repository.
func TestTaddAssignKeepsARequirementOnOneComputerWithoutARepository(t *testing.T) {
	taskID, otherID := id(70), id(71)
	sentence := "this requirement would work on more than one computer and the group has no shared repository: an admin sets it in the group's details"

	s, d := taddState(t)
	s.Tasks[taskID] = taddTask(taskID, 1, taddReq, "active", nil)
	s.Tasks[otherID] = taddTask(otherID, 2, taddReq, "queued", func(t *proto.TaskRow) { t.Assignee = tskC })
	res := taddSend(t, s, d, laptop, tskAssignCmd(26, aiID, taskID, tskA))
	briefRefused(t, res, "conflict")
	equal(t, res.Msg, sentence)

	s.Group.Repo = "git@example.com:team/website.git"
	res = taddSend(t, s, d, laptop, tskAssignCmd(27, aiID, taskID, tskA))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, taddTaskRows(res)[taskID].Assignee, tskA)

	// A task without a requirement is not checked.
	s, d = taddState(t)
	s.Tasks[taskID] = taddTask(taskID, 1, "", "active", nil)
	res = taddSend(t, s, d, laptop, tskAssignCmd(26, aiID, taskID, tskA))
	equal(t, res.Answer, store.Outcome{OK: true})

	// The assignee is judged as the command leaves it: one that brings the work back to one computer is taken.
	s, d = taddState(t)
	s.Tasks[taskID] = taddTask(taskID, 1, taddReq, "active", func(t *proto.TaskRow) { t.Assignee = tskA })
	s.Tasks[otherID] = taddTask(otherID, 2, taddReq, "queued", func(t *proto.TaskRow) { t.Assignee = tskB })
	res = taddSend(t, s, d, laptop, tskAssignCmd(26, aiID, taskID, tskC))
	equal(t, res.Answer, store.Outcome{OK: true})
}
