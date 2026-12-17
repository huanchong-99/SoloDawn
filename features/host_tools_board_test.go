//go:build acceptance

package features

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func init() {
	stepSets["host_tools_board"] = hostToolsBoardSteps
}

func htbID(tag string) string {
	const pad = "_____________________"
	return (tag + pad)[:21] + "A"
}

type htbStep struct {
	reply   string
	wireErr *proto.WireError
	onSend  func(st *htbState, req any)
}

type htbHome struct {
	done  chan struct{}
	st    *htbState
	asked []any
	steps []htbStep
}

func (f *htbHome) Send(any) error               { return nil }
func (f *htbHome) Path() string                 { return "local" }
func (f *htbHome) PathChanged() <-chan struct{} { return nil }
func (f *htbHome) Done() <-chan struct{}        { return f.done }

func (f *htbHome) Request(_ context.Context, build func(int64) any) (json.RawMessage, error) {
	idx := len(f.asked)
	id := int64(idx + 1)
	req := build(id)
	f.asked = append(f.asked, req)
	if idx < len(f.steps) {
		step := f.steps[idx]
		if step.onSend != nil {
			step.onSend(f.st, req)
		}
		if step.wireErr != nil {
			raw, _ := json.Marshal(proto.ErrorResponse{Re: id, Err: *step.wireErr})
			return raw, nil
		}
		if step.reply != "" {
			return json.RawMessage(step.reply), nil
		}
	}
	return json.RawMessage(fmt.Sprintf(`{"re":%d,"ok":true}`, id)), nil
}

type htbState struct {
	t       *testing.T
	cleanup func(func())
	h       *host.Host
	home    *htbHome
	caller  host.Caller
	out     any
	err     error
	// askedBefore is how many requests the home had before the last board_read with entry.
	askedBefore int

	groupID string
	req1ID  string
	req3ID  string
	task11  string
	task12  string
	task13  string
	secID   string
	atlasID string
	birchID string
	alexID  string
	alexUsr string
	entries map[string]proto.BoardRow
}

func hostToolsBoardSteps(sc *godog.ScenarioContext, f fixtures) {
	cleanup := afterScenario(sc)
	st := &htbState{t: f.t, cleanup: cleanup}
	registerHTBSetupSteps(sc, st)
	registerHTBPutSteps(sc, st)
	registerHTBReadAndPassSteps(sc, st)
}

func registerHTBSetupSteps(sc *godog.ScenarioContext, st *htbState) {
	sc.Step(`^a host with AI "([^"]+)" on a scripted home that holds REQ-3 "([^"]+)" at stage "([^"]+)"$`, st.setupHost)
	sc.Step(`^tasks T-12 "([^"]+)" \(active, "([^"]+)"\), T-13 "([^"]+)" \(queued, depends on T-12, "([^"]+)"\) and T-11 "([^"]+)" \(done, branch "([^"]+)", commit "([^"]+)"\), all of REQ-3$`, st.seedTasks)
	sc.Step(`^"([^"]+)" is in the task session of T-12$`, st.enterTaskSession)
	sc.Step(`^"([^"]+)" is in its group session$`, st.enterGroupSession)
	sc.Step(`^"([^"]+)" is in the task session of T-12 and the host holds E-812, a claim of "([^"]+)", and E-640, a question of "([^"]+)"$`, st.seedTwoEntriesInTask)
	sc.Step(`^"([^"]+)" is in the task session of T-12 and the host holds E-812 \(claim, open, "([^"]+)", what "([^"]+)"\), E-825 \(agreement, open, approved by "([^"]+)"\) and E-700 \(question, closed\)$`, st.seedReadEntriesInTask)
}

func registerHTBPutSteps(sc *godog.ScenarioContext, st *htbState) {
	sc.Step(`^"([^"]+)" calls board_put with kind "([^"]+)", what "([^"]+)" and text "([^"]+)"$`, st.callPutNewClaim)
	sc.Step(`^the home receives "board put" signed for "([^"]+)" with the id of REQ-3 as req, the id of T-12 as task, kind "([^"]+)", status "([^"]+)", refs \[\] and to \[\]$`, st.checkSignedBoardPut)
	sc.Step(`^when the home's row has pos (\d+) and status "([^"]+)" the tool answers (\{.*\})$`, st.checkToolAnswer)
	sc.Step(`^the home's row of the next claim has pos (\d+), status "([^"]+)" and waits for an entry of "([^"]+)"$`, st.callPutWaitingClaim)
	sc.Step(`^the tool answers (\{.*\})$`, st.checkExactAnswer)
	sc.Step(`^"([^"]+)" calls board_put with entry "([^"]+)", status "([^"]+)" and text "([^"]+)"$`, st.callPutCloseEntry)
	sc.Step(`^the home receives "board put" with the id of E-812, status "([^"]+)", text "([^"]+)" and the kind, req, task and what of that entry$`, st.checkClosedPut)
	sc.Step(`^"([^"]+)" calls board_put with kind "([^"]+)", text "([^"]+)" and refs \["([^"]+)","([^"]+)"\]$`, st.callPutWithRefs)
	sc.Step(`^the refs sent are the id of E-640 and the id of T-13$`, st.checkSentRefs)
	sc.Step(`^"([^"]+)" calls board_put with kind "([^"]+)", text "([^"]+)" and to \["([^"]+)"\]$`, st.callPutWithTo)
	sc.Step(`^the to sent is the member id of "([^"]+)"$`, st.checkSentTo)
	sc.Step(`^a call with refs \["([^"]+)"\] fails with "([^"]+)" and nothing is sent$`, st.checkBadRefsCall)
	sc.Step(`^a call with neither kind nor entry fails with "([^"]+)" and nothing is sent$`, st.checkNeitherKindNorEntry)
	sc.Step(`^a call with entry "([^"]+)" fails with "([^"]+)", which says that T-12 is a task, and nothing is sent$`, st.checkTaskEntryPut)
	sc.Step(`^a call whose text holds a line "([^"]+)" fails with "([^"]+)" and nothing is sent$`, st.checkSecretLineCall)
	sc.Step(`^an answer "([^"]+)" of the home is the tool's error "([^"]+)"$`, st.checkHomeError)
	sc.Step(`^board_put with kind "([^"]+)" and text "([^"]+)" fails with "([^"]+)" and nothing is sent$`, st.checkMissingReqInGroup)
	sc.Step(`^"([^"]+)" calls board_put with kind "([^"]+)", text "([^"]+)" and req "([^"]+)"$`, st.callPutWithReq)
	sc.Step(`^the home receives "board put" with the id of REQ-3 as req and no task$`, st.checkGroupPut)
}

