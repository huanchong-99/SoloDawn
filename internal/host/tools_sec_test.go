package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

const (
	secGroupID   = "rZNvy-1jH6Z-BcPqA5U5BQ"
	secSecID     = "qBSFMsr2hHYKOMblEA_kdA"
	secClaudeID  = "1PC8WineBrUQ-apCjx7tug"
	secCodexID   = "LXCZmuGAXkvO-bSrOkuCfw"
	secOwnerMID  = "4xq2Q8RPeg7IJLWdEZTWDQ"
	secAliceMID  = "9kbEU81-A3uJPqD1MdM1WA"
	secBriefID   = "KaiCW9JC8UOG7lKNduDo8Q"
	secTask12ID  = "DrtCn6htSBwmMPrFPbHJHA"
	secTask2ID   = "hVhh0SQDDWIzdLF3fDLiBA"
	secOwnerUID  = "akWV_5PtNLIGhakuMAvpD9LcG1D8TUfc1URh48VREcs"
	secAliceUID  = "J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q"
	secTestToken = "sk-proj-EXAMPLEexampleEXAMPLEexample_EXAMPLE-00"
)

type secTestHome struct {
	done     chan struct{}
	requests []any
	onReq    func(id int64, req any) (json.RawMessage, error)
}

func newSecTestHome(onReq func(id int64, req any) (json.RawMessage, error)) *secTestHome {
	return &secTestHome{done: make(chan struct{}), onReq: onReq}
}

func (f *secTestHome) Send(any) error               { return nil }
func (f *secTestHome) Path() string                 { return "local" }
func (f *secTestHome) PathChanged() <-chan struct{} { return nil }
func (f *secTestHome) Done() <-chan struct{}        { return f.done }

