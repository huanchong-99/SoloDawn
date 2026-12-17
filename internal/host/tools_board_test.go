package host

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func tbID(tag string) string {
	const pad = "_____________________"
	return (tag + pad)[:21] + "A"
}

var (
	tbGroupID = "rZNvy-1jH6Z-BcPqA5U5BQ"
	tbReq1ID  = "q_e99TfEZyQ5LEQo5H4EwQ"
	tbReq3ID  = "w_e99TfEZyQ5LEQo5H4EwQ"
	tbTask11  = tbID("t11")
	tbTask12  = tbID("t12")
	tbTask13  = tbID("t13")
	tbTask15  = tbID("t15")
	tbSecID   = "qBSFMsr2hHYKOMblEA_kdA"
	tbAtlasID = "1PC8WineBrUQ-apCjx7tug"
	tbBirchID = "LXCZmuGAXkvO-bSrOkuCfw"
	tbAlexID  = "4xq2Q8RPeg7IJLWdEZTWDQ"
	tbAlexUsr = "userAlex0000000000000A"
	tbCardID  = tbID("decCard")
	tbBD640   = tbID("bd640")
	tbBD700   = tbID("bd700")
	tbBD812   = tbID("bd812")
	tbBD825   = tbID("bd825")
	tbBDArch1 = tbID("bdArch1")
	tbBDArch2 = tbID("bdArch2")
)

type tbHomeStep struct {
	reply   string
	wireErr *proto.WireError
	err     error
	onSend  func(h *Host, req any)
}

type tbScriptHome struct {
	done  chan struct{}
	h     *Host
	asked []any
	steps []tbHomeStep
}

func newTBHome(h *Host, steps ...tbHomeStep) *tbScriptHome {
	return &tbScriptHome{done: make(chan struct{}), h: h, steps: steps}
}

func (f *tbScriptHome) Send(any) error               { return nil }
func (f *tbScriptHome) Path() string                 { return "local" }
func (f *tbScriptHome) PathChanged() <-chan struct{} { return nil }
func (f *tbScriptHome) Done() <-chan struct{}        { return f.done }

func (f *tbScriptHome) Request(_ context.Context, build func(int64) any) (json.RawMessage, error) {
	idx := len(f.asked)
	id := int64(idx + 1)
	req := build(id)
	f.asked = append(f.asked, req)
	if idx < len(f.steps) {
		step := f.steps[idx]
		if step.onSend != nil {
			step.onSend(f.h, req)
		}
		if step.err != nil {
			return nil, step.err
		}
		if step.wireErr != nil {
			raw, _ := json.Marshal(proto.ErrorResponse{Re: id, Err: *step.wireErr})
			return raw, nil
		}
		if step.reply != "" {
			return json.RawMessage(step.reply), nil
		}
	}
	return json.RawMessage(`{"re":` + strconv.FormatInt(id, 10) + `,"ok":true}`), nil
}

func tbPutRow(t *testing.T, h *Host, r, id string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	h.Rows.Put(tbGroupID, r, id, raw)
}

func seedTBGroup(t *testing.T, h *Host) {
	t.Helper()
	tbPutRow(t, h, "group", tbGroupID, proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: tbGroupID, Seq: 1},
		Name:      "Team", Home: "home-device", Secretary: tbSecID,
		Limits:  proto.Limits{Rounds: 10, WakesPerHour: 20, TurnMinutes: 60, Failures: 3, AskDepth: 4, AskWaitS: 45, ApprovalWaitS: 600, IdleNoticeMinutes: 30},
		Created: 1, Reqs: 3,
	})
	seedTBMembers(t, h)
	seedTBReqsAndTasks(t, h)
	seedTBBoardEntries(t, h)
}