func registerHTBReadAndPassSteps(sc *godog.ScenarioContext, st *htbState) {
	sc.Step(`^"([^"]+)" calls meeting_pass with req "([^"]+)" and ready (true|false)$`, st.callMeetingPass)
	sc.Step(`^the home receives "req pass" signed for "([^"]+)" with the id of REQ-3 and ready (true|false), and the tool answers (\{.*\})$`, st.checkMeetingPass)
	sc.Step(`^"([^"]+)" calls board_read$`, st.callBoardReadDefault)
	sc.Step(`^the result names REQ-3 with its title and the stage "([^"]+)"$`, st.checkReadHeader)
	sc.Step(`^its entries are, in this order: ([^;]+); ([^;]+); ([^;]+); ([^;]+); (.+)$`, st.checkReadOrder)
	sc.Step(`^E-825 has approved "([^"]+)" and E-700 is not among them$`, st.checkReadApprovedAndHidden)
	sc.Step(`^"([^"]+)" calls board_read with closed true$`, st.callBoardReadClosed)
	sc.Step(`^E-700 is among the entries$`, st.checkE700Present)
	sc.Step(`^"([^"]+)" calls board_read with entry "([^"]+)"$`, st.callBoardReadHistory)
	sc.Step(`^the host sends a fetch of kind "rev" for the id of E-812 and the result holds its versions, newest first$`, st.checkRevHistoryResult)
	sc.Step(`^the result is T-12 as the section lists it, "([^"]+)" and "([^"]+)", with no versions, and nothing is fetched$`, st.checkTaskEntryRead)
	sc.Step(`^"([^"]+)" calls board_read with req "([^"]+)", which is archived$`, st.callBoardReadArchived)
	sc.Step(`^the host sends fetches of kind "board" for REQ-1 until "more" is false$`, st.checkArchivedFetches)
	sc.Step(`^the tool lists of the five kinds of session are those of tools\.json$`, st.checkFiveSessionToolLists)
}

func (st *htbState) setupHost(aiName, reqTitle, stage string) error {
	db, err := store.Open(":memory:")
	if err != nil {
		return err
	}
	st.cleanup(func() { db.Close() })
	key := identity.Key(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	h, _, err := host.New(db, key, func() time.Time { return time.UnixMilli(1_763_600_120_000) })
	if err != nil {
		return err
	}
	st.h = h
	st.groupID = htbID("grp")
	st.req1ID = htbID("req1")
	st.req3ID = htbID("req3")
	st.task11 = htbID("t11")
	st.task12 = htbID("t12")
	st.task13 = htbID("t13")
	st.secID = htbID("sec")
	st.atlasID = htbID("atlas")
	st.birchID = htbID("birch")
	st.alexID = htbID("alex")
	st.alexUsr = htbID("alexUsr")
	st.entries = map[string]proto.BoardRow{}
	st.home = &htbHome{done: make(chan struct{}), st: st}
	h.Attach("home-dev", st.home)
	st.seedGroupAndMembers(aiName, reqTitle, stage)
	return nil
}

func (st *htbState) putRow(r, id string, v any) {
	raw, _ := json.Marshal(v)
	st.h.Rows.Put(st.groupID, r, id, raw)
}

func (st *htbState) seedGroupAndMembers(aiName, reqTitle, stage string) {
	st.putRow("group", st.groupID, proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: st.groupID, Seq: 1},
		Name:      "Team", Home: "home-dev", Secretary: st.secID,
		Limits:  proto.Limits{Rounds: 10, WakesPerHour: 20, TurnMinutes: 60, Failures: 3, AskDepth: 4, AskWaitS: 45, ApprovalWaitS: 600, IdleNoticeMinutes: 30},
		Created: 1, Reqs: 3,
	})
	st.putRow("member", st.alexID, proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: st.alexID, Seq: 2}, Group: st.groupID, Kind: "human", User: st.alexUsr, Name: "Alex", LastSeen: 1},
		Role:      "owner", Online: true,
	})
	st.putRow("member", st.secID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: st.secID, Seq: 3}, Group: st.groupID, Kind: "ai", User: st.alexUsr, Name: "Secretary", LastSeen: 1},
		CLI:       "claude", Host: st.h.Key.ID(), HostName: "mac", Workspace: "/sec", Secretary: true, Allow: []string{}, Approvers: []string{st.alexUsr}, State: "waiting", Path: "local",
	})
	st.putRow("member", st.atlasID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: st.atlasID, Seq: 4}, Group: st.groupID, Kind: "ai", User: st.alexUsr, Name: aiName, LastSeen: 1},
		CLI:       "claude", Host: st.h.Key.ID(), HostName: "mac", Workspace: "/a", Allow: []string{}, Approvers: []string{st.alexUsr}, State: "working", Task: st.task12, Path: "local",
	})
	st.putRow("member", st.birchID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: st.birchID, Seq: 5}, Group: st.groupID, Kind: "ai", User: st.alexUsr, Name: "Birch", LastSeen: 1},
		CLI:       "codex", Host: st.h.Key.ID(), HostName: "mac", Workspace: "/b", Allow: []string{}, Approvers: []string{st.alexUsr}, State: "waiting", Path: "local",
	})
	arch := int64(500)
	st.putRow("req", st.req1ID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: st.req1ID, Seq: 6},
		Pos:       10, Group: st.groupID, Num: 1, Title: "Old req", Stage: "archived", Requester: st.alexID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1, Archived: &arch,
	})
	st.putRow("req", st.req3ID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: st.req3ID, Seq: 7},
		Pos:       20, Group: st.groupID, Num: 3, Title: reqTitle, Stage: stage, Requester: st.alexID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1,
	})
}