func (f *secTestHome) Request(_ context.Context, build func(int64) any) (json.RawMessage, error) {
	id := int64(len(f.requests) + 1)
	req := build(id)
	f.requests = append(f.requests, req)
	if f.onReq != nil {
		return f.onReq(id, req)
	}
	return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true}`, id)), nil
}

func secPutJSON(h *Host, r, id string, v any) {
	raw, _ := json.Marshal(v)
	h.Rows.Put(secGroupID, r, id, raw)
}

func secMustEq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func secMustTrue(t *testing.T, ok bool, detail string) {
	t.Helper()
	if !ok {
		t.Fatal(detail)
	}
}

func newSecFixture(t *testing.T) (*Host, *secTestHome) {
	t.Helper()
	h, _ := seamHost(t, seamStore(t))
	home := newSecTestHome(nil)
	h.Attach("home-dev", home)
	secPutJSON(h, "group", secGroupID, proto.GroupRow{
		RowHeader:      proto.RowHeader{Type: "group", ID: secGroupID, Seq: 1},
		Name:           "Website",
		Home:           "home-dev",
		Secretary:      secSecID,
		Pass:           85,
		PassFoundation: 70,
		Created:        seamStart,
	})
	secPutJSON(h, "member", secOwnerMID, proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: secOwnerMID, Seq: 2}, Group: secGroupID, Kind: "human", User: secOwnerUID, Name: "owner", LastSeen: seamStart},
		Role:      "owner",
		Online:    true,
	})
	secPutJSON(h, "member", secAliceMID, proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: secAliceMID, Seq: 3}, Group: secGroupID, Kind: "human", User: secAliceUID, Name: "Alice", LastSeen: seamStart},
		Role:      "member",
		Online:    false,
	})
	secPutJSON(h, "member", secSecID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: secSecID, Seq: 4}, Group: secGroupID, Kind: "ai", User: secOwnerUID, Name: "Secretary", LastSeen: seamStart},
		CLI:       "claude", Host: seamKey().ID(), HostName: "ws", Secretary: true, Account: "personal", Allow: []string{}, Approvers: []string{secOwnerUID}, State: "working", Path: "local",
	})
	secPutJSON(h, "member", secClaudeID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: secClaudeID, Seq: 5}, Group: secGroupID, Kind: "ai", User: secOwnerUID, Name: "Claude Code", LastSeen: seamStart},
		CLI:       "claude", Host: seamKey().ID(), HostName: "ws", Account: "personal", Allow: []string{}, Approvers: []string{secOwnerUID}, State: "working", Path: "local",
	})
	secPutJSON(h, "member", secCodexID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: secCodexID, Seq: 6}, Group: secGroupID, Kind: "ai", User: secOwnerUID, Name: "Codex", LastSeen: seamStart},
		CLI:       "codex", Host: seamKey().ID(), HostName: "ws", Account: "personal", Allow: []string{}, Approvers: []string{secOwnerUID}, State: "waiting", Path: "local",
	})
	h.Rows.Put(secGroupID, "member", "gone-member", json.RawMessage(`{"r":"member","id":"gone-member","seq":7,"gone":true}`))
	secPutJSON(h, "task", secTask12ID, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: secTask12ID, Seq: 8},
		Group:     secGroupID, Num: 12, Title: "Show path", Origin: "brief", Brief: secBriefID,
		State: "active", Step: "work", Assignee: secClaudeID, Reviewer: secCodexID, Pass: 85, Depends: []string{},
		Stats: proto.TaskStats{Started: seamStart}, Created: seamStart,
	})
	secPutJSON(h, "task", secTask2ID, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: secTask2ID, Seq: 9},
		Group:     secGroupID, Num: 2, Title: "Direct fix", Origin: "direct",
		State: "paused", Step: "work", Assignee: secCodexID, Pass: 85, Depends: []string{},
		Stats: proto.TaskStats{Started: seamStart}, Created: seamStart,
	})
	h.Rows.Put(secGroupID, "task", "gone-task", json.RawMessage(`{"r":"task","id":"gone-task","seq":10,"gone":true}`))
	return h, home
}

func secSecretaryCaller(thread string) Caller {
	return Caller{
		Session: Session{
			SessionKey: SessionKey{Group: secGroupID, Member: secSecID},
			Kind:       GroupSession,
			Home:       "home-dev",
			Name:       "Secretary",
			Secretary:  true,
		},
		Level: 1,
		Turn:  Turn{Kind: ItemsTurn, Thread: thread},
	}
}

func secWorkerCaller(kind Kind, member, task string) Caller {
	return Caller{
		Session: Session{
			SessionKey: SessionKey{Group: secGroupID, Member: member, Task: task},
			Kind:       kind,
			Home:       "home-dev",
			Name:       "Claude Code",
		},
		Level: 2,
		Turn:  Turn{Kind: ItemsTurn, Thread: task},
	}
}

func secOpenCmd[T any](t *testing.T, h *Host, req any) T {
	t.Helper()
	cmd, ok := req.(proto.Cmd)
	secMustTrue(t, ok, "expected proto.Cmd")
	trusted := func(dev string) bool { return dev == h.Key.ID() }
	_, err := identity.OpenCommand(cmd.Env, "", trusted, h.Now())
	secMustEq(t, err, nil)
	var payload T
	secMustEq(t, proto.Decode([]byte(cmd.Env.Payload), &payload), nil)
	return payload
}

func secGoldenSchema(t *testing.T, list proto.ToolList, name string) any {
	t.Helper()
	idx := slices.IndexFunc(list.Tools, func(tl proto.Tool) bool { return tl.Name == name })
	secMustTrue(t, idx >= 0, "missing tool in tools.json: "+name)
	raw, _ := json.Marshal(list.Tools[idx].InputSchema)
	var v any
	secMustEq(t, json.Unmarshal(raw, &v), nil)
	return v
}

func TestSecToolsMatchGoldenSchemas(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "proto", "testdata", "tools.json"))
	secMustEq(t, err, nil)
	var lists proto.ToolLists
	secMustEq(t, json.Unmarshal(data, &lists), nil)

	wantSchemas := map[string]any{
		"propose_brief":       secGoldenSchema(t, lists.Secretary, "propose_brief"),
		"set_task":            secGoldenSchema(t, lists.Secretary, "set_task"),
		"request_decision":    secGoldenSchema(t, lists.Group, "request_decision"),
		"offer_meeting":       secGoldenSchema(t, lists.Secretary, "offer_meeting"),
		"add_task":            secGoldenSchema(t, lists.Secretary, "add_task"),
		"answer_decision":     secGoldenSchema(t, lists.Secretary, "answer_decision"),
		"archive_requirement": secGoldenSchema(t, lists.Secretary, "archive_requirement"),
	}
	for name, want := range wantSchemas {
		tool, ok := Tools[name]
		secMustTrue(t, ok, "missing registration: "+name)
		secMustTrue(t, tool.Description != "", "empty description: "+name)
		secMustTrue(t, tool.Call != nil, "nil Call: "+name)
		var got any
		secMustEq(t, json.Unmarshal(tool.Schema, &got), nil)
		secMustEq(t, got, want)
	}
}

func TestSecToolsSessionVisibility(t *testing.T) {
	secOnly := []string{"propose_brief", "set_task", "answer_decision", "offer_meeting", "add_task", "archive_requirement"}
	secListed := ToolsFor(secSecretaryCaller(""))
	for _, name := range append(slices.Clone(secOnly), "request_decision") {
		_, ok := secListed[name]
		secMustTrue(t, ok, name+" not listed to secretary")
	}
	for _, c := range []Caller{
		secWorkerCaller(GroupSession, secClaudeID, ""),
		secWorkerCaller(TaskSession, secClaudeID, secTask12ID),
		secWorkerCaller(ReviewSession, secCodexID, secTask12ID),
		{Session: Session{SessionKey: SessionKey{Group: secGroupID, Member: secClaudeID}, Kind: GroupSession}, Level: 3, External: true},
	} {
		listed := ToolsFor(c)
		for _, name := range secOnly {
			_, has := listed[name]
			secMustEq(t, has, false)
		}
		_, hasDec := listed["request_decision"]
		secMustEq(t, hasDec, true)
	}
}

func TestProposeBriefBuildsSignedPostWithPassAndMentions(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")

	// Explicit requester, replaces (home id, not scanned as free text), foundation true/default, depends [0]/default.
	rawArgs := json.RawMessage(`{
		"title": "Connection indicator",
		"goal": "Show path state.",
		"criteria": ["Updates within 1 s"],
		"scope_in": ["host", "web"],
		"scope_out": ["relay"],
		"tasks": [
			{"title": "Host events", "assignee": "Claude Code", "reviewer": "Codex", "foundation": true, "depends": []},
			{"title": "Web badge", "assignee": "Codex", "reviewer": "Claude Code", "depends": [0]}
		],
		"requester": "Alice",
		"replaces": "` + secTestToken + `",
		"preset": "Calm dashboard"
	}`)
	out, err := Tools["propose_brief"].Call(t.Context(), h, c, rawArgs)
	secMustEq(t, err, nil)
	reply := out.(secIDReply)
	secMustEq(t, len(reply.ID), 22)
	secMustEq(t, len(home.requests), 1)

	replaces := secTestToken
	want := proto.Post[proto.BriefBody]{
		HomeCommand: proto.HomeCommand{
			Type: "post", Nonce: proto.ID(reply.ID), Timestamp: seamStart, Group: secGroupID, As: secSecID,
		},
		Kind:     "brief",
		Mentions: []proto.ID{secAliceMID},
		Body: proto.BriefBody{
			Title:    "Connection indicator",
			Goal:     "Show path state.",
			Criteria: []string{"Updates within 1 s"},
			Scope:    proto.BriefScope{In: []string{"host", "web"}, Out: []string{"relay"}},
			Tasks: []proto.BriefTask{
				{Title: "Host events", Assignee: secClaudeID, Reviewer: secCodexID, Foundation: true, Depends: []int{}},
				{Title: "Web badge", Assignee: secCodexID, Reviewer: secClaudeID, Foundation: false, Depends: []int{0}},
			},
			Pass:      85,
			Requester: secAliceMID,
			Replaces:  &replaces,
			Preset:    "Calm dashboard",
		},
	}
	secMustEq(t, secOpenCmd[proto.Post[proto.BriefBody]](t, h, home.requests[0]), want)

	// Omitted replaces and omitted depends encode as null and [] on the wire.
	home.requests = nil
	out2, err := Tools["propose_brief"].Call(t.Context(), h, c, json.RawMessage(`{
		"title": "Second brief",
		"goal": "Keep defaults.",
		"criteria": ["Clean"],
		"scope_in": [],
		"scope_out": [],
		"tasks": [{"title": "Only task", "assignee": "Claude Code", "reviewer": "Codex"}],
		"requester": "owner"
	}`))
	secMustEq(t, err, nil)
	cmd2 := home.requests[0].(proto.Cmd)
	secMustTrue(t, strings.Contains(cmd2.Env.Payload, `"replaces":null`), cmd2.Env.Payload)
	secMustTrue(t, strings.Contains(cmd2.Env.Payload, `"depends":[]`), cmd2.Env.Payload)
	secMustTrue(t, !strings.Contains(cmd2.Env.Payload, `"preset"`), cmd2.Env.Payload)
	post2 := secOpenCmd[proto.Post[proto.BriefBody]](t, h, cmd2)
	secMustTrue(t, out2.(secIDReply).ID != reply.ID, "expected distinct nonces")
	secMustEq(t, post2.Body.Replaces, (*string)(nil))
	secMustEq(t, post2.Body.Preset, "")
	secMustEq(t, post2.Body.Requester, secOwnerMID)

	// A secret in preset is refused locally without sending cmd.
	home.requests = nil
	_, err = Tools["propose_brief"].Call(t.Context(), h, c, json.RawMessage(`{
		"title": "Secret preset", "goal": "Goal", "criteria": ["Done"], "scope_in": [], "scope_out": [],
		"tasks": [{"title": "Only task", "assignee": "Claude Code", "reviewer": "Codex"}],
		"requester": "owner", "preset": "`+secTestToken+`"
	}`))
	seamCode(t, err, "secret")
	secMustEq(t, len(home.requests), 0)
}

func TestProposeBriefDefaultRequesterSingleMultiAndZeroPeople(t *testing.T) {
	const minimalBrief = `{
		"title": "Brief",
		"goal": "Goal",
		"criteria": ["Done"],
		"scope_in": [],
		"scope_out": [],
		"tasks": [{"title": "Work", "assignee": "Claude Code", "reviewer": "Codex"}]
	}`

	// 1. Two people in fixture (Alice, owner): omitted requester is refused naming both.
	h, home := newSecFixture(t)
	_, err := Tools["propose_brief"].Call(t.Context(), h, secSecretaryCaller(""), json.RawMessage(minimalBrief))
	seamCode(t, err, "bad_request")
	secMustTrue(t, strings.Contains(err.Error(), "more than one person (Alice, owner)"), err.Error())
	secMustEq(t, len(home.requests), 0)

	// 2. One person in group: omitted requester uses that person without fetching.
	h.Rows.Put(secGroupID, "member", secAliceMID, json.RawMessage(`{"r":"member","id":"`+secAliceMID+`","seq":11,"gone":true}`))
	_, err = Tools["propose_brief"].Call(t.Context(), h, secSecretaryCaller(""), json.RawMessage(minimalBrief))
	secMustEq(t, err, nil)
	secMustEq(t, len(home.requests), 1)
	post := secOpenCmd[proto.Post[proto.BriefBody]](t, h, home.requests[0])
	secMustEq(t, post.Body.Requester, secOwnerMID)
	secMustEq(t, post.Mentions, []proto.ID{secOwnerMID})

	// 3. Zero people in group: omitted requester is refused with bad_request.
	h.Rows.Put(secGroupID, "member", secOwnerMID, json.RawMessage(`{"r":"member","id":"`+secOwnerMID+`","seq":12,"gone":true}`))
	_, err = Tools["propose_brief"].Call(t.Context(), h, secSecretaryCaller(""), json.RawMessage(minimalBrief))
	seamCode(t, err, "bad_request")
	secMustTrue(t, strings.Contains(err.Error(), "no person"), err.Error())
}

func secBaseBriefMap() map[string]any {
	return map[string]any{
		"title":     "Clean title",
		"goal":      "Clean goal",
		"criteria":  []string{"Clean criterion"},
		"scope_in":  []string{"in"},
		"scope_out": []string{"out"},
		"tasks": []map[string]any{
			{"title": "Clean task", "assignee": "Claude Code", "reviewer": "Codex"},
		},
		"requester": "owner",
	}
}

func TestProposeBriefSecretGuard(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	close(home.done)

	mutations := []func(map[string]any){
		func(m map[string]any) { m["title"] = secTestToken },
		func(m map[string]any) { m["goal"] = secTestToken },
		func(m map[string]any) { m["criteria"] = []string{"ok", secTestToken} },
		func(m map[string]any) { m["scope_in"] = []string{secTestToken} },
		func(m map[string]any) { m["scope_out"] = []string{secTestToken} },
		func(m map[string]any) { m["tasks"].([]map[string]any)[0]["title"] = secTestToken },
	}
	for _, mutate := range mutations {
		m := secBaseBriefMap()
		mutate(m)
		raw, _ := json.Marshal(m)
		_, err := Tools["propose_brief"].Call(t.Context(), h, c, raw)
		seamCode(t, err, "secret")
		secMustEq(t, err.Error(), "secret: this looks like a secret; remove it and send again")
	}
	secMustEq(t, len(home.requests), 0)
}

func TestProposeBriefRefusals(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	secMustEq(t, loadSecDirectory(h.Rows, secGroupID).byName["Alice"].ID, secAliceMID)

	for _, raw := range []string{
		`{`,
		`{"title":"T"}`,
		`{"title":"T","goal":"G","criteria":["C"],"scope_in":[],"scope_out":[],"tasks":[{"title":"X","assignee":"Claude Code","reviewer":"Codex","depends":null}]}`,
	} {
		_, err := Tools["propose_brief"].Call(t.Context(), h, c, json.RawMessage(raw))
		seamCode(t, err, "bad_request")
	}

	// Unknown assignee, reviewer, and explicit requester list sorted valid member names.
	wantSub := `unknown member "Ghost" (valid: Alice, Claude Code, Codex, Secretary, owner)`
	for _, mutate := range []func(map[string]any){
		func(m map[string]any) { m["tasks"].([]map[string]any)[0]["assignee"] = "Ghost" },
		func(m map[string]any) { m["tasks"].([]map[string]any)[0]["reviewer"] = "Ghost" },
		func(m map[string]any) { m["requester"] = "Ghost" },
	} {
		m := secBaseBriefMap()
		mutate(m)
		raw, _ := json.Marshal(m)
		_, err := Tools["propose_brief"].Call(t.Context(), h, c, raw)
		seamCode(t, err, "not_found")
		secMustTrue(t, strings.Contains(err.Error(), wantSub), err.Error())
	}

	// Command failure, corrupt group row, and missing group row.
	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"err":{"code":"conflict","msg":"bad brief"}}`, id)), nil
	}
	cleanRaw, _ := json.Marshal(secBaseBriefMap())
	_, err := Tools["propose_brief"].Call(t.Context(), h, c, cleanRaw)
	seamCode(t, err, "conflict")

	h.Rows.Put(secGroupID, "group", secGroupID, json.RawMessage(`{"r":"group"}`))
	_, err = Tools["propose_brief"].Call(t.Context(), h, c, cleanRaw)
	seamCode(t, err, "bad_request")

	h.Rows.Reset(secGroupID)
	_, err = Tools["propose_brief"].Call(t.Context(), h, c, cleanRaw)
	seamCode(t, err, "not_found")
}