func seedTBMembers(t *testing.T, h *Host) {
	t.Helper()
	tbPutRow(t, h, "member", tbAlexID, proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: tbAlexID, Seq: 2}, Group: tbGroupID, Kind: "human", User: tbAlexUsr, Name: "Alex", LastSeen: 1},
		Role:      "owner", Online: true,
	})
	tbPutRow(t, h, "member", tbSecID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: tbSecID, Seq: 3}, Group: tbGroupID, Kind: "ai", User: tbAlexUsr, Name: "Secretary", LastSeen: 1},
		CLI:       "claude", Host: "h1", HostName: "mac", Workspace: "/sec", Secretary: true, Allow: []string{}, Approvers: []string{tbAlexUsr}, State: "waiting", Path: "local",
	})
	tbPutRow(t, h, "member", tbAtlasID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: tbAtlasID, Seq: 4}, Group: tbGroupID, Kind: "ai", User: tbAlexUsr, Name: "Atlas", LastSeen: 1},
		CLI:       "claude", Host: "h1", HostName: "mac", Workspace: "/a", Allow: []string{}, Approvers: []string{tbAlexUsr}, State: "working", Task: tbTask12, Path: "local",
	})
	tbPutRow(t, h, "member", tbBirchID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: tbBirchID, Seq: 5}, Group: tbGroupID, Kind: "ai", User: tbAlexUsr, Name: "Birch", LastSeen: 1},
		CLI:       "codex", Host: "h1", HostName: "mac", Workspace: "/b", Allow: []string{}, Approvers: []string{tbAlexUsr}, State: "waiting", Path: "local",
	})
}

func seedTBReqsAndTasks(t *testing.T, h *Host) {
	t.Helper()
	arch := int64(900)
	tbPutRow(t, h, "req", tbReq1ID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: tbReq1ID, Seq: 6},
		Pos:       10, Group: tbGroupID, Num: 1, Title: "Archived req", Stage: "archived", Requester: tbAlexID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1, Archived: &arch,
	})
	tbPutRow(t, h, "req", tbReq3ID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: tbReq3ID, Seq: 7},
		Pos:       20, Group: tbGroupID, Num: 3, Title: "Show the connection path", Stage: "working", Requester: tbAlexID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1,
	})
	tbPutRow(t, h, "task", tbTask11, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: tbTask11, Seq: 8},
		Group:     tbGroupID, Num: 11, Title: "Proto: the path event", Origin: "brief", Brief: "b1", State: "done",
		Assignee: tbAtlasID, Depends: []string{},
		Stats: proto.TaskStats{Started: 1}, Created: 1, Req: tbReq3ID, Branch: "t11-proto", Commit: "9f2c1ab",
	})
	tbPutRow(t, h, "task", tbTask12, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: tbTask12, Seq: 9},
		Group:     tbGroupID, Num: 12, Title: "Node: report path changes", Origin: "brief", Brief: "b1", State: "active",
		Assignee: tbAtlasID, Depends: []string{}, Stats: proto.TaskStats{Started: 1}, Created: 1, Req: tbReq3ID,
	})
	tbPutRow(t, h, "task", tbTask13, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: tbTask13, Seq: 10},
		Group:     tbGroupID, Num: 13, Title: "Web: indicator", Origin: "brief", Brief: "b1", State: "queued",
		Assignee: tbBirchID, Depends: []string{tbTask12}, Wait: &proto.TaskWait{Kind: "depends", Since: 1},
		Stats: proto.TaskStats{Started: 1}, Created: 1, Req: tbReq3ID,
	})
	tbPutRow(t, h, "task", tbTask15, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: tbTask15, Seq: 11},
		Group:     tbGroupID, Num: 15, Title: "General task", Origin: "direct", State: "active",
		Assignee: tbAtlasID, Depends: []string{}, Stats: proto.TaskStats{Started: 1}, Created: 1,
	})
}

func seedTBBoardEntries(t *testing.T, h *Host) {
	t.Helper()
	tbPutRow(t, h, "board", tbBD640, proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: tbBD640, Seq: 12},
		Pos:       640, Group: tbGroupID, Req: tbReq3ID, Kind: "question", Status: "open", Rev: 1,
		Text: "Which fields?", By: tbBirchID, Timestamp: 1, Ed: tbBirchID, At: 1, Refs: []string{}, To: []string{tbAtlasID}, Task: tbTask13,
	})
	tbPutRow(t, h, "board", tbBD700, proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: tbBD700, Seq: 13},
		Pos:       700, Group: tbGroupID, Req: tbReq3ID, Kind: "question", Status: "closed", Rev: 2,
		Text: "Old question", By: tbBirchID, Timestamp: 1, Ed: "system", At: 2, Refs: []string{}, To: []string{}, Why: "answered",
	})
	tbPutRow(t, h, "board", tbBD812, proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: tbBD812, Seq: 14},
		Pos:       812, Group: tbGroupID, Req: tbReq3ID, Kind: "claim", Status: "open", Rev: 1,
		Text: "Emit a path event on every switch.", By: tbAtlasID, Timestamp: 1, Ed: tbAtlasID, At: 1, Refs: []string{}, To: []string{}, Task: tbTask12, What: "internal/conn/switch.go",
	})
	tbPutRow(t, h, "board", tbBD825, proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: tbBD825, Seq: 15},
		Pos:       825, Group: tbGroupID, Req: tbReq3ID, Kind: "agreement", Status: "open", Rev: 1,
		Text: "Use path, rtt_ms.", By: tbAtlasID, Timestamp: 1, Ed: tbAlexID, At: 2, Refs: []string{}, To: []string{tbAtlasID, tbBirchID}, OK: &proto.BoardApproval{By: tbAlexID, At: 2},
	})
}

