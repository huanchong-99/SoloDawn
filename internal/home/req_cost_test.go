package home_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

var (
	rcostReq1 = id(180)
	rcostReq2 = id(181)
	rcostAI1  = id(182)
	rcostAI2  = id(183)
	rcostTask = id(184)
)

func rcostState(t *testing.T) *home.State {
	t.Helper()
	s := group(t)
	s.AIs[rcostAI1] = ai(rcostAI1, laptop)
	s.AIs[rcostAI2] = ai(rcostAI2, laptop)
	s.Reqs[rcostReq1] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: rcostReq1}, Group: groupID, Num: 1, Title: "Path",
		Stage: "working", Requester: ownerID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: clock,
	}
	s.Reqs[rcostReq2] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: rcostReq2}, Group: groupID, Num: 2, Title: "CSV",
		Stage: "planning", Requester: ownerID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: clock,
	}
	s.Tasks[rcostTask] = proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: rcostTask}, Group: groupID, Num: 1, Req: rcostReq1,
		Title: "Node", Origin: "brief", State: "active", Step: "work", Assignee: rcostAI1, Reviewer: rcostAI2,
		Pass: 90, Depends: []string{}, Created: clock,
	}
	return s
}

func rcostCheckNulls(t *testing.T, row any, allowed ...string) {
	t.Helper()
	raw, err := json.Marshal(row)
	equal(t, err, nil)
	equal(t, proto.UnexpectedNulls(raw, allowed...), []string{})
}

func rcostFindReq(rows []home.Row, reqID string) (proto.ReqRow, int) {
	count := 0
	var found proto.ReqRow
	for _, r := range rows {
		if req, ok := r.Value().(proto.ReqRow); ok && req.ID == reqID {
			found = req
			count++
		}
	}
	return found, count
}

func TestRcostLeavesResultsWithoutRelevantItemsUntouched(t *testing.T) {
	s := rcostState(t)
	s.Tasks[id(185)] = proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id(185)}, Group: groupID, Num: 2, State: "active", Step: "work", Assignee: rcostAI1}
	finisher := home.Finishers["cost"]

	// A result without items is returned as it is.
	noItems := home.Result{Rows: []home.Row{home.RowOf(s.Tasks[rcostTask])}}
	got := finisher(s, nil, disk{}, clock, noItems)
	equal(t, len(got.Rows), 1)
	equal(t, len(got.Items), 0)
	equal(t, finisher(s, nil, disk{}, clock, home.Result{}), home.Result{})

	// Items without a requirement (main line, General task, or unknown req) change no requirement row.
	irrelevant := home.Result{
		Rows: []home.Row{home.RowOf(proto.NoteRow{RowHeader: proto.RowHeader{Type: "note", ID: id(186)}})},
		Items: []home.Item{
			{AI: rcostAI1, Why: "mention", Msg: id(187)},
			{AI: rcostAI1, Why: "mention", Task: id(185), Msg: id(188)},
			{AI: rcostAI1, Why: "board", Req: id(189), Entry: id(190)},
		},
	}
	got = finisher(s, nil, disk{}, clock, irrelevant)
	equal(t, len(got.Rows), 1)
	equal(t, got.Items, irrelevant.Items)
}

// General is no requirement: its cap is 0 and its items are not counted.
func TestRcostLeavesGeneralWithoutCost(t *testing.T) {
	s := rcostState(t)
	s.Reqs[groupID] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: groupID}, Group: groupID, Title: "General",
		Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}, Created: clock,
	}
	s.Tasks[id(185)] = proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id(185)}, Group: groupID, Num: 2, State: "active", Step: "work", Assignee: rcostAI1}
	items := []home.Item{
		{AI: rcostAI1, Why: "board", Req: groupID, Entry: id(190)},
		{AI: rcostAI1, Why: "mention", Task: id(185), Msg: id(188)},
	}
	got := home.Finishers["cost"](s, nil, disk{}, clock, home.Result{Items: items})
	equal(t, len(got.Rows), 0)
	equal(t, got.Items, items)
}

