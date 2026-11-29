package home

import (
	"encoding/json"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// bwakeItem is an item of the board for an AI.
func bwakeItem(ai, code, req, entry, task string) Item {
	return Item{AI: ai, Why: "board", Task: task, Code: code, Req: req, Entry: entry}
}

// event runs the finisher on a result that no command made, as a timer or
// an event does, and commits it.
func (w *bputWorld) event(rows ...Row) Result {
	w.t.Helper()
	w.now += 1000
	return w.commit(bwakeFinish(w.s, nil, w.d, w.now, Result{Rows: rows}))
}

// setTask changes a task of the state.
func (w *bputWorld) setTask(id string, change func(*proto.TaskRow)) proto.TaskRow {
	task := w.s.Tasks[id]
	change(&task)
	w.s.Tasks[id] = task
	return task
}

// worker adds an AI of Alex that is the assignee of a task of its own in a
// requirement, and returns its id.
func (w *bputWorld) worker(n int, req, state string) string {
	ai := bputID(300 + n)
	w.s.AIs[ai] = proto.AIMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: ai}, User: "alex-user"}, Host: "laptop"}
	task := bputTaskRow(bputID(400+n), req, 40+n, ai, "")
	task.State = state
	w.s.Tasks[task.ID] = task
	return ai
}

func TestBwakeIsTheFinisherBoard(t *testing.T) {
	if Finishers["board"] == nil {
		t.Fatal("no finisher under board")
	}
	w := bputNew(t)
	claim := w.seed(bputReq2, boardClaim, boardOpen, bputC, nil)
	blocked := w.seed(bputReq1, boardBlocked, boardOpen, bputB, func(e *proto.BoardRow) { e.Refs = []string{bputTask3, claim} })

	// A result without a row of a task, a requirement or an entry is returned as it is.
	note := RowOf(proto.NoteRow{RowHeader: proto.RowHeader{Type: "note", ID: "n"}})
	items := []Item{{AI: bputA, Why: "notice", Code: "quiet"}}
	for _, res := range []Result{{}, {Rows: []Row{note}, Items: items}} {
		runSame(t, bwakeFinish(w.s, nil, w.d, w.now, res), res)
	}

	// The row of a task, of a requirement or of an entry makes it look at the board.
	done := w.s.Tasks[bputTask3]
	done.State = taskDone
	filed := w.s.Reqs[bputReq2]
	filed.Stage = reqArchived
	closed := w.s.Board[claim]
	closed.Status = boardClosed
	for name, c := range map[string]struct {
		rows   []Row
		status string
	}{
		"a task":                {[]Row{note, RowOf(done)}, "open"},
		"an entry":              {[]Row{note, RowOf(closed)}, "open"},
		"a requirement":         {[]Row{RowOf(done), RowOf(filed)}, "closed"},
		"a task and an entry":   {[]Row{RowOf(done), RowOf(closed)}, "closed"},
		"neither, with a task":  {[]Row{RowOf(w.s.Tasks[bputTask3]), RowOf(w.s.Board[claim])}, "open"},
		"an entry, then a task": {[]Row{RowOf(closed), note, RowOf(done)}, "closed"},
	} {
		out := bwakeFinish(w.s, nil, w.d, w.now, Result{Rows: c.rows, Items: items})
		want := []Item{items[0]}
		if c.status == "closed" {
			want = append(want, bwakeItem(bputB, "unblocked", bputReq1, blocked, bputTask2))
		}
		runSame(t, out.Items, want)
		if got := stateAfter(w.s, out.Rows).Board[blocked].Status; got != c.status || len(out.Rows) != len(c.rows)+2*len(want)-2 {
			t.Errorf("%s: %s, %v", name, got, bputRows(out))
		}
	}
}

// W2: a question wakes each AI that is new in its to.
func TestBwakeAsksWhoAQuestionNames(t *testing.T) {
	w := bputNew(t)
	alex, a := bputPerson(bputAlex), bputAI(bputA)

	// The item names the entry's task for its assignee and its reviewer, else the task of the AI it wakes.
	fields := w.put(boardQuestion, bputF{"task": bputTask1, "to": []string{bputB, bputSec, bputA}})
	id := fields["id"].(string)
	res := w.ok(a, "put", fields)
	runSame(t, res.Items, []Item{bwakeItem(bputB, "asked", bputReq1, id, bputTask1), bwakeItem(bputSec, "asked", bputReq1, id, "")})
	fields = w.put(boardQuestion, bputF{"to": []string{bputB}})
	res = w.ok(a, "put", fields)
	runSame(t, res.Items, []Item{bwakeItem(bputB, "asked", bputReq1, fields["id"].(string), bputTask2)})

	// A change wakes who it adds, and a question that it closes wakes nobody.
	id = fields["id"].(string)
	res = w.ok(a, "put", w.again(id, bputF{"to": []string{bputB, bputSec}}))
	runSame(t, res.Items, []Item{bwakeItem(bputSec, "asked", bputReq1, id, "")})
	res = w.ok(a, "put", w.again(id, bputF{"to": []string{bputSec}, "text": "no more"}))
	runSame(t, len(res.Items), 0)
	res = w.ok(a, "put", w.again(id, bputF{"to": []string{bputSec, bputB}, "status": "closed"}))
	runSame(t, len(res.Items), 0)

	// A person's question wakes the AI it names.
	fields = w.put(boardQuestion, bputF{"to": []string{bputA}})
	res = w.ok(alex, "put", fields)
	runSame(t, res.Items, []Item{bwakeItem(bputA, "asked", bputReq1, fields["id"].(string), bputTask1)})

	// Only a question asks: an agreement or a decision that names AIs wakes nobody when it is new.
	for _, kind := range []string{boardAgreement, boardDecision} {
		res = w.ok(alex, "put", w.put(kind, bputF{"to": []string{bputA, bputB}}))
		runSame(t, len(res.Items), 0)
	}
}

