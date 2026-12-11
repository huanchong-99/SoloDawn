//go:build acceptance

package features

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["host_tools_sec"] = hostToolsSecSteps
}

type secScenarioHome struct {
	done      chan struct{}
	requests  []any
	cmds      []proto.Cmd
	onReq     func(id int64, cmd proto.Cmd) (json.RawMessage, error)
	groupID   string
	briefID   string
	ownerMID  string
	claudeMID string
	codexMID  string
	secMID    string
	req3ID    string
	req4ID    string
	entry640  string
	entry825  string
}

func (f *secScenarioHome) Send(any) error               { return nil }
func (f *secScenarioHome) Path() string                 { return "local" }
func (f *secScenarioHome) PathChanged() <-chan struct{} { return nil }
func (f *secScenarioHome) Done() <-chan struct{}        { return f.done }

func (f *secScenarioHome) Request(_ context.Context, build func(int64) any) (json.RawMessage, error) {
	id := int64(len(f.requests) + 1)
	req := build(id)
	f.requests = append(f.requests, req)
	if cmd, ok := req.(proto.Cmd); ok {
		f.cmds = append(f.cmds, cmd)
		if f.onReq != nil {
			return f.onReq(id, cmd)
		}
	}
	return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true}`, id)), nil
}

type secScenarioWorld struct {
	h           *host.Host
	home        *secScenarioHome
	secCaller   host.Caller
	tskCaller   host.Caller
	grpCaller   host.Caller
	out         any
	err         error
	ownerUID    string
	taskID      string
	lastPostID  string
	meetTitle   string
	meetTopic   string
	offeredCard string
	// rc.16: what the secretary recommends for the meeting, and why.
	meetRecommend string
	meetReason    string
}

func hostToolsSecSteps(sc *godog.ScenarioContext, _ fixtures) {
	cleanup := afterScenario(sc)
	w := &secScenarioWorld{}

	sc.Step(`^a host group with secretary "([^"]+)", AIs "([^"]+)" and "([^"]+)", owner "([^"]+)", and task "T-12"$`, func(secName, ai1, ai2, ownerName string) error {
		return w.setup(cleanup, secName, ai1, ai2, ownerName)
	})
	sc.Step(`^a host group with secretary "([^"]+)", no working AI, owner "([^"]+)"$`, func(secName, ownerName string) error {
		if err := w.setup(cleanup, secName, "Claude Code", "Codex", ownerName); err != nil {
			return err
		}
		for i, id := range []string{w.home.claudeMID, w.home.codexMID} {
			raw, err := json.Marshal(proto.GoneRow{
				RowHeader: proto.RowHeader{Type: "member", ID: id, Seq: int64(9 + i)},
				Gone:      true,
			})
			if err != nil {
				return err
			}
			w.h.Rows.Put(w.home.groupID, "member", id, raw)
		}
		return nil
	})
	sc.Step(`^the home received no commands$`, func() error {
		if len(w.home.cmds) != 0 {
			return fmt.Errorf("got %d cmds, want 0", len(w.home.cmds))
		}
		return nil
	})
	sc.Step(`^only "request_decision" of the HS-11 tools is listed to working AI "([^"]+)"$`, func(_ string) error {
		listed := host.ToolsFor(w.tskCaller)
		_, hasBrief := listed["propose_brief"]
		_, hasSet := listed["set_task"]
		_, hasDec := listed["request_decision"]
		if hasBrief || hasSet || !hasDec {
			return fmt.Errorf("unexpected listed flags brief=%v set=%v decision=%v", hasBrief, hasSet, hasDec)
		}
		return nil
	})
	sc.Step(`^secretary "([^"]+)" invokes "([^"]+)" with '([^']*)'$`, func(_, toolName, rawArgs string) error {
		w.home.cmds = nil
		tool, ok := host.ToolsFor(w.secCaller)[toolName]
		if !ok {
			return fmt.Errorf("tool %q not listed to secretary", toolName)
		}
		w.out, w.err = tool.Call(context.Background(), w.h, w.secCaller, json.RawMessage(rawArgs))
		return nil
	})
	sc.Step(`^task session "([^"]+)" on "T-12" invokes "([^"]+)" with '([^']*)'$`, func(_, toolName, rawArgs string) error {
		w.home.cmds = nil
		tool, ok := host.ToolsFor(w.tskCaller)[toolName]
		if !ok {
			return fmt.Errorf("tool %q not listed to task session", toolName)
		}
		w.out, w.err = tool.Call(context.Background(), w.h, w.tskCaller, json.RawMessage(rawArgs))
		return nil
	})
	sc.Step(`^the secretary tool call returns a random id$`, w.checkID)
	sc.Step(`^the secretary tool call returns ok$`, w.checkOK)
	sc.Step(`^the secretary tool call fails with "([^"]*)"$`, func(want string) error {
		if w.err == nil || w.err.Error() != want {
			return fmt.Errorf("got %v, want %q", w.err, want)
		}
		return nil
	})
	sc.Step(`^the home received a signed "brief" post from "([^"]+)" mentioning "([^"]+)"$`, func(_, _ string) error {
		return w.checkBriefPost()
	})
	sc.Step(`^the home received "task" commands "([^"]+)" for task "T-12"$`, w.checkTaskCommands)
	sc.Step(`^the home received a "decision" post on "T-12" recommending "([^"]+)" to "([^"]+)"$`, func(rec, _ string) error {
		return w.checkDecisionPost(rec)
	})
	registerSecBoardSteps(sc, cleanup, w)
	registerSecChoiceSteps(sc, w)
}

