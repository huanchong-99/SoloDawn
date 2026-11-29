package home

import (
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func reqTestAccept(id, req, state string) proto.TaskRow {
	task := reqTestTask(id, req, state, "a", "b")
	task.Accept = true
	return task
}

func reqTestMap(tasks ...proto.TaskRow) map[string]proto.TaskRow {
	m := map[string]proto.TaskRow{}
	for _, task := range tasks {
		m[task.ID] = task
	}
	return m
}

// The stage is the first that holds of working, accepting, accepted, ready.
func TestReqStageFollowsFromTheTasks(t *testing.T) {
	part := func(id, state string) proto.TaskRow { return reqTestTask(id, "r1", state, "a", "b") }
	accept := func(id, state string) proto.TaskRow { return reqTestAccept(id, "r1", state) }
	elsewhere := reqTestTask("x", "r2", taskActive, "a", "b")
	for _, tc := range []struct {
		name  string
		tasks []proto.TaskRow
		want  string
	}{
		{"no task", nil, "ready"},
		{"only the tasks of another requirement", []proto.TaskRow{elsewhere, reqTestAccept("y", "r2", taskActive)}, "ready"},
		{"a part is queued", []proto.TaskRow{part("p", taskQueued)}, "working"},
		{"a part is active", []proto.TaskRow{part("p", taskActive), part("q", taskDone)}, "working"},
		{"a part is paused", []proto.TaskRow{part("p", taskPaused)}, "working"},
		{"a part is failed", []proto.TaskRow{part("p", taskFailed)}, "working"},
		{"a part works beside the acceptance", []proto.TaskRow{part("p", taskActive), accept("a", taskQueued)}, "working"},
		{"a part works after an acceptance passed", []proto.TaskRow{part("p", taskActive), accept("a", taskDone)}, "working"},
		{"the parts are final, the acceptance waits", []proto.TaskRow{part("p", taskDone), part("q", taskCancelled), accept("a", taskQueued)}, "accepting"},
		{"the acceptance is active", []proto.TaskRow{part("p", taskDone), accept("a", taskActive)}, "accepting"},
		{"the acceptance is paused", []proto.TaskRow{accept("a", taskPaused)}, "accepting"},
		{"the acceptance is failed", []proto.TaskRow{part("p", taskDone), accept("a", taskFailed)}, "accepting"},
		{"a second acceptance after one that passed", []proto.TaskRow{accept("a", taskDone), accept("b", taskActive)}, "accepting"},
		{"the acceptance passed", []proto.TaskRow{part("p", taskDone), accept("a", taskDone)}, "accepted"},
		{"a later acceptance passed", []proto.TaskRow{accept("a", taskCancelled), accept("b", taskDone)}, "accepted"},
		{"the parts are done and nothing accepts", []proto.TaskRow{part("p", taskDone), part("q", taskDone)}, "ready"},
		{"every part is cancelled", []proto.TaskRow{part("p", taskCancelled)}, "ready"},
		{"the acceptance did not pass", []proto.TaskRow{part("p", taskDone), accept("a", taskCancelled)}, "ready"},
	} {
		if got := reqStage(reqTestMap(append(tc.tasks, elsewhere)...), "r1"); got != tc.want {
			t.Errorf("%s: stage %q, want %q", tc.name, got, tc.want)
		}
	}
}

func reqTestStaged(stage string) *State {
	s := reqTestState()
	s.Reqs["r1"] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: "r1"}, Num: 1, Stage: stage, Title: "one"}
	s.Reqs["r2"] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: "r2"}, Num: 2, Stage: reqPlanning, Title: "two"}
	return s
}

// reqTestFinish runs the finisher on a result and returns the requirement
// rows it holds then, by id, and its items.
func reqTestFinish(s *State, res Result) (map[string]proto.ReqRow, []Item, Result) {
	out := reqStageFinish(s, nil, cardTestDisk{}, 0, res)
	rows := map[string]proto.ReqRow{}
	for _, row := range out.Rows {
		if req, ok := row.Value().(proto.ReqRow); ok {
			rows[req.ID] = req
		}
	}
	return rows, out.Items, out
}