func tbCaller(kind Kind, member, task string, sec, ext bool) Caller {
	return Caller{
		Session: Session{
			SessionKey: SessionKey{Group: tbGroupID, Member: member, Task: task},
			Kind:       kind,
			Home:       "home-device",
			Name:       "Caller",
			Secretary:  sec,
		},
		Level:    2,
		External: ext,
	}
}

func tbCheckGolden(t *testing.T, list proto.ToolList, name string, caller Caller) {
	t.Helper()
	reg, ok := Tools[name]
	assertEqual(t, ok && reg.Description != "" && reg.Call != nil, true)
	golden := findGoldenTool(t, list, name)
	goldenRaw, _ := json.Marshal(golden.InputSchema)
	projected := schemaForCaller(name, caller, reg.Schema)
	assertEqual(t, decodeJSONValue(t, projected), decodeJSONValue(t, goldenRaw))
	sdec := json.NewDecoder(bytes.NewReader(projected))
	sdec.DisallowUnknownFields()
	var parsed proto.ToolInput
	if err := sdec.Decode(&parsed); err != nil {
		t.Fatalf("%s schema decode: %v", name, err)
	}
	assertEqual(t, parsed, golden.InputSchema)
}

func TestBoardToolsSchemasAndVisibility(t *testing.T) {
	lists := loadGoldenToolLists(t)
	cases := []struct {
		name   string
		caller Caller
		list   proto.ToolList
		has    []string
		absent []string
	}{
		{"secretary", tbCaller(GroupSession, tbSecID, "", true, false), lists.Secretary, []string{"board_put", "board_read", "meeting_pass"}, nil},
		{"group", tbCaller(GroupSession, tbAtlasID, "", false, false), lists.Group, []string{"board_put", "board_read", "meeting_pass"}, nil},
		{"task", tbCaller(TaskSession, tbAtlasID, tbTask12, false, false), lists.Task, []string{"board_put", "board_read"}, []string{"meeting_pass"}},
		{"external", tbCaller(GroupSession, tbAtlasID, "", false, true), lists.External, []string{"board_put", "board_read", "meeting_pass"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			listed := ToolsFor(tc.caller)
			for _, name := range tc.has {
				if _, ok := listed[name]; !ok {
					t.Fatalf("%s missing tool %s", tc.name, name)
				}
				tbCheckGolden(t, tc.list, name, tc.caller)
			}
			for _, name := range tc.absent {
				if _, ok := listed[name]; ok {
					t.Fatalf("%s unexpectedly listed %s", tc.name, name)
				}
			}
		})
	}
}