func (w *secScenarioWorld) setup(cleanup func(func()), secName, ai1, ai2, ownerName string) error {
	db, err := store.Open(":memory:")
	if err != nil {
		return err
	}
	cleanup(func() { db.Close() })
	key := identity.Key(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	h, _, err := host.New(db, key, func() time.Time { return time.UnixMilli(1_763_600_120_000) })
	if err != nil {
		return err
	}
	w.ownerUID = "akWV_5PtNLIGhakuMAvpD9LcG1D8TUfc1URh48VREcs"
	w.taskID = "DrtCn6htSBwmMPrFPbHJHA"
	home := &secScenarioHome{
		done:      make(chan struct{}),
		groupID:   "rZNvy-1jH6Z-BcPqA5U5BQ",
		briefID:   "KaiCW9JC8UOG7lKNduDo8Q",
		ownerMID:  "4xq2Q8RPeg7IJLWdEZTWDQ",
		claudeMID: "1PC8WineBrUQ-apCjx7tug",
		codexMID:  "LXCZmuGAXkvO-bSrOkuCfw",
		secMID:    "qBSFMsr2hHYKOMblEA_kdA",
		req3ID:    "w_e99TfEZyQ5LEQo5H4EwQ",
		req4ID:    "x_e99TfEZyQ5LEQo5H4EwQ",
		entry640:  "0dCNuUaePpCdy5onb6L8QQ",
		entry825:  "4YuzcPL24dPeYI3-P46eQA",
	}
	h.Attach("home-dev", home)
	w.h, w.home = h, home
	w.seedRows(secName, ai1, ai2, ownerName, key.ID())
	return w.createSessions(secName, ai1)
}

func (w *secScenarioWorld) seedRows(secName, ai1, ai2, ownerName, hostDev string) {
	put := func(r, id string, v any) {
		raw, _ := json.Marshal(v)
		w.h.Rows.Put(w.home.groupID, r, id, raw)
	}
	put("group", w.home.groupID, proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: w.home.groupID, Seq: 1},
		Name:      "Website", Home: "home-dev",
		Secretary: w.home.secMID, Created: 1_763_600_000_000,
	})
	put("member", w.home.ownerMID, proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: w.home.ownerMID, Seq: 2}, Group: w.home.groupID, Kind: "human", User: w.ownerUID, Name: ownerName, LastSeen: 1_763_600_000_000},
		Role:      "owner", Online: true,
	})
	for i, ai := range []struct {
		id, cli, name string
		sec           bool
	}{
		{w.home.secMID, "claude", secName, true},
		{w.home.claudeMID, "claude", ai1, false},
		{w.home.codexMID, "codex", ai2, false},
	} {
		put("member", ai.id, proto.AIMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: ai.id, Seq: int64(3 + i)}, Group: w.home.groupID, Kind: "ai", User: w.ownerUID, Name: ai.name, LastSeen: 1_763_600_000_000},
			CLI:       ai.cli, Host: hostDev, HostName: "ws", Secretary: ai.sec, Account: "personal", Allow: []string{}, Approvers: []string{w.ownerUID}, State: "working", Path: "local",
		})
	}
	put("task", w.taskID, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: w.taskID, Seq: 10},
		Group:     w.home.groupID, Num: 12, Title: "Show path", Origin: "brief", Brief: w.home.briefID,
		State: "active", Assignee: w.home.claudeMID, Depends: []string{},
		Stats: proto.TaskStats{Started: 1_763_600_000_000}, Created: 1_763_600_000_000,
	})
}