func (st *htbState) seedTasks(t12Title, t12Ass, t13Title, t13Ass, t11Title, branch, commit string) {
	byName := map[string]string{"Atlas": st.atlasID, "Birch": st.birchID}
	st.putRow("task", st.task11, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: st.task11, Seq: 8},
		Group:     st.groupID, Num: 11, Title: t11Title, Origin: "brief", Brief: "b1", State: "done",
		Assignee: st.atlasID, Depends: []string{},

		Stats: proto.TaskStats{Started: 1}, Created: 1, Req: st.req3ID, Branch: branch, Commit: commit,
	})
	st.putRow("task", st.task12, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: st.task12, Seq: 9},
		Group:     st.groupID, Num: 12, Title: t12Title, Origin: "brief", Brief: "b1", State: "active",
		Assignee: byName[t12Ass], Depends: []string{},
		Stats: proto.TaskStats{Started: 1}, Created: 1, Req: st.req3ID,
	})
	st.putRow("task", st.task13, proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: st.task13, Seq: 10},
		Group:     st.groupID, Num: 13, Title: t13Title, Origin: "brief", Brief: "b1", State: "queued",
		Assignee: byName[t13Ass], Depends: []string{st.task12},
		Wait:  &proto.TaskWait{Kind: "depends", Since: 1},
		Stats: proto.TaskStats{Started: 1}, Created: 1, Req: st.req3ID,
	})
}

func (st *htbState) enterTaskSession(aiName string) error {
	key := host.SessionKey{Group: st.groupID, Member: st.atlasID, Task: st.task12}
	if err := st.h.Sessions.Create(host.Session{SessionKey: key, Kind: host.TaskSession, Folder: handFolder, Agent: "claude", Home: "home-dev", Name: aiName}); err != nil {
		return err
	}
	tok := st.h.Sessions.Admit(key, 2, false)
	st.caller, _ = st.h.Sessions.Caller(tok)
	return nil
}

func (st *htbState) enterGroupSession(aiName string) error {
	key := host.SessionKey{Group: st.groupID, Member: st.atlasID}
	if err := st.h.Sessions.Create(host.Session{SessionKey: key, Kind: host.GroupSession, Folder: handFolder, Agent: "claude", Home: "home-dev", Name: aiName}); err != nil {
		return err
	}
	tok := st.h.Sessions.Admit(key, 2, false)
	st.caller, _ = st.h.Sessions.Caller(tok)
	return nil
}

func (st *htbState) seedTwoEntriesInTask(aiName, owner1, owner2 string) error {
	if err := st.enterTaskSession(aiName); err != nil {
		return err
	}
	byName := map[string]string{"Atlas": st.atlasID, "Birch": st.birchID}
	e812 := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: htbID("e812"), Seq: 20},
		Pos:       812, Group: st.groupID, Req: st.req3ID, Kind: "claim", Status: "open", Rev: 1,
		Text: "Emit path events.", By: byName[owner1], Timestamp: 1, Ed: byName[owner1], At: 1, Refs: []string{}, To: []string{}, Task: st.task12, What: "internal/conn/switch.go",
	}
	e640 := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: htbID("e640"), Seq: 21},
		Pos:       640, Group: st.groupID, Req: st.req3ID, Kind: "question", Status: "open", Rev: 1,
		Text: "Which fields?", By: byName[owner2], Timestamp: 1, Ed: byName[owner2], At: 1, Refs: []string{}, To: []string{st.atlasID},
	}
	st.entries["E-812"] = e812
	st.entries["E-640"] = e640
	st.putRow("board", e812.ID, e812)
	st.putRow("board", e640.ID, e640)
	return nil
}

