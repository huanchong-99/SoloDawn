package home

import (
	"maps"
	"strconv"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The rows of the written entries of the group board
// (planning/contracts/board.md sections 2.3, 2.4, 2.6, 5.4 and 5.7): how the
// state holds them, the two rows of every write of an entry, and what the
// rules judge by entries. The commands and the wake-ups of the board are in
// the files of their unit; they build on what is here.

// The two values of why that an inbox item of the board has
// (planning/contracts/board.md 4.3): boardWhy tells an AI of an entry, with
// one of the codes of 5.4, and boardMeetWhy gives an attendee its turn in a
// meeting. A notice about a requirement is reqNotice.
const (
	boardWhy     = "board"
	boardMeetWhy = "meet"
)

// The kinds and the statuses of an entry, who writes a version that the home
// writes, and why it does.
const (
	boardClaim     = "claim"
	boardAgreement = "agreement"
	boardBlocked   = "blocked"
	boardQuestion  = "question"
	boardDecision  = "decision"

	boardOpen    = "open"
	boardWaiting = "waiting"
	boardClosed  = "closed"
	boardVetoed  = "vetoed"

	boardSystem = "system"

	boardAnswered  = "answered"
	boardUnblocked = "unblocked"
	boardReleased  = "released"
)

// holdBoard keeps a row of the board. A requirement that arrives archived
// takes its entries out of the state; they stay in the store, which rewrites
// none of them. A version is not held.
func (s *State) holdBoard(row any) {
	switch r := row.(type) {
	case proto.ReqRow:
		r.Stage = reqNormStage(r.Stage)
		s.Reqs[r.ID] = r
		if r.Stage == reqArchived {
			maps.DeleteFunc(s.Board, func(_ string, entry proto.BoardRow) bool { return entry.Req == r.ID })
		}
	case proto.BoardRow:
		s.Board[r.ID] = r
	}
}

// stateAfter is the state as the rows of a result leave its tasks, its
// requirements and its entries: what a finisher judges, with the methods of
// a State. Everything else in it is the state's own, to read only.
func stateAfter(s *State, rows []Row) *State {
	view := *s
	view.Tasks, view.Reqs, view.Board = tskAfter(s.Tasks, rows), maps.Clone(s.Reqs), maps.Clone(s.Board)
	for _, row := range rows {
		view.holdBoard(row.Value())
	}
	return &view
}

// reqsAfter is the group's requirements as rows leave them.
func reqsAfter(s *State, rows []Row) map[string]proto.ReqRow { return stateAfter(s, rows).Reqs }

// boardAfter is the group's entries as rows leave them, without those of a
// requirement that the rows archive.
func boardAfter(s *State, rows []Row) map[string]proto.BoardRow { return stateAfter(s, rows).Board }

// boardNew returns the two rows of a new entry: the entry as its first
// version, which that member wrote at that time, and that version by itself.
// The caller gives the entry with what it says: id, g, req, kind, status,
// text, refs and to (lists, never nil), ok and its optional fields.
func boardNew(entry proto.BoardRow, by string, at int64) (proto.BoardRow, proto.RevRow) {
	entry.Type, entry.Rev, entry.By, entry.Timestamp = "board", 0, by, at
	return boardNext(entry, by, at)
}

// boardNext returns the two rows of a change: the entry as the caller
// changed it, as its next version, which that member or boardSystem wrote at
// that time, and that version by itself.
func boardNext(entry proto.BoardRow, by string, at int64) (proto.BoardRow, proto.RevRow) {
	entry.Rev, entry.Ed, entry.At = entry.Rev+1, by, at
	return entry, proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: entry.ID + ":" + strconv.Itoa(entry.Rev)}, Group: entry.Group,
		Entry: entry.ID, Req: entry.Req, N: entry.Rev, Kind: entry.Kind, Status: entry.Status, Text: entry.Text,
		By: by, Timestamp: at, Refs: entry.Refs, To: entry.To, OK: entry.OK,
		What: entry.What, Wait: entry.Wait, Veto: entry.Veto, Why: entry.Why,
	}
}

// boardClose returns the two rows of the version in which the home closes an
// entry, for one of the reasons boardAnswered, boardUnblocked and
// boardReleased. A claim that waited names nobody it waits for any more.
func boardClose(entry proto.BoardRow, why string, at int64) (proto.BoardRow, proto.RevRow) {
	entry.Status, entry.Wait, entry.Why = boardClosed, "", why
	return boardNext(entry, boardSystem, at)
}

// settled reports whether what a ref names is settled
// (planning/contracts/board.md 5.4): a task that is done or cancelled; an
// entry that is closed, that is a decision, or that the home does not hold.
// It judges the tasks and entries of s: stateAfter gives them as a result
// leaves them.
func (s *State) settled(ref string) bool {
	if task, ok := s.Tasks[ref]; ok {
		return cftFinal(task.State)
	}
	entry, held := s.Board[ref]
	return !held || entry.Status == boardClosed || entry.Kind == boardDecision
}

// activity is when a task was last active
// (planning/contracts/board.md 5.7): the later of its last thread message
// and of what its assignee wrote of the entries whose task it is. An entry
// that only names the task in refs does not count.
func (s *State) activity(task proto.TaskRow) int64 {
	last := rndLastActivity(task)
	for _, entry := range s.Board {
		if entry.Task == task.ID {
			last = max(last, boardWrote(entry, task.Assignee))
		}
	}
	return last
}

// boardWrote is when a member last wrote an entry, as far as its row says:
// the time of its current version, else of its first, else 0. A version in
// between is in the store only.
func boardWrote(entry proto.BoardRow, member string) int64 {
	if entry.Ed == member {
		return entry.At
	}
	if entry.By == member {
		return entry.Timestamp
	}
	return 0
}