func (w *secScenarioWorld) createSessions(secName, ai1 string) error {
	secKey := host.SessionKey{Group: w.home.groupID, Member: w.home.secMID}
	if err := w.h.Sessions.Create(host.Session{SessionKey: secKey, Kind: host.GroupSession, Folder: handFolder, Agent: "claude", Home: "home-dev", Name: secName, Secretary: true}); err != nil {
		return err
	}
	w.h.Sessions.SetTurn(secKey, host.Turn{Kind: host.ItemsTurn})
	var secOK bool
	if w.secCaller, secOK = w.h.Sessions.Caller(w.h.Sessions.Admit(secKey, 1, false)); !secOK {
		return errors.New("secretary token not admitted")
	}

	tskKey := host.SessionKey{Group: w.home.groupID, Member: w.home.claudeMID, Task: w.taskID}
	if err := w.h.Sessions.Create(host.Session{SessionKey: tskKey, Kind: host.TaskSession, Folder: handFolder, Agent: "claude", Home: "home-dev", Name: ai1}); err != nil {
		return err
	}
	w.h.Sessions.SetTurn(tskKey, host.Turn{Kind: host.ItemsTurn, Thread: w.taskID})
	var tskOK bool
	if w.tskCaller, tskOK = w.h.Sessions.Caller(w.h.Sessions.Admit(tskKey, 2, false)); !tskOK {
		return errors.New("task token not admitted")
	}
	return nil
}

func (w *secScenarioWorld) checkID() error {
	if w.err != nil {
		return w.err
	}
	raw, _ := json.Marshal(w.out)
	var got struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &got) != nil || len(got.ID) != 22 {
		return fmt.Errorf("got %s, want 22-char id", raw)
	}
	return nil
}

func (w *secScenarioWorld) checkOK() error {
	if w.err != nil {
		return w.err
	}
	raw, _ := json.Marshal(w.out)
	if string(raw) != `{"ok":true}` {
		return fmt.Errorf("got %s, want {\"ok\":true}", raw)
	}
	return nil
}

func (w *secScenarioWorld) checkBriefPost() error {
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	known := func(dev string) bool { return dev == w.h.Key.ID() }
	if _, err := identity.OpenCommand(w.home.cmds[0].Env, "", known, w.h.Now()); err != nil {
		return err
	}
	var p proto.Post[proto.BriefBody]
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &p); err != nil {
		return err
	}
	return w.verifyBriefFields(p)
}

