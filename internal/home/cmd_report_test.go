package home_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func repDerivedID(prefix, nonce string) string {
	sum := sha256.Sum256([]byte(prefix + nonce))
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

func repCmd(n byte, as, taskID, text, branch, commit string) proto.Post[proto.ReportBody] {
	tid := proto.ID(taskID)
	return proto.Post[proto.ReportBody]{
		HomeCommand: proto.HomeCommand{
			Type: "post", Nonce: proto.ID(id(n)), Timestamp: clock - 300,
			Group: proto.ID(groupID), As: proto.ID(as),
		},
		Kind:     "report",
		Thread:   &tid,
		Text:     text,
		Mentions: []proto.ID{},
		Body:     proto.ReportBody{Branch: branch, Commit: commit},
	}
}

func TestReportCompletesTaskExpiresCardsAndReleasesQueued(t *testing.T) {
	taskID, depID, busyID, reqID := id(70), id(71), id(72), id(73)
	s := tskState(t)
	s.Group.Repo = "git@example.com:team/website.git"
	s.Reqs[reqID] = boardReq(reqID, "working")

	active := tskActive(taskID, 1)
	active.Req = reqID
	active.Report = ""
	s.Tasks[taskID] = active

	dep := tskActive(depID, 2)
	dep.State, dep.Assignee, dep.Report = "queued", tskB, ""
	dep.Depends = []string{taskID}
	dep.Wait = &proto.TaskWait{Kind: "depends", Since: clock - 500}
	s.Tasks[depID] = dep

	behind := tskBehind(busyID, 3, tskA)
	s.Tasks[busyID] = behind

	appCard := tskApprovalCard(id(80), taskID, clock-600, browser.ID())
	decCard := tskDecisionCard(id(81), taskID, clock-500, browser.ID())
	d := tskDisk{pending: []proto.MsgRow{appCard, decCard}}

	res := taddSend(t, s, d, laptop, repCmd(40, tskA, taskID, "All done.", "t1-path", "9f2c1ab"))
	equal(t, res.Answer, store.Outcome{OK: true})

	sysID := repDerivedID("SoloDawn task_done ", id(40))
	ended := int64(clock)
	rows := briefRows(res)
	// Rows: report msg, task_done sys msg, done task, 2 expired cards, released dep, released busy, req row (ready).
	equal(t, len(rows), 8)

	repMsg := rows[0].(proto.MsgRow)
	equal(t, []any{repMsg.ID, repMsg.Kind, repMsg.By, *repMsg.Thread, repMsg.Text},
		[]any{id(40), "report", tskA, taskID, "All done."})
	equal(t, repMsg.Body, briefRaw(t, proto.ReportBody{Branch: "t1-path", Commit: "9f2c1ab"}))

	sysMsg := rows[1].(proto.MsgRow)
	equal(t, []any{sysMsg.ID, sysMsg.Kind, sysMsg.By, *sysMsg.Thread},
		[]any{sysID, "system", "system", taskID})
	equal(t, sysMsg.Body, json.RawMessage(`{"code":"task_done","task":"`+taskID+`"}`))

	doneTask := rows[2].(proto.TaskRow)
	equal(t, []any{doneTask.State, doneTask.Report, doneTask.Branch, doneTask.Commit, *doneTask.Stats.Ended},
		[]any{"done", id(40), "t1-path", "9f2c1ab", ended})
	equal(t, doneTask.Thread.Count, 4)

	equal(t, rows[3].(proto.MsgRow).State.Status, "expired")
	equal(t, rows[4].(proto.MsgRow).State.Status, "expired")
	equal(t, rows[5].(proto.TaskRow).State, "active")
	equal(t, rows[6].(proto.TaskRow).State, "active")
	equal(t, rows[7].(proto.ReqRow).Stage, "ready")

	equal(t, res.Items, []home.Item{
		{AI: aiID, Why: "notice", Task: taskID, Msg: sysID, Code: "task_done"},
		{AI: tskB, Why: "assign", Task: depID, Msg: depID},
		{AI: tskA, Why: "assign", Task: busyID, Msg: busyID},
		{AI: aiID, Why: "notice", Code: "req_ready", Req: reqID},
	})
}

func TestReportWithoutSharedRepoAndWithoutSecretary(t *testing.T) {
	taskID := id(70)
	s := tskState(t)
	s.Group.Secretary = ""
	s.Tasks[taskID] = tskActive(taskID, 1)

	res := tskSend(t, s, tskDisk{}, receipts{}, laptop, repCmd(41, tskA, taskID, "Finished.", "", ""))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, len(res.Items), 0)
	done := res.Rows[2].Value().(proto.TaskRow)
	equal(t, []any{done.State, done.Report, done.Branch, done.Commit}, []any{"done", id(41), "", ""})
}

