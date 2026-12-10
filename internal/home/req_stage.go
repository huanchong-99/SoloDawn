package home

import (
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The stage of a requirement from planning on
// (planning/contracts/board.md 2.5): one function of the requirement's task
// rows, applied by the finisher stage whenever a result changes one of them.
// The stages before it, offered and meeting, are written with the meeting
// card, and archived by req archive.

func init() {
	Finishers.Add("stage", reqStageFinish)
}

// reqReadyCode is the notice of a requirement whose tasks are all final
// (planning/contracts/task-machine.md section 5).
const reqReadyCode = "req_ready"

// reqStageFinish writes, for each requirement that a task row of the result
// belongs to, the stage its tasks give as the result leaves them. A result
// without such a row, as most are, is returned as it is.
func reqStageFinish(s *State, _ *Command, _ Disk, _ int64, res Result) Result {
	touched := reqTouched(res.Rows)
	if len(touched) == 0 {
		return res
	}
	return s.reqStaged(touched, res)
}

// reqStaged gives each of those requirements its stage. A requirement that
// goes from working to ready is told to the secretary. An archived
// requirement keeps its stage: its tasks still change, with a message in a
// thread.
func (s *State) reqStaged(touched []string, res Result) Result {
	view := stateAfter(s, res.Rows)
	for _, id := range touched {
		req, stage := view.Reqs[id], reqStage(view.Tasks, id)
		if req.Stage == reqArchived || req.Stage == stage {
			continue
		}
		if req.Stage == reqWorking && stage == reqReady {
			res.Items = append(res.Items, s.reqNotice(Item{Code: reqReadyCode, Req: id})...)
		}
		req.Stage = stage
		reqPut(&res, req)
	}
	return res
}

// reqTouched lists the requirements that the task rows among rows belong
// to, each once and in the order of their ids.
func reqTouched(rows []Row) []string {
	var ids []string
	for _, row := range rows {
		if task, ok := row.Value().(proto.TaskRow); ok && task.Req != "" {
			ids = append(ids, task.Req)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// reqStage is the stage that the tasks of a requirement give: working while
// any task of the requirement is not final, else ready.
func reqStage(tasks map[string]proto.TaskRow, req string) string {
	for _, task := range tasks {
		if task.Req == req && !cftFinal(task.State) {
			return reqWorking
		}
	}
	return reqReady
}