func (st *htbState) seedReadEntriesInTask(aiName, claimOwner, what, approver string) error {
	if err := st.enterTaskSession(aiName); err != nil {
		return err
	}
	byName := map[string]string{"Atlas": st.atlasID, "Birch": st.birchID, "Alex": st.alexID}
	e812 := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: htbID("e812"), Seq: 20},
		Pos:       812, Group: st.groupID, Req: st.req3ID, Kind: "claim", Status: "open", Rev: 1,
		Text: "Emit path events.", By: byName[claimOwner], Timestamp: 1, Ed: byName[claimOwner], At: 1, Refs: []string{}, To: []string{}, Task: st.task12, What: what,
	}
	e825 := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: htbID("e825"), Seq: 21},
		Pos:       825, Group: st.groupID, Req: st.req3ID, Kind: "agreement", Status: "open", Rev: 1,
		Text: "Path fields agreed.", By: st.atlasID, Timestamp: 1, Ed: byName[approver], At: 2, Refs: []string{}, To: []string{st.atlasID, st.birchID},
		OK: &proto.BoardApproval{By: byName[approver], At: 2},
	}
	e700 := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: htbID("e700"), Seq: 22},
		Pos:       700, Group: st.groupID, Req: st.req3ID, Kind: "question", Status: "closed", Rev: 2,
		Text: "Old question.", By: st.birchID, Timestamp: 1, Ed: "system", At: 2, Refs: []string{}, To: []string{}, Why: "answered",
	}
	st.entries["E-812"] = e812
	st.entries["E-825"] = e825
	st.entries["E-700"] = e700
	st.putRow("board", e812.ID, e812)
	st.putRow("board", e825.ID, e825)
	st.putRow("board", e700.ID, e700)
	return nil
}

func (st *htbState) callTool(name string, args any) {
	raw, _ := json.Marshal(args)
	tool := host.ToolsFor(st.caller)[name]
	st.out, st.err = tool.Call(context.Background(), st.h, st.caller, raw)
}

func (st *htbState) callPutNewClaim(_, kind, what, text string) {
	st.home.steps = append(st.home.steps, htbStep{onSend: func(st *htbState, req any) {
		p := decodePutPayload(req)
		row := proto.BoardRow{
			RowHeader: proto.RowHeader{Type: "board", ID: string(p.ID), Seq: 812},
			Pos:       812, Group: st.groupID, Req: string(p.Req), Kind: p.Kind, Status: "open", Rev: 1,
			Text: p.Text, By: string(p.As), Timestamp: 1, Ed: string(p.As), At: 1, Refs: []string{}, To: []string{}, Task: string(p.Task), What: p.What,
		}
		st.putRow("board", row.ID, row)
	}})
	st.callTool("board_put", map[string]any{"kind": kind, "what": what, "text": text})
}

func decodePutPayload(req any) proto.BoardPut {
	cmd := req.(proto.Cmd)
	var p proto.BoardPut
	json.Unmarshal([]byte(cmd.Env.Payload), &p)
	return p
}

func (st *htbState) openPutCmd(req any) (proto.BoardPut, error) {
	cmd := req.(proto.Cmd)
	known := func(dev string) bool { return dev == st.h.Key.ID() }
	if _, err := identity.OpenCommand(cmd.Env, "", known, st.h.Now()); err != nil {
		return proto.BoardPut{}, fmt.Errorf("open command: %w", err)
	}
	var p proto.BoardPut
	if err := proto.Decode([]byte(cmd.Env.Payload), &p); err != nil {
		return proto.BoardPut{}, fmt.Errorf("decode board put: %w", err)
	}
	return p, nil
}

func (st *htbState) checkSignedBoardPut(_, kind, status string) error {
	p, err := st.openPutCmd(st.home.asked[len(st.home.asked)-1])
	if err != nil {
		return err
	}
	got := [5]string{string(p.As), string(p.Req), string(p.Task), p.Kind, p.Status}
	want := [5]string{st.atlasID, st.req3ID, st.task12, kind, status}
	if got != want || len(p.Refs) != 0 || len(p.To) != 0 {
		return fmt.Errorf("unexpected board put: %+v", p)
	}
	return nil
}

func (st *htbState) checkToolAnswer(_ int, _, wantJSON string) error {
	return st.checkExactAnswer(wantJSON)
}

func (st *htbState) checkExactAnswer(wantJSON string) error {
	if st.err != nil {
		return fmt.Errorf("unexpected error: %v", st.err)
	}
	gotRaw, _ := json.Marshal(st.out)
	var gotVal, wantVal any
	json.Unmarshal(gotRaw, &gotVal)
	json.Unmarshal([]byte(wantJSON), &wantVal)
	if !reflect.DeepEqual(gotVal, wantVal) {
		return fmt.Errorf("got %s, want %s", gotRaw, wantJSON)
	}
	return nil
}

func (st *htbState) callPutWaitingClaim(pos int, status, holderName string) {
	holderID := map[string]string{"Birch": st.birchID}[holderName]
	birchClaim := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: htbID("birchClaim"), Seq: 30},
		Pos:       800, Group: st.groupID, Req: st.req3ID, Kind: "claim", Status: "open", Rev: 1,
		Text: "Birch holds it.", By: holderID, Timestamp: 1, Ed: holderID, At: 1, Refs: []string{}, To: []string{}, What: "internal/conn/switch.go",
	}
	st.putRow("board", birchClaim.ID, birchClaim)
	st.home.steps = append(st.home.steps, htbStep{onSend: func(st *htbState, req any) {
		p := decodePutPayload(req)
		row := proto.BoardRow{
			RowHeader: proto.RowHeader{Type: "board", ID: string(p.ID), Seq: 31},
			Pos:       int64(pos), Group: st.groupID, Req: string(p.Req), Kind: p.Kind, Status: status, Rev: 1,
			Text: p.Text, By: string(p.As), Timestamp: 1, Ed: string(p.As), At: 1, Refs: []string{}, To: []string{}, Task: string(p.Task), What: p.What, Wait: birchClaim.ID,
		}
		st.putRow("board", row.ID, row)
	}})
	st.callTool("board_put", map[string]any{"kind": "claim", "what": "internal/conn/switch.go", "text": "Second claim."})
}

