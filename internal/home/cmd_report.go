package home

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Task completion reports: post of kind report
// (planning/contracts/commands.md 1.3; planning/contracts/messages.md 2.7 and
// 2.11; planning/contracts/task-machine.md row 5; planning/contracts/board.md
// 4.2 and section 10).

func init() {
	Commands.Add("post/report", repPost)
}

// repCommit is the form of the commit of a report: 7 to 40 hexadecimal
// characters. Nothing else about it is checked.
var repCommit = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

// repPost is post of kind report, the completion report of its task: row 5 of
// the task machine records the report, branch and commit, marks the task done,
// expires its pending cards, writes the task_done system message, notifies the
// secretary, and releases queued tasks waiting on it or its folder.
func repPost(s *State, c Command) (Result, *Refusal) {
	_, msg, refusal := postWrite[proto.EmptyBody](s, c, postKindReport, true, true)
	if refusal != nil {
		return Result{}, refusal
	}
	body, refusal := repWhere(c)
	if refusal != nil {
		return Result{}, refusal
	}
	msg.Body = briefJSON(body)
	ev := Event{Kind: OnReport, Report: msg.ID, Branch: body.Branch, Commit: body.Commit}
	moved, fx, refusal := s.tskStep(c, proto.ID(*msg.Thread), ev)
	if refusal != nil {
		return Result{}, refusal
	}
	if refusal := s.repShared(body); refusal != nil {
		return Result{}, refusal
	}
	return s.repFinish(c, moved, fx, msg), nil
}

// repWhere reads where a report says its work is: the branch, one line, and
// the commit, both optional. Their form is part of the shape of the command,
// and is checked before the task is looked at.
func repWhere(c Command) (proto.ReportBody, *Refusal) {
	var p proto.Post[proto.ReportBody]
	if refusal := c.Decode(&p); refusal != nil {
		return p.Body, refusal
	}
	if !repWhereFormed(p.Body) {
		return p.Body, &Refusal{"bad_request", "the branch of a report is one line, and its commit 7 to 40 hexadecimal characters"}
	}
	return p.Body, nil
}

// repShared is the condition of row 5 on a group with a shared repository:
// a submission names the branch and the commit of its work
// (planning/contracts/board.md section 10). The task machine has judged the
// sender and the task before it.
func (s *State) repShared(body proto.ReportBody) *Refusal {
	if s.Group.Repo != "" && (body.Branch == "" || body.Commit == "") {
		return &Refusal{"bad_request", "the group has a shared repository: a report names the branch and the commit of its work"}
	}
	return nil
}

func repWhereFormed(b proto.ReportBody) bool {
	return !strings.ContainsAny(b.Branch, "\r\n") && (b.Commit == "" || repCommit.MatchString(b.Commit))
}

// repFinish writes the report message, the task_done system message, the done
// task row and any expired cards, queues the task_done notice, and releases
// queued tasks that can start now.
func (s *State) repFinish(c Command, moved proto.TaskRow, fx Effects, report proto.MsgRow) Result {
	moved = postAdvanceThread(moved, report)
	sys := s.repDoneSystem(c, &moved, fx)
	rows := append([]Row{RowOf(report), RowOf(sys), RowOf(moved)}, tskCardRows(c, moved.ID, fx.Cards)...)
	ctx := tskItemCtx{taskID: moved.ID, secretary: s.Group.Secretary, noticeMsg: sys.ID}
	return s.tskRelease(c, Result{Rows: rows, Items: ctx.items(fx.Items)})
}

func (s *State) repDoneSystem(c Command, task *proto.TaskRow, fx Effects) proto.MsgRow {
	id := revDerivedID("SoloDawn "+fx.System+" ", c.Nonce)
	body := proto.TaskDoneBody{SystemCode: proto.SystemCode{Code: fx.System}, Task: task.ID}
	return s.tskThreadSystem(c, id, "system", task, []string{}, body)
}

// revDerivedID derives a 16-byte id from prefix and nonce when that nonce
// already names another message row of the command.
func revDerivedID(prefix string, nonce proto.ID) string {
	sum := sha256.Sum256([]byte(prefix + string(nonce)))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}