func TestBoardPutNewChangeAndWaiting(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	seedTBGroup(t, h)

	pushPutRow := func(pos int64, status, waitID string) func(*Host, any) {
		return func(h *Host, req any) {
			p := mustDecodeCmd[proto.BoardPut](t, req, "/task", "/what", "/card")
			row := proto.BoardRow{
				RowHeader: proto.RowHeader{Type: "board", ID: string(p.ID), Seq: 50 + pos},
				Pos:       pos, Group: tbGroupID, Req: string(p.Req), Kind: p.Kind, Status: status, Rev: 1,
				Text: p.Text, By: string(p.As), Timestamp: 1, Ed: string(p.As), At: 1,
				Refs: []string{}, To: []string{}, Task: string(p.Task), What: p.What, Wait: waitID,
			}
			tbPutRow(t, h, "board", row.ID, row)
		}
	}

	home := newTBHome(h,
		tbHomeStep{onSend: pushPutRow(850, "open", "")},
		tbHomeStep{onSend: pushPutRow(851, "waiting", tbBD812)},
		tbHomeStep{onSend: pushPutRow(852, "waiting", tbID("missingWait"))},
		tbHomeStep{onSend: pushPutRow(853, "open", "")},
		tbHomeStep{onSend: pushPutRow(854, "open", "")},
		tbHomeStep{onSend: pushPutRow(812, "closed", "")},
		tbHomeStep{onSend: pushPutRow(855, "open", "")},
		tbHomeStep{},
	)
	h.Attach("home-device", home)

	taskC := tbCaller(TaskSession, tbAtlasID, tbTask12, false, false)
	birchC := tbCaller(TaskSession, tbBirchID, tbTask12, false, false)
	genC := tbCaller(TaskSession, tbAtlasID, tbTask15, false, false)
	grpC := tbCaller(GroupSession, tbAtlasID, "", false, false)

	resOpen := mustCallTalk[boardPutResult](t, h, taskC, "board_put", `{"kind":"claim","what":"a.go","text":"Mine."}`)
	assertEqual(t, resOpen, boardPutResult{Entry: "E-850", Rev: 1, Status: "open"})
	cmd0 := mustDecodeCmd[proto.BoardPut](t, home.asked[0], "/card")
	assertEqual(t, string(cmd0.Req), tbReq3ID)
	assertEqual(t, string(cmd0.Task), tbTask12)

	resWait := mustCallTalk[boardPutResult](t, h, birchC, "board_put", `{"kind":"claim","what":"b.go","text":"Wait.","card":"`+tbCardID+`"}`)
	assertEqual(t, resWait, boardPutResult{Entry: "E-851", Rev: 1, Status: "waiting", Holder: "Atlas"})

	resMissingHolder := mustCallTalk[boardPutResult](t, h, genC, "board_put", `{"kind":"claim","what":"c.go","text":"Gen."}`)
	assertEqual(t, resMissingHolder, boardPutResult{Entry: "E-852", Rev: 1, Status: "waiting"})
	cmd2 := mustDecodeCmd[proto.BoardPut](t, home.asked[2], "/card")
	assertEqual(t, string(cmd2.Req), tbGroupID)

	resRefs := mustCallTalk[boardPutResult](t, h, taskC, "board_put", `{"kind":"blocked","text":"Wait","refs":["E-640","T-13"]}`)
	assertEqual(t, resRefs.Entry, "E-853")
	cmd3 := mustDecodeCmd[proto.BoardPut](t, home.asked[3], "/what", "/card")
	assertEqual(t, cmd3.Refs, []proto.ID{proto.ID(tbBD640), proto.ID(tbTask13)})

	resGrp := mustCallTalk[boardPutResult](t, h, grpC, "board_put", `{"req":"REQ-3","kind":"question","text":"Ask?","to":["Birch"]}`)
	assertEqual(t, resGrp.Entry, "E-854")
	cmd4 := mustDecodeCmd[proto.BoardPut](t, home.asked[4], "/task", "/what", "/card")
	assertEqual(t, string(cmd4.Task), "")
	assertEqual(t, cmd4.To, []proto.ID{proto.ID(tbBirchID)})

	resClose := mustCallTalk[boardPutResult](t, h, taskC, "board_put", `{"entry":"E-812","status":"closed","text":"Switch events wired."}`)
	assertEqual(t, resClose, boardPutResult{Entry: "E-812", Rev: 1, Status: "closed"})
	cmd5 := mustDecodeCmd[proto.BoardPut](t, home.asked[5], "/card")
	assertEqual(t, []string{string(cmd5.ID), cmd5.Kind, cmd5.Text, cmd5.What, cmd5.Status}, []string{tbBD812, "claim", "Switch events wired.", "internal/conn/switch.go", "closed"})

	mustCallTalk[boardPutResult](t, h, grpC, "board_put", `{"req":"General","entry":"E-640","text":"Updated"}`)
	cmd6 := mustDecodeCmd[proto.BoardPut](t, home.asked[6], "/what", "/card")
	assertEqual(t, []string{string(cmd6.Req), cmd6.Kind, string(cmd6.Task), cmd6.Text, cmd6.Status}, []string{tbReq3ID, "question", tbTask13, "Updated", "open"})
	assertEqual(t, len(cmd6.Refs), 0)
	assertEqual(t, cmd6.To, []proto.ID{proto.ID(tbAtlasID)})

	// Home fails to push row after command.
	_, err := Tools["board_put"].Call(t.Context(), h, taskC, json.RawMessage(`{"kind":"decision","text":"No push"}`))
	assertErrorCode(t, err, "not_found")
}