func (w *secScenarioWorld) verifyBriefFields(p proto.Post[proto.BriefBody]) error {
	if string(p.As) != w.home.secMID {
		return fmt.Errorf("unexpected brief header: %+v", p)
	}
	if p.Body.Requester != w.home.ownerMID || !slices.Equal(p.Mentions, []proto.ID{proto.ID(w.home.ownerMID)}) {
		return fmt.Errorf("unexpected brief requester/mentions: %+v", p)
	}
	return nil
}

func (w *secScenarioWorld) checkTaskCommands(wantOps string) error {
	var ops []string
	for _, cmd := range w.home.cmds {
		var tc proto.TaskCommand
		if err := proto.Decode([]byte(cmd.Env.Payload), &tc); err != nil {
			return err
		}
		if string(tc.ID) != w.taskID {
			return fmt.Errorf("got task %s, want %s", tc.ID, w.taskID)
		}
		ops = append(ops, tc.Op)
	}
	if strings.Join(ops, ", ") != wantOps {
		return fmt.Errorf("got ops %q, want %q", strings.Join(ops, ", "), wantOps)
	}
	return nil
}

func (w *secScenarioWorld) checkDecisionPost(wantRec string) error {
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	var p proto.Post[proto.DecisionBody]
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &p); err != nil {
		return err
	}
	return w.verifyDecisionFields(p, wantRec)
}

func (w *secScenarioWorld) verifyDecisionFields(p proto.Post[proto.DecisionBody], wantRec string) error {
	tid := proto.ID(w.taskID)
	if p.Main || !reflect.DeepEqual(p.Thread, &tid) {
		return errors.New("unexpected decision post main or task thread")
	}
	if !reflect.DeepEqual(p.Body.Recommended, &wantRec) || !slices.Equal(p.Body.To, []string{w.ownerUID}) {
		return fmt.Errorf("unexpected decision body: %+v", p.Body)
	}
	return nil
}

func registerSecBoardSteps(sc *godog.ScenarioContext, cleanup func(func()), w *secScenarioWorld) {
	sc.Step(`^the secretary of a group with the person "([^"]+)" and working AIs "([^"]+)" and "([^"]+)"$`, func(ownerName, ai1, ai2 string) error {
		return w.setupBoard(cleanup, ownerName, ai1, ai2)
	})
	sc.Step(`^the secretary calls offer_meeting with title "([^"]+)", topic "([^"]+)", attendees \[([^\]]+)\], recommend "([^"]+)" and reason "([^"]+)"$`, func(title, topic, rawAtt, recommend, reason string) error {
		w.meetTitle, w.meetTopic, w.meetRecommend, w.meetReason = title, topic, recommend, reason
		args := map[string]any{"title": title, "topic": topic, "attendees": parseSecCSV(rawAtt), "recommend": recommend, "reason": reason}
		return w.callSecTool("offer_meeting", args)
	})
	sc.Step(`^the home receives "post" kind "meeting" in the main line whose body has that title, topic, recommendation and reason, the member ids of "Atlas" and "Birch" as attendees and the member id of "Alex" as requester, and which mentions "Alex"$`, func() error {
		return w.checkMeetingOffer(w.meetTitle, w.meetTopic, []string{w.home.claudeMID, w.home.codexMID}, w.home.ownerMID)
	})
	sc.Step(`^when the requirement row with that card in its cards has num 4 the tool answers \{"id":"<the post's n>","req":"([^"]+)"\}$`, func(wantReq string) error {
		return w.checkJSON(map[string]string{"id": w.lastPostID, "req": wantReq})
	})
	sc.Step(`^the secretary calls offer_meeting with topic "([^"]+)", attendees \[([^\]]+)\] and req "([^"]+)"$`, func(topic, rawAtt, req string) error {
		return w.callSecTool("offer_meeting", map[string]any{"topic": topic, "attendees": parseSecCSV(rawAtt), "req": req, "recommend": "skip", "reason": "A small matter."})
	})
	sc.Step(`^the body carries the id of REQ-3 and the tool answers with "req":"([^"]+)"$`, func(wantReq string) error {
		return w.checkExistingReqMeeting(wantReq)
	})
	sc.Step(`^offer_meeting with start true sends start true without recommend or reason$`, w.checkDirectStartMeeting)
	sc.Step(`^offer_meeting with start true and recommend "([^"]+)" fails with "([^"]+)" and nothing is sent$`, func(rec, code string) error {
		if err := w.callSecTool("offer_meeting", map[string]any{"title": "T", "topic": "T", "attendees": []string{"Atlas"}, "start": true, "recommend": rec}); err != nil {
			return err
		}
		return w.expectSecErr(code)
	})
	sc.Step(`^offer_meeting with attendees \[([^\]]+)\] fails with "([^"]+)" and nothing is sent$`, func(rawAtt, code string) error {
		if err := w.callSecTool("offer_meeting", map[string]any{"title": "T", "topic": "T", "attendees": parseSecCSV(rawAtt), "recommend": "skip", "reason": "A small matter."}); err != nil {
			return err
		}
		return w.expectSecErr(code)
	})
	sc.Step(`^offer_meeting without title and without req fails with "([^"]+)" and nothing is sent$`, func(code string) error {
		if err := w.callSecTool("offer_meeting", map[string]any{"topic": "T", "attendees": []string{"Atlas"}, "recommend": "skip", "reason": "A small matter."}); err != nil {
			return err
		}
		return w.expectSecErr(code)
	})
	sc.Step(`^a text argument that holds a secret pattern fails with "([^"]+)" and nothing is sent$`, func(code string) error {
		if err := w.callSecTool("offer_meeting", map[string]any{"title": "Key sk-proj-EXAMPLEexampleEXAMPLEexample_EXAMPLE-00", "topic": "T", "attendees": []string{"Atlas"}, "recommend": "skip", "reason": "A small matter."}); err != nil {
			return err
		}
		return w.expectSecErr(code)
	})
	registerSecBoardStepsPart2(sc, cleanup, w)
}