func TestSetTaskAssignsRoles(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")

	// 1. Assignee alone omits reviewer on wire.
	out, err := Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-12","assignee":"Codex"}`))
	secMustEq(t, err, nil)
	secMustEq(t, out, secOKReply{OK: true})
	secMustEq(t, len(home.requests), 1)
	cmd1 := home.requests[0].(proto.Cmd)
	secMustTrue(t, !strings.Contains(cmd1.Env.Payload, `"reviewer"`), cmd1.Env.Payload)
	assign1 := secOpenCmd[proto.TaskAssign](t, h, cmd1)
	secMustEq(t, assign1.Op, "assign")
	secMustEq(t, string(assign1.ID), secTask12ID)
	secMustEq(t, string(assign1.Assignee), secCodexID)
	secMustEq(t, string(assign1.Reviewer), "")
	secMustEq(t, string(assign1.As), secSecID)

	// 2. Reviewer alone omits assignee on wire.
	home.requests = nil
	_, err = Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-2","reviewer":"Claude Code"}`))
	secMustEq(t, err, nil)
	cmd2 := home.requests[0].(proto.Cmd)
	secMustTrue(t, !strings.Contains(cmd2.Env.Payload, `"assignee"`), cmd2.Env.Payload)
	assign2 := secOpenCmd[proto.TaskAssign](t, h, cmd2)
	secMustEq(t, string(assign2.ID), secTask2ID)
	secMustEq(t, string(assign2.Reviewer), secClaudeID)
	secMustEq(t, string(assign2.Assignee), "")
}

func TestSetTaskTransitionsAndCombinedOrder(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")

	for _, action := range []string{"pause", "resume", "cancel"} {
		home.requests = nil
		raw := json.RawMessage(fmt.Sprintf(`{"task":"T-12","action":%q}`, action))
		_, err := Tools["set_task"].Call(t.Context(), h, c, raw)
		secMustEq(t, err, nil)
		secMustEq(t, len(home.requests), 1)
		tc := secOpenCmd[proto.TaskCommand](t, h, home.requests[0])
		secMustEq(t, tc.Op, action)
		secMustEq(t, string(tc.ID), secTask12ID)
		secMustEq(t, string(tc.As), secSecID)
	}

	// Both roles and action together: sends task assign first, then task action.
	home.requests = nil
	_, err := Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-2","assignee":"Claude Code","reviewer":"Codex","action":"resume"}`))
	secMustEq(t, err, nil)
	secMustEq(t, len(home.requests), 2)
	bothAssign := secOpenCmd[proto.TaskAssign](t, h, home.requests[0])
	bothResume := secOpenCmd[proto.TaskCommand](t, h, home.requests[1])
	secMustEq(t, bothAssign.Op, "assign")
	secMustEq(t, string(bothAssign.Assignee), secClaudeID)
	secMustEq(t, string(bothAssign.Reviewer), secCodexID)
	secMustEq(t, bothResume.Op, "resume")
	secMustEq(t, string(bothResume.ID), secTask2ID)
	secMustTrue(t, bothAssign.Nonce != bothResume.Nonce, "expected distinct nonces")
}

func TestSetTaskValidationRefusals(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")

	for _, bad := range []string{`{}`, `{"task":"T-12"}`, `{"task":"T-12","action":null}`} {
		_, err := Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(bad))
		seamCode(t, err, "bad_request")
	}

	// Unknown task lists sorted valid T-<num> names.
	_, err := Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-99","action":"pause"}`))
	seamCode(t, err, "not_found")
	secMustTrue(t, strings.Contains(err.Error(), `unknown task "T-99" (valid: T-2, T-12)`), err.Error())

	// Unknown assignee or reviewer refuses before sending any command.
	for _, raw := range []string{
		`{"task":"T-12","assignee":"Nobody","action":"pause"}`,
		`{"task":"T-12","reviewer":"Nobody","action":"pause"}`,
	} {
		_, err := Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(raw))
		seamCode(t, err, "not_found")
	}
	secMustEq(t, len(home.requests), 0)

	// Empty group lists "valid: none" for unknown task and unknown member.
	h.Rows.Reset(secGroupID)
	_, err = Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-1","action":"pause"}`))
	secMustTrue(t, strings.Contains(err.Error(), "valid: none"), err.Error())

	secPutJSON(h, "task", secTask2ID, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: secTask2ID, Seq: 1},
		Group:     secGroupID, Num: 2, Title: "T", Origin: "direct",
		State: "active", Step: "work", Assignee: secCodexID, Pass: 85, Depends: []string{},
	})
	_, err = Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-9","action":"pause"}`))
	secMustTrue(t, strings.Contains(err.Error(), "valid: T-2)"), err.Error())

	_, err = Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-2","assignee":"Nobody"}`))
	secMustTrue(t, strings.Contains(err.Error(), "valid: none"), err.Error())
}