// The rules of every wake-up: who an item reaches.
func TestBwakeReachesOnlyWhoTakesPartAndDoesNotMeet(t *testing.T) {
	w := bputNew(t)
	alex := bputPerson(bputAlex)
	asks := func(req string, to ...string) proto.BoardRow {
		w.sent++
		return proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: bputID(9000 + w.sent)}, Group: bputGroup, Req: req,
			Kind: boardQuestion, Status: boardOpen, Rev: 1, Text: "?", By: bputAlex, Refs: []string{}, To: to}
	}
	woken := func(res Result) []string {
		ais := []string{}
		for _, it := range res.Items {
			ais = append(ais, it.AI)
		}
		return ais
	}

	// An AI that takes no part when the item would be queued is not woken; a person never is.
	res := w.event(RowOf(asks(bputReq1, bputA, bputC, bputD, bputBob, bputB, bputSec)))
	runSame(t, woken(res), []string{bputA, bputB, bputSec})
	// The result decides who takes part: here it ends the task of a and starts none.
	done := w.s.Tasks[bputTask1]
	done.State = taskDone
	res = w.event(RowOf(asks(bputReq1, bputA, bputB)), RowOf(done))
	runSame(t, woken(res), []string{bputB})

	// Nobody who attends the running meeting of the requirement: the AIs it lists, and the secretary.
	w = bputNew(t)
	meets := w.s.Reqs[bputReq1]
	meets.Meeting = &proto.ReqMeeting{Attendees: []string{bputB}}
	w.s.Reqs[bputReq1] = meets
	res = w.event(RowOf(asks(bputReq1, bputA, bputB, bputSec)))
	runSame(t, woken(res), []string{bputA})
	res = w.event(RowOf(asks(bputReq2, bputC, bputSec)))
	runSame(t, woken(res), []string{bputC, bputSec})
	// A meeting that the result starts counts, and one that it ends does not.
	started := w.s.Reqs[bputReq2]
	started.Meeting = &proto.ReqMeeting{Attendees: []string{bputC}}
	res = w.event(RowOf(started), RowOf(asks(bputReq2, bputC)))
	runSame(t, woken(res), []string{})
	meets.Meeting = nil
	res = w.event(RowOf(meets), RowOf(asks(bputReq1, bputB, bputSec)))
	runSame(t, woken(res), []string{bputB, bputSec})

	// Once per entry in one result, whatever else the result tells of that entry.
	asked := asks(bputReq1, bputSec, bputA)
	res = bwakeFinish(w.s, nil, w.d, w.now, Result{Rows: []Row{RowOf(asked)},
		Items: []Item{{AI: bputSec, Why: "notice", Code: "board_stale", Entry: asked.ID}, bwakeItem(bputA, "changed", bputReq1, asked.ID, bputTask1)}})
	runSame(t, res.Items[2:], []Item{bwakeItem(bputSec, "asked", bputReq1, asked.ID, "")})

	// Never the writer of the command; a command of a person has no AI as its writer.
	w = bputNew(t)
	res = w.ok(bputAI(bputB), "put", w.put(boardQuestion, bputF{"to": []string{bputA, bputB}}))
	runSame(t, woken(res), []string{bputA})
	res = w.ok(alex, "put", w.put(boardQuestion, bputF{"to": []string{bputA, bputB}}))
	runSame(t, woken(res), []string{bputA, bputB})
}