// An item with neither req nor a task of one counts for the requirement of
// the card it names (rc.8 F-4): the secretary's confirmed item of a skipped
// meeting, of a confirmed or a revised brief, and its notice of a colleague's
// confirm card for a meeting. Other messages, a brief without a requirement
// and a message the disk does not hold count for none.
func TestRcostCountsAnItemForTheRequirementOfItsCard(t *testing.T) {
	s := rcostState(t)
	meeting, brief, general, confirm, text := id(202), id(203), id(204), id(205), id(206)
	d := disk{
		meeting: {RowHeader: proto.RowHeader{Type: "msg", ID: meeting}, Kind: "meeting", Body: json.RawMessage(`{"req":"` + rcostReq1 + `"}`)},
		brief:   {RowHeader: proto.RowHeader{Type: "msg", ID: brief}, Kind: "brief", Body: json.RawMessage(`{"req":"` + rcostReq2 + `"}`)},
		general: {RowHeader: proto.RowHeader{Type: "msg", ID: general}, Kind: "brief", Body: json.RawMessage(`{"title":"Step 1"}`)},
		confirm: {RowHeader: proto.RowHeader{Type: "msg", ID: confirm}, Kind: "confirm", Re: &meeting, Body: json.RawMessage(`{"what":"direct"}`)},
		text:    {RowHeader: proto.RowHeader{Type: "msg", ID: text}, Kind: "text", Body: json.RawMessage(`{}`)},
	}
	items := []home.Item{
		{AI: aiID, Why: "confirmed", Msg: meeting},
		{AI: aiID, Why: "confirmed", Msg: brief},
		{AI: aiID, Why: "confirmed", Msg: general},
		{AI: aiID, Why: "notice", Code: "confirm_denied", Msg: confirm},
		{AI: aiID, Why: "mention", Msg: text},
		{AI: aiID, Why: "confirmed", Msg: id(207)},
	}
	out := home.Finishers["cost"](s, nil, d, clock, home.Result{Items: items})
	got1, _ := rcostFindReq(out.Rows, rcostReq1)
	got2, _ := rcostFindReq(out.Rows, rcostReq2)
	equal(t, len(out.Rows), 2)
	equal(t, got1.Cost, []proto.ReqCost{{AI: aiID, Work: 2}})
	equal(t, got2.Cost, []proto.ReqCost{{AI: aiID, Work: 1}})
	equal(t, out.Items, items)
}

func TestRcostCountsMeetAndWorkPerAIAndRequirement(t *testing.T) {
	s := rcostState(t)
	newTask := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id(191)}, Group: groupID, Num: 3, Req: rcostReq2,
		Title: "Export", Origin: "brief", State: "active", Step: "work", Assignee: rcostAI2, Reviewer: rcostAI1,
		Pass: 90, Depends: []string{}, Created: clock,
	}
	req1 := s.Reqs[rcostReq1]
	req1.Cost = []proto.ReqCost{{AI: rcostAI1, Meet: 1, Work: 2}}
	s.Reqs[rcostReq1] = req1
	stagedReq := req1
	stagedReq.Stage = "ready"

	res := home.Result{
		Rows: []home.Row{home.RowOf(stagedReq), home.RowOf(newTask)},
		Items: []home.Item{
			{AI: rcostAI1, Why: "meet", Req: rcostReq2, Msg: id(192)},
			{AI: rcostAI1, Why: "mention", Task: rcostTask, Msg: id(193)},
			{AI: rcostAI2, Why: "review", Task: rcostTask, Msg: id(194)},
			{AI: rcostAI2, Why: "assign", Task: newTask.ID, Msg: newTask.ID},
			{AI: aiID, Why: "notice", Code: "req_ready", Req: rcostReq1},
		},
	}
	out := home.Finishers["cost"](s, nil, disk{}, clock, res)

	// Input state's Cost slice was not mutated before Commit.
	equal(t, s.Reqs[rcostReq1].Cost, []proto.ReqCost{{AI: rcostAI1, Meet: 1, Work: 2}})

	// REQ-1 replaced in place; REQ-2 appended after rows.
	got1, count1 := rcostFindReq(out.Rows, rcostReq1)
	got2, count2 := rcostFindReq(out.Rows, rcostReq2)
	equal(t, []int{count1, count2, len(out.Rows)}, []int{1, 1, 3})
	equal(t, out.Rows[0].Value(), any(got1))
	equal(t, out.Rows[2].Value(), any(got2))
	equal(t, got1.Stage, "ready")
	equal(t, got1.Cost, []proto.ReqCost{
		{AI: rcostAI1, Meet: 1, Work: 3},
		{AI: rcostAI2, Work: 1},
		{AI: aiID, Work: 1},
	})
	equal(t, got2.Cost, []proto.ReqCost{
		{AI: rcostAI1, Meet: 1},
		{AI: rcostAI2, Work: 1},
	})
	rcostCheckNulls(t, got1, "/meeting", "/archived")
	rcostCheckNulls(t, got2, "/meeting", "/archived")

	// Sorted order of touched requirements when appending multiple rows.
	s2 := rcostState(t)
	multi := home.Finishers["cost"](s2, nil, disk{}, clock, home.Result{
		Items: []home.Item{
			{AI: rcostAI1, Why: "meet", Req: rcostReq2, Msg: id(195)},
			{AI: rcostAI1, Why: "board", Req: rcostReq1, Entry: id(196)},
		},
	})
	equal(t, []string{multi.Rows[0].Value().(proto.ReqRow).ID, multi.Rows[1].Value().(proto.ReqRow).ID}, []string{rcostReq1, rcostReq2})
}

