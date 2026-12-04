package home

import (
	"encoding/json"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Tasks that the secretary adds to a requirement: task add
// (planning/contracts/task-machine.md row 2b; planning/contracts/board.md
// 7.2, 7.4 and 7.5), which also makes the acceptance task and the rework
// tasks of a requirement, and what the other rows of the task machine read
// of those two kinds.

func init() { Commands.Add("task/add", taddTask) }

const (
	taddOrigin = "added"
	// taddLimit is how many tasks the secretary adds to a requirement between
	// two confirmations of a brief of it (planning/contracts/board.md
	// section 13). Acceptance and rework tasks are not counted.
	taddLimit = 3
)

// taddWaiting are the states of an acceptance task that a part added later
// holds: queued, or started and not failed.
var taddWaiting = []string{taskQueued, taskActive, taskPaused}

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
	res, refusal := s.taddCreate(c, a)
	if refusal != nil {
		return Result{}, refusal
	}
	return s.taddParts(c, string(a.Req), a.brief.ID, res), nil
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

// taddShape is what a task add must be by itself. An acceptance task stores
// no depends, so it names no task in after; the secretary's choice is as in
// an entry of a brief.
func taddShape(p proto.TaskAdd) *Refusal {
	if p.Accept && len(p.After) > 0 {
		return &Refusal{"bad_request", "an acceptance task waits for every task of its requirement and names none in after"}
	}
	if !briefChoiceValid(proto.TaskChoice{Model: p.Model, Effort: p.Effort, Check: p.Check}) || !profileSkills(p.Why) {
		return &Refusal{"bad_request", "model, effort, check and why are as in an entry of a brief"}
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
// first that fails is the answer. That the assignee is not the reviewer is
// the task machine's own check.
func (s *State) taddChecks(c Command, a taddAdd) *Refusal {
	if s.tskTaken(c.Disk, string(a.ID)) {
		return &Refusal{"conflict", "the id of the task is taken"}
	}
	for _, check := range []func(taddAdd) *Refusal{s.taddRoles, s.taddAfter, s.taddAccept, s.taddFixes, s.taddRepo, s.taddWithin} {
		if refusal := check(a); refusal != nil {
			return refusal
		}
	}
	return nil
}

func (s *State) taddRoles(a taddAdd) *Refusal {
	if !s.briefWorking(string(a.Assignee)) || !s.briefWorking(string(a.Reviewer)) {
		return &Refusal{"conflict", "assignee and reviewer must be working AIs of the group"}
	}
	return nil
}

// taddAfter is the check of after: each task it names exists and is not
// cancelled. None is an acceptance task: that one waits for every task of
// its requirement, so a part that came after it would wait for ever.
func (s *State) taddAfter(a taddAdd) *Refusal {
	for _, id := range a.After {
		task, ok := s.Tasks[string(id)]
		if task.Accept {
			return &Refusal{"bad_request", "after names an acceptance task"}
		}
		if !ok || task.State == taskCancelled {
			return &Refusal{"conflict", "after names a task that does not exist or is cancelled"}
		}
	}
	return nil
}

// taddAccept is the check of an acceptance task: its requirement has no other
// one that is not final.
func (s *State) taddAccept(a taddAdd) *Refusal {
	if !a.Accept {
		return nil
	}
	for _, task := range s.Tasks {
		if bool(task.Accept) && task.Req == string(a.Req) && !cftFinal(task.State) {
			return &Refusal{"conflict", "the requirement has an acceptance task that is not final"}
		}
	}
	return nil
}

// taddFixes is the check of a rework task: the task it reworks is a done
// task of the same requirement.
func (s *State) taddFixes(a taddAdd) *Refusal {
	fixed := s.Tasks[string(a.Fixes)]
	if a.Fixes != "" && (fixed.State != taskDone || fixed.Req != string(a.Req)) {
		return &Refusal{"conflict", "fixes names no done task of the requirement"}
	}
	return nil
}

func (s *State) taddRepo(a taddAdd) *Refusal {
	return s.repoOK(s.Tasks, string(a.Req), string(a.Assignee), string(a.Reviewer))
}

// taddWithin is the limit of row 2b: once taddLimit tasks were added to the
// requirement since a person last confirmed a brief of it, more work needs a
// brief. An added task names the brief that was the newest when it was
// added, so the tasks added since that confirmation are those that name it.
func (s *State) taddWithin(a taddAdd) *Refusal {
	if a.Accept || a.Fixes != "" {
		return nil
	}
	n := 0
	for _, task := range s.Tasks {
		if taddCounted(task, a.brief.ID) {
			n++
		}
	}
	if n >= taddLimit {
		return &Refusal{"limit", "3 tasks were added to this requirement since a person confirmed a brief of it: post a brief for more work"}
	}
	return nil
}

// taddCounted reports whether a task counts for the limit of that brief: the
// secretary added it under that brief, and it is no acceptance task and no
// rework task.
func taddCounted(task proto.TaskRow, brief string) bool {
	return task.Origin == taddOrigin && task.Brief == brief && !bool(task.Accept) && task.Fixes == ""
}

// taddCreate makes the task through row 2b of the task machine, judged as a
// task of a confirmed brief is, and writes its task message in the main
// line.
func (s *State) taddCreate(c Command, a taddAdd) (Result, *Refusal) {
	id := string(a.ID)
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id}, Group: s.ID, Num: s.Num + 1, Title: a.Title,
		Origin: taddOrigin, Brief: a.brief.ID, Plan: a.Plan, Assignee: string(a.Assignee), Reviewer: string(a.Reviewer),
		Foundation: a.Foundation, Pass: s.taddPass(a), Depends: taddDepends(a.After), Created: c.Now,
		Stats: proto.TaskStats{Started: c.Now}, Req: string(a.Req), Accept: a.Accept, Fixes: string(a.Fixes),
		Model: a.Model, Effort: a.Effort, Check: a.Check,
	}
	ev := Event{Kind: OnAdd, By: BySecretary, Now: c.Now, Blocked: tskHeld(s.Tasks, task), Busy: s.tskBusy(s.Tasks, id, task.Assignee)}
	task, fx, err := Step(task, ev)
	if err != nil {
		return Result{}, &Refusal{err.Error(), "the assignee of the task is also its reviewer"}
	}
	items := tskItemCtx{taskID: id, assignMsg: tskFirstMsg(c.Disk, s.Tasks, task)}.items(fx.Items)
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

// taddParts is what the parts that a result adds to a requirement, by a
// confirmed brief (row 1) or by task add (row 2b), do to its acceptance task
// that is not final (planning/contracts/board.md 7.4). It waits for them by
// its own rule. One that has started and not failed would check the whole
// without them: it ends as row 15 ends a task, and a new acceptance task
// takes its place (taddReplace). Then the queued tasks are looked at, so that
// a queued acceptance task's wait says that it waits for the parts, and a
// part starts in the folder that an ended one freed. brief is the newest
// confirmed brief of the requirement. An acceptance task that the result
// adds is no part: none is added while another one is not final.
func (s *State) taddParts(c Command, req, brief string, res Result) Result {
	accept, ok := taddWaitingAccept(s.Tasks, req)
	if !ok {
		return res
	}
	if accept.State != taskQueued {
		res = s.taddReplace(c, accept, brief, res)
	}
	return s.tskRelease(c, res)
}

// taddWaitingAccept is the acceptance task of a requirement that is queued,
// active or paused: not final, and not failed, which waits for a person. A
// requirement has at most one that is not final.
func taddWaitingAccept(tasks map[string]proto.TaskRow, req string) (proto.TaskRow, bool) {
	for _, task := range tasks {
		if bool(task.Accept) && task.Req == req && slices.Contains(taddWaiting, task.State) {
			return task, true
		}
	}
	return proto.TaskRow{}, false
}

// taddReplace ends an acceptance task that started as row 15 ends a task,
// and adds to res a new acceptance task with its title, plan, roles and pass,
// under the newest confirmed brief and with its task message. It is queued
// for the other tasks of its requirement, the parts res adds among them. Its
// id follows from the nonce of the command.
func (s *State) taddReplace(c Command, started proto.TaskRow, brief string, res Result) Result {
	ended, fx, _ := Step(started, Event{Kind: OnCancel, By: ByHome, Now: c.Now})
	retire, _ := tskSettleQueue(c.Disk.Queued(), started.ID, fx.Retire)
	id := revDerivedID("SoloDawn acceptance again ", c.Nonce)
	again, _, _ := Step(proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id}, Group: s.ID, Num: max(s.Num, runNum(res.Rows)) + 1, Title: started.Title,
		Origin: taddOrigin, Brief: brief, Plan: started.Plan, Assignee: started.Assignee, Reviewer: started.Reviewer,
		Foundation: started.Foundation, Pass: started.Pass, Depends: []string{}, Created: c.Now,
		Stats: proto.TaskStats{Started: c.Now}, Req: started.Req, Accept: true,
	}, Event{Kind: OnAdd, By: ByHome, Now: c.Now, Blocked: true})
	res.Rows = append(append(res.Rows, RowOf(ended)), tskCardRows(c, started.ID, fx.Cards)...)
	res.Rows = append(res.Rows, RowOf(again), RowOf(briefTaskMsg(s, c, id)))
	res.Retire = append(res.Retire, retire...)
	return res
}

