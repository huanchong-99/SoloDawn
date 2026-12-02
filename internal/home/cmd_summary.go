package home

import "github.com/huanchong-99/SoloDawn/internal/proto"

// The secretary's summary of a done task, and of a requirement: post of kind
// summary (planning/contracts/commands.md 1.3; planning/contracts/messages.md
// 2.5; planning/contracts/board.md 4.2).

const (
	sumKindSummary = "summary"
	sumMinuteMS    = 60_000
)

func init() { Commands.Add("post/summary", sumSummary) }

// sumSummary writes the secretary's completion summary for a done task in its
// thread and in the main line, filling the summary body from the task row.
// Without a thread and with req in its body it is the summary of that
// requirement.
func sumSummary(s *State, c Command) (Result, *Refusal) {
	if !s.Secretary(c.Who) {
		return Result{}, &Refusal{Code: "forbidden", Msg: "only the secretary posts a summary"}
	}
	var p proto.Post[proto.SummarySigned]
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if p.Thread == nil && p.Body.Req != "" {
		return s.sumReq(c, p)
	}
	return s.sumTask(c, p)
}

func (s *State) sumTask(c Command, p proto.Post[proto.SummarySigned]) (Result, *Refusal) {
	task, mentions, refusal := s.sumSummaryTarget(p)
	if refusal != nil {
		return Result{}, refusal
	}
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	msg := s.sumSummaryMsg(c, p, &task.ID, mentions, sumSummaryBody(task))
	return Result{Rows: []Row{RowOf(msg), RowOf(postAdvanceThread(task, msg))}}, nil
}

// sumReq writes the summary of a requirement in the main line, whatever its
// stage, filling the body from the requirement's row and its task rows.
func (s *State) sumReq(c Command, p proto.Post[proto.SummarySigned]) (Result, *Refusal) {
	req, ok := s.Reqs[string(p.Body.Req)]
	if !ok {
		return Result{}, &Refusal{Code: "not_found", Msg: "summary names no requirement"}
	}
	mentions, refusal := s.postMentions(p.Mentions)
	if refusal != nil {
		return Result{}, refusal
	}
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	body := s.sumReqBody(req, c.Timestamp)
	return Result{Rows: []Row{RowOf(s.sumSummaryMsg(c, p, nil, mentions, body))}}, nil
}

// sumReqBody is the body of the summary of a requirement at that time: how
// many of its tasks are done, the wake-ups it cost, and the whole minutes
// since it was created.
func (s *State) sumReqBody(req proto.ReqRow, ts int64) proto.ReqSummaryBody {
	body := proto.ReqSummaryBody{Req: req.ID, Num: req.Num, Title: req.Title, Minutes: int((ts - req.Created) / sumMinuteMS)}
	for _, task := range s.Tasks {
		if task.Req == req.ID && task.State == taskDone {
			body.Tasks++
		}
	}
	for _, cost := range req.Cost {
		body.Wakes += cost.Meet + cost.Work
	}
	return body
}

func (s *State) sumSummaryTarget(p proto.Post[proto.SummarySigned]) (proto.TaskRow, []string, *Refusal) {
	if p.Thread == nil {
		return proto.TaskRow{}, nil, &Refusal{Code: "bad_request", Msg: "summary post requires a task thread"}
	}
	task, exists := s.Tasks[string(*p.Thread)]
	if !exists {
		return proto.TaskRow{}, nil, &Refusal{Code: "not_found", Msg: "summary names no task"}
	}
	mentions, refusal := s.postMentions(p.Mentions)
	if refusal != nil {
		return proto.TaskRow{}, nil, refusal
	}
	if task.State != taskDone {
		return proto.TaskRow{}, nil, &Refusal{Code: "conflict", Msg: "summary requires a done task"}
	}
	return task, mentions, nil
}

// sumSummaryMsg is the summary message: in that thread and in the main line,
// or in the main line alone.
func (s *State) sumSummaryMsg(c Command, p proto.Post[proto.SummarySigned], thread *string, mentions []string, body any) proto.MsgRow {
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: string(c.Nonce)},
		Group:     s.ID,
		Thread:    thread,
		Main:      true,
		By:        c.Who.Member(),
		Kind:      sumKindSummary,
		Timestamp: c.Timestamp,
		Text:      p.Text,
		Mentions:  mentions,
		Re:        (*string)(p.Re),
		Body:      briefJSON(body),
		Env:       &c.Env,
	}
}

func sumSummaryBody(task proto.TaskRow) proto.SummaryBody {
	return proto.SummaryBody{
		Task:    task.ID,
		Score:   task.Review.Score,
		Rounds:  task.Review.Round,
		Minutes: int((*task.Stats.Ended - task.Stats.Started) / sumMinuteMS),
	}
}