func TestSetTaskCommandErrorsAndPartialSuccess(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")

	// 1. Failure on task assign itself does not claim assign succeeded and stops before action.
	home.onReq = func(int64, any) (json.RawMessage, error) {
		return json.RawMessage(`{"re":1,"err":{"code":"conflict","msg":"cannot assign"}}`), nil
	}
	_, err := Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-2","assignee":"Claude Code","action":"resume"}`))
	seamCode(t, err, "conflict")
	secMustEq(t, err.Error(), "conflict: cannot assign")
	secMustEq(t, len(home.requests), 1)

	// 2. Failure on action alone returns the home error unchanged.
	home.requests = nil
	home.onReq = func(int64, any) (json.RawMessage, error) {
		return json.RawMessage(`{"re":1,"err":{"code":"conflict","msg":"cannot pause"}}`), nil
	}
	_, err = Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-2","action":"pause"}`))
	seamCode(t, err, "conflict")
	secMustEq(t, err.Error(), "conflict: cannot pause")

	// 3. Failure on second command of combined assign+action notes that task assign succeeded first.
	home.requests = nil
	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		if id == 2 {
			return json.RawMessage(`{"re":2,"err":{"code":"conflict","msg":"cannot resume"}}`), nil
		}
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true}`, id)), nil
	}
	_, err = Tools["set_task"].Call(t.Context(), h, c, json.RawMessage(`{"task":"T-2","assignee":"Claude Code","action":"resume"}`))
	seamCode(t, err, "conflict")
	secMustEq(t, err.Error(), "conflict: task assign succeeded before task resume failed: cannot resume")
	secMustEq(t, len(home.requests), 2)
}

func TestSecToolDescriptionsSayHowTheyReachPeopleAndAIs(t *testing.T) {
	secMustEq(t, Tools["set_task"].Description, "Assign a task's roles or pause, resume or cancel it. A new assignee or reviewer is given the task and its brief in the task's own session: do not also mention them about it.")
	secMustEq(t, Tools["request_decision"].Description, "Raise a decision card for people in the group: a choice, an agreement, an approval, or a step only a person can take. Use it instead of asking in a message. The card shows each option with its own letter, so a label starts with its content, not a letter.")
}

func TestSecretaryRaisesADecisionCardInTheMainLine(t *testing.T) {
	h, home := newSecFixture(t)
	_, err := Tools["request_decision"].Call(t.Context(), h, secSecretaryCaller(""), json.RawMessage(`{
		"question": "Swap the assignees of T-12 and T-13?",
		"options": [{"label": "Swap", "effect": "Codex takes T-12."}, {"label": "Keep", "effect": "Nothing changes."}],
		"to": ["owner"]
	}`))
	secMustEq(t, err, nil)
	got := secOpenCmd[proto.Post[proto.DecisionBody]](t, h, home.requests[0])
	secMustEq(t, got.Kind, "decision")
	secMustEq(t, got.As, proto.ID(secSecID))
	secMustEq(t, got.Thread == nil && got.Body.Task == nil, true)
	secMustEq(t, got.Mentions, []proto.ID{secOwnerMID})
	secMustEq(t, got.Body.To, []string{secOwnerUID})
}

func TestRequestDecisionInGroupSession(t *testing.T) {
	h, home := newSecFixture(t)
	groupCaller := secWorkerCaller(GroupSession, secClaudeID, "")

	// 1. Deduplicated recipients, options A/B, recommended 1 -> "B", context, zero Main/Thread/Text/Re.
	out, err := Tools["request_decision"].Call(t.Context(), h, groupCaller, json.RawMessage(`{
		"question": "Where should the banner appear?",
		"context": "Space is tight.",
		"options": [
			{"label": "Top bar", "effect": "Always visible."},
			{"label": "Status dot", "effect": "Subtle."}
		],
		"recommended": 1,
		"to": ["owner", "Alice", "owner"]
	}`))
	secMustEq(t, err, nil)
	reply := out.(secIDReply)
	ctx := "Space is tight."
	recB := "B"
	want := proto.Post[proto.DecisionBody]{
		HomeCommand: proto.HomeCommand{
			Type: "post", Nonce: proto.ID(reply.ID), Timestamp: seamStart, Group: secGroupID, As: secClaudeID,
		},
		Kind:     "decision",
		Mentions: []proto.ID{secOwnerMID, secAliceMID},
		Body: proto.DecisionBody{
			Question: "Where should the banner appear?",
			Context:  &ctx,
			Options: []proto.DecisionOption{
				{ID: "A", Label: "Top bar", Effect: "Always visible."},
				{ID: "B", Label: "Status dot", Effect: "Subtle."},
			},
			Recommended: &recB,
			To:          []string{secOwnerUID, secAliceUID},
		},
	}
	secMustEq(t, secOpenCmd[proto.Post[proto.DecisionBody]](t, h, home.requests[0]), want)

	// 2. Empty options and empty context ("") omit context and recommended on wire; single explicit recipient.
	home.requests = nil
	_, err = Tools["request_decision"].Call(t.Context(), h, groupCaller, json.RawMessage(`{
		"question": "What label?",
		"context": "",
		"options": [],
		"to": ["Alice"]
	}`))
	secMustEq(t, err, nil)
	rawFree := home.requests[0].(proto.Cmd).Env.Payload
	secMustTrue(t, !strings.Contains(rawFree, `"context"`), rawFree)
	secMustTrue(t, !strings.Contains(rawFree, `"recommended"`), rawFree)
	secMustTrue(t, strings.Contains(rawFree, `"options":[]`), rawFree)
	singlePost := secOpenCmd[proto.Post[proto.DecisionBody]](t, h, home.requests[0])
	secMustEq(t, singlePost.Body.To, []string{secAliceUID})
	secMustEq(t, singlePost.Mentions, []proto.ID{secAliceMID})

	// 3. Boundary recommended = 0 on single option -> "A".
	home.requests = nil
	_, err = Tools["request_decision"].Call(t.Context(), h, groupCaller, json.RawMessage(`{
		"question": "Confirm?",
		"options": [{"label": "Yes", "effect": "Proceed."}],
		"recommended": 0,
		"to": ["owner"]
	}`))
	secMustEq(t, err, nil)
	recA := "A"
	secMustEq(t, secOpenCmd[proto.Post[proto.DecisionBody]](t, h, home.requests[0]).Body.Recommended, &recA)
}

func TestRequestDecisionDefaultsToGroupPeopleInTaskAndReviewSessions(t *testing.T) {
	h, home := newSecFixture(t)
	tid := proto.ID(secTask12ID)
	task := secTask12ID

	for _, caller := range []Caller{
		secWorkerCaller(TaskSession, secClaudeID, secTask12ID),
		secWorkerCaller(ReviewSession, secCodexID, secTask12ID),
	} {
		home.requests = nil
		_, err := Tools["request_decision"].Call(t.Context(), h, caller, json.RawMessage(`{
			"question": "Retry timeout?",
			"options": [{"label": "5s", "effect": "Fast"}]
		}`))
		secMustEq(t, err, nil)
		secMustEq(t, len(home.requests), 1)
		got := secOpenCmd[proto.Post[proto.DecisionBody]](t, h, home.requests[0])
		secMustEq(t, got.Main, false)
		secMustEq(t, got.Thread, &tid)
		secMustEq(t, got.Body.Task, &task)
		secMustEq(t, got.Body.To, []string{secAliceUID, secOwnerUID})
		secMustEq(t, got.Mentions, []proto.ID{secAliceMID, secOwnerMID})
	}
}

func TestRequestDecisionValidationAndSecretGuard(t *testing.T) {
	h, home := newSecFixture(t)
	groupCaller := secWorkerCaller(GroupSession, secClaudeID, "")
	taskCaller := secWorkerCaller(TaskSession, secClaudeID, secTask12ID)

	// Secret guard runs before any network call on question, context, option.label and option.effect.
	close(home.done)
	for _, raw := range []string{
		fmt.Sprintf(`{"question":%q,"options":[]}`, secTestToken),
		fmt.Sprintf(`{"question":"Q?","context":%q,"options":[]}`, secTestToken),
		fmt.Sprintf(`{"question":"Q?","options":[{"label":%q,"effect":"E"}]}`, secTestToken),
		fmt.Sprintf(`{"question":"Q?","options":[{"label":"L","effect":%q}]}`, secTestToken),
	} {
		_, err := Tools["request_decision"].Call(t.Context(), h, taskCaller, json.RawMessage(raw))
		seamCode(t, err, "secret")
	}
	secMustEq(t, len(home.requests), 0)

	home = newSecTestHome(nil)
	h.Attach("home-dev", home)

	// Bad arguments, recommended bounds (== len, 0 on empty), empty explicit to.
	for _, tc := range []struct {
		caller Caller
		raw    string
	}{
		{groupCaller, `{`},
		{groupCaller, `{"question":"Q?","options":null,"to":["owner"]}`},
		{groupCaller, `{"question":"Q?","options":[],"to":[]}`},
		{taskCaller, `{"question":"Q?","options":[],"to":[]}`},
		{groupCaller, `{"question":"Q?","options":[{"label":"A","effect":"E"},{"label":"B","effect":"E"}],"recommended":2,"to":["owner"]}`},
		{groupCaller, `{"question":"Q?","options":[],"recommended":0,"to":["owner"]}`},
	} {
		_, err := Tools["request_decision"].Call(t.Context(), h, tc.caller, json.RawMessage(tc.raw))
		seamCode(t, err, "bad_request")
	}

	// Non-human AI member or unknown name in to fails with not_found listing only people.
	for _, badName := range []string{"Codex", "Stranger"} {
		raw := json.RawMessage(fmt.Sprintf(`{"question":"Q?","options":[],"to":[%q]}`, badName))
		_, err := Tools["request_decision"].Call(t.Context(), h, groupCaller, raw)
		seamCode(t, err, "not_found")
		secMustTrue(t, strings.Contains(err.Error(), `valid: Alice, owner)`), err.Error())
	}

	// Command refusal propagated, and omitted to when group has no people fails with bad_request.
	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"err":{"code":"conflict","msg":"task closed"}}`, id)), nil
	}
	_, err := Tools["request_decision"].Call(t.Context(), h, groupCaller, json.RawMessage(`{"question":"Q?","options":[],"to":["owner"]}`))
	seamCode(t, err, "conflict")

	home.onReq = nil
	h.Rows.Reset(secGroupID)
	_, err = Tools["request_decision"].Call(t.Context(), h, taskCaller, json.RawMessage(`{"question":"Q?","options":[]}`))
	seamCode(t, err, "bad_request")
}