func TestRcostEmitsReqOverAtCapAndCountsSecretaryNotice(t *testing.T) {
	finisher := home.Finishers["cost"]

	t.Run("under cap and cap zero emit nothing", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			cap  int
			work int
		}{
			{"one below cap", 3, 1},
			{"cap disabled at zero", 0, 2},
		} {
			s := rcostState(t)
			req := s.Reqs[rcostReq1]
			req.Cap, req.Cost = tc.cap, []proto.ReqCost{{AI: rcostAI1, Work: tc.work}}
			s.Reqs[rcostReq1] = req

			out := finisher(s, nil, disk{}, clock, home.Result{Items: []home.Item{{AI: rcostAI1, Why: "mention", Task: rcostTask, Msg: id(197)}}})
			equal(t, len(out.Rows), 1)
			equal(t, len(out.Items), 1)
			got := out.Rows[0].Value().(proto.ReqRow)
			equal(t, got.Over, false)
		}
	})

	t.Run("exact cap writes req_over message, queues and counts secretary notice, and notifies once", func(t *testing.T) {
		s := rcostState(t)
		req := s.Reqs[rcostReq1]
		req.Cap, req.Cost = 4, []proto.ReqCost{{AI: rcostAI1, Work: 2}, {AI: aiID, Work: 1}}
		s.Reqs[rcostReq1] = req

		cmd := home.Command{PayloadHeader: proto.PayloadHeader{Nonce: proto.ID(id(198))}}
		out := finisher(s, &cmd, disk{}, clock, home.Result{
			Items: []home.Item{{AI: rcostAI1, Why: "mention", Task: rcostTask, Msg: id(199)}},
		})
		equal(t, len(out.Rows), 2)
		msg := out.Rows[0].Value().(proto.MsgRow)
		equal(t, []any{msg.Group, msg.Thread, msg.Main, msg.By, msg.Kind, msg.Timestamp, msg.Text, msg.Mentions, msg.Re},
			[]any{groupID, (*string)(nil), false, "system", "system", int64(clock), "", []string{ownerID}, (*string)(nil)})
		var body proto.ReqOverBody
		equal(t, json.Unmarshal(msg.Body, &body), nil)
		equal(t, body, proto.ReqOverBody{SystemCode: proto.SystemCode{Code: "req_over"}, Req: rcostReq1, N: 4, Cap: 4})
		rcostCheckNulls(t, msg, "/thread", "/re", "/state")
		equal(t, msg.ID == id(198), false)

		equal(t, out.Items, []home.Item{
			{AI: rcostAI1, Why: "mention", Task: rcostTask, Msg: id(199)},
			{AI: aiID, Why: "notice", Code: "req_over", Req: rcostReq1, Msg: msg.ID},
		})
		gotReq := out.Rows[1].Value().(proto.ReqRow)
		equal(t, gotReq.Over, true)
		equal(t, gotReq.Cost, []proto.ReqCost{{AI: rcostAI1, Work: 3}, {AI: aiID, Work: 2}})

		// A further wake-up while already over writes no second req_over.
		s.Commit(out)
		again := finisher(s, nil, disk{}, clock+1000, home.Result{
			Items: []home.Item{{AI: rcostAI1, Why: "mention", Task: rcostTask, Msg: id(200)}},
		})
		equal(t, len(again.Rows), 1)
		equal(t, len(again.Items), 1)
	})

	t.Run("no secretary still records over cleanly", func(t *testing.T) {
		s := rcostState(t)
		s.Group.Secretary = ""
		req := s.Reqs[rcostReq1]
		req.Cap = 1
		s.Reqs[rcostReq1] = req

		out := finisher(s, nil, disk{}, clock, home.Result{
			Items: []home.Item{{AI: rcostAI1, Why: "meet", Req: rcostReq1, Msg: id(201)}},
		})
		equal(t, len(out.Rows), 2)
		msg := out.Rows[0].Value().(proto.MsgRow)
		equal(t, msg.Mentions, []string{req.Requester})
		rcostCheckNulls(t, msg, "/thread", "/re", "/state")
		equal(t, len(out.Items), 1)
		gotReq := out.Rows[1].Value().(proto.ReqRow)
		equal(t, gotReq.Over, true)
		equal(t, gotReq.Cost, []proto.ReqCost{{AI: rcostAI1, Meet: 1}})
	})
}