func registerSecBoardStepsPart2(sc *godog.ScenarioContext, cleanup func(func()), w *secScenarioWorld) {
	sc.Step(`^the secretary's host holds REQ-3, its task T-12 and the entries E-640 and E-825$`, func() error {
		return w.setupBoard(cleanup, "Alex", "Atlas", "Birch")
	})
	sc.Step(`^the secretary calls propose_brief with req "([^"]+)", agreements (\[\{.*\}\]), a task with after \["([^"]+)"\] and a second task$`, w.whenProposeReqBrief)
	sc.Step(`^the brief's body has the id of REQ-3 as req, the first agreement with to \[the member id of "Atlas"\], the second with the id of E-640 as entry, and the id of T-12 in after of that task$`, func() error {
		return w.checkReqBriefBody()
	})
	sc.Step(`^the secretary calls add_task with req "([^"]+)", title "([^"]+)", plan "([^"]+)" and assignee "([^"]+)"$`, w.whenAddTask)
	sc.Step(`^the home receives "task add" with those ids and after \[\], and when the home answers num (\d+) the tool answers (\{.*\})$`, w.checkTaskAddAndResult)
	sc.Step(`^the secretary calls archive_requirement with req "([^"]+)"$`, func(req string) error {
		return w.callSecTool("archive_requirement", map[string]any{"req": req})
	})
	sc.Step(`^the home receives "req archive" with the id of (REQ-\d+) and keep \[\], and the tool answers (\{.*\})$`, w.checkArchiveAndResult)
	sc.Step(`^a working AI is listed none of the three tools$`, w.checkWorkingAINoBoardSecTools)
}

func parseSecCSV(raw string) []string {
	var list []string
	_ = json.Unmarshal([]byte("["+raw+"]"), &list)
	return list
}