func TestProposeBriefRefusesWithoutTwoWorkingAIs(t *testing.T) {
	checkActionable := func(t *testing.T, err error) {
		t.Helper()
		seamCode(t, err, "conflict")
		for _, want := range []string{"2 working AIs", "secretary", "do not invent AI names", "Add AI"} {
			secMustTrue(t, strings.Contains(err.Error(), want), err.Error())
		}
	}
	removeAI := func(h *Host, id string, seq int64) {
		secPutJSON(h, "member", id, proto.GoneRow{
			RowHeader: proto.RowHeader{Type: "member", ID: id, Seq: seq},
			Gone:      true,
		})
	}

	t.Run("zero working AIs and invented name refuses locally", func(t *testing.T) {
		h, home := newSecFixture(t)
		removeAI(h, secClaudeID, 20)
		removeAI(h, secCodexID, 21)
		m := secBaseBriefMap()
		m["tasks"].([]map[string]any)[0]["assignee"] = "Ghost"
		raw, _ := json.Marshal(m)
		_, err := Tools["propose_brief"].Call(t.Context(), h, secSecretaryCaller(""), raw)
		checkActionable(t, err)
		secMustEq(t, len(home.requests), 0)
	})

	t.Run("one working AI refuses locally", func(t *testing.T) {
		h, home := newSecFixture(t)
		removeAI(h, secCodexID, 20)
		raw, _ := json.Marshal(secBaseBriefMap())
		_, err := Tools["propose_brief"].Call(t.Context(), h, secSecretaryCaller(""), raw)
		checkActionable(t, err)
		secMustEq(t, len(home.requests), 0)
	})

	t.Run("two working AIs beside secretary succeeds", func(t *testing.T) {
		h, home := newSecFixture(t)
		raw, _ := json.Marshal(secBaseBriefMap())
		_, err := Tools["propose_brief"].Call(t.Context(), h, secSecretaryCaller(""), raw)
		secMustEq(t, err, error(nil))
		secMustEq(t, len(home.requests), 1)
	})
}

func secPutReqRow(h *Host, id string, num int, title, stage string, cards []string) {
	secPutJSON(h, "req", id, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: id, Seq: int64(20 + num)},
		Pos:       int64(100 + num),
		Group:     secGroupID,
		Num:       num,
		Title:     title,
		Stage:     stage,
		Requester: secOwnerMID,
		Cards:     cards,
		Cost:      []proto.ReqCost{},
		Cap:       200,
		Created:   seamStart,
	})
}

func secPutBoardRow(h *Host, id string, pos int64, reqID, kind, text string) {
	secPutJSON(h, "board", id, proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: id, Seq: pos},
		Pos:       pos,
		Group:     secGroupID,
		Req:       reqID,
		Kind:      kind,
		Status:    "open",
		Rev:       1,
		Text:      text,
		By:        secClaudeID,
		Timestamp: seamStart,
		Ed:        secClaudeID,
		At:        seamStart,
		Refs:      []string{},
		To:        []string{},
	})
}

func TestOfferMeetingBuildsPostAndReadsNewReqRow(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	const ai3ID = "3PC8WineBrUQ-apCjx7tug"
	const ai4ID = "4PC8WineBrUQ-apCjx7tug"
	const req3ID = "w_e99TfEZyQ5LEQo5H4EwQ"
	const req4ID = "x_e99TfEZyQ5LEQo5H4EwQ"
	secPutJSON(h, "member", ai3ID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: ai3ID, Seq: 31}, Group: secGroupID, Kind: "ai", User: secOwnerUID, Name: "AI3", LastSeen: seamStart},
		CLI:       "claude", Host: seamKey().ID(), HostName: "ws", Account: "personal", Allow: []string{}, Approvers: []string{secOwnerUID}, State: "working", Path: "local",
	})
	secPutJSON(h, "member", ai4ID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: ai4ID, Seq: 32}, Group: secGroupID, Kind: "ai", User: secOwnerUID, Name: "AI4", LastSeen: seamStart},
		CLI:       "codex", Host: seamKey().ID(), HostName: "ws", Account: "personal", Allow: []string{}, Approvers: []string{secOwnerUID}, State: "working", Path: "local",
	})
	// General row (num 0) and a gone req row must be ignored when scanning req rows.
	secPutReqRow(h, secGroupID, 0, "General", "open", []string{})
	h.Rows.Put(secGroupID, "req", "gone-req", stdjsonRaw(`{"r":"req","id":"gone-req","seq":99,"gone":true}`))

	home.onReq = func(id int64, req any) (json.RawMessage, error) {
		p := secOpenCmd[proto.Post[proto.MeetingSigned]](t, h, req)
		if p.Body.Req == "" {
			secPutReqRow(h, req4ID, 4, p.Body.Title, "offered", []string{string(p.Nonce)})
		}
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true}`, id)), nil
	}

	// 1. New requirement with 4 attendees and explicit requester.
	out, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{
		"title": "Connection path",
		"topic": "Where the path is read",
		"recommend": "start", "reason": "Two parts meet here.",
		"attendees": ["Claude Code", "Codex", "AI3", "AI4"],
		"requester": "Alice"
	}`))
	secMustEq(t, err, nil)
	reply := out.(offerMeetingReply)
	secMustEq(t, len(reply.ID), 22)
	secMustEq(t, reply.Req, "REQ-4")
	cmd := home.requests[0].(proto.Cmd)
	secMustTrue(t, !strings.Contains(cmd.Env.Payload, `"req"`), cmd.Env.Payload)
	got := secOpenCmd[proto.Post[proto.MeetingSigned]](t, h, cmd)
	secMustEq(t, got, proto.Post[proto.MeetingSigned]{
		HomeCommand: proto.HomeCommand{Type: "post", Nonce: proto.ID(reply.ID), Timestamp: seamStart, Group: secGroupID, As: secSecID},
		Kind:        "meeting",
		Thread:      nil,
		Main:        false,
		Text:        "",
		Mentions:    []proto.ID{secAliceMID},
		Re:          nil,
		Body: proto.MeetingSigned{
			Title:     "Connection path",
			Topic:     "Where the path is read",
			Attendees: []proto.ID{secClaudeID, secCodexID, ai3ID, ai4ID},
			Requester: secAliceMID,
			Recommend: "start",
			Reason:    "Two parts meet here.",
		},
	})

	// 2. Existing requirement with 1 attendee, omitted title (filled from ReqRow), and single default person.
	h.Rows.Put(secGroupID, "member", secAliceMID, stdjsonRaw(`{"r":"member","id":"`+secAliceMID+`","seq":33,"gone":true}`))
	secPutReqRow(h, req3ID, 3, "Existing req title", "ready", []string{})
	home.requests = nil
	out2, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{
		"topic": "Why acceptance failed",
		"recommend": "start", "reason": "Two parts meet here.",
		"attendees": ["Claude Code"],
		"req": "REQ-3"
	}`))
	secMustEq(t, err, nil)
	reply2 := out2.(offerMeetingReply)
	secMustEq(t, reply2.Req, "REQ-3")
	got2 := secOpenCmd[proto.Post[proto.MeetingSigned]](t, h, home.requests[0])
	secMustEq(t, got2.Body.Title, "Existing req title")
	secMustEq(t, got2.Body.Req, proto.ID(req3ID))
	secMustEq(t, got2.Body.Requester, proto.ID(secOwnerMID))
	secMustEq(t, got2.Mentions, []proto.ID{secOwnerMID})

	// 3. When req is given, reqRow.Title is sent; missing pushed ReqRow omits req from reply.
	home.onReq = nil
	home.requests = nil
	out3, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{
		"title": "Ignored title",
		"topic": "Blocker",
		"recommend": "start", "reason": "Two parts meet here.",
		"attendees": ["Codex"],
		"req": "REQ-3"
	}`))
	secMustEq(t, err, nil)
	secMustEq(t, out3.(offerMeetingReply).Req, "REQ-3")
	got3 := secOpenCmd[proto.Post[proto.MeetingSigned]](t, h, home.requests[0])
	secMustEq(t, got3.Body.Title, "Existing req title")

	home.requests = nil
	out4, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{
		"title": "No pushed req row",
		"topic": "Details",
		"recommend": "start", "reason": "Two parts meet here.",
		"attendees": ["Codex"]
	}`))
	secMustEq(t, err, nil)
	secMustEq(t, out4.(offerMeetingReply).Req, "")

	_, err = Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{
		"topic": "General cannot be targeted",
		"recommend": "start", "reason": "Two parts meet here.",
		"attendees": ["Codex"],
		"req": "REQ-0"
	}`))
	seamCode(t, err, "not_found")
}

