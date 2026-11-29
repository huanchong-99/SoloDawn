package home

import (
	"encoding/json"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func boardTestEntry(id, req, kind, status string) proto.BoardRow {
	return proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: id}, Group: "g", Req: req, Kind: kind, Status: status,
		Refs: []string{}, To: []string{}}
}

func boardTestReq(id, stage string) proto.ReqRow {
	return proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: id}, Group: "g", Stage: stage}
}

func TestBoardNewIsTheFirstVersionOfAnEntry(t *testing.T) {
	ok := &proto.BoardApproval{By: "alex", At: 5}
	veto := &proto.BoardVetoInfo{By: "bob", At: 6}
	said := proto.BoardRow{
		RowHeader: proto.RowHeader{ID: "e1"}, Group: "g", Req: "r1", Kind: "claim", Status: "waiting", Rev: 7,
		Text: "Emit a path event.", Refs: []string{"t1"}, To: []string{"b"}, OK: ok,
		Task: "t1", What: "conn/switch.go", Wait: "e0", Veto: veto, Why: "answered",
	}
	entry, rev := boardNew(said, "a", 100)

	want := said
	want.Type, want.Rev, want.By, want.Timestamp, want.Ed, want.At = "board", 1, "a", 100, "a", 100
	runSame(t, entry, want)
	runSame(t, rev, proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: "e1:1"}, Group: "g", Entry: "e1", Req: "r1", N: 1,
		Kind: "claim", Status: "waiting", Text: "Emit a path event.", By: "a", Timestamp: 100,
		Refs: []string{"t1"}, To: []string{"b"}, OK: ok, What: "conn/switch.go", Wait: "e0", Veto: veto, Why: "answered",
	})
	runSame(t, []int64{entry.Pos, entry.Seq, rev.Pos, rev.Seq}, []int64{0, 0, 0, 0})

	// A version has no task: it never changes and is read from the entry.
	raw, err := json.Marshal(rev)
	runSame(t, err, nil)
	var fields map[string]any
	runSame(t, json.Unmarshal(raw, &fields), nil)
	_, hasTask := fields["task"]
	runSame(t, hasTask, false)
}

func TestBoardNextIsTheNextVersion(t *testing.T) {
	first, _ := boardNew(boardTestEntry("e1", "r1", "question", "open"), "a", 100)
	first.Pos, first.Seq = 12, 12
	changed := first
	changed.Text, changed.To = "Which fields?", []string{"b"}

	entry, rev := boardNext(changed, "alex", 200)
	want := changed
	want.Rev, want.Ed, want.At = 2, "alex", 200
	runSame(t, entry, want)
	runSame(t, []any{entry.By, entry.Timestamp, entry.Pos}, []any{"a", int64(100), int64(12)})
	runSame(t, rev, proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: "e1:2"}, Group: "g", Entry: "e1", Req: "r1", N: 2,
		Kind: "question", Status: "open", Text: "Which fields?", By: "alex", Timestamp: 200,
		Refs: []string{}, To: []string{"b"},
	})

	third, rev := boardNext(entry, "a", 300)
	runSame(t, []any{third.Rev, rev.ID, rev.N}, []any{3, "e1:3", 3})
}

func TestBoardCloseIsAVersionOfTheHome(t *testing.T) {
	waiting, _ := boardNew(boardTestEntry("e2", "r1", "claim", "waiting"), "b", 100)
	waiting.Wait, waiting.What = "e1", "a.go"

	entry, rev := boardClose(waiting, boardReleased, 400)
	want := waiting
	want.Status, want.Wait, want.Why, want.Rev, want.Ed, want.At = "closed", "", "released", 2, "system", 400
	runSame(t, entry, want)
	runSame(t, rev, proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: "e2:2"}, Group: "g", Entry: "e2", Req: "r1", N: 2,
		Kind: "claim", Status: "closed", By: "system", Timestamp: 400,
		Refs: []string{}, To: []string{}, What: "a.go", Why: "released",
	})
	runSame(t, []string{boardAnswered, boardUnblocked, boardReleased}, []string{"answered", "unblocked", "released"})
}