func (w *secScenarioWorld) setupBoard(cleanup func(func()), ownerName, ai1, ai2 string) error {
	if err := w.setup(cleanup, "Secretary", ai1, ai2, ownerName); err != nil {
		return err
	}
	w.seedBoardRows()
	w.home.onReq = w.handleBoardHomeReq
	grpKey := host.SessionKey{Group: w.home.groupID, Member: w.home.claudeMID}
	if err := w.h.Sessions.Create(host.Session{SessionKey: grpKey, Kind: host.GroupSession, Folder: handFolder, Agent: "claude", Home: "home-dev", Name: ai1}); err != nil {
		return err
	}
	w.h.Sessions.SetTurn(grpKey, host.Turn{Kind: host.ItemsTurn})
	var ok bool
	if w.grpCaller, ok = w.h.Sessions.Caller(w.h.Sessions.Admit(grpKey, 2, false)); !ok {
		return errors.New("working group token not admitted")
	}
	return nil
}

func (w *secScenarioWorld) seedBoardRows() {
	put := func(r, id string, v any) {
		raw, _ := json.Marshal(v)
		w.h.Rows.Put(w.home.groupID, r, id, raw)
	}
	put("req", w.home.req3ID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: w.home.req3ID, Seq: 11}, Pos: 103, Group: w.home.groupID,
		Num: 3, Title: "Show the connection path", Stage: "working", Requester: w.home.ownerMID,
		Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1_763_600_000_000,
	})
	for _, entry := range []struct {
		id  string
		pos int64
	}{{w.home.entry640, 640}, {w.home.entry825, 825}} {
		put("board", entry.id, proto.BoardRow{
			RowHeader: proto.RowHeader{Type: "board", ID: entry.id, Seq: entry.pos}, Pos: entry.pos, Group: w.home.groupID,
			Req: w.home.req3ID, Kind: "agreement", Status: "open", Rev: 1, Text: "Agreement", By: w.home.claudeMID,
			Timestamp: 1_763_600_000_000, Ed: w.home.claudeMID, At: 1_763_600_000_000, Refs: []string{}, To: []string{},
		})
	}
}

func (w *secScenarioWorld) handleBoardHomeReq(id int64, cmd proto.Cmd) (json.RawMessage, error) {
	var hdr struct {
		Type string `json:"t"`
		Op   string `json:"op,omitempty"`
		Kind string `json:"kind,omitempty"`
	}
	_ = json.Unmarshal([]byte(cmd.Env.Payload), &hdr)
	if hdr.Type == "post" && hdr.Kind == "meeting" {
		w.pushOfferedReqIfNew(cmd.Env.Payload)
	}
	if hdr.Type == "task" && hdr.Op == "add" {
		return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true,"num":19}`, id)), nil
	}
	return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true}`, id)), nil
}

func (w *secScenarioWorld) pushOfferedReqIfNew(payload string) {
	var p proto.Post[proto.MeetingSigned]
	if proto.Decode([]byte(payload), &p) != nil || p.Body.Req != "" {
		return
	}
	raw, _ := json.Marshal(proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: w.home.req4ID, Seq: 99}, Pos: 99, Group: w.home.groupID,
		Num: 4, Title: p.Body.Title, Stage: "offered", Requester: string(p.Body.Requester),
		Cards: []string{string(p.Nonce)}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1_763_600_120_000,
	})
	w.h.Rows.Put(w.home.groupID, "req", w.home.req4ID, raw)
}

func (w *secScenarioWorld) callSecTool(name string, args any) error {
	w.home.cmds = nil
	raw, _ := json.Marshal(args)
	tool, ok := host.ToolsFor(w.secCaller)[name]
	if !ok {
		return fmt.Errorf("tool %q not listed to secretary", name)
	}
	w.out, w.err = tool.Call(context.Background(), w.h, w.secCaller, raw)
	return nil
}

func (w *secScenarioWorld) expectSecErr(code string) error {
	if err := checkHostErrorCode(w.err, code); err != nil {
		return err
	}
	if len(w.home.cmds) != 0 {
		return fmt.Errorf("got %d cmds, want 0", len(w.home.cmds))
	}
	return nil
}