// taddPass is the pass score of an added task, as a task of its brief gets
// it: the brief's, or the group's for a foundation task.
func (s *State) taddPass(a taddAdd) int {
	if a.Foundation {
		return s.Group.PassFoundation
	}
	var body proto.BriefBody
	json.Unmarshal(a.brief.Body, &body) // the body was checked when the brief was posted, and never changes
	return body.Pass
}

// taddDepends is the depends of an added task: the tasks of after.
func taddDepends(after []proto.ID) []string {
	depends := make([]string, len(after))
	for i, id := range after {
		depends[i] = string(id)
	}
	return depends
}

// taddFaulted reports whether a task is an acceptance task whose latest
// review did not pass.
func taddFaulted(task proto.TaskRow) bool {
	return bool(task.Accept) && task.Review != nil && !task.Review.OK
}

// taddRejected counts the acceptance tasks of a requirement that a review
// did not pass: what row 7 of the task machine needs to know of the others
// when one more does not pass.
func taddRejected(tasks map[string]proto.TaskRow, req string) int {
	n := 0
	for _, task := range tasks {
		if task.Req == req && taddFaulted(task) {
			n++
		}
	}
	return n
}

// taddReview is the newest failed acceptance review of a requirement, the
// message, or "": the latest review of its acceptance task with the highest
// number among those that did not pass. The row without a number that the
// list begins with stands for none.
func taddReview(d Disk, tasks map[string]proto.TaskRow, req string) string {
	faulted := []proto.TaskRow{{}}
	for _, task := range tasks {
		if task.Req == req && taddFaulted(task) {
			faulted = append(faulted, task)
		}
	}
	newest := slices.MaxFunc(faulted, func(a, b proto.TaskRow) int { return a.Num - b.Num })
	return tskLatestReview(d, newest.ID)
}