func TestReqStageFinishWritesTheStageATaskRowGives(t *testing.T) {
	s := reqTestStaged(reqPlanning)
	note := proto.NoteRow{RowHeader: proto.RowHeader{Type: "note", ID: "n"}}
	kept := Item{AI: "a", Why: itemAssign, Task: "t1"}

	// Nothing of a requirement changes: the result is as it was.
	for _, res := range []Result{
		{},
		{Rows: []Row{RowOf(note)}, Items: []Item{kept}},
		{Rows: []Row{RowOf(reqTestTask("free", "", taskActive, "a", "b"))}},
	} {
		rows, items, out := reqTestFinish(s, res)
		runSame(t, []any{len(rows), len(out.Rows), items}, []any{0, len(res.Rows), res.Items})
	}

	// A first task: planning becomes working, after the rows of the result.
	rows, items, out := reqTestFinish(s, Result{Rows: []Row{RowOf(note), RowOf(reqTestTask("t1", "r1", taskActive, "a", "b"))}, Items: []Item{kept}})
	want := s.Reqs["r1"]
	want.Stage = reqWorking
	runSame(t, rows, map[string]proto.ReqRow{"r1": want})
	runSame(t, out.Rows[2].Value(), any(want))
	runSame(t, items, []Item{kept})

	// The stage is the same: no row.
	s = reqTestStaged(reqWorking)
	s.Tasks["t1"] = reqTestTask("t1", "r1", taskActive, "a", "b")
	paused := reqTestTask("t1", "r1", taskPaused, "a", "b")
	rows, items, out = reqTestFinish(s, Result{Rows: []Row{RowOf(paused)}})
	runSame(t, []any{len(rows), len(out.Rows), len(items)}, []any{0, 1, 0})
}

func TestReqStageFinishTellsTheSecretaryOfReady(t *testing.T) {
	done := reqTestTask("t1", "r1", taskDone, "a", "b")
	notice := Item{AI: "sec", Why: "notice", Code: "req_ready", Req: "r1"}
	kept := Item{AI: "a", Why: itemAssign, Task: "t2"}

	// From working to ready, judged by the tasks as the result leaves them.
	s := reqTestStaged(reqWorking)
	s.Tasks["t1"] = reqTestTask("t1", "r1", taskActive, "a", "b")
	rows, items, _ := reqTestFinish(s, Result{Rows: []Row{RowOf(done)}, Items: []Item{kept}})
	runSame(t, rows["r1"].Stage, "ready")
	runSame(t, items, []Item{kept, notice})

	// A group without a secretary has nobody to tell.
	s.Group.Secretary = ""
	rows, items, _ = reqTestFinish(s, Result{Rows: []Row{RowOf(done)}})
	runSame(t, []any{rows["r1"].Stage, len(items)}, []any{"ready", 0})

	// Ready from another stage than working, and another stage from working: no notice.
	for _, tc := range []struct {
		from string
		task proto.TaskRow
		want string
	}{
		{reqPlanning, done, "ready"},
		{reqAccepting, reqTestAccept("t9", "r1", taskCancelled), "ready"},
		{reqAccepted, done, "ready"},
		{reqWorking, reqTestAccept("t9", "r1", taskQueued), "accepting"},
		{reqWorking, reqTestAccept("t9", "r1", taskDone), "accepted"},
	} {
		rows, items, _ = reqTestFinish(reqTestStaged(tc.from), Result{Rows: []Row{RowOf(tc.task)}})
		runSame(t, []any{rows["r1"].Stage, len(items)}, []any{tc.want, 0})
	}
}

func TestReqStageFinishLeavesAnArchivedRequirementAndKeepsTheRowOfTheResult(t *testing.T) {
	// An archived requirement keeps its stage when a row of its tasks changes.
	s := reqTestStaged(reqArchived)
	rows, items, out := reqTestFinish(s, Result{Rows: []Row{RowOf(reqTestTask("t1", "r1", taskDone, "a", "b"))}})
	runSame(t, []any{len(rows), len(out.Rows), len(items)}, []any{0, 1, 0})

	// The result changes the requirement itself: its row takes the stage, in its place.
	s = reqTestStaged(reqPlanning)
	carded := s.Reqs["r1"]
	carded.Cards = []string{"brief"}
	_, _, out = reqTestFinish(s, Result{Rows: []Row{RowOf(carded), RowOf(reqTestTask("t1", "r1", taskActive, "a", "b"))}})
	carded.Stage = reqWorking
	runSame(t, len(out.Rows), 2)
	runSame(t, out.Rows[0].Value(), any(carded))

	// Two requirements in one result, each once and in the order of their ids.
	_, _, out = reqTestFinish(s, Result{Rows: []Row{
		RowOf(reqTestTask("t3", "r2", taskActive, "a", "b")), RowOf(reqTestTask("t1", "r1", taskActive, "a", "b")),
		RowOf(reqTestTask("t2", "r1", taskQueued, "b", "a")),
	}})
	runSame(t, len(out.Rows), 5)
	runSame(t, []string{out.Rows[3].Value().(proto.ReqRow).ID, out.Rows[4].Value().(proto.ReqRow).ID}, []string{"r1", "r2"})
	runSame(t, []string{out.Rows[3].Value().(proto.ReqRow).Stage, out.Rows[4].Value().(proto.ReqRow).Stage}, []string{"working", "working"})
}

func TestReqStageIsTheFinisherStage(t *testing.T) {
	s := reqTestStaged(reqPlanning)
	res := Finishers["stage"](s, nil, cardTestDisk{}, 0, Result{Rows: []Row{RowOf(reqTestTask("t1", "r1", taskActive, "a", "b"))}})
	runSame(t, res.Rows[1].Value().(proto.ReqRow).Stage, "working")
}