// 4.3: the task of an item of the board.
func TestBwakeNamesTheTaskOfTheSessionAnItemGoesTo(t *testing.T) {
	w := bputNew(t)
	alex := bputPerson(bputAlex)
	task := func(to string, more bputF) string {
		t.Helper()
		fields := w.put(boardQuestion, bputF{"to": []string{to}})
		for name, value := range more {
			fields[name] = value
		}
		res, refusal := w.send(alex, "put", fields)
		if refusal != nil || len(res.Items) != 1 {
			t.Fatalf("%v, %v", refusal, res.Items)
		}
		return res.Items[0].Task
	}
	// b works on task 2 and, from a task that began later, on task 5, which is paused.
	later := bputTaskRow(bputID(25), bputReq1, 5, bputB, "")
	later.State = taskPaused
	w.s.Tasks[later.ID] = later
	general := bputTaskRow(bputID(26), "", 1, bputB, "")
	w.s.Tasks[general.ID] = general
	runSame(t, task(bputB, nil), bputTask2)
	runSame(t, task(bputB, bputF{"req": bputGroup}), general.ID)

	// The entry's task counts for its assignee and its reviewer only.
	entry := w.seed(bputReq1, boardQuestion, boardOpen, bputA, func(e *proto.BoardRow) { e.Task = bputTask1 })
	res := w.ok(alex, "put", w.again(entry, bputF{"to": []string{bputA, bputB, bputSec}}))
	runSame(t, res.Items, []Item{bwakeItem(bputA, "asked", bputReq1, entry, bputTask1), bwakeItem(bputB, "asked", bputReq1, entry, bputTask1),
		bwakeItem(bputSec, "asked", bputReq1, entry, "")})
	w.s.Tasks[bputTask1] = bputTaskRow(bputTask1, bputReq1, 1, bputA, "")
	entry = w.seed(bputReq1, boardQuestion, boardOpen, bputA, func(e *proto.BoardRow) { e.Task = bputTask1 })
	res = w.ok(alex, "put", w.again(entry, bputF{"to": []string{bputB}}))
	runSame(t, res.Items, []Item{bwakeItem(bputB, "asked", bputReq1, entry, bputTask2)})

	// Else the oldest active or paused task of the requirement in which the AI takes part.
	for name, c := range map[string]struct {
		change func(*proto.TaskRow)
		want   string
	}{
		"a failed task is not worked on":   {func(t *proto.TaskRow) { t.State = taskFailed }, later.ID},
		"a queued task is not worked on":   {func(t *proto.TaskRow) { t.State = taskQueued }, later.ID},
		"a paused task is worked on":       {func(t *proto.TaskRow) { t.State = taskPaused }, bputTask2},
		"a task of another requirement":    {func(t *proto.TaskRow) { t.Req = bputReq2 }, later.ID},
		"a task of another AI":             {func(t *proto.TaskRow) { t.Assignee = bputD }, later.ID},
		"the lower number is the older":    {func(t *proto.TaskRow) { t.Num = 6 }, later.ID},
		"a task b only reviews, from work": {func(t *proto.TaskRow) { t.Assignee, t.Reviewer = bputD, bputB }, later.ID},
	} {
		held := w.s.Tasks[bputTask2]
		w.setTask(bputTask2, c.change)
		if got := task(bputB, nil); got != c.want {
			t.Errorf("%s: task %q", name, got)
		}
		w.s.Tasks[bputTask2] = held
	}
	// An AI without such a task, as the secretary, gets an item without one.
	runSame(t, task(bputSec, nil), "")
}

// W3: an open question that an open agreement or decision names is closed.
func TestBwakeClosesAnAnsweredQuestion(t *testing.T) {
	w := bputNew(t)
	alex, a, b := bputPerson(bputAlex), bputAI(bputA), bputAI(bputB)

	for _, kind := range []string{boardDecision, boardAgreement} {
		q := w.add(a, boardQuestion, bputF{"task": bputTask1})
		fields := w.put(kind, bputF{"refs": []string{bputTask2, q}})
		res := w.ok(b, "put", fields)
		runSame(t, bputRows(res)[:4], []string{"board open v1", "rev 1", "board closed v2", "rev 2"})
		closed := w.s.Board[q]
		runSame(t, []any{closed.Status, closed.Rev, closed.Ed, closed.At, closed.Why, closed.By, closed.Text},
			[]any{"closed", 2, "system", w.now, "answered", bputA, "words"})
		version := res.Rows[3].Value().(proto.RevRow)
		runSame(t, []any{version.ID, version.By, version.Status, version.Why, version.Timestamp}, []any{q + ":2", "system", "closed", "answered", w.now})
		runSame(t, res.Items, []Item{bwakeItem(bputA, "answered", bputReq1, q, bputTask1)})
	}

	// Who answers its own question is not woken, and the question is closed all the same.
	q := w.add(a, boardQuestion, nil)
	res := w.ok(a, "put", w.put(boardDecision, bputF{"refs": []string{q}}))
	runSame(t, []any{w.s.Board[q].Status, len(res.Items)}, []any{"closed", 0})

	// A change that begins to name the question answers it too.
	q = w.add(a, boardQuestion, nil)
	decision := w.add(alex, boardDecision, nil)
	res = w.ok(alex, "put", w.again(decision, bputF{"refs": []string{q}}))
	runSame(t, []any{w.s.Board[q].Status, res.Items}, []any{"closed", []Item{bwakeItem(bputA, "answered", bputReq1, q, bputTask1)}})

	// No answer: an entry of another kind that names it, and an agreement or a decision that is not open.
	q = w.add(a, boardQuestion, nil)
	w.add(alex, boardBlocked, bputF{"refs": []string{q}})
	w.add(alex, boardQuestion, bputF{"refs": []string{q}})
	runSame(t, w.s.Board[q].Status, "open")
	vetoed := w.seed(bputReq1, boardDecision, boardVetoed, bputAlex, func(e *proto.BoardRow) { e.Veto = &proto.BoardVetoInfo{By: bputBob} })
	w.ok(alex, "put", w.again(vetoed, bputF{"refs": []string{q}}))
	runSame(t, w.s.Board[q].Status, "open")
	// Once the veto is lifted, the decision is open and answers it.
	res = w.ok(bputPerson(bputBob), "ok", bputF{"id": vetoed})
	runSame(t, []any{w.s.Board[q].Status, res.Items}, []any{"closed", []Item{bwakeItem(bputA, "answered", bputReq1, q, bputTask1)}})

	// Only an open question is answered: no claim that a decision names, and no vetoed question,
	// which is closed in the result that lifts its veto.
	claim := w.add(a, boardClaim, nil)
	q = w.add(a, boardQuestion, nil)
	w.ok(alex, "veto", bputF{"id": q})
	w.add(alex, boardDecision, bputF{"refs": []string{claim, q}})
	runSame(t, []string{w.s.Board[claim].Status, w.s.Board[q].Status}, []string{"open", "vetoed"})
	res = w.ok(alex, "ok", bputF{"id": q})
	lifted := w.s.Board[q]
	runSame(t, bputRows(res)[:3], []string{"board closed v4", "rev 3", "rev 4"})
	runSame(t, []any{lifted.Status, lifted.Veto, lifted.Why, lifted.Ed}, []any{"closed", (*proto.BoardVetoInfo)(nil), "answered", "system"})
	runSame(t, res.Rows[1].Value().(proto.RevRow).Status, "open")
}

