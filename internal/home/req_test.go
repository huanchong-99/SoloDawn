package home

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// reqTestState is a group "g" with a secretary and three working AIs: "a"
// and "b" on the computer "h1", "c" on "h2".
func reqTestState() *State {
	s := NewState("g", "home", "owner")
	s.Group = proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: "g"}, Secretary: "sec", Reqs: 2}
	for ai, host := range map[string]string{"sec": "h1", "a": "h1", "b": "h1", "c": "h2"} {
		s.AIs[ai] = proto.AIMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: ai}, User: "owner"}, Host: host}
	}
	return s
}

func reqTestTask(id, req, state, assignee, reviewer string) proto.TaskRow {
	return proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id}, Group: "g", Req: req, State: state, Step: stepWork,
		Assignee: assignee, Reviewer: reviewer}
}

func reqTestNulls(t *testing.T, row any) {
	t.Helper()
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	runSame(t, proto.UnexpectedNulls(raw, "/meeting", "/archived"), []string{})
}

func TestReqNewNumbersTheRequirementAndTheGroup(t *testing.T) {
	s := reqTestState()
	c := Command{PayloadHeader: proto.PayloadHeader{Nonce: "nonce-1"}, Now: 77}
	sum := sha256.Sum256([]byte("SoloDawn req nonce-1"))
	id := base64.RawURLEncoding.EncodeToString(sum[:16])

	req, group := reqNew(s, c, "Show the path", "alex", "card-1")
	runSame(t, req, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: id}, Group: "g", Num: 3, Title: "Show the path", Stage: "offered",
		Requester: "alex", Cards: []string{"card-1"}, Cost: []proto.ReqCost{}, Cap: 200, Created: 77,
	})
	reqTestNulls(t, req)
	want := s.Group
	want.Reqs = 3
	runSame(t, group, want)
	runSame(t, s.Group.Reqs, 2)

	other, _ := reqNew(s, Command{PayloadHeader: proto.PayloadHeader{Nonce: "nonce-2"}}, "t", "alex", "card-2")
	runSame(t, other.ID == id, false)
}

func TestReqGeneralIsTheSectionOfTheGroupsOwnID(t *testing.T) {
	general := reqGeneral(reqTestState(), 55)
	runSame(t, general, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: "g"}, Group: "g", Title: "General", Stage: "open",
		Cards: []string{}, Cost: []proto.ReqCost{}, Created: 55,
	})
	reqTestNulls(t, general)
}

func TestReqOfAndReqLabel(t *testing.T) {
	runSame(t, reqOf(reqTestTask("t1", "r1", taskActive, "a", "b")), "r1")
	runSame(t, reqOf(reqTestTask("t1", "", taskActive, "a", "b")), "g")
	runSame(t, reqLabel(proto.ReqRow{Num: 3}), "REQ-3")
	runSame(t, reqLabel(proto.ReqRow{Num: 12}), "REQ-12")
}

func TestReqPutReplacesTheRowOfThatRequirement(t *testing.T) {
	req := func(id, title string) proto.ReqRow {
		return proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: id}, Title: title}
	}
	res := Result{Rows: []Row{RowOf(reqTestTask("r1", "", taskActive, "a", "")), RowOf(req("r2", "two")), RowOf(req("r1", "one"))}}
	reqPut(&res, req("r1", "changed"))
	runSame(t, len(res.Rows), 3)
	runSame(t, res.Rows[0].Value().(proto.TaskRow).ID, "r1")
	runSame(t, res.Rows[1].Value(), any(req("r2", "two")))
	runSame(t, res.Rows[2].Value(), any(req("r1", "changed")))

	reqPut(&res, req("r3", "three"))
	runSame(t, len(res.Rows), 4)
	runSame(t, res.Rows[2].Value(), any(req("r1", "changed")))
	runSame(t, res.Rows[3].Value(), any(req("r3", "three")))
}

func TestReqNoticeIsForTheSecretary(t *testing.T) {
	s := reqTestState()
	runSame(t, s.reqNotice(Item{Code: "claim_released", Req: "r1", Entry: "e1", Task: "t1", Msg: "m1"}),
		[]Item{{AI: "sec", Why: "notice", Code: "claim_released", Req: "r1", Entry: "e1", Task: "t1", Msg: "m1"}})
	s.Group.Secretary = ""
	runSame(t, s.reqNotice(Item{Code: "req_ready", Req: "r1"}), []Item(nil))
}