func stdjsonRaw(s string) json.RawMessage { return json.RawMessage(s) }

func TestOfferMeetingValidationSecretsAndErrors(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	const req3ID = "w_e99TfEZyQ5LEQo5H4EwQ"
	const req10ID = "z_e99TfEZyQ5LEQo5H4EwQ"
	secPutReqRow(h, req10ID, 10, "Tenth", "working", []string{})
	secPutReqRow(h, req3ID, 3, "Third", "working", []string{})

	// Secret checks run before other validation.
	for _, raw := range []string{
		fmt.Sprintf(`{"title":%q,"topic":"t","recommend":"skip","reason":"Small.","attendees":["Claude Code"]}`, secTestToken),
		fmt.Sprintf(`{"title":"Title","topic":%q,"recommend":"skip","reason":"Small.","attendees":["Claude Code"]}`, secTestToken),
	} {
		_, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(raw))
		seamCode(t, err, "secret")
	}

	// Bad requests: invalid JSON, missing title without req, secretary in attendees, omitted requester with multiple people.
	for _, raw := range []string{
		`{`,
		`{"topic":"T","recommend":"skip","reason":"Small.","attendees":["Claude Code"]}`,
		`{"topic":"T","recommend":"skip","reason":"Small.","title":"T","attendees":["Claude Code","Secretary"]}`,
		`{"topic":"T","recommend":"skip","reason":"Small.","title":"T","attendees":["Claude Code"]}`,
	} {
		_, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(raw))
		seamCode(t, err, "bad_request")
	}

	// Unknown req and unknown/non-working AI attendees list sorted valid names.
	_, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{"topic":"T","recommend":"skip","reason":"Small.","req":"REQ-99","attendees":["Claude Code"]}`))
	seamCode(t, err, "not_found")
	secMustTrue(t, strings.Contains(err.Error(), `valid: General, REQ-3, REQ-10)`), err.Error())

	for _, who := range []string{"Ghost", "owner"} {
		_, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(fmt.Sprintf(`{"topic":"T","recommend":"skip","reason":"Small.","title":"Title","attendees":[%q]}`, who)))
		seamCode(t, err, "not_found")
		secMustTrue(t, strings.Contains(err.Error(), `valid: Claude Code, Codex)`), err.Error())
	}

	// Unknown or AI requester -> not_found listing only people.
	for _, who := range []string{"Ghost", "Codex"} {
		_, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(fmt.Sprintf(`{"topic":"T","recommend":"skip","reason":"Small.","title":"Title","attendees":["Claude Code"],"requester":%q}`, who)))
		seamCode(t, err, "not_found")
		secMustTrue(t, strings.Contains(err.Error(), `valid: Alice, owner)`), err.Error())
	}

	// Zero people and omitted requester -> bad_request.
	h.Rows.Put(secGroupID, "member", secAliceMID, stdjsonRaw(`{"r":"member","id":"`+secAliceMID+`","seq":31,"gone":true}`))
	h.Rows.Put(secGroupID, "member", secOwnerMID, stdjsonRaw(`{"r":"member","id":"`+secOwnerMID+`","seq":32,"gone":true}`))
	_, err = Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{"topic":"T","recommend":"skip","reason":"Small.","title":"Title","attendees":["Claude Code"]}`))
	seamCode(t, err, "bad_request")
	secMustEq(t, len(home.requests), 0)

	// Home error propagates.
	h, home = newSecFixture(t)
	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"err":{"code":"conflict","msg":"already offered"}}`, id)), nil
	}
	_, err = Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(`{"topic":"T","recommend":"skip","reason":"Small.","title":"Title","attendees":["Claude Code"],"requester":"owner"}`))
	seamCode(t, err, "conflict")
}

func TestProposeBriefReqAgreementsAfterAcceptAndErrors(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	const req3ID = "w_e99TfEZyQ5LEQo5H4EwQ"
	const entry640ID = "0dCNuUaePpCdy5onb6L8QQ"
	const entry825ID = "4YuzcPL24dPeYI3-P46eQA"
	secPutReqRow(h, req3ID, 3, "Connection path", "planning", []string{})
	secPutBoardRow(h, entry825ID, 825, req3ID, "agreement", "Existing agreement")
	secPutBoardRow(h, entry640ID, 640, req3ID, "decision", "Existing decision")
	h.Rows.Put(secGroupID, "board", "gone-entry", stdjsonRaw(`{"r":"board","id":"gone-entry","seq":99,"gone":true}`))

	out, err := Tools["propose_brief"].Call(t.Context(), h, c, json.RawMessage(`{
		"title": "Connection paths",
		"goal": "Show paths.",
		"criteria": ["Within 1 s"],
		"scope_in": ["node"],
		"scope_out": ["relay"],
		"req": "REQ-3",
		"requester": "owner",
		"agreements": [
			{"text": "Path events use path, rtt_ms.", "to": ["Claude Code"]},
			{"text": "Format Go files."},
			{"entry": "E-640"}
		],
		"tasks": [
			{"title": "Part 1", "assignee": "Claude Code", "reviewer": "Codex", "after": ["T-12", "T-2"], "accept": false},
			{"title": "Accept whole", "assignee": "Codex", "reviewer": "Claude Code", "accept": true}
		]
	}`))
	secMustEq(t, err, nil)
	secMustEq(t, len(out.(secIDReply).ID), 22)
	cmd := home.requests[0].(proto.Cmd)
	secMustTrue(t, strings.Contains(cmd.Env.Payload, `"to":[]`), cmd.Env.Payload)
	secMustTrue(t, !strings.Contains(cmd.Env.Payload, `"accept":false`), cmd.Env.Payload)
	post := secOpenCmd[proto.Post[proto.BriefBody]](t, h, cmd)
	secMustEq(t, post.Body.Req, req3ID)
	emptyTo := []string{}
	claudeTo := []string{secClaudeID}
	secMustEq(t, post.Body.Agreements, []proto.BriefAgreement{
		{Text: "Path events use path, rtt_ms.", To: &claudeTo},
		{Text: "Format Go files.", To: &emptyTo},
		{Entry: entry640ID},
	})
	secMustEq(t, post.Body.Tasks[0].After, []string{secTask12ID, secTask2ID})
	secMustEq(t, post.Body.Tasks[0].Accept, proto.True(false))
	secMustEq(t, post.Body.Tasks[1].Accept, proto.True(true))

	// Refusals: secret in agreement text, malformed agreements, unknown req/entry/AI/after task.
	home.requests = nil
	mutBad := []struct {
		mutate func(map[string]any)
		code   string
		sub    string
	}{
		{func(m map[string]any) { m["agreements"] = []map[string]any{{"text": secTestToken}} }, "secret", ""},
		{func(m map[string]any) { m["req"] = "REQ-99" }, "not_found", `unknown requirement "REQ-99"`},
		{func(m map[string]any) { m["agreements"] = []map[string]any{{"entry": "E-999"}} }, "not_found", `valid: E-640, E-825)`},
		{func(m map[string]any) {
			m["agreements"] = []map[string]any{{"text": "Rule", "to": []string{"owner"}}}
		}, "not_found", `unknown AI member "owner" (valid: Claude Code, Codex, Secretary)`},
		{func(m map[string]any) { m["tasks"].([]map[string]any)[0]["after"] = []string{"T-99"} }, "not_found", `unknown task "T-99"`},
	}
	for _, tc := range mutBad {
		m := secBaseBriefMap()
		tc.mutate(m)
		raw, _ := json.Marshal(m)
		_, err := Tools["propose_brief"].Call(t.Context(), h, c, raw)
		seamCode(t, err, tc.code)
		if tc.sub != "" {
			secMustTrue(t, strings.Contains(err.Error(), tc.sub), err.Error())
		}
	}
	secMustEq(t, len(home.requests), 0)
}

func TestAddTaskToolAndRefusals(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	const req3ID = "w_e99TfEZyQ5LEQo5H4EwQ"
	secPutReqRow(h, req3ID, 3, "Connection path", "working", []string{})

	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true,"num":19}`, id)), nil
	}
	out, err := Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(`{
		"req": "REQ-3",
		"title": "Fix the event order",
		"plan": "Order by since.",
		"assignee": "Claude Code",
		"reviewer": "Codex",
		"fixes": "T-12"
	}`))
	secMustEq(t, err, nil)
	secMustEq(t, out, addTaskReply{Task: "T-19"})
	cmd1 := home.requests[0].(proto.Cmd)
	secMustTrue(t, strings.Contains(cmd1.Env.Payload, `"after":[]`), cmd1.Env.Payload)
	secMustTrue(t, strings.Contains(cmd1.Env.Payload, `"foundation":false`), cmd1.Env.Payload)
	secMustTrue(t, !strings.Contains(cmd1.Env.Payload, `"accept"`), cmd1.Env.Payload)
	ta1 := secOpenCmd[proto.TaskAdd](t, h, cmd1)
	secMustEq(t, ta1.Op, "add")
	secMustTrue(t, ta1.ID != "" && ta1.ID != ta1.Nonce, "expected fresh task id distinct from nonce")
	secMustEq(t, ta1.Req, proto.ID(req3ID))
	secMustEq(t, ta1.Assignee, proto.ID(secClaudeID))
	secMustEq(t, ta1.Reviewer, proto.ID(secCodexID))
	secMustEq(t, ta1.After, []proto.ID{})
	secMustEq(t, ta1.Foundation, false)
	secMustEq(t, ta1.Accept, proto.True(false))
	secMustEq(t, ta1.Fixes, proto.ID(secTask12ID))

	// With after, foundation, and accept true.
	home.requests = nil
	_, err = Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(`{
		"req": "REQ-3",
		"title": "Accept whole",
		"plan": "Check all criteria.",
		"assignee": "Codex",
		"reviewer": "Claude Code",
		"after": ["T-2"],
		"foundation": true,
		"accept": true
	}`))
	secMustEq(t, err, nil)
	ta2 := secOpenCmd[proto.TaskAdd](t, h, home.requests[0])
	secMustEq(t, ta2.After, []proto.ID{secTask2ID})
	secMustEq(t, ta2.Foundation, true)
	secMustEq(t, ta2.Accept, proto.True(true))
	secMustEq(t, ta2.Fixes, proto.ID(""))

	// Refusals: bad_request, secret, not_found, home error.
	home.requests = nil
	for _, tc := range []struct {
		raw  string
		code string
	}{
		{`{`, "bad_request"},
		{`{"req":"REQ-3"}`, "bad_request"},
		{fmt.Sprintf(`{"req":"REQ-3","title":%q,"plan":"P","assignee":"Claude Code","reviewer":"Codex"}`, secTestToken), "secret"},
		{fmt.Sprintf(`{"req":"REQ-3","title":"T","plan":%q,"assignee":"Claude Code","reviewer":"Codex"}`, secTestToken), "secret"},
		{`{"req":"REQ-99","title":"T","plan":"P","assignee":"Claude Code","reviewer":"Codex"}`, "not_found"},
		{`{"req":"REQ-3","title":"T","plan":"P","assignee":"Secretary","reviewer":"Codex"}`, "not_found"},
		{`{"req":"REQ-3","title":"T","plan":"P","assignee":"Claude Code","reviewer":"owner"}`, "not_found"},
		{`{"req":"REQ-3","title":"T","plan":"P","assignee":"Claude Code","reviewer":"Codex","after":["T-99"]}`, "not_found"},
		{`{"req":"REQ-3","title":"T","plan":"P","assignee":"Claude Code","reviewer":"Codex","fixes":"T-99"}`, "not_found"},
	} {
		_, err := Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(tc.raw))
		seamCode(t, err, tc.code)
	}
	secMustEq(t, len(home.requests), 0)

	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"err":{"code":"limit","msg":"post a brief"}}`, id)), nil
	}
	_, err = Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(`{"req":"REQ-3","title":"T","plan":"P","assignee":"Claude Code","reviewer":"Codex"}`))
	seamCode(t, err, "limit")
}

func TestArchiveRequirementToolAndRefusals(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	const req3ID = "w_e99TfEZyQ5LEQo5H4EwQ"
	const entry825ID = "4YuzcPL24dPeYI3-P46eQA"
	secPutReqRow(h, req3ID, 3, "Connection path", "accepted", []string{})
	secPutBoardRow(h, entry825ID, 825, req3ID, "agreement", "Keep me")

	out, err := Tools["archive_requirement"].Call(t.Context(), h, c, json.RawMessage(`{"req":"REQ-3","keep":["E-825"]}`))
	secMustEq(t, err, nil)
	secMustEq(t, out, secOKReply{OK: true})
	arch1 := secOpenCmd[proto.ReqArchive](t, h, home.requests[0])
	secMustEq(t, arch1.Op, "archive")
	secMustEq(t, arch1.ID, proto.ID(req3ID))
	secMustEq(t, arch1.Keep, []proto.ID{entry825ID})

	// Empty keep list sends "keep":[] and succeeds.
	home.requests = nil
	out2, err := Tools["archive_requirement"].Call(t.Context(), h, c, json.RawMessage(`{"req":"REQ-3","keep":[]}`))
	secMustEq(t, err, nil)
	secMustEq(t, out2, secOKReply{OK: true})
	secMustTrue(t, strings.Contains(home.requests[0].(proto.Cmd).Env.Payload, `"keep":[]`), home.requests[0].(proto.Cmd).Env.Payload)

	// Refusals: bad_request, unknown req, unknown keep entry, home error.
	home.requests = nil
	for _, tc := range []struct {
		raw  string
		code string
	}{
		{`{`, "bad_request"},
		{`{"req":"REQ-3"}`, "bad_request"},
		{`{"req":"REQ-3","keep":null}`, "bad_request"},
		{`{"req":"REQ-99","keep":[]}`, "not_found"},
		{`{"req":"REQ-3","keep":["E-999"]}`, "not_found"},
	} {
		_, err := Tools["archive_requirement"].Call(t.Context(), h, c, json.RawMessage(tc.raw))
		seamCode(t, err, tc.code)
	}
	secMustEq(t, len(home.requests), 0)

	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"err":{"code":"conflict","msg":"open task"}}`, id)), nil
	}
	_, err = Tools["archive_requirement"].Call(t.Context(), h, c, json.RawMessage(`{"req":"REQ-3","keep":[]}`))
	seamCode(t, err, "conflict")
}