// W1: an open blocked entry is closed once all it waits for is settled.
func TestBwakeClosesABlockedEntryWhenItsRefsAreSettled(t *testing.T) {
	w := bputNew(t)
	alex, a, b := bputPerson(bputAlex), bputAI(bputA), bputAI(bputB)
	claim := w.add(a, boardClaim, bputF{"task": bputTask1})
	blocked := w.add(b, boardBlocked, bputF{"task": bputTask2, "refs": []string{claim, bputTask1}})
	runSame(t, w.s.Board[blocked].Status, "open")

	// One of the two is settled: nothing yet.
	res := w.ok(a, "put", w.again(claim, bputF{"status": "closed"}))
	runSame(t, []any{bputRows(res), len(res.Items), w.s.Board[blocked].Status}, []any{[]string{"board closed v2", "rev 2"}, 0, "open"})
	// Both are, with the task: the home closes it and wakes its author.
	res = w.event(RowOf(w.setTask(bputTask1, func(t *proto.TaskRow) { t.State = taskCancelled })))
	e := w.s.Board[blocked]
	runSame(t, bputRows(res), []string{"task", "board closed v2", "rev 2"})
	runSame(t, []any{e.Status, e.Rev, e.Ed, e.At, e.Why}, []any{"closed", 2, "system", w.now, "unblocked"})
	runSame(t, res.Items, []Item{bwakeItem(bputB, "unblocked", bputReq1, blocked, bputTask2)})

	// An entry whose refs are settled already is written and closed in one result, at the place it was
	// created at, and its writer is not woken.
	fields := w.put(boardBlocked, bputF{"refs": []string{claim, bputTask1}})
	res = w.ok(b, "put", fields)
	e = w.s.Board[fields["id"].(string)]
	runSame(t, bputRows(res), []string{"board closed v2", "rev 1", "rev 2"})
	runSame(t, []any{e.Status, e.Why, e.Ed, e.By, e.Pos == e.Seq, len(res.Items)}, []any{"closed", "unblocked", "system", bputB, true, 0})
	first, second := res.Rows[1].Value().(proto.RevRow), res.Rows[2].Value().(proto.RevRow)
	runSame(t, []any{first.Status, first.By, second.Status, second.By, second.Why}, []any{"open", bputB, "closed", "system", "unblocked"})

	// An entry the home does not hold is settled: here its requirement is archived by the result.
	gone := w.seed(bputReq2, boardClaim, boardOpen, bputC, nil)
	waits := w.add(alex, boardBlocked, bputF{"refs": []string{gone}})
	filed := w.s.Reqs[bputReq2]
	filed.Stage = reqArchived
	res = w.event(RowOf(filed))
	runSame(t, []any{w.s.Board[waits].Status, len(w.s.Board[gone].ID), len(res.Items)}, []any{"closed", 0, 0})

	// A blocked entry that waits for another is closed in the same result as that one.
	w = bputNew(t)
	claim = w.add(a, boardClaim, nil)
	inner := w.add(b, boardBlocked, bputF{"refs": []string{claim}})
	outer := w.add(alex, boardBlocked, bputF{"refs": []string{inner}})
	third := w.add(alex, boardBlocked, bputF{"refs": []string{outer, bputTask1}})
	res = w.ok(a, "put", w.again(claim, bputF{"status": "closed"}))
	runSame(t, []string{w.s.Board[inner].Status, w.s.Board[outer].Status, w.s.Board[third].Status}, []string{"closed", "closed", "open"})
	runSame(t, res.Items, []Item{bwakeItem(bputB, "unblocked", bputReq1, inner, bputTask2)})

	// Not closed: a blocked entry without refs, one that is vetoed, and an entry of another kind.
	w = bputNew(t)
	bare := w.seed(bputReq1, boardBlocked, boardOpen, bputB, nil)
	vetoed := w.seed(bputReq1, boardBlocked, boardVetoed, bputB, func(e *proto.BoardRow) { e.Refs = []string{bputID(99)} })
	question := w.seed(bputReq1, boardQuestion, boardOpen, bputB, func(e *proto.BoardRow) { e.Refs = []string{bputID(99)} })
	res = w.event(RowOf(w.s.Tasks[bputTask1]))
	runSame(t, []any{w.s.Board[bare].Status, w.s.Board[vetoed].Status, w.s.Board[question].Status, len(res.Rows)}, []any{"open", "vetoed", "open", 1})

	// An author that no longer takes part is not woken, and the entry is closed all the same.
	left := w.seed(bputReq1, boardBlocked, boardOpen, bputC, func(e *proto.BoardRow) { e.Refs = []string{bputID(99)} })
	res = w.event(RowOf(w.s.Tasks[bputTask1]))
	runSame(t, []any{w.s.Board[left].Status, len(res.Items)}, []any{"closed", 0})
}