func (w *secScenarioWorld) checkJSON(want any) error {
	if w.err != nil {
		return w.err
	}
	gotRaw, _ := json.Marshal(w.out)
	wantRaw, _ := json.Marshal(want)
	var gotVal, wantVal any
	_ = json.Unmarshal(gotRaw, &gotVal)
	_ = json.Unmarshal(wantRaw, &wantVal)
	if !reflect.DeepEqual(gotVal, wantVal) {
		return fmt.Errorf("got %s, want %s", gotRaw, wantRaw)
	}
	return nil
}

func (w *secScenarioWorld) checkMeetingOffer(title, topic string, wantAtt []string, wantReq string) error {
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	var p proto.Post[proto.MeetingSigned]
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &p); err != nil {
		return err
	}
	w.lastPostID = string(p.Nonce)
	if p.Body.Recommend != w.meetRecommend || p.Body.Reason != w.meetReason {
		return fmt.Errorf("meeting recommends %q because %q", p.Body.Recommend, p.Body.Reason)
	}
	return w.verifyMeetingPost(p, title, topic, wantAtt, wantReq)
}

func (w *secScenarioWorld) verifyMeetingPost(p proto.Post[proto.MeetingSigned], title, topic string, wantAtt []string, wantReq string) error {
	if p.Kind != "meeting" || p.Thread != nil || p.Main {
		return fmt.Errorf("unexpected meeting envelope: %+v", p)
	}
	return verifyMeetingContent(p, title, topic, wantAtt, wantReq)
}

func verifyMeetingContent(p proto.Post[proto.MeetingSigned], title, topic string, wantAtt []string, wantReq string) error {
	if p.Body.Title != title || p.Body.Topic != topic || string(p.Body.Requester) != wantReq {
		return fmt.Errorf("unexpected meeting body: %+v", p.Body)
	}
	return verifyMeetingAttendees(p, wantAtt, wantReq)
}

func verifyMeetingAttendees(p proto.Post[proto.MeetingSigned], wantAtt []string, wantReq string) error {
	if !slices.Equal(p.Mentions, []proto.ID{proto.ID(wantReq)}) {
		return fmt.Errorf("unexpected mentions: %+v", p.Mentions)
	}
	if len(p.Body.Attendees) != len(wantAtt) {
		return fmt.Errorf("unexpected attendees count: %+v", p.Body.Attendees)
	}
	for i, id := range wantAtt {
		if string(p.Body.Attendees[i]) != id {
			return fmt.Errorf("attendee %d = %s, want %s", i, p.Body.Attendees[i], id)
		}
	}
	return nil
}

func (w *secScenarioWorld) checkExistingReqMeeting(wantReq string) error {
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	var p proto.Post[proto.MeetingSigned]
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &p); err != nil {
		return err
	}
	if string(p.Body.Req) != w.home.req3ID {
		return fmt.Errorf("got req %s, want %s", p.Body.Req, w.home.req3ID)
	}
	return w.checkJSON(map[string]string{"id": string(p.Nonce), "req": wantReq})
}

func (w *secScenarioWorld) whenProposeReqBrief(req, rawAg, afterTask string) error {
	var ags []any
	if err := json.Unmarshal([]byte(rawAg), &ags); err != nil {
		return err
	}
	return w.callSecTool("propose_brief", map[string]any{
		"title": "Connection paths", "reason": "Two parts share the path event.", "goal": "Show paths.", "criteria": []string{"Works"},
		"scope_in": []string{"node"}, "scope_out": []string{"relay"},
		"req": req, "agreements": ags,
		"tasks": []map[string]any{
			{"title": "Part 1", "assignee": "Atlas", "after": []string{afterTask}},
			{"title": "Part 2", "assignee": "Birch"},
		},
	})
}

func (w *secScenarioWorld) checkReqBriefBody() error {
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	var p proto.Post[proto.BriefBody]
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &p); err != nil {
		return err
	}
	if p.Body.Req != w.home.req3ID || len(p.Body.Agreements) != 2 {
		return fmt.Errorf("unexpected brief body: %+v", p.Body)
	}
	return w.verifyReqBriefDetails(p.Body)
}