func TestTakesPartInARequirement(t *testing.T) {
	s := reqTestState()
	review := reqTestTask("t-review", "r2", taskActive, "b", "c")
	review.Step = stepReview
	held := reqTestTask("t-held", "r3", taskActive, "c", "")
	held.Asked = []string{"c"}
	for _, task := range []proto.TaskRow{
		reqTestTask("t-active", "r1", taskActive, "a", "b"),
		reqTestTask("t-paused", "r4", taskPaused, "a", ""),
		reqTestTask("t-done", "r5", taskDone, "a", ""),
		reqTestTask("t-cancelled", "r6", taskCancelled, "a", ""),
		reqTestTask("t-queued", "r7", taskQueued, "a", ""),
		reqTestTask("t-general", "", taskActive, "b", ""),
		review, held,
	} {
		s.Tasks[task.ID] = task
	}
	pending := proto.MsgRow{RowHeader: proto.RowHeader{ID: cfmCardID("t-held", "c")}, State: &proto.CardState{Status: cardStatusPending}}
	confirmed := pending
	confirmed.State = &proto.CardState{Status: briefConfirmed}

	for _, tc := range []struct {
		name    string
		d       Disk
		req, ai string
		want    bool
	}{
		{"the secretary, in a requirement without tasks", cardTestDisk{}, "r9", "sec", true},
		{"the secretary, in General", cardTestDisk{}, "g", "sec", true},
		{"the assignee of an active task", cardTestDisk{}, "r1", "a", true},
		{"its reviewer before a submission", cardTestDisk{}, "r1", "b", false},
		{"an AI of another task", cardTestDisk{}, "r1", "c", false},
		{"the assignee, asked about another requirement", cardTestDisk{}, "r2", "a", false},
		{"the assignee of a paused task", cardTestDisk{}, "r4", "a", true},
		{"the assignee of a done task", cardTestDisk{}, "r5", "a", false},
		{"the assignee of a cancelled task", cardTestDisk{}, "r6", "a", false},
		{"the assignee of a queued task", cardTestDisk{}, "r7", "a", false},
		{"the reviewer of a submitted task", cardTestDisk{}, "r2", "c", true},
		{"General: the assignee of a task without a requirement", cardTestDisk{}, "g", "b", true},
		{"General: the assignee of a task of a requirement", cardTestDisk{}, "g", "a", false},
		{"a role whose card is pending", cardTestDisk{pending}, "r3", "c", false},
		{"a role whose card is confirmed", cardTestDisk{confirmed}, "r3", "c", true},
	} {
		if got := s.takesPart(tc.d, tc.req, tc.ai); got != tc.want {
			t.Errorf("%s: takesPart(%q, %q) = %t", tc.name, tc.req, tc.ai, got)
		}
	}
}

func TestAcceptBlockedWhileAnotherTaskOfTheRequirementIsNotFinal(t *testing.T) {
	accept := reqTestTask("accept", "r1", taskQueued, "a", "b")
	accept.Accept = true
	tasks := map[string]proto.TaskRow{
		"accept":    accept,
		"done":      reqTestTask("done", "r1", taskDone, "a", ""),
		"cancelled": reqTestTask("cancelled", "r1", taskCancelled, "a", ""),
		"elsewhere": reqTestTask("elsewhere", "r2", taskActive, "a", ""),
		"general":   reqTestTask("general", "", taskActive, "a", ""),
	}
	runSame(t, acceptBlocked(tasks, accept), false)
	for _, state := range []string{taskQueued, taskActive, taskPaused, taskFailed} {
		tasks["part"] = reqTestTask("part", "r1", state, "a", "")
		runSame(t, acceptBlocked(tasks, accept), true)
	}
	tasks["part"] = reqTestTask("part", "r1", taskDone, "a", "")
	runSame(t, acceptBlocked(tasks, accept), false)
}

func TestRepoOKWhereWorkIsGiven(t *testing.T) {
	const msg = "this requirement would work on more than one computer and the group has no shared repository: an admin sets it in the group's details"
	refused := &Refusal{"conflict", msg}
	here := reqTestTask("here", "r1", taskActive, "a", "b")
	there := reqTestTask("there", "r1", taskQueued, "c", "")
	for _, tc := range []struct {
		name  string
		repo  string
		tasks []proto.TaskRow
		req   string
		ais   []string
		want  *Refusal
	}{
		{"no task and nobody added", "", nil, "r1", nil, nil},
		{"one computer", "", []proto.TaskRow{here}, "r1", []string{"a", "sec"}, nil},
		{"a second computer among the tasks", "", []proto.TaskRow{here, there}, "r1", nil, refused},
		{"a second computer by its reviewer", "", []proto.TaskRow{reqTestTask("t", "r1", taskActive, "a", "c")}, "r1", nil, refused},
		{"a second computer among those added", "", []proto.TaskRow{here}, "r1", []string{"c"}, refused},
		{"two computers, both added", "", nil, "r1", []string{"a", "c"}, refused},
		{"with a shared repository", "git@example.com:team/site.git", []proto.TaskRow{here, there}, "r1", []string{"c"}, nil},
		{"a task without a requirement", "", []proto.TaskRow{reqTestTask("x", "", taskActive, "a", "c")}, "", []string{"a", "c"}, nil},
		{"the other computer works for another requirement", "", []proto.TaskRow{here, reqTestTask("x", "r2", taskActive, "c", "")}, "r1", nil, nil},
		{"the other computer's task is done", "", []proto.TaskRow{here, reqTestTask("x", "r1", taskDone, "c", "")}, "r1", nil, nil},
		{"the other computer's task is cancelled", "", []proto.TaskRow{here, reqTestTask("x", "r1", taskCancelled, "c", "")}, "r1", nil, nil},
		{"no reviewer and a former member count for no computer", "", []proto.TaskRow{reqTestTask("x", "r1", taskActive, "a", "")}, "r1", []string{"gone", ""}, nil},
	} {
		s := reqTestState()
		s.Group.Repo = tc.repo
		tasks := map[string]proto.TaskRow{}
		for _, task := range tc.tasks {
			tasks[task.ID] = task
		}
		ais := append([]string(nil), tc.ais...)
		got := s.repoOK(tasks, tc.req, ais...)
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("%s: repoOK = %+v", tc.name, got)
		}
		runSame(t, ais, append([]string(nil), tc.ais...))
	}
}