// W4: a changed, closed or vetoed agreement or decision wakes whom it binds.
func TestBwakeTellsWhomAChangedAgreementBinds(t *testing.T) {
	w := bputNew(t)
	alex, bob, a := bputPerson(bputAlex), bputPerson(bputBob), bputAI(bputA)
	paused, failed, queued := w.worker(1, bputReq1, taskPaused), w.worker(2, bputReq1, taskFailed), w.worker(3, bputReq1, taskQueued)
	changed := func(res Result) []string {
		ais := []string{}
		for _, it := range res.Items {
			if it.Code == "changed" {
				ais = append(ais, it.AI)
			}
		}
		return ais
	}

	// With to: the AIs it names. Its text changes, it is vetoed, and it is closed.
	for _, kind := range []string{boardAgreement, boardDecision} {
		id := w.add(alex, kind, bputF{"to": []string{bputB, failed}})
		res := w.ok(alex, "put", w.again(id, bputF{"text": "other words"}))
		runSame(t, res.Items[:2], []Item{bwakeItem(bputB, "changed", bputReq1, id, bputTask2), bwakeItem(failed, "changed", bputReq1, id, "")})
		runSame(t, changed(w.ok(bob, "veto", bputF{"id": id})), []string{bputB, failed})
		runSame(t, changed(w.ok(alex, "put", w.again(id, bputF{"status": "closed"}))), []string{bputB, failed})
	}

	// Without to: every AI that takes part in an active or paused task of the requirement.
	id := w.add(alex, boardAgreement, nil)
	runSame(t, changed(w.ok(alex, "put", w.again(id, bputF{"text": "other words"}))), []string{bputA, bputB, paused})
	runSame(t, changed(w.ok(alex, "put", w.again(id, bputF{"status": "closed"}))), []string{bputA, bputB, paused})
	general := w.add(alex, boardDecision, bputF{"req": bputGroup})
	runSame(t, changed(w.ok(alex, "veto", bputF{"id": general})), []string{bputD})

	// What tells nobody: a new one, an approval, a change of its refs or its to, also while it is
	// vetoed, a lifted veto, and the changed text of an entry of another kind.
	id = w.add(a, boardAgreement, bputF{"to": []string{bputB}})
	held := w.add(alex, boardAgreement, bputF{"to": []string{bputB}})
	w.ok(bob, "veto", bputF{"id": held})
	for name, res := range map[string]Result{
		"new":       w.ok(alex, "put", w.put(boardAgreement, bputF{"to": []string{bputB}})),
		"approved":  w.ok(alex, "ok", bputF{"id": id}),
		"refs":      w.ok(alex, "put", w.again(id, bputF{"refs": []string{bputTask1}})),
		"vetoed":    w.ok(alex, "put", w.again(held, bputF{"refs": []string{bputTask1}})),
		"to":        w.ok(alex, "put", w.again(id, bputF{"to": []string{bputB, paused}})),
		"lifted":    w.ok(alex, "ok", bputF{"id": general}),
		"a claim":   w.ok(alex, "put", w.again(w.add(a, boardClaim, nil), bputF{"text": "other words"})),
		"a blocked": w.ok(alex, "put", w.again(w.add(a, boardBlocked, bputF{"refs": []string{bputTask2}}), bputF{"text": "other words"})),
	} {
		if len(changed(res)) != 0 {
			t.Errorf("%s: %v", name, res.Items)
		}
	}
	runSame(t, queued != "", true)

	// The AI that wrote a vetoed agreement is told of the veto, once.
	w = bputNew(t)
	id = w.add(a, boardAgreement, nil)
	res := w.ok(bob, "veto", bputF{"id": id})
	runSame(t, res.Items, []Item{bwakeItem(bputA, "vetoed", bputReq1, id, bputTask1), bwakeItem(bputB, "changed", bputReq1, id, bputTask2)})
}

