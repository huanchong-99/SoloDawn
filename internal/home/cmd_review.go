package home

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Submissions and reviews of tasks: post of kinds report and review
// (planning/contracts/commands.md 1.3 and 1.8; planning/contracts/messages.md
// 2.7, 2.9 and 2.11; planning/contracts/task-machine.md rows 5, 7 and 14;
// planning/contracts/board.md 4.2, 7.4 and section 10).

func init() {
	Commands.Add("post/report", revReport)
	Commands.Add("post/review", revPost)
}

const revKindReview = "review"

// revCommit is the form of the commit of a report: 7 to 40 hexadecimal
// characters. Nothing else about it is checked.
var revCommit = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

// revReport is post of kind report, the submission of its task: row 5 of the
// task machine makes the message the report under review, writes the branch
// and the commit of its body into the task, and retires any queued review
// item for an earlier one.
func revReport(s *State, c Command) (Result, *Refusal) {
	_, msg, refusal := postWrite(s, c, postKindReport, true, true)
	if refusal != nil {
		return Result{}, refusal
	}
	body, refusal := revWhere(c)
	if refusal != nil {
		return Result{}, refusal
	}
	msg.Body = briefJSON(body)
	ev := Event{Kind: OnReport, Report: msg.ID, Branch: body.Branch, Commit: body.Commit}
	moved, fx, refusal := s.tskStep(c, proto.ID(*msg.Thread), ev)
	if refusal != nil {
		return Result{}, refusal
	}
	if refusal := s.revShared(body); refusal != nil {
		return Result{}, refusal
	}
	retire, _ := tskSettleQueue(c.Disk.Queued(), moved.ID, fx.Retire)
	items := tskItemCtx{taskID: moved.ID, secretary: s.Group.Secretary}.items(fx.Items)
	return Result{Rows: []Row{RowOf(msg), RowOf(postAdvanceThread(moved, msg))}, Items: items, Retire: retire}, nil
}

// revWhere reads where a report says its work is: the branch, one line, and
// the commit, both optional. Their form is part of the shape of the command,
// and is checked before the task is looked at.
func revWhere(c Command) (proto.ReportBody, *Refusal) {
	var p proto.Post[proto.ReportBody]
	if refusal := c.Decode(&p); refusal != nil {
		return p.Body, refusal
	}
	if !revWhereFormed(p.Body) {
		return p.Body, &Refusal{"bad_request", "the branch of a report is one line, and its commit 7 to 40 hexadecimal characters"}
	}
	return p.Body, nil
}

// revShared is the condition of row 5 on a group with a shared repository:
// a submission names the branch and the commit of its work
// (planning/contracts/board.md section 10). The task machine has judged the
// sender and the task before it.
func (s *State) revShared(body proto.ReportBody) *Refusal {
	if s.Group.Repo != "" && (body.Branch == "" || body.Commit == "") {
		return &Refusal{"bad_request", "the group has a shared repository: a report names the branch and the commit of its work"}
	}
	return nil
}

func revWhereFormed(b proto.ReportBody) bool {
	return !strings.ContainsAny(b.Branch, "\r\n") && (b.Commit == "" || revCommit.MatchString(b.Commit))
}

// revPost is post of kind review: computes the review outcome, steps the task
// through row 7 (and row 14 on the sixth failed review), writes the completed
// review row in the thread, and answers with passed and round. A review that
// passes ends the task: nothing is merged and no host acts.
func revPost(s *State, c Command) (Result, *Refusal) {
	var p proto.Post[proto.ReviewSigned]
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if p.Thread == nil || *p.Thread != p.Body.Task {
		return Result{}, &Refusal{"bad_request", "a review post belongs in the thread of its task"}
	}
	return s.revApplyReview(c, p)
}

func (s *State) revApplyReview(c Command, p proto.Post[proto.ReviewSigned]) (Result, *Refusal) {
	task := s.Tasks[string(p.Body.Task)]
	score, passed := revOutcome(p.Body, task.Pass)
	ev := Event{Kind: OnReview, Report: string(p.Body.Report), OK: passed, Score: score, Rejected: taddRejected(s.Tasks, task.Req)}
	moved, fx, refusal := s.tskStep(c, p.Body.Task, ev)
	if refusal != nil {
		return Result{}, refusal
	}
	mentions, refusal := s.postMentions(p.Mentions)
	if refusal != nil {
		return Result{}, refusal
	}
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	msg := s.revBuildMsg(c, p, moved, mentions, score, passed)
	moved = postAdvanceThread(moved, msg)
	return s.revFinish(c, moved, fx, msg, store.Outcome{Passed: &passed, Round: moved.Review.Round}), nil
}

func revOutcome(b proto.ReviewSigned, pass int) (score int, ok bool) {
	for _, it := range b.Items {
		if it.Veto {
			return 0, false
		}
	}
	return b.Score, b.Score >= pass
}

func (s *State) revBuildMsg(c Command, p proto.Post[proto.ReviewSigned], task proto.TaskRow, mentions []string, score int, ok bool) proto.MsgRow {
	tid := task.ID
	body := proto.ReviewBody{
		Task: task.ID, Num: task.Num, Title: task.Title, Report: string(p.Body.Report),
		Round: task.Review.Round, Score: score, Pass: task.Pass, OK: ok, Items: p.Body.Items,
	}
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: string(c.Nonce)}, Group: s.ID, Thread: &tid,
		By: c.Who.Member(), Kind: revKindReview, Timestamp: c.Timestamp, Text: p.Text,
		Mentions: mentions, Re: (*string)(p.Re), Body: briefJSON(body), Env: &c.Env,
	}
}

// revFinish is what a review leaves: its message; the system message of a
// task that is done or stopped, which the secretary's notice names; the task;
// the cards a task that ended expires; and the queued tasks that start now.
// An acceptance task that did not pass ends with no system message: its
// notice names the review, and its queued items are retired.
func (s *State) revFinish(c Command, moved proto.TaskRow, fx Effects, review proto.MsgRow, answer store.Outcome) Result {
	rows := []Row{RowOf(review)}
	ctx := tskItemCtx{taskID: moved.ID, req: moved.Req, secretary: s.Group.Secretary, feedbackMsg: review.ID, noticeMsg: review.ID}
	if fx.System != "" {
		sys := s.revSystem(c, &moved, fx)
		rows, ctx.noticeMsg = append(rows, RowOf(sys)), sys.ID
	}
	rows = append(append(rows, RowOf(moved)), tskCardRows(c, moved.ID, fx.Cards)...)
	retire, _ := tskSettleQueue(c.Disk.Queued(), moved.ID, fx.Retire)
	return s.tskRelease(c, Result{Rows: rows, Items: ctx.items(fx.Items), Retire: retire, Answer: answer})
}

// revSystem is the task_done or task_failed message of a review, in the
// task's thread.
func (s *State) revSystem(c Command, task *proto.TaskRow, fx Effects) proto.MsgRow {
	id := revDerivedID("SoloDawn "+fx.System+" ", c.Nonce)
	if fx.Reason != "" {
		return s.tskFailedSystem(c, id, task, fx)
	}
	body := proto.TaskDoneBody{SystemCode: proto.SystemCode{Code: fx.System}, Task: task.ID}
	return s.tskThreadSystem(c, id, "system", task, []string{}, body)
}

// revDerivedID derives a 16-byte id from prefix and nonce when that nonce
// already names another message row of the command.
func revDerivedID(prefix string, nonce proto.ID) string {
	sum := sha256.Sum256([]byte(prefix + string(nonce)))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}
