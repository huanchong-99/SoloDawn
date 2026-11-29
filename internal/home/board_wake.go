package home

import (
	"cmp"
	"maps"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The finisher board (planning/contracts/board.md 5.4 to 5.6): what follows
// from the entries and the tasks that a result changed, whatever made the
// result. It queues the six wake-ups of the board (W1 to W6), closes what
// the home closes, gives a part that became free to the claim that waited
// longest, tells the secretary of a claim that has to wait, and counts the
// board in the rounds of a task. It judges the group as the result leaves
// it, and what it writes itself.

func init() {
	Finishers.Add("board", bwakeFinish)
}

// The codes of an item of the board that neither a status nor the why of a
// version names already: an answered and an unblocked entry are told by
// boardAnswered and boardUnblocked, a vetoed one by boardVetoed.
const (
	bwakeAsked     = "asked"
	bwakeChanged   = "changed"
	bwakeClaimFree = "claim_free"
	bwakeCollision = "claim_conflict"
)

// bwakeCommand is the type of the commands of the board, whose rounds count.
const bwakeCommand = "board"

// bwakeRun is one run of the finisher.
type bwakeRun struct {
	was *State   // the group before the result
	is  *State   // the group as the result leaves it, with what the run has written
	c   *Command // nil for a timer and an event
	d   Disk
	now int64
	res Result
}

// bwakeFinish is the finisher board. A result without a row of a task, of a
// requirement or of an entry leaves the board as it was, and is returned as
// it is.
func bwakeFinish(s *State, c *Command, d Disk, now int64, res Result) Result {
	var written []proto.BoardRow
	concerned := false
	for _, row := range res.Rows {
		switch r := row.Value().(type) {
		case proto.BoardRow:
			written, concerned = append(written, r), true
		case proto.TaskRow, proto.ReqRow:
			concerned = true
		}
	}
	if !concerned {
		return res
	}
	r := &bwakeRun{was: s, is: stateAfter(s, res.Rows), c: c, d: d, now: now, res: res}
	for _, e := range written {
		r.follow(e)
	}
	r.answer(written)
	r.unblock()
	r.rounds()
	return r.res
}

// follow applies the rules that one written entry sets off by itself.
func (r *bwakeRun) follow(e proto.BoardRow) {
	was := r.was.Board[e.ID]
	// W6: a veto wakes the AI that wrote the entry.
	if e.Status == boardVetoed && was.Status != boardVetoed {
		r.wake(e.By, boardVetoed, e)
	}
	// W2: a question wakes each AI that is new in its to.
	if e.Kind == boardQuestion && e.Status == boardOpen {
		r.wakeAll(bputAdded(e.To, was.To), bwakeAsked, e)
	}
	r.revised(e, was)
	r.claimed(e, was)
}

// revised is W4: an agreement or a decision whose text changed, or that
// was closed or vetoed, wakes the AIs it binds. A new one wakes nobody.
func (r *bwakeRun) revised(e, was proto.BoardRow) {
	if was.ID != "" && bputApproved(e.Kind) && (e.Text != was.Text || bwakeEnded(e, was)) {
		r.wakeAll(r.bound(e), bwakeChanged, e)
	}
}

// bwakeEnded reports whether a version closes or vetoes its entry.
func bwakeEnded(e, was proto.BoardRow) bool {
	return e.Status != was.Status && (e.Status == boardClosed || e.Status == boardVetoed)
}

// bound lists whom an agreement or a decision binds: the AIs in its to, and
// without one every AI at work on its requirement.
func (r *bwakeRun) bound(e proto.BoardRow) []string {
	if len(e.To) > 0 {
		return e.To
	}
	var ais []string
	for _, ai := range slices.Sorted(maps.Keys(r.is.AIs)) {
		if r.is.bwakeTaskOf(r.d, e.Req, ai) != "" {
			ais = append(ais, ai)
		}
	}
	return ais
}

// claimed is 5.5 and W5: a claim that begins to wait is told to the
// secretary, and a claim that held its part and ends frees it.
func (r *bwakeRun) claimed(e, was proto.BoardRow) {
	if e.Status == boardWaiting && was.Status != boardWaiting {
		r.res.Items = append(r.res.Items, r.is.reqNotice(Item{Code: bwakeCollision, Req: e.Req, Entry: e.ID, Task: e.Task})...)
	}
	if e.Kind == boardClaim && was.Status == boardOpen && bwakeEnded(e, was) {
		r.free(bputPart(e))
	}
}

// free gives a part to the claim that waited longest for it, unless an
// open claim of another member still holds it, and lets every other claim
// that waits for the part wait behind the claim that holds it now. A claim
// that waits on is written without an item: its author is told nothing new.
func (r *bwakeRun) free(part string) {
	waiting := r.is.bwakeWaiting(part)
	if len(waiting) == 0 {
		return
	}
	next := waiting[0]
	holder, held := r.is.bwakeHolder(next, next.By)
	if !held {
		next.Status, next.Wait = boardOpen, ""
		r.write(boardNext(next, boardSystem, r.now))
		r.wake(next.By, bwakeClaimFree, next)
		holder, waiting = next, waiting[1:]
	}
	for _, e := range waiting {
		if e.Wait != holder.ID {
			e.Wait = holder.ID
			r.write(boardNext(e, boardSystem, r.now))
		}
	}
}

// answer is W3: an open question that an open agreement or decision names
// is closed, and its author woken. It looks at the written entries and at
// what they name.
func (r *bwakeRun) answer(written []proto.BoardRow) {
	for _, e := range written {
		for _, id := range append([]string{e.ID}, e.Refs...) {
			if q := r.is.Board[id]; q.Kind == boardQuestion && q.Status == boardOpen && r.is.bwakeHasAnswer(id) {
				r.close(q, boardAnswered)
			}
		}
	}
}

// unblock is W1: an open blocked entry is closed, and its author woken,
// once everything it waits for is settled. A blocked entry may wait for
// another, so it looks again after each round of closing.
func (r *bwakeRun) unblock() {
	for ready := r.is.bwakeFreed(); len(ready) > 0; ready = r.is.bwakeFreed() {
		for _, e := range ready {
			r.close(e, boardUnblocked)
		}
	}
}

// close writes the version in which the home closes an entry, and wakes its
// author with the reason as the code.
func (r *bwakeRun) close(e proto.BoardRow, why string) {
	r.write(boardClose(e, why, r.now))
	r.wake(e.By, why, e)
}

// write puts a version that the home wrote into the result: the entry in
// place of the row the result has of it, so that an entry of this result
// keeps the place it was created at, and the version after the rows.
func (r *bwakeRun) write(e proto.BoardRow, version proto.RevRow) {
	r.is.Board[e.ID] = e
	same := func(row Row) bool {
		held, entry := row.Value().(proto.BoardRow)
		return entry && held.ID == e.ID
	}
	if i := slices.IndexFunc(r.res.Rows, same); i >= 0 {
		r.res.Rows[i] = RowOf(e)
	} else {
		r.res.Rows = append(r.res.Rows, RowOf(e))
	}
	r.res.Rows = append(r.res.Rows, RowOf(version))
}

func (r *bwakeRun) wakeAll(ais []string, code string, e proto.BoardRow) {
	for _, ai := range ais {
		r.wake(ai, code, e)
	}
}

// wake queues the item of an entry for an AI that it reaches. The item
// names the task whose session gets it (4.3): the entry's when the AI is
// its assignee or reviewer, else the oldest the AI works on in that
// requirement.
func (r *bwakeRun) wake(ai, code string, e proto.BoardRow) {
	if !r.reaches(ai, e) {
		return
	}
	task := e.Task
	if !cftNames(r.is.Tasks[task], ai) {
		task = r.is.bwakeTaskOf(r.d, e.Req, ai)
	}
	r.res.Items = append(r.res.Items, Item{AI: ai, Why: boardWhy, Task: task, Code: code, Req: e.Req, Entry: e.ID})
}

// reaches applies the rules of every wake-up: an item reaches an AI once per
// entry, never the writer of the command, never an attendee of the
// requirement's running meeting, and only an AI that takes part in the
// requirement as the result leaves it. A person takes part in none.
func (r *bwakeRun) reaches(ai string, e proto.BoardRow) bool {
	wrote := r.c != nil && r.c.Who.AI == ai
	return !wrote && !r.told(ai, e.ID) && !r.meets(ai, e.Req) && r.is.takesPart(r.d, e.Req, ai)
}

// told reports whether the result holds an item of that entry for an AI.
func (r *bwakeRun) told(ai, entry string) bool {
	return slices.ContainsFunc(r.res.Items, func(it Item) bool {
		return it.Why == boardWhy && it.AI == ai && it.Entry == entry
	})
}

// meets reports whether an AI attends the running meeting of a requirement:
// the working AIs it lists, and the secretary, who hosts.
func (r *bwakeRun) meets(ai, req string) bool {
	meeting := r.is.Reqs[req].Meeting
	return meeting != nil && (ai == r.is.Group.Secretary || slices.Contains(meeting.Attendees, ai))
}

// rounds is 5.6. A board command of an AI steps each task that an item of
// the board names in its result as a mention in the task's thread does
// (task-machine row 21). A board command of a person steps each task of the
// entry's requirement that has counted rounds as a text of a person does
// (row 22). One command may pause several tasks at the limit: the id of each
// system message follows from the nonce of the command and from its task.
func (r *bwakeRun) rounds() {
	if r.c == nil || r.c.Type != bwakeCommand {
		return
	}
	ids := r.named()
	if r.c.Who.AI == "" {
		ids = r.counted()
	}
	for _, id := range ids {
		task, c := r.is.Tasks[id], *r.c
		c.Nonce += proto.ID(" " + id)
		cftPutTask(&r.res, task)
		if c.Who.AI == "" {
			r.res = r.was.rndPersonPost(c, r.res, task)
		} else {
			r.res = r.was.rndCountRound(c, r.res, task)
		}
	}
}

// named lists the tasks that the items of the board in the result name,
// each once.
func (r *bwakeRun) named() []string {
	var ids []string
	for _, it := range r.res.Items {
		if it.Why == boardWhy && it.Task != "" {
			ids = append(ids, it.Task)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// counted lists the tasks with counted rounds in the requirement of the
// entry that the command names.
func (r *bwakeRun) counted() []string {
	var ids []string
	entry, _ := r.c.field("id")
	for _, id := range slices.Sorted(maps.Keys(r.is.Tasks)) {
		if task := r.is.Tasks[id]; reqOf(task) == r.is.Board[entry].Req && task.Thread.Rounds > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// bwakeOldest returns the entry created first among those that is selects.
func (s *State) bwakeOldest(is func(proto.BoardRow) bool) (oldest proto.BoardRow, found bool) {
	for _, e := range s.Board {
		if is(e) && (!found || e.Pos < oldest.Pos) {
			oldest, found = e, true
		}
	}
	return oldest, found
}

// bwakeWaiting lists the claims that wait for a part, the one created first
// first.
func (s *State) bwakeWaiting(part string) []proto.BoardRow {
	var waiting []proto.BoardRow
	for _, e := range s.Board {
		if e.Status == boardWaiting && bputPart(e) == part {
			waiting = append(waiting, e)
		}
	}
	slices.SortFunc(waiting, func(a, b proto.BoardRow) int { return cmp.Compare(a.Pos, b.Pos) })
	return waiting
}

// bwakeHolder returns the open claim of another member that holds the part
// a claim of that member claims (5.5).
func (s *State) bwakeHolder(claim proto.BoardRow, member string) (proto.BoardRow, bool) {
	return s.bwakeOldest(func(e proto.BoardRow) bool {
		return claim.Kind == boardClaim && e.Kind == boardClaim && e.Status == boardOpen && e.By != member && bputPart(e) == bputPart(claim)
	})
}

// bwakePlaced returns an entry of that member as it is stored: a claim on a
// part that an open claim of another member holds waits behind that claim.
func (s *State) bwakePlaced(e proto.BoardRow, member string) proto.BoardRow {
	if holder, held := s.bwakeHolder(e, member); held {
		e.Status, e.Wait = boardWaiting, holder.ID
	}
	return e
}

// bwakeHasAnswer reports whether an open agreement or decision names an
// entry in its refs.
func (s *State) bwakeHasAnswer(question string) bool {
	_, found := s.bwakeOldest(func(e proto.BoardRow) bool {
		return bputApproved(e.Kind) && e.Status == boardOpen && slices.Contains(e.Refs, question)
	})
	return found
}

// bwakeFreed lists the open blocked entries whose refs are all settled, in
// the order of their ids.
func (s *State) bwakeFreed() []proto.BoardRow {
	waits := func(ref string) bool { return !s.settled(ref) }
	var ready []proto.BoardRow
	for _, id := range slices.Sorted(maps.Keys(s.Board)) {
		if e := s.Board[id]; e.Kind == boardBlocked && e.Status == boardOpen && len(e.Refs) > 0 && !slices.ContainsFunc(e.Refs, waits) {
			ready = append(ready, e)
		}
	}
	return ready
}

// bwakeTaskOf is the oldest task of a requirement that an AI works on, ""
// when it has none.
func (s *State) bwakeTaskOf(d Disk, req, ai string) string {
	var oldest proto.TaskRow
	for _, task := range s.Tasks {
		if bwakeWorks(d, task, req, ai) && (oldest.ID == "" || task.Num < oldest.Num) {
			oldest = task
		}
	}
	return oldest.ID
}

// bwakeWorks reports whether an AI works on a task of a requirement: the
// task is active or paused, and the AI takes part in it.
func bwakeWorks(d Disk, task proto.TaskRow, req, ai string) bool {
	return reqOf(task) == req && slices.Contains(statesRunning, task.State) && cfmInTask(d, task, ai)
}