// 5.5 and W5: a claim that waits is told to the secretary, and a part that
// becomes free goes to the claim that waited longest.
func TestBwakeGivesAFreePartToTheOldestWaitingClaim(t *testing.T) {
	w := bputNew(t)
	alex, a, b, d := bputPerson(bputAlex), bputAI(bputA), bputAI(bputB), bputAI(bputD)
	notice := func(entry, req, task string) Item {
		return Item{AI: bputSec, Why: "notice", Code: "claim_conflict", Req: req, Entry: entry, Task: task}
	}
	first := w.add(a, boardClaim, bputF{"task": bputTask1})

	// A claim that has to wait: the secretary is told, once.
	fields := w.put(boardClaim, bputF{"task": bputTask2, "what": " a.go"})
	second := fields["id"].(string)
	res := w.ok(b, "put", fields)
	runSame(t, res.Items, []Item{notice(second, bputReq1, bputTask2)})
	runSame(t, bputRows(res), []string{"board waiting v1", "rev 1"})
	fields = w.put(boardClaim, bputF{"req": bputGroup})
	third := fields["id"].(string)
	res = w.ok(d, "put", fields)
	runSame(t, res.Items, []Item{notice(third, bputGroup, "")})
	res = w.ok(b, "put", w.again(second, bputF{"text": "still waiting"}))
	runSame(t, len(res.Items), 0)

	// The holder closes its claim: the oldest waiting claim is open, in a version of the home, and its author woken.
	res = w.ok(a, "put", w.again(first, bputF{"status": "closed"}))
	e := w.s.Board[second]
	runSame(t, bputRows(res)[:4], []string{"board closed v2", "rev 2", "board open v3", "rev 3"})
	runSame(t, []any{e.Status, e.Wait, e.Ed, e.At, e.Why, e.Rev}, []any{"open", "", "system", w.now, "", 3})
	version := res.Rows[3].Value().(proto.RevRow)
	runSame(t, []any{version.ID, version.Status, version.Wait, version.By}, []any{second + ":3", "open", "", "system"})
	runSame(t, res.Items, []Item{bwakeItem(bputB, "claim_free", bputReq1, second, bputTask2)})
	// The claim that waits on waits behind the new holder, in a version of the home, and nobody is told of it.
	e = w.s.Board[third]
	runSame(t, bputRows(res)[4:6], []string{"board waiting v2", "rev 2"})
	runSame(t, []any{e.Status, e.Wait, e.Ed, e.At, e.Why}, []any{"waiting", second, "system", w.now, ""})
	runSame(t, res.Rows[5].Value().(proto.RevRow).Wait, second)

	// A veto frees the part as well: the vetoed claim's author is told, and the next claim gets the part.
	res = w.ok(alex, "veto", bputF{"id": second})
	runSame(t, w.s.Board[third].Status, "open")
	runSame(t, res.Items[:2], []Item{bwakeItem(bputB, "vetoed", bputReq1, second, bputTask2), bwakeItem(bputD, "claim_free", bputGroup, third, bputTask4)})

	// A part that a claim of another member still holds is not given.
	w = bputNew(t)
	first, other := w.add(a, boardClaim, nil), w.add(a, boardClaim, nil)
	waiting := w.add(b, boardClaim, nil)
	extra, late := w.add(a, boardClaim, nil), w.add(d, boardClaim, bputF{"req": bputGroup})
	res = w.ok(a, "put", w.again(first, bputF{"status": "closed"}))
	runSame(t, []any{w.s.Board[waiting].Status, w.s.Board[waiting].Wait, w.s.Board[late].Wait, len(res.Items)}, []any{"waiting", other, other, 0})
	runSame(t, bputRows(res), []string{"board closed v2", "rev 2", "board waiting v2", "rev 2", "board waiting v2", "rev 2"})
	// A claim that waits behind the holder already is not written again.
	res = w.ok(a, "put", w.again(extra, bputF{"status": "closed"}))
	runSame(t, []any{bputRows(res), w.s.Board[waiting].Rev, w.s.Board[waiting].Wait}, []any{[]string{"board closed v2", "rev 2"}, 2, other})
	w.ok(a, "put", w.again(other, bputF{"status": "closed"}))
	runSame(t, []string{w.s.Board[waiting].Status, w.s.Board[late].Status, w.s.Board[late].Wait}, []string{"open", "waiting", waiting})

	// A claim that only waited frees nothing when it ends.
	w = bputNew(t)
	first, waiting = w.add(a, boardClaim, nil), w.add(b, boardClaim, nil)
	last := w.add(d, boardClaim, bputF{"req": bputGroup})
	res = w.ok(b, "put", w.again(waiting, bputF{"status": "closed"}))
	runSame(t, []any{w.s.Board[last].Status, len(res.Rows)}, []any{"waiting", 2})
	// The home closes the holder, as a timer does: nobody wrote the result, and who waits is woken.
	holder, version := boardClose(w.s.Board[first], boardReleased, w.now)
	res = w.event(RowOf(holder), RowOf(version))
	runSame(t, []any{w.s.Board[last].Status, res.Items}, []any{"open", []Item{bwakeItem(bputD, "claim_free", bputGroup, last, bputTask4)}})

	// Another part's claim stays; an entry that is no claim frees nothing; an author that takes no part is not woken.
	w = bputNew(t)
	first = w.add(a, boardClaim, nil)
	elsewhere := w.seed(bputReq1, boardClaim, boardWaiting, bputB, func(e *proto.BoardRow) { e.What = "b.go" })
	bare := w.seed(bputReq1, boardClaim, boardWaiting, bputB, nil)
	absent := w.seed(bputReq1, boardClaim, boardWaiting, bputC, func(e *proto.BoardRow) { e.What = "a.go" })
	question := w.add(a, boardQuestion, nil)
	w.ok(a, "put", w.again(question, bputF{"status": "closed"}))
	runSame(t, w.s.Board[bare].Status, "waiting")
	res = w.ok(a, "put", w.again(first, bputF{"status": "closed"}))
	runSame(t, []any{w.s.Board[elsewhere].Status, w.s.Board[absent].Status, len(res.Items)}, []any{"waiting", "open", 0})

	// A group without a secretary gets no notice.
	w = bputNew(t)
	w.s.Group.Secretary = ""
	w.add(a, boardClaim, nil)
	runSame(t, len(w.ok(b, "put", w.put(boardClaim, nil)).Items), 0)
}