func TestReportOnPausedTaskCompletesAndClearsWait(t *testing.T) {
	taskID := id(70)
	s := tskState(t)
	task := tskActive(taskID, 1)
	task.State, task.Wait = "paused", &proto.TaskWait{Kind: "manual", Since: clock - 100}
	s.Tasks[taskID] = task

	res := tskSend(t, s, tskDisk{}, receipts{}, laptop, repCmd(41, tskA, taskID, "Finished in flight.", "", ""))
	equal(t, res.Answer, store.Outcome{OK: true})
	done := res.Rows[2].Value().(proto.TaskRow)
	equal(t, []any{done.State, done.Wait == nil, done.Report}, []any{"done", true, id(41)})
}

func TestReportRefusals(t *testing.T) {
	taskID := id(70)
	for name, tc := range map[string]struct {
		by     identity.Key
		as     string
		repo   string
		state  string
		branch string
		commit string
		code   string
	}{
		"by a person": {
			by: browser, state: "active", code: "forbidden",
		},
		"by another AI": {
			by: node, as: tskB, state: "active", code: "forbidden",
		},
		"by secretary": {
			by: laptop, as: aiID, state: "active", code: "forbidden",
		},
		"on a queued task": {
			by: laptop, as: tskA, state: "queued", code: "conflict",
		},
		"on a done task": {
			by: laptop, as: tskA, state: "done", code: "conflict",
		},
		"multiline branch": {
			by: laptop, as: tskA, state: "active", branch: "a\nb", commit: "9f2c1ab", code: "bad_request",
		},
		"short commit": {
			by: laptop, as: tskA, state: "active", branch: "t1", commit: "9f2c1a", code: "bad_request",
		},
		"non-hex commit": {
			by: laptop, as: tskA, state: "active", branch: "t1", commit: "zzzzzzz", code: "bad_request",
		},
		"shared repo missing branch": {
			by: laptop, as: tskA, repo: "git@example.com:team/repo.git", state: "active", commit: "9f2c1ab", code: "bad_request",
		},
		"shared repo missing commit": {
			by: laptop, as: tskA, repo: "git@example.com:team/repo.git", state: "active", branch: "t1", code: "bad_request",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := tskState(t)
			s.Group.Repo = tc.repo
			task := tskActive(taskID, 1)
			task.State = tc.state
			if tc.state == "paused" {
				task.Wait = &proto.TaskWait{Kind: "manual", Since: clock - 100}
			}
			s.Tasks[taskID] = task
			briefRefused(t, tskSend(t, s, tskDisk{}, receipts{}, tc.by, repCmd(42, tc.as, taskID, "Done.", tc.branch, tc.commit)), tc.code)
		})
	}
}

// A report that is well-formed but for the type of one member of its body is
// refused for that member, and leaves the task as it is.
func TestReportBodyOfTheWrongType(t *testing.T) {
	taskID := id(70)
	for _, member := range []string{"branch", "commit"} {
		s := tskState(t)
		s.Tasks[taskID] = tskActive(taskID, 1)
		good := string(briefRaw(t, repCmd(42, tskA, taskID, "Done.", "", "")))
		bad := strings.Replace(good, `"body":{}`, `"body":{"`+member+`":7}`, 1)
		res := tskRawSend(t, s, tskDisk{}, laptop, bad)
		briefRefused(t, res, "bad_request")
		if !strings.Contains(res.Msg, "body."+member) {
			t.Errorf("a number as %s is refused with %q; want the member named", member, res.Msg)
		}
		equal(t, tskRawSend(t, s, tskDisk{}, laptop, good).Answer, store.Outcome{OK: true})
	}
}