func (st *htbState) callPutCloseEntry(_, entry, status, text string) {
	st.home.steps = append(st.home.steps, htbStep{onSend: func(st *htbState, _ any) {
		row := st.entries[entry]
		row.Status, row.Text, row.Seq, row.Rev = status, text, 50, row.Rev+1
		st.putRow("board", row.ID, row)
	}})
	st.callTool("board_put", map[string]any{"entry": entry, "status": status, "text": text})
}

func (st *htbState) checkClosedPut(status, text string) error {
	p, err := st.openPutCmd(st.home.asked[len(st.home.asked)-1])
	if err != nil {
		return err
	}
	orig := st.entries["E-812"]
	got := [7]string{string(p.ID), p.Status, p.Text, p.Kind, string(p.Req), string(p.Task), p.What}
	want := [7]string{orig.ID, status, text, orig.Kind, orig.Req, orig.Task, orig.What}
	if got != want {
		return fmt.Errorf("unexpected close put: %+v", p)
	}
	return nil
}

func (st *htbState) callPutWithRefs(_, kind, text, ref1, ref2 string) {
	st.home.steps = append(st.home.steps, htbStep{onSend: func(st *htbState, req any) {
		p := decodePutPayload(req)
		st.putRow("board", string(p.ID), proto.BoardRow{
			RowHeader: proto.RowHeader{Type: "board", ID: string(p.ID), Seq: 51}, Pos: 851, Group: st.groupID, Req: string(p.Req), Kind: p.Kind, Status: "open", Rev: 1,
			Text: p.Text, By: string(p.As), Timestamp: 1, Ed: string(p.As), At: 1, Refs: []string{}, To: []string{}, Task: string(p.Task),
		})
	}})
	st.callTool("board_put", map[string]any{"kind": kind, "text": text, "refs": []string{ref1, ref2}})
}

func (st *htbState) checkSentRefs() error {
	p, err := st.openPutCmd(st.home.asked[len(st.home.asked)-1])
	if err != nil {
		return err
	}
	want := []proto.ID{proto.ID(st.entries["E-640"].ID), proto.ID(st.task13)}
	if !slices.Equal(p.Refs, want) {
		return fmt.Errorf("refs = %v, want %v", p.Refs, want)
	}
	return nil
}

func (st *htbState) callPutWithTo(_, kind, text, toName string) {
	st.home.steps = append(st.home.steps, htbStep{onSend: func(st *htbState, req any) {
		p := decodePutPayload(req)
		st.putRow("board", string(p.ID), proto.BoardRow{
			RowHeader: proto.RowHeader{Type: "board", ID: string(p.ID), Seq: 52}, Pos: 852, Group: st.groupID, Req: string(p.Req), Kind: p.Kind, Status: "open", Rev: 1,
			Text: p.Text, By: string(p.As), Timestamp: 1, Ed: string(p.As), At: 1, Refs: []string{}, To: []string{}, Task: string(p.Task),
		})
	}})
	st.callTool("board_put", map[string]any{"kind": kind, "text": text, "to": []string{toName}})
}

func (st *htbState) checkSentTo(name string) error {
	raw := st.home.asked[len(st.home.asked)-1]
	p, err := st.openPutCmd(raw)
	if err != nil {
		return err
	}
	want := []proto.ID{proto.ID(st.birchID)}
	if name != "Birch" || !slices.Equal(p.To, want) {
		return fmt.Errorf("to = %v, want %v", p.To, want)
	}
	if !strings.Contains(raw.(proto.Cmd).Env.Payload, `"named":[`) {
		return fmt.Errorf("missing wire named field: %s", raw.(proto.Cmd).Env.Payload)
	}
	return nil
}

func (st *htbState) checkUnsentFailure(args any, code string) error {
	before := len(st.home.asked)
	st.callTool("board_put", args)
	if len(st.home.asked) != before {
		return fmt.Errorf("sent command unexpectedly")
	}
	if st.err == nil || !strings.HasPrefix(st.err.Error(), code+": ") {
		return fmt.Errorf("got err %v, want prefix %q", st.err, code+": ")
	}
	return nil
}

func (st *htbState) checkBadRefsCall(ref, code string) error {
	return st.checkUnsentFailure(map[string]any{"kind": "blocked", "text": "x", "refs": []string{ref}}, code)
}

func (st *htbState) checkNeitherKindNorEntry(code string) error {
	return st.checkUnsentFailure(map[string]any{"text": "x"}, code)
}

func (st *htbState) checkTaskEntryPut(entry, code string) error {
	if err := st.checkUnsentFailure(map[string]any{"entry": entry, "status": "closed", "text": "x"}, code); err != nil {
		return err
	}
	if want := fmt.Sprintf("entry %q is a task, not a written entry", entry); !strings.Contains(st.err.Error(), want) {
		return fmt.Errorf("got err %v, want it to say %q", st.err, want)
	}
	return nil
}