// W6: a veto wakes the AI that wrote the entry.
func TestBwakeTellsAnAIOfAVeto(t *testing.T) {
	w := bputNew(t)
	alex, bob := bputPerson(bputAlex), bputPerson(bputBob)
	claim := w.add(bputAI(bputA), boardClaim, bputF{"task": bputTask1})
	res := w.ok(bob, "veto", bputF{"id": claim})
	runSame(t, res.Items, []Item{bwakeItem(bputA, "vetoed", bputReq1, claim, bputTask1)})
	// Once: a change of the vetoed entry tells nobody again, and a person is not woken.
	res = w.ok(alex, "put", w.again(claim, bputF{"text": "other words"}))
	runSame(t, len(res.Items), 0)
	res = w.ok(bob, "veto", bputF{"id": w.add(alex, boardQuestion, nil)})
	runSame(t, len(res.Items), 0)
}

// 5.6: a board command of an AI counts a round of each task that an item of
// its result names, as a mention in the thread does.
func TestBwakeCountsARoundOfTheTaskAnAIWakes(t *testing.T) {
	w := bputNew(t)
	a, b := bputAI(bputA), bputAI(bputB)
	rounds := func() []int { return []int{w.s.Tasks[bputTask1].Thread.Rounds, w.s.Tasks[bputTask2].Thread.Rounds} }

	// An item with a task counts for that task; an item without one counts for none.
	res := w.ok(a, "put", w.put(boardQuestion, bputF{"to": []string{bputB}}))
	runSame(t, []any{bputRows(res), rounds()}, []any{[]string{"board open v1", "rev 1", "task"}, []int{0, 1}})
	res = w.ok(a, "put", w.put(boardQuestion, bputF{"to": []string{bputSec}}))
	runSame(t, []any{bputRows(res), rounds()}, []any{[]string{"board open v1", "rev 1"}, []int{0, 1}})
	res = w.ok(b, "put", w.put(boardQuestion, bputF{"to": []string{bputA}}))
	runSame(t, []any{len(res.Rows), rounds()}, []any{3, []int{1, 1}})

	// Two items of one result that name the same task count one round.
	claim := w.add(a, boardClaim, nil)
	w.add(b, boardClaim, bputF{"task": bputTask2})
	w.add(b, boardBlocked, bputF{"task": bputTask2, "refs": []string{claim}})
	res = w.ok(a, "put", w.again(claim, bputF{"status": "closed"}))
	runSame(t, []any{len(res.Items), res.Items[0].Task, res.Items[1].Task, rounds()}, []any{2, bputTask2, bputTask2, []int{1, 2}})

	// At limits.rounds the task is paused, the system message is written and the secretary is told.
	res = w.ok(a, "put", w.put(boardQuestion, bputF{"to": []string{bputB}}))
	task := w.s.Tasks[bputTask2]
	runSame(t, bputRows(res), []string{"board open v1", "rev 1", "task", "msg"})
	runSame(t, []any{task.State, task.Wait.Kind, task.Thread.Rounds}, []any{"paused", "rounds", 3})
	msg := res.Rows[3].Value().(proto.MsgRow)
	var body proto.RoundsLimitBody
	if err := json.Unmarshal(msg.Body, &body); err != nil {
		t.Fatal(err)
	}
	runSame(t, []any{msg.Kind, msg.By, msg.Thread, body}, []any{"system", "system", (*string)(nil),
		proto.RoundsLimitBody{SystemCode: proto.SystemCode{Code: "rounds_limit"}, Task: bputTask2, N: 3}})
	runSame(t, res.Items[1], Item{AI: bputSec, Why: "notice", Task: bputTask2, Msg: msg.ID, Code: "rounds_limit"})

	// One command that takes two tasks to the limit writes a system message for each.
	w = bputNew(t)
	w.setTask(bputTask1, func(t *proto.TaskRow) { t.Thread.Rounds = 2 })
	w.setTask(bputTask2, func(t *proto.TaskRow) { t.Thread.Rounds = 2 })
	agreement := w.add(bputAI(bputSec), boardAgreement, nil)
	res = w.ok(bputAI(bputSec), "put", w.again(agreement, bputF{"text": "other words"}))
	runSame(t, bputRows(res), []string{"board open v2", "rev 2", "task", "msg", "task", "msg"})
	one, two := res.Rows[3].Value().(proto.MsgRow), res.Rows[5].Value().(proto.MsgRow)
	runSame(t, []any{one.ID == two.ID, len(one.ID), w.s.Tasks[bputTask1].State, w.s.Tasks[bputTask2].State}, []any{false, 22, "paused", "paused"})
	runSame(t, res.Items[2:], []Item{{AI: bputSec, Why: "notice", Task: bputTask1, Msg: one.ID, Code: "rounds_limit"},
		{AI: bputSec, Why: "notice", Task: bputTask2, Msg: two.ID, Code: "rounds_limit"}})

	// Only a board command counts: the same rows from another command of the AI, and from no command, count nothing.
	w = bputNew(t)
	asks := proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: bputID(77)}, Group: bputGroup, Req: bputReq1, Kind: boardQuestion,
		Status: boardOpen, Rev: 1, Text: "?", By: bputA, Refs: []string{}, To: []string{bputB}}
	post := w.command(a, "post", "", nil)
	out := bwakeFinish(w.s, &post, w.d, w.now, Result{Rows: []Row{RowOf(asks)}})
	runSame(t, []any{bputRows(out), len(out.Items)}, []any{[]string{"board open v1"}, 1})
	out = bwakeFinish(w.s, nil, w.d, w.now, Result{Rows: []Row{RowOf(asks)}})
	runSame(t, []any{bputRows(out), len(out.Items)}, []any{[]string{"board open v1"}, 1})
}