func secOneLineCases() []string {
	return []string{"two\nlines", "two\rlines", strings.Repeat("é", 201)}
}

// offer_meeting sends the recommendation as given and refuses a reason of
// more than one line or of more than 200 code points (contracts/board.md 8.2).
func TestOfferMeetingReasonIsOneLine(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	call := func(reason string) error {
		raw := fmt.Sprintf(`{"title":"T","topic":"T","attendees":["Codex"],"requester":"owner","recommend":"skip","reason":%q}`, reason)
		_, err := Tools["offer_meeting"].Call(t.Context(), h, c, json.RawMessage(raw))
		return err
	}
	for _, bad := range secOneLineCases() {
		seamCode(t, call(bad), "bad_request")
	}
	seamCode(t, call(secTestToken), "secret")
	secMustEq(t, len(home.requests), 0)
	err := call(strings.Repeat("é", 201))
	secMustEq(t, err.Error(), "bad_request: reason must be one line of at most 200 characters (it has 201)")
	secMustEq(t, call(strings.Repeat("é", 200)), nil)
	got := secOpenCmd[proto.Post[proto.MeetingSigned]](t, h, home.requests[0])
	secMustEq(t, []string{got.Body.Recommend, got.Body.Reason}, []string{"skip", strings.Repeat("é", 200)})
}

// add_task sends model, effort, check and why as given, "" left out.
func TestAddTaskSendsTheSecretarysChoice(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	secPutReqRow(h, "w_e99TfEZyQ5LEQo5H4EwQ", 3, "Connection path", "working", []string{})
	base := `"req":"REQ-3","title":"T","plan":"P","assignee":"Claude Code","reviewer":"Codex"`
	_, err := Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(`{`+base+`,"model":"gpt-5.4","effort":"high","check":"test","why":"Protocol work."}`))
	secMustEq(t, err, nil)
	ta := secOpenCmd[proto.TaskAdd](t, h, home.requests[0])
	secMustEq(t, []string{ta.Model, ta.Effort, ta.Check, ta.Why}, []string{"gpt-5.4", "high", "test", "Protocol work."})
	_, err = Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(`{`+base+`,"model":"","effort":"","check":"","why":"Small."}`))
	secMustEq(t, err, nil)
	payload := home.requests[1].(proto.Cmd).Env.Payload
	for _, key := range []string{`"model"`, `"effort"`, `"check"`} {
		secMustTrue(t, !strings.Contains(payload, key), payload)
	}
	home.requests = nil
	for _, bad := range secOneLineCases() {
		_, err := Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(fmt.Sprintf(`{%s,"why":%q}`, base, bad)))
		seamCode(t, err, "bad_request")
	}
	_, err = Tools["add_task"].Call(t.Context(), h, c, json.RawMessage(fmt.Sprintf(`{%s,"why":%q}`, base, secTestToken)))
	seamCode(t, err, "secret")
	secMustEq(t, len(home.requests), 0)
}