func TestRcostRunsThroughLoopCommandsAndTimers(t *testing.T) {
	db := runOpen(t)
	grp := proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: groupID, Seq: 1}, Name: "Website", Home: node.ID(),
		Secretary: aiID, Pass: 90, PassFoundation: 70, Limits: proto.Limits{IdleNoticeMinutes: 30}, Created: clock,
	}
	hum := proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: ownerID, Seq: 2}, Group: groupID, Kind: "human", User: browser.ID(), Name: "owner"},
		Role:      "owner", Online: true,
	}
	sec := proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: aiID, Seq: 3}, Group: groupID, Kind: "ai", User: browser.ID(), Name: "sec"},
		Host:      laptop.ID(), Workspace: "/work/sec", Secretary: true, State: "waiting",
	}
	req := proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: rcostReq1, Seq: 4}, Pos: 4, Group: groupID, Num: 1, Title: "Path",
		Stage: "working", Requester: ownerID, Cards: []string{}, Cost: []proto.ReqCost{{AI: aiID, Work: 1}}, Cap: 2, Created: clock,
	}
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: rcostTask, Seq: 5}, Group: groupID, Num: 1, Req: rcostReq1,
		Title: "Node", Origin: "brief", State: "active", Step: "work", Assignee: aiID, Pass: 90, Depends: []string{},
		Stats: proto.TaskStats{Started: clock}, Created: clock,
	}
	equal(t, db.Write(func(tx *store.Tx) error {
		for _, r := range []home.Row{home.RowOf(grp), home.RowOf(hum), home.RowOf(sec), home.RowOf(req), home.RowOf(task)} {
			if _, err := tx.NextSeq(groupID); err != nil {
				return err
			}
			if err := r.Put(tx, groupID, clock); err != nil {
				return err
			}
		}
		return tx.RaiseNum(groupID, 1)
	}), nil)

	w := runStart(t, db, home.NodeTables())
	owner := w.attach(browser)
	owner.watch(groupID, false)

	// A post/text in the thread triggers req_over via Commands.Apply -> Finishers["cost"].
	re := owner.send(groupID, "post", `,"kind":"text","thread":"`+rcostTask+`","main":false,"text":"Check","mentions":["`+aiID+`"],"re":null,"body":{}`)
	frame := owner.next()
	equal(t, strings.Contains(frame, `"code":"req_over"`), true)
	owner.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, re))

	// Raising the cap to 4 and letting the quiet timer fire triggers a second req_over with c == nil.
	re = owner.send(groupID, "req", `,"op":"set","id":"`+rcostReq1+`","cap":4`)
	owner.next()
	owner.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, re))
	w.loop.Tick(time.UnixMilli(clock + 31*60_000))
	quietFrame := owner.next()
	equal(t, strings.Contains(quietFrame, `"code":"req_over"`), true)

	// Verify in store that cost holds 1 initial + 1 mention + 1 first req_over + 1 quiet + 1 second req_over = 5.
	var stored proto.ReqRow
	equal(t, w.db.Write(func(tx *store.Tx) error {
		raw, err := tx.Row(groupID, "req", rcostReq1)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, &stored)
	}), nil)
	equal(t, stored.Over, true)
	equal(t, stored.Cost, []proto.ReqCost{{AI: aiID, Work: 5}})
}