// 5.6: a board command of a person on an entry returns the counted rounds
// of the tasks of its requirement to 0, as a text of a person in a thread
// does.
func TestBwakeLetsAPersonsCommandResetTheRounds(t *testing.T) {
	w := bputNew(t)
	alex, bob := bputPerson(bputAlex), bputPerson(bputBob)
	count := func(id string, rounds int, state string) {
		w.setTask(id, func(t *proto.TaskRow) {
			t.Thread.Rounds, t.State = rounds, state
			if state == taskPaused {
				t.Wait = &proto.TaskWait{Kind: waitRounds, Since: bputClock}
			}
		})
	}
	state := func() []any {
		var all []any
		for _, id := range []string{bputTask1, bputTask2, bputTask3, bputTask4} {
			all = append(all, w.s.Tasks[id].Thread.Rounds, w.s.Tasks[id].State)
		}
		return all
	}
	fill := func() {
		count(bputTask1, 1, taskActive)
		count(bputTask2, 3, taskPaused)
		count(bputTask3, 2, taskActive)
		count(bputTask4, 2, taskPaused)
	}

	// Each of the three commands: the tasks of that requirement with rounds, and no other task.
	fill()
	res := w.ok(alex, "put", w.put(boardQuestion, nil))
	runSame(t, bputRows(res), []string{"board open v1", "rev 1", "task", "task"})
	runSame(t, state(), []any{0, "active", 0, "active", 2, "active", 2, "paused"})
	runSame(t, w.s.Tasks[bputTask2].Wait, (*proto.TaskWait)(nil))
	id := res.Rows[0].Value().(proto.BoardRow).ID
	res = w.ok(bob, "veto", bputF{"id": id})
	runSame(t, bputRows(res), []string{"board vetoed v2", "rev 2"})
	fill()
	w.ok(bob, "ok", bputF{"id": id})
	runSame(t, state(), []any{0, "active", 0, "active", 2, "active", 2, "paused"})
	fill()
	w.ok(bob, "veto", bputF{"id": id})
	runSame(t, state(), []any{0, "active", 0, "active", 2, "active", 2, "paused"})

	// An entry of General: the tasks without a requirement.
	fill()
	w.ok(bob, "put", w.put(boardQuestion, bputF{"req": bputGroup}))
	runSame(t, state(), []any{1, "active", 3, "paused", 2, "active", 0, "active"})

	// A command of an AI resets nothing.
	w.ok(bputAI(bputC), "put", w.put(boardQuestion, bputF{"req": bputReq2}))
	runSame(t, state(), []any{1, "active", 3, "paused", 2, "active", 0, "active"})
}