func TestStateAfterIsTheStateAsRowsLeaveIt(t *testing.T) {
	s := reqTestState()
	s.Reqs["r1"], s.Reqs["r2"] = boardTestReq("r1", reqWorking), boardTestReq("r2", reqWorking)
	s.Board["e1"], s.Board["e2"] = boardTestEntry("e1", "r1", "claim", "open"), boardTestEntry("e2", "r2", "claim", "open")
	s.Tasks["t1"] = reqTestTask("t1", "r1", taskActive, "a", "b")
	rows := []Row{
		RowOf(reqTestTask("t1", "r1", taskDone, "a", "b")),
		RowOf(boardTestEntry("e3", "r2", "question", "open")),
		RowOf(boardTestEntry("e1", "r1", "claim", "closed")),
		RowOf(proto.RevRow{RowHeader: proto.RowHeader{Type: "rev", ID: "e1:2"}, Entry: "e1"}),
		RowOf(boardTestReq("r3", reqOffered)),
		RowOf(proto.GoneRow{RowHeader: proto.RowHeader{Type: "member", ID: "a"}, Gone: true}),
		RowOf(proto.DeviceRow{RowHeader: proto.RowHeader{Type: "device", ID: "u:1"}}),
	}

	view := stateAfter(s, rows)
	runSame(t, view.Tasks["t1"].State, "done")
	runSame(t, []int{len(view.Reqs), len(view.Board)}, []int{3, 3})
	runSame(t, []string{view.Board["e1"].Status, view.Board["e3"].Kind, view.Reqs["r3"].Stage}, []string{"closed", "question", "offered"})
	runSame(t, []any{view.Group, len(view.AIs)}, []any{s.Group, 4})
	runSame(t, reqsAfter(s, rows), view.Reqs)
	runSame(t, boardAfter(s, rows), view.Board)

	// The state itself is as it was.
	runSame(t, []any{s.Tasks["t1"].State, len(s.Reqs), len(s.Board), s.Board["e1"].Status, len(s.AIs)}, []any{"active", 2, 2, "open", 4})

	// A requirement that the rows archive takes its entries with it, also one of the same rows.
	archive := []Row{RowOf(boardTestEntry("e4", "r2", "claim", "open")), RowOf(boardTestReq("r2", reqArchived))}
	runSame(t, boardAfter(s, archive), map[string]proto.BoardRow{"e1": s.Board["e1"]})
	runSame(t, reqsAfter(s, archive)["r2"].Stage, "archived")
	runSame(t, len(s.Board), 2)
}

func TestSettledIsWhatABlockedEntryWaitsFor(t *testing.T) {
	s := reqTestState()
	for _, state := range []string{taskQueued, taskActive, taskPaused, taskFailed, taskDone, taskCancelled} {
		s.Tasks["t-"+state] = reqTestTask("t-"+state, "r1", state, "a", "b")
	}
	for _, e := range []proto.BoardRow{
		boardTestEntry("claim-open", "r1", boardClaim, boardOpen), boardTestEntry("claim-waiting", "r1", boardClaim, boardWaiting),
		boardTestEntry("claim-closed", "r1", boardClaim, boardClosed), boardTestEntry("question-vetoed", "r1", boardQuestion, boardVetoed),
		boardTestEntry("agreement-open", "r1", boardAgreement, boardOpen), boardTestEntry("blocked-closed", "r1", boardBlocked, boardClosed),
		boardTestEntry("decision-open", "r1", boardDecision, boardOpen), boardTestEntry("decision-vetoed", "r1", boardDecision, boardVetoed),
	} {
		s.Board[e.ID] = e
	}
	for ref, want := range map[string]bool{
		"t-queued": false, "t-active": false, "t-paused": false, "t-failed": false, "t-done": true, "t-cancelled": true,
		"claim-open": false, "claim-waiting": false, "claim-closed": true, "question-vetoed": false,
		"agreement-open": false, "blocked-closed": true, "decision-open": true, "decision-vetoed": true,
		"held-by-nobody": true,
	} {
		if got := s.settled(ref); got != want {
			t.Errorf("settled(%q) = %t", ref, got)
		}
	}
}

func TestActivityCountsWhatTheAssigneeWroteOnTheBoard(t *testing.T) {
	s := reqTestState()
	task := reqTestTask("t1", "r1", taskActive, "a", "b")
	task.Thread.Last = &proto.ThreadMessage{Timestamp: 100}
	wrote := func(id, taskID, by string, ts int64, ed string, at int64) {
		e := boardTestEntry(id, "r1", boardClaim, boardOpen)
		e.Task, e.By, e.Timestamp, e.Ed, e.At = taskID, by, ts, ed, at
		s.Board[id] = e
	}
	runSame(t, s.activity(task), int64(100))

	wrote("older", "t1", "a", 40, "a", 50)
	runSame(t, s.activity(task), int64(100))
	wrote("reviewer", "t1", "b", 300, "b", 300)
	wrote("other-task", "t2", "a", 400, "a", 400)
	named := boardTestEntry("named", "r1", boardBlocked, boardOpen)
	named.Refs, named.By, named.Timestamp, named.Ed, named.At = []string{"t1"}, "a", 500, "a", 500
	s.Board["named"] = named
	runSame(t, s.activity(task), int64(100))

	wrote("current", "t1", "a", 110, "a", 150)
	runSame(t, s.activity(task), int64(150))
	wrote("first", "t1", "a", 180, "system", 900)
	runSame(t, s.activity(task), int64(180))

	runSame(t, boardWrote(s.Board["current"], "a"), int64(150))
	runSame(t, boardWrote(s.Board["first"], "a"), int64(180))
	runSame(t, boardWrote(s.Board["first"], "system"), int64(900))
	runSame(t, boardWrote(s.Board["first"], "b"), int64(0))
}

func TestBoardItemWhysAndTheStaleMemory(t *testing.T) {
	runSame(t, []string{boardWhy, boardMeetWhy}, []string{"board", "meet"})
	s := NewState("g", "h", "owner")
	runSame(t, s.stale, map[string]int{})
	s.stale["e1"] = 2
	runSame(t, stateAfter(s, nil).stale, map[string]int{"e1": 2})
}