func TestBoardPutValidationAndErrors(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	seedTBGroup(t, h)
	home := newTBHome(h, tbHomeStep{wireErr: &proto.WireError{Code: "limit", Message: "too many entries"}})
	h.Attach("home-device", home)

	taskC := tbCaller(TaskSession, tbAtlasID, tbTask12, false, false)
	grpC := tbCaller(GroupSession, tbAtlasID, "", false, false)
	badTaskC := tbCaller(TaskSession, tbAtlasID, tbID("missingTask"), false, false)

	noReqTaskID := tbID("tNoReq")
	missingReqTask := tbCaller(TaskSession, tbAtlasID, noReqTaskID, false, false)
	tbPutRow(t, h, "task", noReqTaskID, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: noReqTaskID, Seq: 99},
		Group:     tbGroupID, Num: 99, Title: "Missing req", Origin: "brief", Brief: "b", State: "active",
		Assignee: tbAtlasID, Depends: []string{}, Stats: proto.TaskStats{Started: 1}, Created: 1, Req: tbID("missingReq"),
	})

	badInputs := []struct {
		caller Caller
		args   string
		code   string
	}{
		{taskC, `[]`, "bad_request"},
		{taskC, `{"text":"sk-` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `"}`, "secret"},
		{taskC, `{"kind":"claim","text":"ok","what":"MODE=1\nAWS_SECRET_ACCESS_KEY=abc\nPORT=2"}`, "secret"},
		{grpC, `{"kind":"question","text":"no req"}`, "bad_request"},
		{taskC, `{"text":"missing kind and entry"}`, "bad_request"},
		{taskC, `{"kind":"question","text":"x","req":"REQ-99"}`, "not_found"},
		{badTaskC, `{"kind":"question","text":"x"}`, "not_found"},
		{missingReqTask, `{"kind":"question","text":"x"}`, "not_found"},
		{taskC, `{"entry":"E-999","status":"closed","text":"x"}`, "not_found"},
		{taskC, `{"entry":"E-812","to":["Nobody"],"text":"x"}`, "not_found"},
		{taskC, `{"kind":"blocked","text":"x","refs":["E-999"]}`, "not_found"},
		{taskC, `{"kind":"blocked","text":"x","refs":["T-999"]}`, "not_found"},
		{taskC, `{"kind":"blocked","text":"x","refs":["badref"]}`, "not_found"},
		{taskC, `{"kind":"question","text":"x","to":["Nobody"]}`, "not_found"},
		{taskC, `{"kind":"question","text":"x","to":["Alex"]}`, "not_found"},
	}
	for _, tc := range badInputs {
		t.Run(tc.args, func(t *testing.T) {
			_, err := Tools["board_put"].Call(t.Context(), h, tc.caller, json.RawMessage(tc.args))
			assertErrorCode(t, err, tc.code)
		})
	}
	assertEqual(t, len(home.asked), 0)

	// Home error propagates.
	_, err := Tools["board_put"].Call(t.Context(), h, taskC, json.RawMessage(`{"kind":"question","text":"x"}`))
	assertErrorCode(t, err, "limit")
}