func (st *htbState) checkSecretLineCall(line, code string) error {
	return st.checkUnsentFailure(map[string]any{"kind": "question", "text": "MODE=test\n" + line + "\nPORT=8000"}, code)
}

func (st *htbState) checkHomeError(code, _ string) error {
	st.home.steps = append(make([]htbStep, len(st.home.asked)), htbStep{wireErr: &proto.WireError{Code: code, Message: "too many entries"}})
	st.callTool("board_put", map[string]any{"kind": "question", "text": "Check limit"})
	if st.err == nil || !strings.HasPrefix(st.err.Error(), code+": ") {
		return fmt.Errorf("got %v, want %s:", st.err, code)
	}
	return nil
}

func (st *htbState) checkMissingReqInGroup(kind, text, code string) error {
	return st.checkUnsentFailure(map[string]any{"kind": kind, "text": text}, code)
}

func (st *htbState) callPutWithReq(_, kind, text, req string) {
	st.home.steps = append(make([]htbStep, len(st.home.asked)), htbStep{onSend: func(st *htbState, req any) {
		p := decodePutPayload(req)
		st.putRow("board", string(p.ID), proto.BoardRow{
			RowHeader: proto.RowHeader{Type: "board", ID: string(p.ID), Seq: 53}, Pos: 853, Group: st.groupID, Req: string(p.Req), Kind: p.Kind, Status: "open", Rev: 1,
			Text: p.Text, By: string(p.As), Timestamp: 1, Ed: string(p.As), At: 1, Refs: []string{}, To: []string{},
		})
	}})
	st.callTool("board_put", map[string]any{"kind": kind, "text": text, "req": req})
}

func (st *htbState) checkGroupPut() error {
	p, err := st.openPutCmd(st.home.asked[len(st.home.asked)-1])
	if err != nil {
		return err
	}
	if string(p.Req) != st.req3ID || p.Task != "" {
		return fmt.Errorf("got req=%q task=%q", p.Req, p.Task)
	}
	return nil
}

func (st *htbState) callMeetingPass(_, req, ready string) {
	st.callTool("meeting_pass", map[string]any{"req": req, "ready": ready == "true"})
}

func (st *htbState) checkMeetingPass(_, ready, wantJSON string) error {
	cmd := st.home.asked[len(st.home.asked)-1].(proto.Cmd)
	var p proto.ReqPass
	if err := proto.Decode([]byte(cmd.Env.Payload), &p); err != nil {
		return err
	}
	if string(p.As) != st.atlasID || string(p.ID) != st.req3ID || p.Ready != (ready == "true") {
		return fmt.Errorf("unexpected req pass: %+v", p)
	}
	return st.checkExactAnswer(wantJSON)
}

func (st *htbState) callBoardReadDefault(_ string) {
	st.callTool("board_read", map[string]any{})
}

func (st *htbState) readResultMap() (map[string]any, error) {
	if st.err != nil {
		return nil, st.err
	}
	raw, _ := json.Marshal(st.out)
	var m map[string]any
	return m, json.Unmarshal(raw, &m)
}

func (st *htbState) checkReadHeader(stage string) error {
	m, err := st.readResultMap()
	if err != nil {
		return err
	}
	req := m["req"].(map[string]any)
	if req["id"] != "REQ-3" || req["title"] != "Show the connection path" || req["stage"] != stage {
		return fmt.Errorf("req = %v", req)
	}
	return nil
}

func (st *htbState) checkReadOrder(a1, a2, a3, a4, a5 string) error {
	m, err := st.readResultMap()
	if err != nil {
		return err
	}
	entries := m["entries"].([]any)
	wants := []string{a1, a2, a3, a4, a5}
	if len(entries) != len(wants) {
		return fmt.Errorf("got %d entries, want %d: %v", len(entries), len(wants), entries)
	}
	for i, w := range wants {
		if err := checkOneReadEntryOrder(entries[i].(map[string]any), w); err != nil {
			return err
		}
	}
	return nil
}

func checkOneReadEntryOrder(got map[string]any, desc string) error {
	fields := strings.Fields(desc)
	if got["id"] != fields[0] || got["kind"] != fields[1] {
		return fmt.Errorf("entry %v does not match %q", got, desc)
	}
	if err := checkReadEntryTextMarkers(got, desc); err != nil {
		return err
	}
	return checkReadEntryDoneFields(got, desc)
}

func checkReadEntryTextMarkers(got map[string]any, desc string) error {
	for _, marker := range []string{"waits for T-12", "working"} {
		if strings.Contains(desc, marker) && !strings.Contains(got["text"].(string), marker) {
			return fmt.Errorf("missing %s: %v", marker, got)
		}
	}
	return nil
}

func checkReadEntryDoneFields(got map[string]any, desc string) error {
	if !strings.Contains(desc, `"done"`) {
		return nil
	}
	meta := [2]any{got["branch"], got["commit"]}
	if meta != [2]any{"t11-proto", "9f2c1ab"} || !strings.Contains(got["text"].(string), "done") {
		return fmt.Errorf("done entry mismatch: %v", got)
	}
	return nil
}

