package home

import (
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Tasks that the secretary adds to a requirement: task add
// (planning/contracts/task-machine.md row 2b; planning/contracts/board.md 7.2).

func init() { Commands.Add("task/add", taddTask) }

const (
	taddOrigin = "added"
	// taddLimit is how many tasks the secretary adds to a requirement between
	// two confirmations of a brief of it (planning/contracts/board.md
	// section 13).
	taddLimit = 3
)

// taddAdd is a task add for a requirement that takes one: the command and
// the newest confirmed brief of its requirement.
type taddAdd struct {
	proto.TaskAdd
	brief proto.MsgRow
}

// taddTask is task add, row 2b of the task machine: the secretary adds a task
// to a requirement with no new confirmation. The task starts, or waits, as a
// task of a confirmed brief does, and the answer carries its number.
func taddTask(s *State, c Command) (Result, *Refusal) {
	if !s.Secretary(c.Who) {
		return Result{}, &Refusal{"forbidden", "only the secretary adds a task"}
	}
	var p proto.TaskAdd
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	a, refusal := s.taddOpen(c.Disk, p)
	if refusal != nil {
		return Result{}, refusal
	}
	if refusal := s.taddChecks(c, a); refusal != nil {
		return Result{}, refusal
	}
	return s.taddCreate(c, a)
}

// taddOpen finds the requirement of a task add and its newest confirmed
// brief.
func (s *State) taddOpen(d Disk, p proto.TaskAdd) (taddAdd, *Refusal) {
	if refusal := taddShape(p); refusal != nil {
		return taddAdd{}, refusal
	}
	req, ok := s.Reqs[string(p.Req)]
	if !ok {
		return taddAdd{}, &Refusal{"not_found", "the group has no such requirement"}
	}
	brief := taddBrief(d, req)
	if req.Stage == reqArchived || brief.ID == "" {
		return taddAdd{}, &Refusal{"conflict", "a task is added to a requirement that is not archived and has a confirmed brief"}
	}
	return taddAdd{p, brief}, nil
}

// taddShape is what a task add must be by itself: the secretary's choice is
// as in an entry of a brief.
func taddShape(p proto.TaskAdd) *Refusal {
	if !briefChoiceValid(proto.TaskChoice{Model: p.Model, Effort: p.Effort}) || !profileSkills(p.Why) {
		return &Refusal{"bad_request", "model, effort and why are as in an entry of a brief"}
	}
	return nil
}

// taddBrief is the newest confirmed brief among the cards of a requirement,
// or a message without an id. Its cards are briefs and meeting cards, and no
// meeting card has the status confirmed.
func taddBrief(d Disk, req proto.ReqRow) proto.MsgRow {
	for _, id := range slices.Backward(req.Cards) {
		if card, _ := d.Msg(id); briefStatus(card) == briefConfirmed {
			return card
		}
	}
	return proto.MsgRow{}
}

// taddChecks makes the checks of a task add in the group as it is, and the
// first that fails is the answer.
func (s *State) taddChecks(c Command, a taddAdd) *Refusal {
	if s.tskTaken(c.Disk, string(a.ID)) {
		return &Refusal{"conflict", "the id of the task is taken"}
	}
	for _, check := range []func(taddAdd) *Refusal{s.taddRoles, s.taddOffers, s.taddAfter, s.taddRepo, s.taddWithin} {
		if refusal := check(a); refusal != nil {
			return refusal
		}
	}
	return nil
}

func (s *State) taddRoles(a taddAdd) *Refusal {
	if !s.briefWorking(string(a.Assignee)) {
		return &Refusal{"conflict", "assignee must be a working AI of the group"}
	}
	return nil
}

func (s *State) taddOffers(a taddAdd) *Refusal {
	if fault := offersFault(s.AIs[string(a.Assignee)], a.Model, a.Effort); fault != "" {
		return &Refusal{"conflict", fault}
	}
	return nil
}

// taddAfter is the check of after: each task it names exists and is not
// cancelled.
func (s *State) taddAfter(a taddAdd) *Refusal {
	for _, id := range a.After {
		task, ok := s.Tasks[string(id)]
		if !ok || task.State == taskCancelled {
			return &Refusal{"conflict", "after names a task that does not exist or is cancelled"}
		}
	}
	return nil
}

func (s *State) taddRepo(a taddAdd) *Refusal {
	return s.repoOK(s.Tasks, string(a.Req), string(a.Assignee))
}

// taddWithin is the limit of row 2b: once taddLimit tasks were added to the
// requirement since a person last confirmed a brief of it, more work needs a
// brief. An added task names the brief that was the newest when it was
// added, so the tasks added since that confirmation are those that name it.
func (s *State) taddWithin(a taddAdd) *Refusal {
	n := 0
	for _, task := range s.Tasks {
		if task.Origin == taddOrigin && task.Brief == a.brief.ID {
			n++
		}
	}
	if n >= taddLimit {
		return &Refusal{"limit", "3 tasks were added to this requirement since a person confirmed a brief of it: post a brief for more work"}
	}
	return nil
}

// taddCreate makes the task through row 2b of the task machine, judged as a
// task of a confirmed brief is, and writes its task message in the main
// line.
func (s *State) taddCreate(c Command, a taddAdd) (Result, *Refusal) {
	id := string(a.ID)
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id}, Group: s.ID, Num: s.Num + 1, Title: a.Title,
		Origin: taddOrigin, Brief: a.brief.ID, Plan: a.Plan, Assignee: string(a.Assignee),
		Depends: taddDepends(a.After), Created: c.Now, Stats: proto.TaskStats{Started: c.Now},
		Req: string(a.Req), Model: a.Model, Effort: a.Effort,
	}
	ev := Event{Kind: OnAdd, By: BySecretary, Now: c.Now, Blocked: tskBlocked(s.Tasks, task.Depends), Busy: s.tskBusy(s.Tasks, id, task.Assignee)}
	task, fx, _ := Step(task, ev)
	items := tskItemCtx{taskID: id, assignMsg: id}.items(fx.Items)
	rows := []Row{RowOf(task), RowOf(briefTaskMsg(s, c, id)), RowOf(s.taddReport(c, a))}
	return Result{Rows: rows, Items: items, Answer: store.Outcome{Num: task.Num}}, nil
}

// taddReport is the report of the added task in the main line, which the
// secretary needs no confirmation for (planning/contracts/messages.md 2.5).
// Its id follows from the nonce of the command.
func (s *State) taddReport(c Command, a taddAdd) proto.MsgRow {
	body := proto.AddedSummaryBody{Added: string(a.ID), Model: a.Model, Effort: a.Effort, Why: a.Why}
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: revDerivedID("SoloDawn added ", c.Nonce)}, Group: s.ID, Main: true, By: "system",
		Kind: sumKindSummary, Timestamp: c.Now, Mentions: []string{}, Body: briefJSON(body),
	}
}

// taddDepends is the depends of an added task: the tasks of after.
func taddDepends(after []proto.ID) []string {
	depends := make([]string, len(after))
	for i, id := range after {
		depends[i] = string(id)
	}
	return depends
}