// propose_brief carries each task's choice and the lookup: at is the given
// day at 00:00 UTC, or the command's ts (contracts/board.md 8.3).
func TestProposeBriefChoiceAndLookup(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	call := func(lookup string) (proto.Post[proto.BriefBody], error) {
		raw := `{"title":"B","goal":"G","criteria":["C"],"scope_in":[],"scope_out":[],"requester":"owner",
			"tasks":[{"title":"T","assignee":"Claude Code","reviewer":"Codex","model":"gpt-5.4","effort":"high","check":"browser","why":"A view."}]` + lookup + `}`
		home.requests = nil
		_, err := Tools["propose_brief"].Call(t.Context(), h, c, json.RawMessage(raw))
		if err != nil {
			return proto.Post[proto.BriefBody]{}, err
		}
		return secOpenCmd[proto.Post[proto.BriefBody]](t, h, home.requests[0]), nil
	}
	post, err := call("")
	secMustEq(t, err, nil)
	task := post.Body.Tasks[0]
	secMustEq(t, []string{task.Model, task.Effort, task.Check, task.Why}, []string{"gpt-5.4", "high", "browser", "A view."})
	secMustEq(t, post.Body.Lookup, (*proto.BriefLookup)(nil))
	for lookup, want := range map[string]proto.BriefLookup{
		`,"lookup":{"online":false}`:                    {},
		`,"lookup":{"online":true,"date":"2026-12-03"}`: {Online: true, At: 1796256000000},
	} {
		post, err := call(lookup)
		secMustEq(t, err, nil)
		secMustEq(t, *post.Body.Lookup, want)
	}
	post, err = call(`,"lookup":{"online":true}`)
	secMustEq(t, err, nil)
	secMustEq(t, *post.Body.Lookup, proto.BriefLookup{Online: true, At: post.Timestamp})
	for _, lookup := range []string{`,"lookup":{"online":false,"date":"2026-12-03"}`, `,"lookup":{"online":true,"date":"2026-12-3"}`} {
		_, err := call(lookup)
		seamCode(t, err, "bad_request")
		secMustEq(t, len(home.requests), 0)
	}
	_, err = call(`,"lookup":{"online":true,"date":"03.12.2026"}`)
	secMustEq(t, err.Error(), `bad_request: lookup.date "03.12.2026" is not YYYY-MM-DD`)
	h.Rows.Put(secGroupID, "member", secCodexID, stdjsonRaw(`{"r":"member","id":"`+secCodexID+`","seq":40,"gone":true}`))
	_, err = call(`,"lookup":{"online":false,"date":"2026-12-03"}`)
	seamCode(t, err, "conflict")
}

func TestProposeBriefWhyIsCheckedForSecrets(t *testing.T) {
	h, home := newSecFixture(t)
	raw := fmt.Sprintf(`{"title":"B","goal":"G","criteria":["C"],"scope_in":[],"scope_out":[],"requester":"owner","tasks":[{"title":"T","assignee":"Claude Code","reviewer":"Codex","why":%q}]}`, secTestToken)
	_, err := Tools["propose_brief"].Call(t.Context(), h, secSecretaryCaller(""), json.RawMessage(raw))
	seamCode(t, err, "secret")
	secMustEq(t, len(home.requests), 0)
}

const secCardID = "hq411Ypqo7V0LflO-dcWIg"

func secPutDecision(h *Host, id, kind string, options []proto.DecisionOption) {
	secPutJSON(h, "msg", id, proto.MessageRow[proto.DecisionBody, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: id, Seq: 50}, Pos: 50, Group: secGroupID, Main: true, By: secClaudeID, Kind: kind,
		Timestamp: seamStart, Text: "Choose.", Mentions: []string{},
		Body:  proto.DecisionBody{Question: "Where?", Options: options, To: []string{secOwnerUID}},
		State: &proto.CardState{Status: "asked"},
	})
}

// answer_decision settles an asked card with choice and refers it without,
// the opinion being the text of the act (contracts/mcp-tools.md section 2).
func TestAnswerDecisionSettlesOrRefers(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	secPutDecision(h, secCardID, "decision", []proto.DecisionOption{{ID: "A", Label: "Header", Effect: "Visible."}, {ID: "B", Label: "Indicator", Effect: "Quiet."}})
	out, err := Tools["answer_decision"].Call(t.Context(), h, c, json.RawMessage(`{"decision":"`+secCardID+`","opinion":"The header is where people look.","choice":"A"}`))
	secMustEq(t, err, nil)
	secMustEq(t, out, answerDecisionReply{Status: "decided"})
	act := secOpenCmd[proto.Act](t, h, home.requests[0])
	secMustEq(t, act, proto.Act{
		HomeCommand: proto.HomeCommand{Type: "act", Nonce: act.Nonce, Timestamp: seamStart, Group: secGroupID, As: secSecID},
		Msg:         secCardID, Action: "settle", Arg: "A", Text: "The header is where people look.",
	})
	out, err = Tools["answer_decision"].Call(t.Context(), h, c, json.RawMessage(`{"decision":"`+secCardID+`","opinion":"I would take B."}`))
	secMustEq(t, err, nil)
	secMustEq(t, out, answerDecisionReply{Status: "pending"})
	act = secOpenCmd[proto.Act](t, h, home.requests[1])
	secMustEq(t, []string{act.Action, act.Arg, act.Text}, []string{"refer", "", "I would take B."})
	payload := home.requests[1].(proto.Cmd).Env.Payload
	secMustTrue(t, !strings.Contains(payload, `"arg"`), payload)
	home.onReq = func(id int64, _ any) (json.RawMessage, error) {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"err":{"code":"conflict","msg":"the card is pending"}}`, id)), nil
	}
	_, err = Tools["answer_decision"].Call(t.Context(), h, c, json.RawMessage(`{"decision":"`+secCardID+`","opinion":"Late."}`))
	secMustEq(t, err.Error(), "conflict: the card is pending")
}

func TestAnswerDecisionRefusals(t *testing.T) {
	h, home := newSecFixture(t)
	c := secSecretaryCaller("")
	const noOptions = "Ka5LviRG2Vx9E7IYkwi2iw"
	const textMsg = "d52sXh5I3HXbau1VOk_aww"
	secPutDecision(h, secCardID, "decision", []proto.DecisionOption{{ID: "A", Label: "Header", Effect: "Visible."}, {ID: "B", Label: "Indicator", Effect: "Quiet."}})
	secPutDecision(h, noOptions, "decision", []proto.DecisionOption{})
	secPutDecision(h, textMsg, "question", nil)
	at512 := strings.Repeat("a", maxOpinionJSONBytes-2)
	for _, tc := range []struct{ raw, want string }{
		{`{`, "bad_request: invalid tool arguments"},
		{`{"decision":"` + secCardID + `","opinion":""}`, "bad_request: answer_decision requires an opinion"},
		{`{"decision":"` + secCardID + `","opinion":"` + at512 + `a"}`, "bad_request: opinion is 513 bytes as JSON text; the limit is 512"},
		{`{"decision":"` + secCardID + `","opinion":"` + secTestToken + `"}`, "secret"},
		{`{"decision":"` + secTask12ID + `","opinion":"x"}`, `not_found: unknown decision card "` + secTask12ID + `"`},
		{`{"decision":"` + textMsg + `","opinion":"x"}`, `not_found: unknown decision card "` + textMsg + `"`},
		{`{"decision":"` + secCardID + `","opinion":"x","choice":"C"}`, `bad_request: choice "C" is no option of the card (options: A, B)`},
		{`{"decision":"` + noOptions + `","opinion":"x","choice":"A"}`, `bad_request: choice "A" is no option of the card (options: none)`},
	} {
		_, err := Tools["answer_decision"].Call(t.Context(), h, c, json.RawMessage(tc.raw))
		secMustTrue(t, err != nil && strings.HasPrefix(err.Error(), tc.want), fmt.Sprint(tc.raw, " -> ", err))
	}
	secMustEq(t, len(home.requests), 0)
	_, err := Tools["answer_decision"].Call(t.Context(), h, c, json.RawMessage(`{"decision":"`+secCardID+`","opinion":"`+at512+`"}`))
	secMustEq(t, err, nil)
}