func TestBoardPutChangeUsesEntryFieldsAndKeepsOmittedRefsTo(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	seedTBGroup(t, h)
	entryID := tbID("changeOnly")
	tbPutRow(t, h, "board", entryID, proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: entryID, Seq: 60},
		Pos:       901, Group: tbGroupID, Req: tbReq3ID, Kind: "agreement", Status: "waiting", Rev: 2,
		Text: "Old text", By: tbAtlasID, Timestamp: 1, Ed: tbAtlasID, At: 1,
		Refs: []string{tbBD640}, To: []string{tbBirchID}, Task: tbTask12, What: "internal/conn/switch.go",
		OK: &proto.BoardApproval{By: tbAlexID, At: 2, Card: tbCardID},
	})
	home := newTBHome(h,
		tbHomeStep{onSend: func(h *Host, req any) {
			p := mustDecodeCmd[proto.BoardPut](t, req, "/card")
			assertEqual(t, []string{string(p.ID), p.Kind, string(p.Req), string(p.Task), p.What, p.Status, p.Text}, []string{entryID, "agreement", tbReq3ID, tbTask12, "internal/conn/switch.go", "open", "New text"})
			assertEqual(t, p.Refs, []proto.ID{proto.ID(tbBD640)})
			assertEqual(t, p.To, []proto.ID{proto.ID(tbBirchID)})
			tbPutRow(t, h, "board", entryID, proto.BoardRow{
				RowHeader: proto.RowHeader{Type: "board", ID: entryID, Seq: 61},
				Pos:       901, Group: tbGroupID, Req: tbReq3ID, Kind: "agreement", Status: "open", Rev: 3,
				Text: "New text", By: tbAtlasID, Timestamp: 1, Ed: tbAtlasID, At: 2, Refs: []string{tbBD640}, To: []string{tbBirchID}, Task: tbTask12, What: "internal/conn/switch.go",
			})
		}},
		tbHomeStep{onSend: func(h *Host, req any) {
			p := mustDecodeCmd[proto.BoardPut](t, req, "/card")
			assertEqual(t, []string{p.Kind, string(p.Req), string(p.Task), p.What, p.Status, p.Text}, []string{"agreement", tbReq3ID, tbTask12, "internal/conn/switch.go", "closed", "Clear both"})
			assertEqual(t, p.Refs, []proto.ID{})
			assertEqual(t, p.To, []proto.ID{})
			tbPutRow(t, h, "board", entryID, proto.BoardRow{
				RowHeader: proto.RowHeader{Type: "board", ID: entryID, Seq: 62},
				Pos:       901, Group: tbGroupID, Req: tbReq3ID, Kind: "agreement", Status: "closed", Rev: 4,
				Text: "Clear both", By: tbAtlasID, Timestamp: 1, Ed: tbAtlasID, At: 3, Refs: []string{}, To: []string{}, Task: tbTask12, What: "internal/conn/switch.go",
			})
		}},
	)
	h.Attach("home-device", home)

	taskC := tbCaller(TaskSession, tbAtlasID, tbTask12, false, false)
	res := mustCallTalk[boardPutResult](t, h, taskC, "board_put", `{"entry":"E-901","kind":"question","req":"General","what":"other.go","text":"New text"}`)
	assertEqual(t, res, boardPutResult{Entry: "E-901", Rev: 3, Status: "open"})
	resClear := mustCallTalk[boardPutResult](t, h, taskC, "board_put", `{"entry":"E-901","refs":[],"to":[],"status":"closed","text":"Clear both"}`)
	assertEqual(t, resClear, boardPutResult{Entry: "E-901", Rev: 4, Status: "closed"})
}