func (w *secScenarioWorld) verifyReqBriefDetails(body proto.BriefBody) error {
	if body.Agreements[0].To == nil || !slices.Equal(*body.Agreements[0].To, []string{w.home.claudeMID}) {
		return fmt.Errorf("unexpected agreement 0: %+v", body.Agreements[0])
	}
	if body.Agreements[1].Entry != w.home.entry640 {
		return fmt.Errorf("unexpected agreement 1: %+v", body.Agreements[1])
	}
	if !slices.Equal(body.Tasks[0].After, []string{w.taskID}) {
		return fmt.Errorf("unexpected brief tasks: %+v", body.Tasks)
	}
	return nil
}

func (w *secScenarioWorld) whenAddTask(req, title, plan, assignee string) error {
	return w.callSecTool("add_task", map[string]any{
		"req": req, "title": title, "plan": plan, "assignee": assignee, "why": "Fix the order.",
	})
}

func (w *secScenarioWorld) checkTaskAddAndResult(_ int, wantJSON string) error {
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	var cmd proto.TaskAdd
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &cmd); err != nil {
		return err
	}
	if err := w.verifyTaskAdd(cmd); err != nil {
		return err
	}
	var want any
	_ = json.Unmarshal([]byte(wantJSON), &want)
	return w.checkJSON(want)
}

func (w *secScenarioWorld) verifyTaskAdd(cmd proto.TaskAdd) error {
	if cmd.Op != "add" || string(cmd.Req) != w.home.req3ID {
		return fmt.Errorf("unexpected TaskAdd target: %+v", cmd)
	}
	if len(cmd.After) != 0 {
		return fmt.Errorf("unexpected TaskAdd deps: %+v", cmd)
	}
	return verifyTaskAddRoles(cmd, w.home.claudeMID)
}

func verifyTaskAddRoles(cmd proto.TaskAdd, wantAssignee string) error {
	if string(cmd.Assignee) != wantAssignee {
		return fmt.Errorf("unexpected TaskAdd assignee: %+v", cmd)
	}
	return nil
}

func (w *secScenarioWorld) checkDirectStartMeeting() error {
	if err := w.callSecTool("offer_meeting", map[string]any{"title": "Quick align", "topic": "Confirm shape", "attendees": []string{"Atlas"}, "start": true}); err != nil {
		return err
	}
	if w.err != nil {
		return fmt.Errorf("unexpected error: %v", w.err)
	}
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	var p proto.Post[proto.MeetingSigned]
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &p); err != nil {
		return err
	}
	if !p.Body.Start || p.Body.Recommend != "" || p.Body.Reason != "" {
		return fmt.Errorf("unexpected direct-start meeting body: %+v", p.Body)
	}
	return nil
}

func (w *secScenarioWorld) checkArchiveAndResult(_, wantJSON string) error {
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	var cmd proto.ReqArchive
	if err := proto.Decode([]byte(w.home.cmds[0].Env.Payload), &cmd); err != nil {
		return err
	}
	if cmd.Op != "archive" || string(cmd.ID) != w.home.req3ID || len(cmd.Keep) != 0 {
		return fmt.Errorf("unexpected ReqArchive: %+v", cmd)
	}
	var want any
	_ = json.Unmarshal([]byte(wantJSON), &want)
	return w.checkJSON(want)
}

func (w *secScenarioWorld) checkWorkingAINoBoardSecTools() error {
	for _, caller := range []host.Caller{w.grpCaller, w.tskCaller} {
		listed := host.ToolsFor(caller)
		for _, name := range []string{"offer_meeting", "add_task", "archive_requirement"} {
			if _, ok := listed[name]; ok {
				return fmt.Errorf("working AI listed %s", name)
			}
		}
	}
	return nil
}