func (st *htbState) checkReadApprovedAndHidden(approver string) error {
	m, err := st.readResultMap()
	if err != nil {
		return err
	}
	entries := m["entries"].([]any)
	e825 := entries[0].(map[string]any)
	if e825["approved"] != approver {
		return fmt.Errorf("E-825 approved = %v, want %s", e825["approved"], approver)
	}
	for _, item := range entries {
		if item.(map[string]any)["id"] == "E-700" {
			return fmt.Errorf("E-700 unexpectedly present")
		}
	}
	return nil
}

func (st *htbState) callBoardReadClosed(_ string) {
	st.callTool("board_read", map[string]any{"closed": true})
}

func (st *htbState) checkE700Present() error {
	m, err := st.readResultMap()
	if err != nil {
		return err
	}
	for _, item := range m["entries"].([]any) {
		if item.(map[string]any)["id"] == "E-700" {
			return nil
		}
	}
	return fmt.Errorf("E-700 missing from %v", m["entries"])
}

func (st *htbState) callBoardReadHistory(_, entry string) {
	rev1, _ := json.Marshal(proto.RevRow{RowHeader: proto.RowHeader{Type: "rev", ID: st.entries[entry].ID + ":1", Seq: 30}, Pos: 30, Group: st.groupID, Entry: st.entries[entry].ID, Req: st.req3ID, N: 1, Kind: "claim", Status: "open", Text: "v1", By: st.atlasID, Timestamp: 100, Refs: []string{}, To: []string{}, What: "internal/conn/switch.go"})
	rev2, _ := json.Marshal(proto.RevRow{RowHeader: proto.RowHeader{Type: "rev", ID: st.entries[entry].ID + ":2", Seq: 31}, Pos: 31, Group: st.groupID, Entry: st.entries[entry].ID, Req: st.req3ID, N: 2, Kind: "claim", Status: "open", Text: "v2", By: st.atlasID, Timestamp: 200, Refs: []string{}, To: []string{}, What: "internal/conn/switch.go"})
	resp, _ := json.Marshal(proto.Fetched{Type: "fetched", Success: proto.Success{Re: 1, OK: true}, Rows: []json.RawMessage{rev2, rev1}, More: false})
	st.home.steps = append(make([]htbStep, len(st.home.asked)), htbStep{reply: string(resp)})
	st.askedBefore = len(st.home.asked)
	st.callTool("board_read", map[string]any{"entry": entry})
}

func (st *htbState) checkTaskEntryRead(kind, words string) error {
	m, err := st.readResultMap()
	if err != nil {
		return err
	}
	entry, versions := m["entry"].(map[string]any), m["versions"].([]any)
	want := `T-12 "Node: report path changes" · "Atlas" · ` + words
	if entry["id"] != "T-12" || entry["kind"] != kind || entry["text"] != want || len(versions) != 0 {
		return fmt.Errorf("result = %v", m)
	}
	if len(st.home.asked) != st.askedBefore {
		return fmt.Errorf("fetched %v", st.home.asked[st.askedBefore:])
	}
	return nil
}

func (st *htbState) checkRevHistoryResult() error {
	fk := st.home.asked[len(st.home.asked)-1].(proto.FetchKind)
	if fk.Kind != "rev" || fk.Entry != st.entries["E-812"].ID {
		return fmt.Errorf("fetch = %+v", fk)
	}
	return st.checkRevVersionsOrder()
}

func (st *htbState) checkRevVersionsOrder() error {
	m, err := st.readResultMap()
	if err != nil {
		return err
	}
	vers := m["versions"].([]any)
	if len(vers) != 2 {
		return fmt.Errorf("versions len = %d", len(vers))
	}
	gotRevs := [2]any{vers[0].(map[string]any)["rev"], vers[1].(map[string]any)["rev"]}
	if gotRevs != [2]any{float64(2), float64(1)} {
		return fmt.Errorf("versions = %v", vers)
	}
	return nil
}

func (st *htbState) callBoardReadArchived(_, req string) {
	b1, _ := json.Marshal(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: htbID("arch1"), Seq: 40}, Pos: 101, Group: st.groupID, Req: st.req1ID, Kind: "agreement", Status: "open", Rev: 1, Text: "A1", By: st.atlasID, Timestamp: 1, Ed: st.atlasID, At: 1, Refs: []string{}, To: []string{}})
	b2, _ := json.Marshal(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: htbID("arch2"), Seq: 41}, Pos: 100, Group: st.groupID, Req: st.req1ID, Kind: "decision", Status: "open", Rev: 1, Text: "A2", By: st.birchID, Timestamp: 1, Ed: st.birchID, At: 1, Refs: []string{}, To: []string{}})
	p1, _ := json.Marshal(proto.Fetched{Type: "fetched", Success: proto.Success{Re: 1, OK: true}, Rows: []json.RawMessage{b1}, More: true})
	p2, _ := json.Marshal(proto.Fetched{Type: "fetched", Success: proto.Success{Re: 2, OK: true}, Rows: []json.RawMessage{b2}, More: false})
	base := len(st.home.asked)
	st.home.steps = append(make([]htbStep, base), htbStep{reply: string(p1)}, htbStep{reply: string(p2)})
	st.callTool("board_read", map[string]any{"req": req})
}

func (st *htbState) checkArchivedFetches() error {
	n := len(st.home.asked)
	f1, f2 := st.home.asked[n-2].(proto.FetchKind), st.home.asked[n-1].(proto.FetchKind)
	if [2]string{f1.Kind, f2.Kind} != [2]string{"board", "board"} || f1.Req != st.req1ID || f2.Before != 101 {
		return fmt.Errorf("fetches = %+v / %+v", f1, f2)
	}
	return st.checkResultEntryCount(2)
}