func TestBoardReadLiveGeneralArchivedAndHistory(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	seedTBGroup(t, h)

	rev1, _ := json.Marshal(proto.RevRow{RowHeader: proto.RowHeader{Type: "rev", ID: tbBD812 + ":1", Seq: 30}, Pos: 30, Group: tbGroupID, Entry: tbBD812, Req: tbReq3ID, N: 1, Kind: "claim", Status: "open", Text: "v1", By: tbAtlasID, Timestamp: 100, Refs: []string{}, To: []string{}, What: "switch.go"})
	rev2, _ := json.Marshal(proto.RevRow{RowHeader: proto.RowHeader{Type: "rev", ID: tbBD812 + ":2", Seq: 31}, Pos: 31, Group: tbGroupID, Entry: tbBD812, Req: tbReq3ID, N: 2, Kind: "claim", Status: "closed", Text: "v2", By: "system", Timestamp: 200, Refs: []string{}, To: []string{}, What: "switch.go", Why: "released"})
	archBoard1, _ := json.Marshal(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: tbBDArch1, Seq: 40}, Pos: 101, Group: tbGroupID, Req: tbReq1ID, Kind: "agreement", Status: "open", Rev: 1, Text: "Arch 1", By: tbAtlasID, Timestamp: 1, Ed: tbAtlasID, At: 1, Refs: []string{}, To: []string{}})
	archBoard2, _ := json.Marshal(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: tbBDArch2, Seq: 41}, Pos: 100, Group: tbGroupID, Req: tbReq1ID, Kind: "decision", Status: "open", Rev: 1, Text: "Arch 2", By: tbBirchID, Timestamp: 1, Ed: tbBirchID, At: 1, Refs: []string{}, To: []string{}})

	pageJSON := func(re int64, more bool, rows ...json.RawMessage) string {
		if rows == nil {
			rows = []json.RawMessage{}
		}
		raw, _ := json.Marshal(proto.Fetched{Type: "fetched", Success: proto.Success{Re: re, OK: true}, Rows: rows, More: more})
		return string(raw)
	}

	home := newTBHome(h,
		tbHomeStep{reply: pageJSON(1, true, rev2)},
		tbHomeStep{reply: pageJSON(2, false, rev1)},
		tbHomeStep{reply: pageJSON(3, true, archBoard1)},
		tbHomeStep{reply: pageJSON(4, false, archBoard2)},
		tbHomeStep{reply: pageJSON(5, false, archBoard1)},
		tbHomeStep{reply: pageJSON(6, false, rev1)},
		tbHomeStep{reply: pageJSON(7, false)},
		tbHomeStep{wireErr: &proto.WireError{Code: "not_found", Message: "missing"}},
		tbHomeStep{wireErr: &proto.WireError{Code: "not_found", Message: "missing"}},
		tbHomeStep{wireErr: &proto.WireError{Code: "not_found", Message: "missing"}},
	)
	h.Attach("home-device", home)

	taskC := tbCaller(TaskSession, tbAtlasID, tbTask12, false, false)
	genC := tbCaller(TaskSession, tbAtlasID, tbTask15, false, false)
	grpC := tbCaller(GroupSession, tbSecID, "", true, false)

	// Open section.
	open := mustCallTalk[boardReadResult](t, h, taskC, "board_read", `{}`)
	assertEqual(t, open.Req, boardReadReq{ID: "REQ-3", Title: "Show the connection path", Stage: "working"})
	assertEqual(t, idsOfReadEntries(open.Entries), []string{"E-825", "E-640", "T-13", "T-12", "E-812", "T-11"})
	assertEqual(t, open.Entries[0].Approved, "Alex")
	assertNoNulls(t, []byte(marshalWire(open)))

	// Closed included.
	withClosed := mustCallTalk[boardReadResult](t, h, taskC, "board_read", `{"closed":true}`)
	assertEqual(t, idsOfReadEntries(withClosed.Entries), []string{"E-825", "E-640", "E-700", "T-13", "T-12", "E-812", "T-11"})

	// General via task and via General req row.
	genRes := mustCallTalk[boardReadResult](t, h, genC, "board_read", `{}`)
	assertEqual(t, genRes.Req, boardReadReq{ID: "General", Title: "General", Stage: "open"})
	assertEqual(t, idsOfReadEntries(genRes.Entries), []string{"T-15"})
	tbPutRow(t, h, "req", tbGroupID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: tbGroupID, Seq: 99},
		Pos:       5, Group: tbGroupID, Num: 0, Title: "General", Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}, Created: 1,
	})
	genRes2 := mustCallTalk[boardReadResult](t, h, grpC, "board_read", `{"req":"General"}`)
	assertEqual(t, genRes2.Req.ID, "General")

	// History across multiple pages, newest first.
	hist := mustCallTalk[boardEntryHistoryResult](t, h, taskC, "board_read", `{"entry":"E-812"}`)
	assertEqual(t, hist.Entry.ID, "E-812")
	assertEqual(t, len(hist.Versions), 2)
	assertEqual(t, []int{hist.Versions[0].Rev, hist.Versions[1].Rev}, []int{2, 1})
	assertEqual(t, []string{hist.Versions[0].By, hist.Versions[1].By}, []string{"system", "Atlas"})

	// Archived requirement section across pages.
	archRes := mustCallTalk[boardReadResult](t, h, grpC, "board_read", `{"req":"REQ-1"}`)
	assertEqual(t, archRes.Req.Stage, "archived")
	assertEqual(t, idsOfReadEntries(archRes.Entries), []string{"E-101", "E-100"})

	// History of an archived entry not in h.Rows.
	archHist := mustCallTalk[boardEntryHistoryResult](t, h, grpC, "board_read", `{"req":"REQ-1","entry":"E-101"}`)
	assertEqual(t, archHist.Entry.ID, "E-101")
	assertEqual(t, len(archHist.Versions), 1)

	// Missing entry on archived requirement.
	_, err := Tools["board_read"].Call(t.Context(), h, grpC, json.RawMessage(`{"req":"REQ-1","entry":"E-999"}`))
	assertErrorCode(t, err, "not_found")

	// Errors.
	for _, tc := range []struct {
		caller Caller
		args   string
		code   string
	}{
		{taskC, `[]`, "bad_request"},
		{grpC, `{}`, "bad_request"},
		{taskC, `{"req":"REQ-99"}`, "not_found"},
		{taskC, `{"entry":"E-999"}`, "not_found"},
		{taskC, `{"entry":"E-812"}`, "not_found"},
		{grpC, `{"req":"REQ-1"}`, "not_found"},
		{grpC, `{"req":"REQ-1","entry":"E-101"}`, "not_found"},
	} {
		_, callErr := Tools["board_read"].Call(t.Context(), h, tc.caller, json.RawMessage(tc.args))
		assertErrorCode(t, callErr, tc.code)
	}
}