func (st *htbState) checkResultEntryCount(want int) error {
	m, err := st.readResultMap()
	if err != nil {
		return err
	}
	if len(m["entries"].([]any)) != want {
		return fmt.Errorf("archived entries = %v", m["entries"])
	}
	return nil
}

func (st *htbState) checkFiveSessionToolLists() error {
	lists, err := loadHTBGoldenTools()
	if err != nil {
		return err
	}
	extID := htbID("ext")
	st.putRow("member", extID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: extID, Seq: 60}, Group: st.groupID, Kind: "ai", User: st.alexUsr, Name: "Ext", LastSeen: 1},
		CLI:       "external", Host: st.h.Key.ID(), HostName: "mac", Workspace: "/ext", Allow: []string{}, Approvers: []string{st.alexUsr}, State: "waiting", Path: "local",
	})
	st.h.Sessions.Create(host.Session{SessionKey: host.SessionKey{Group: st.groupID, Member: extID}, Kind: host.GroupSession, Folder: "/ext", Agent: "external", Home: "home-dev", Name: "Ext"})
	tokens := st.createFiveSessionTokens(extID)
	wants := map[string]proto.ToolList{
		"secretary": lists.Secretary,
		"group":     lists.Group,
		"task":      lists.Task,
		"external":  lists.External,
	}
	for kind, tok := range tokens {
		if err := st.verifyMCPToolList(kind, tok, wants[kind]); err != nil {
			return err
		}
	}
	return nil
}

func loadHTBGoldenTools() (proto.ToolLists, error) {
	data, err := os.ReadFile(filepath.Join("..", "internal", "proto", "testdata", "tools.json"))
	if err != nil {
		return proto.ToolLists{}, err
	}
	var lists proto.ToolLists
	return lists, json.Unmarshal(data, &lists)
}

func (st *htbState) createFiveSessionTokens(extID string) map[string]string {
	tokens := map[string]string{"external": extID}
	secKey := host.SessionKey{Group: st.groupID, Member: st.secID}
	grpKey := host.SessionKey{Group: st.groupID, Member: st.birchID}
	st.h.Sessions.Create(host.Session{SessionKey: secKey, Kind: host.GroupSession, Folder: handFolder, Agent: "claude", Home: "home-dev", Name: "Secretary", Secretary: true})
	st.h.Sessions.Create(host.Session{SessionKey: grpKey, Kind: host.GroupSession, Folder: handFolder, Agent: "codex", Home: "home-dev", Name: "Birch"})
	tokens["secretary"] = st.h.Sessions.Admit(secKey, 1, false)
	tokens["group"] = st.h.Sessions.Admit(grpKey, 1, false)
	tokens["task"] = st.h.Sessions.Admit(host.SessionKey{Group: st.groupID, Member: st.atlasID, Task: st.task12}, 1, false)
	return tokens
}

// verifyMCPToolList checks live ServeMCP tools/list for each of the five
// session kinds against tools.json.
func (st *htbState) verifyMCPToolList(kind, token string, want proto.ToolList) error {
	listed, err := listToolsViaMCP(st.h, token)
	if err != nil {
		return fmt.Errorf("%s listTools: %w", kind, err)
	}
	gotByName := map[string]proto.Tool{}
	for _, tl := range listed.Tools {
		raw, _ := json.Marshal(tl.InputSchema)
		var in proto.ToolInput
		json.Unmarshal(raw, &in)
		gotByName[tl.Name] = proto.Tool{Name: tl.Name, InputSchema: in}
	}
	return compareHTBToolList(kind, gotByName, want.Tools)
}

func listToolsViaMCP(h *host.Host, token string) (*mcp.ListToolsResult, error) {
	cConn, sConn := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer cConn.Close()
	go h.ServeMCP(ctx, token, bufio.NewReader(sConn), sConn)
	client := mcp.NewClient(&mcp.Implementation{Name: "htb-test", Version: "1"}, nil)
	sess, err := client.Connect(ctx, &mcp.IOTransport{Reader: cConn, Writer: cConn}, nil)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	return sess.ListTools(ctx, nil)
}

func compareHTBToolList(kind string, gotByName map[string]proto.Tool, wantTools []proto.Tool) error {
	wantNames := map[string]bool{}
	for _, wt := range wantTools {
		wantNames[wt.Name] = true
		if err := checkOneHTBTool(kind, gotByName, wt); err != nil {
			return err
		}
	}
	return checkNoExtraToolNames(kind, gotByName, wantNames)
}

func checkOneHTBTool(kind string, gotByName map[string]proto.Tool, wt proto.Tool) error {
	gt, ok := gotByName[wt.Name]
	if !ok || !reflect.DeepEqual(gt, wt) {
		return fmt.Errorf("%s tool %s: got %+v (ok=%v), want %+v", kind, wt.Name, gt, ok, wt)
	}
	return nil
}

func checkNoExtraToolNames(kind string, gotByName map[string]proto.Tool, wantNames map[string]bool) error {
	for name := range gotByName {
		if name != "approve" && !wantNames[name] {
			return fmt.Errorf("%s unexpectedly listed %s", kind, name)
		}
	}
	return nil
}