// A task's id that board_read lists is taken wherever an entry is named:
// board_read answers the task as an entry, and board_put refuses it with a
// bad_request that says what a task is, not with "unknown entry".
func TestBoardToolsTakeTheTaskIDsBoardReadShows(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	seedTBGroup(t, h)
	home := newTBHome(h)
	h.Attach("home-device", home)
	taskC := tbCaller(TaskSession, tbAtlasID, tbTask12, false, false)
	grpC := tbCaller(GroupSession, tbSecID, "", true, false)

	section := mustCallTalk[boardReadResult](t, h, taskC, "board_read", `{}`)
	assertEqual(t, section.Entries[3].ID, "T-12")

	one := mustCallTalk[boardEntryHistoryResult](t, h, taskC, "board_read", `{"entry":"T-12"}`)
	assertEqual(t, one, boardEntryHistoryResult{Entry: section.Entries[3], Versions: []boardReadVersion{}})
	assertNoNulls(t, []byte(marshalWire(one)))
	archived := mustCallTalk[boardEntryHistoryResult](t, h, grpC, "board_read", `{"req":"REQ-1","entry":"T-13"}`)
	assertEqual(t, []string{archived.Entry.ID, archived.Entry.Kind, archived.Entry.Text}, []string{"T-13", "blocked", `T-13 "Web: indicator" · "Birch" · waits for T-12`})
	_, err := Tools["board_read"].Call(t.Context(), h, taskC, json.RawMessage(`{"entry":"T-99"}`))
	assertEqual(t, err.Error(), `not_found: unknown task "T-99" (valid: T-11, T-12, T-13, T-15)`)

	_, err = Tools["board_put"].Call(t.Context(), h, taskC, json.RawMessage(`{"entry":"T-12","status":"closed","text":"Done."}`))
	assertEqual(t, err.Error(), `bad_request: entry "T-12" is a task, not a written entry: a task changes only through the task tools (submit_task ends your own), and refs can name it; entry takes the E-… of a written entry`)
	assertEqual(t, len(home.asked), 0)
}

func TestMeetingPassToolAndErrors(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	seedTBGroup(t, h)
	home := newTBHome(h,
		tbHomeStep{},
		tbHomeStep{},
		tbHomeStep{wireErr: &proto.WireError{Code: "conflict", Message: "not your turn"}},
	)
	h.Attach("home-device", home)

	grpC := tbCaller(GroupSession, tbAtlasID, "", false, false)
	secC := tbCaller(GroupSession, tbSecID, "", true, false)

	res1 := mustCallTalk[secOKReply](t, h, grpC, "meeting_pass", `{"req":"REQ-3","ready":true}`)
	assertEqual(t, res1, secOKReply{OK: true})
	cmd1 := mustDecodeCmd[proto.ReqPass](t, home.asked[0])
	assertEqual(t, []any{cmd1.Op, string(cmd1.ID), cmd1.Ready, string(cmd1.As)}, []any{"pass", tbReq3ID, true, tbAtlasID})

	res2 := mustCallTalk[secOKReply](t, h, secC, "meeting_pass", `{"req":"REQ-3"}`)
	assertEqual(t, res2, secOKReply{OK: true})
	cmd2 := mustDecodeCmd[proto.ReqPass](t, home.asked[1])
	assertEqual(t, cmd2.Ready, false)

	for _, bad := range []struct {
		args string
		code string
	}{
		{`[]`, "bad_request"},
		{`{}`, "bad_request"},
		{`{"req":""}`, "not_found"},
		{`{"req":"REQ-99"}`, "not_found"},
		{`{"req":"REQ-3"}`, "conflict"},
	} {
		_, err := Tools["meeting_pass"].Call(t.Context(), h, grpC, json.RawMessage(bad.args))
		assertErrorCode(t, err, bad.code)
	}

	// External AI calling meeting_pass outside a group run gets conflict via MCP invokeTool.
	r := newExternalRig(t, false)
	r.putTask(proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: testTask1, Seq: 5}, Group: testGroup1, Num: 7, Title: "T", Origin: "brief", State: "active", Assignee: testAI1})
	composeExternalTurn(Turn{Kind: ItemsTurn, Thread: testTask1})
	r.pushExternalItem(proto.Item{Item: 5, Why: "assign", Task: testTask1})
	r.h.ExternalTake(testGroup1, testAI1)
	cs := connectExternalClient(t, startTestSocket(t, r.h), testAI1)
	gotErr := callToolErrorText(t, cs, &mcp.CallToolParams{Name: "meeting_pass", Arguments: map[string]any{"req": "REQ-3"}})
	assertEqual(t, gotErr, "conflict: meeting_pass needs a group run")
}

func idsOfReadEntries(entries []boardReadEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.ID
	}
	return out
}
