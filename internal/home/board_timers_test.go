package home_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func btimerState(t *testing.T) *home.State {
	t.Helper()
	s := briefState(t)
	s.Group.Limits = proto.Limits{Rounds: 10, Failures: 3, ReviewRounds: 5, AskDepth: 4, IdleNoticeMinutes: 30}
	s.Reqs[id(40)] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: id(40)}, Group: groupID, Num: 1,
		Title: "Path", Stage: "working", Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: clock - 10_000_000,
	}
	return s
}

func btimerTask(idStr string, num int, assignee, reviewer, state string) proto.TaskRow {
	return proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: idStr, Seq: 5},
		Group:     groupID, Req: id(40), Num: num, Title: "Part", Origin: "brief",
		State: state, Step: "work", Assignee: assignee, Reviewer: reviewer,
		Pass: 90, Depends: []string{}, Stats: proto.TaskStats{Started: clock - 10_000_000}, Created: clock - 10_000_000,
	}
}

func btimerEntry(idStr, req, kind, status, by, task, what string, at int64) proto.BoardRow {
	return proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: idStr, Seq: 6},
		Group:     groupID, Req: req, Kind: kind, Status: status, Rev: 1, Text: idStr,
		By: by, Timestamp: at, Ed: by, At: at, Refs: []string{}, To: []string{}, Task: task, What: what,
	}
}

func btimerAssertReleased(t *testing.T, res home.Result, wantEntry proto.BoardRow, at int64, wantNotice bool) {
	t.Helper()
	if len(res.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(res.Rows))
	}
	gotEntry := res.Rows[0].Value().(proto.BoardRow)
	wantClosed := wantEntry
	wantClosed.Status, wantClosed.Wait, wantClosed.Why, wantClosed.Rev, wantClosed.Ed, wantClosed.At = "closed", "", "released", wantEntry.Rev+1, "system", at
	equal(t, gotEntry, wantClosed)

	gotRev := res.Rows[1].Value().(proto.RevRow)
	wantRev := proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: wantEntry.ID + ":2"}, Group: groupID, Entry: wantEntry.ID,
		Req: wantEntry.Req, N: 2, Kind: "claim", Status: "closed", Text: wantEntry.Text,
		By: "system", Timestamp: at, Refs: []string{}, To: []string{}, What: wantEntry.What, Why: "released",
	}
	equal(t, gotRev, wantRev)

	if !wantNotice {
		equal(t, res.Items, []home.Item(nil))
		return
	}
	equal(t, res.Items, []home.Item{{AI: aiID, Why: "notice", Code: "claim_released", Req: wantEntry.Req, Entry: wantEntry.ID, Task: wantEntry.Task}})
}

func TestBtimerClaimsBoundariesAndCases(t *testing.T) {
	claimsFn := home.Timers["claims"]
	const thirtyMin = int64(30 * 60_000)

	t.Run("offline and limited exact millisecond boundaries and non-away states", func(t *testing.T) {
		for _, awayState := range []string{"offline", "limited"} {
			s := btimerState(t)
			t1 := btimerTask(id(70), 1, briefA, briefB, "active")
			s.Tasks[t1.ID] = t1
			c1 := btimerEntry(id(80), id(40), "claim", "open", briefA, t1.ID, "a.go", clock-1000)
			s.Board[c1.ID] = c1

			mem := s.AIs[briefA]
			mem.State, mem.Since = awayState, clock-thirtyMin
			s.AIs[briefA] = mem

			equal(t, claimsFn(s, &rndDisk{}, clock-1), home.Result{})
			res := claimsFn(s, &rndDisk{}, clock)
			btimerAssertReleased(t, res, c1, clock, true)
		}

		for _, stayState := range []string{"working", "waiting", "dormant", "paused", "takeover"} {
			s := btimerState(t)
			t1 := btimerTask(id(70), 1, briefA, briefB, "active")
			t1.Thread.Last = &proto.ThreadMessage{By: briefA, Timestamp: clock - 1000}
			s.Tasks[t1.ID] = t1
			s.Board[id(80)] = btimerEntry(id(80), id(40), "claim", "open", briefA, t1.ID, "a.go", clock-1000)

			mem := s.AIs[briefA]
			mem.State, mem.Since = stayState, clock-3*60*60_000
			s.AIs[briefA] = mem
			equal(t, claimsFn(s, &rndDisk{}, clock), home.Result{})
		}
	})

	t.Run("paused exact boundary and failed task", func(t *testing.T) {
		s := btimerState(t)
		t1 := btimerTask(id(70), 1, briefA, briefB, "paused")
		t1.Wait = &proto.TaskWait{Kind: "manual", Since: clock - thirtyMin, By: ownerID}
		s.Tasks[t1.ID] = t1
		c1 := btimerEntry(id(80), id(40), "claim", "open", briefA, t1.ID, "a.go", clock-1000)
		s.Board[c1.ID] = c1

		equal(t, claimsFn(s, &rndDisk{}, clock-1), home.Result{})
		btimerAssertReleased(t, claimsFn(s, &rndDisk{}, clock), c1, clock, true)

		// Failed task releases immediately with notice.
		t1.State = "failed"
		s.Tasks[t1.ID] = t1
		btimerAssertReleased(t, claimsFn(s, &rndDisk{}, clock), c1, clock, true)
	})

	t.Run("active quiet task thresholds, wait guard, limit guard, and board activity", func(t *testing.T) {
		s := btimerState(t)
		t1 := btimerTask(id(70), 1, briefA, briefB, "active")
		t1.Thread.Last = &proto.ThreadMessage{By: briefA, Timestamp: clock - 3*60*60_000}
		s.Tasks[t1.ID] = t1

		// Claim itself was written by assignee 60 minutes before clock: activity tracks it.
		c1 := btimerEntry(id(80), id(40), "claim", "open", briefA, t1.ID, "a.go", clock-2*thirtyMin)
		s.Board[c1.ID] = c1

		equal(t, claimsFn(s, &rndDisk{}, clock-1), home.Result{})
		btimerAssertReleased(t, claimsFn(s, &rndDisk{}, clock), c1, clock, true)

		// Reviewer activity on the board does not count as task activity.
		cOld := btimerEntry(id(80), id(40), "claim", "open", briefA, t1.ID, "a.go", clock-3*60*60_000)
		qRev := btimerEntry(id(81), id(40), "question", "open", briefB, t1.ID, "", clock-1000)
		s.Board[cOld.ID], s.Board[qRev.ID] = cOld, qRev
		btimerAssertReleased(t, claimsFn(s, &rndDisk{}, clock), cOld, clock, true)

		// Twice idle_notice_minutes follows the configured limit rather than a fixed hour.
		delete(s.Board, qRev.ID)
		s.Group.Limits.IdleNoticeMinutes = 1
		cShort := btimerEntry(id(80), id(40), "claim", "open", briefA, t1.ID, "a.go", clock-120_000)
		s.Board[cShort.ID] = cShort
		equal(t, claimsFn(s, &rndDisk{}, clock-1), home.Result{})
		btimerAssertReleased(t, claimsFn(s, &rndDisk{}, clock), cShort, clock, true)

		// Non-positive idle_notice_minutes disables quiet claim release.
		for _, limit := range []int{0, -5} {
			s.Group.Limits.IdleNoticeMinutes = limit
			equal(t, claimsFn(s, &rndDisk{}, clock), home.Result{})
		}

		// Active task with a wait, or queued task, is not released for quietness.
		s.Group.Limits.IdleNoticeMinutes = 30
		s.Board[cOld.ID] = cOld
		t1.Wait = &proto.TaskWait{Kind: "approval", Since: clock - 3*60*60_000}
		s.Tasks[t1.ID] = t1
		equal(t, claimsFn(s, &rndDisk{}, clock), home.Result{})

		t1.State, t1.Wait = "queued", nil
		s.Tasks[t1.ID] = t1
		equal(t, claimsFn(s, &rndDisk{}, clock), home.Result{})
	})
}

func TestBtimerClaimsCaseOneRolesWaitingAndTaskless(t *testing.T) {
	claimsFn := home.Timers["claims"]

	t.Run("final task, missing task, or lost role releases without notice even if author is offline", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			setup  func(s *home.State)
			entry  proto.BoardRow
			closed bool
		}{
			{
				name: "done task while author offline suppresses notice",
				setup: func(s *home.State) {
					s.Tasks[id(70)] = btimerTask(id(70), 1, briefA, briefB, "done")
					mem := s.AIs[briefA]
					mem.State, mem.Since = "offline", clock-3*60*60_000
					s.AIs[briefA] = mem
				},
				entry:  btimerEntry(id(80), id(40), "claim", "open", briefA, id(70), "a.go", clock-1000),
				closed: true,
			},
			{
				name:   "cancelled task",
				setup:  func(s *home.State) { s.Tasks[id(70)] = btimerTask(id(70), 1, briefA, briefB, "cancelled") },
				entry:  btimerEntry(id(80), id(40), "claim", "open", briefA, id(70), "a.go", clock-1000),
				closed: true,
			},
			{
				name:   "author no longer assignee or reviewer",
				setup:  func(s *home.State) { s.Tasks[id(70)] = btimerTask(id(70), 1, id(25), briefB, "active") },
				entry:  btimerEntry(id(80), id(40), "claim", "open", briefA, id(70), "a.go", clock-1000),
				closed: true,
			},
			{
				name:   "missing task",
				setup:  func(s *home.State) {},
				entry:  btimerEntry(id(80), id(40), "claim", "open", briefA, id(70), "a.go", clock-1000),
				closed: true,
			},
			{
				name: "reviewer author stays open while active",
				setup: func(s *home.State) {
					t1 := btimerTask(id(70), 1, briefA, briefB, "active")
					t1.Thread.Last = &proto.ThreadMessage{By: briefA, Timestamp: clock - 1000}
					s.Tasks[t1.ID] = t1
				},
				entry:  btimerEntry(id(80), id(40), "claim", "open", briefB, id(70), "a.go", clock-1000),
				closed: false,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := btimerState(t)
				tc.setup(s)
				s.Board[tc.entry.ID] = tc.entry
				res := claimsFn(s, &rndDisk{}, clock)
				if !tc.closed {
					equal(t, res, home.Result{})
					return
				}
				btimerAssertReleased(t, res, tc.entry, clock, false)
			})
		}
	})

	t.Run("waiting claim clears wait, taskless claims and non-live claims stay, no secretary skips notice, paused skips all", func(t *testing.T) {
		s := btimerState(t)
		t1 := btimerTask(id(70), 1, briefA, briefB, "active")
		t1.Thread.Last = &proto.ThreadMessage{By: briefA, Timestamp: clock - 1000}
		s.Tasks[t1.ID] = t1
		t2 := btimerTask(id(71), 2, briefB, briefA, "active")
		t2.Req = "" // General task
		s.Tasks[t2.ID] = t2

		memB := s.AIs[briefB]
		memB.State, memB.Since = "offline", clock-3*60*60_000
		s.AIs[briefB] = memB
		memSec := s.AIs[aiID]
		memSec.State, memSec.Since = "offline", clock-3*60*60_000
		s.AIs[aiID] = memSec

		// Waiting claim of offline briefB on General task t2: released and wait cleared.
		wClaim := btimerEntry(id(82), groupID, "claim", "waiting", briefB, t2.ID, "g.go", clock-1000)
		wClaim.Wait = id(80)
		// Open claim of offline briefB on REQ-1 task t1 (reviewer): released in sorted order before id(82).
		rClaim := btimerEntry(id(81), id(40), "claim", "open", briefB, t1.ID, "a.go", clock-1000)
		// Ignored entries: taskless owner claim, taskless secretary claim, closed/vetoed claims, non-claim entries.
		s.Board[wClaim.ID] = wClaim
		s.Board[rClaim.ID] = rClaim
		s.Board[id(83)] = btimerEntry(id(83), id(40), "claim", "open", ownerID, "", "owner.go", clock-3*60*60_000)
		s.Board[id(84)] = btimerEntry(id(84), id(40), "claim", "open", aiID, "", "sec.go", clock-3*60*60_000)
		s.Board[id(85)] = btimerEntry(id(85), id(40), "claim", "closed", briefB, t1.ID, "c.go", clock-1000)
		s.Board[id(86)] = btimerEntry(id(86), id(40), "claim", "vetoed", briefB, t1.ID, "v.go", clock-1000)
		s.Board[id(87)] = btimerEntry(id(87), id(40), "question", "open", briefB, t1.ID, "", clock-1000)
		s.Board[id(88)] = btimerEntry(id(88), id(40), "blocked", "open", briefB, t1.ID, "", clock-1000)

		res := claimsFn(s, &rndDisk{}, clock)
		equal(t, len(res.Rows), 4)
		equal(t, res.Rows[0].Value().(proto.BoardRow).ID, rClaim.ID)
		gotW := res.Rows[2].Value().(proto.BoardRow)
		equal(t, []any{gotW.ID, gotW.Status, gotW.Wait, gotW.Why}, []any{wClaim.ID, "closed", "", "released"})
		equal(t, res.Rows[3].Value().(proto.RevRow).Wait, "")
		equal(t, res.Items, []home.Item{
			{AI: aiID, Why: "notice", Code: "claim_released", Req: id(40), Entry: rClaim.ID, Task: t1.ID},
			{AI: aiID, Why: "notice", Code: "claim_released", Req: groupID, Entry: wClaim.ID, Task: t2.ID},
		})

		// Without a secretary, claims still close without queuing notices.
		s.Group.Secretary = ""
		resNoSec := claimsFn(s, &rndDisk{}, clock)
		equal(t, []int{len(resNoSec.Rows), len(resNoSec.Items)}, []int{4, 0})

		// Paused group releases nothing.
		s.Group.Secretary = aiID
		s.Group.Paused = &proto.GroupPause{By: ownerID, At: clock - 1000}
		equal(t, claimsFn(s, &rndDisk{}, clock), home.Result{})
	})
}

func TestBtimerStaleBoundariesVersionsAndHooks(t *testing.T) {
	staleFn := home.Timers["board_stale"]
	afterFn := home.After["board_stale"]
	const thirtyMin = int64(30 * 60_000)

	s := btimerState(t)
	qTask := btimerEntry(id(81), id(40), "question", "open", briefB, id(71), "", clock-thirtyMin)
	bNoTask := btimerEntry(id(82), groupID, "blocked", "open", briefA, "", "", clock-thirtyMin)
	// Ignored entries: closed, vetoed, claim, agreement, decision.
	s.Board[qTask.ID] = qTask
	s.Board[bNoTask.ID] = bNoTask
	s.Board[id(83)] = btimerEntry(id(83), id(40), "question", "closed", briefA, "", "", clock-3*60*60_000)
	s.Board[id(84)] = btimerEntry(id(84), id(40), "blocked", "vetoed", briefA, "", "", clock-3*60*60_000)
	s.Board[id(85)] = btimerEntry(id(85), id(40), "claim", "open", briefA, id(70), "a.go", clock-3*60*60_000)
	s.Board[id(86)] = btimerEntry(id(86), id(40), "agreement", "open", briefA, "", "", clock-3*60*60_000)
	s.Board[id(87)] = btimerEntry(id(87), id(40), "decision", "open", briefA, "", "", clock-3*60*60_000)

	// Missing secretary or paused group yields nothing.
	s.Group.Secretary = ""
	equal(t, staleFn(s, &rndDisk{}, clock), home.Result{})
	s.Group.Secretary = aiID
	s.Group.Paused = &proto.GroupPause{By: ownerID, At: clock - 1000}
	equal(t, staleFn(s, &rndDisk{}, clock), home.Result{})
	s.Group.Paused = nil

	// 1 ms before 30 minutes: nothing.
	equal(t, staleFn(s, &rndDisk{}, clock-1), home.Result{})

	// Non-board_stale items passed to After["board_stale"] do not suppress notifications.
	afterFn(s, home.Result{Items: []home.Item{
		{AI: aiID, Why: "board", Code: "board_stale", Entry: qTask.ID},
		{AI: aiID, Why: "notice", Code: "claim_released", Entry: bNoTask.ID},
	}})

	// At exact 30 minutes: both notify in sorted entry ID order.
	res := staleFn(s, &rndDisk{}, clock)
	want := []home.Item{
		{AI: aiID, Why: "notice", Code: "board_stale", Req: id(40), Entry: qTask.ID, Task: id(71)},
		{AI: aiID, Why: "notice", Code: "board_stale", Req: groupID, Entry: bNoTask.ID},
	}
	equal(t, res.Items, want)
	afterFn(s, res)

	// Same version stays suppressed at later times.
	equal(t, staleFn(s, &rndDisk{}, clock+2*60*60_000), home.Result{})

	// Version 2 notifies again 30 minutes after the edit, then suppresses version 2.
	qTask.Rev, qTask.At = 2, clock+5000
	s.Board[qTask.ID] = qTask
	equal(t, staleFn(s, &rndDisk{}, clock+5000+thirtyMin-1), home.Result{})
	next := staleFn(s, &rndDisk{}, clock+5000+thirtyMin)
	equal(t, next.Items, want[:1])
	afterFn(s, next)
	equal(t, staleFn(s, &rndDisk{}, clock+5000+2*thirtyMin), home.Result{})
}

func TestBtimerLoopIntegrationAndRestart(t *testing.T) {
	tables := home.NodeTables()
	localCmds := map[string]home.Func{}
	for k, v := range tables.Commands {
		localCmds[k] = v
	}
	reqID, t1ID := id(40), id(70)
	claimID, quesID := id(80), id(81)
	localCmds["group/create"] = func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
		grp := proto.GroupRow{
			RowHeader: proto.RowHeader{Type: "group", ID: s.ID}, Name: "Timers",
			Home: s.Home, Secretary: aiID, Pass: 90, PassFoundation: 70,
			Limits: proto.Limits{Rounds: 10, Failures: 3, ReviewRounds: 5, IdleNoticeMinutes: 120},
		}
		req := proto.ReqRow{
			RowHeader: proto.RowHeader{Type: "req", ID: reqID}, Group: s.ID, Num: 1,
			Title: "Timers", Stage: "working", Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: c.Now,
		}
		own := person(ownerID, browser, "owner")
		own.Group, own.Kind = s.ID, "human"
		btimerAI := func(memberID, state string) proto.AIMemberRow {
			m := ai(memberID, laptop)
			m.Group, m.Kind, m.State, m.Since = s.ID, "ai", state, c.Now
			return m
		}
		secAI := btimerAI(aiID, "waiting")
		secAI.Secretary = true
		offAI := btimerAI(briefA, "offline")
		liveAI := btimerAI(briefB, "waiting")
		task := btimerTask(t1ID, 1, briefA, briefB, "active")
		task.Stats.Started, task.Created = c.Now, c.Now
		claim := btimerEntry(claimID, reqID, "claim", "open", briefA, t1ID, "a.go", c.Now)
		claimRev := proto.RevRow{
			RowHeader: proto.RowHeader{Type: "rev", ID: claimID + ":1"}, Group: s.ID, Entry: claimID,
			Req: reqID, N: 1, Kind: "claim", Status: "open", Text: claimID, By: briefA, Timestamp: c.Now,
			Refs: []string{}, To: []string{}, What: "a.go",
		}
		ques := btimerEntry(quesID, reqID, "question", "open", briefB, "", "", c.Now)
		quesRev := proto.RevRow{
			RowHeader: proto.RowHeader{Type: "rev", ID: quesID + ":1"}, Group: s.ID, Entry: quesID,
			Req: reqID, N: 1, Kind: "question", Status: "open", Text: quesID, By: briefB, Timestamp: c.Now,
			Refs: []string{}, To: []string{},
		}
		return home.Result{
			Rows: []home.Row{
				home.RowOf(grp), home.RowOf(own),
				home.RowOf(secAI), home.RowOf(offAI), home.RowOf(liveAI),
				home.RowOf(req), home.RowOf(task), home.RowOf(claim), home.RowOf(claimRev), home.RowOf(ques), home.RowOf(quesRev),
			},
			GroupsChanged: true,
		}, nil
	}
	tables.Commands = localCmds

	db := runOpen(t)
	w := runStart(t, db, tables)
	p, host := w.attach(browser), w.attach(laptop)
	p.does(groupID, "group", `,"op":"create"`)
	p.next()
	host.next()
	p.watch(groupID, false)
	host.watch(groupID, true)
	w.loop.Inbox(host.conn)

	const thirtyMin = int64(30 * 60_000)
	// At exact 30 minutes: board_stale notifies quesID and claims releases claimID.
	w.clock.Store(clock + thirtyMin)
	w.loop.Tick(time.UnixMilli(clock + thirtyMin))

	// Each result also carries the requirement row with its cost (the finisher of unit X).
	reqOf := func(raw json.RawMessage) proto.ReqRow {
		var r proto.ReqRow
		equal(t, json.Unmarshal(raw, &r), nil)
		return r
	}
	var hostReq1, ownerReq1 proto.Rows
	equal(t, json.Unmarshal([]byte(host.next()), &hostReq1), nil)
	equal(t, len(hostReq1.Rows), 1)
	r1 := reqOf(hostReq1.Rows[0])
	equal(t, []any{string(r1.ID), r1.Seq, r1.Cost}, []any{string(reqID), int64(12), []proto.ReqCost{{AI: aiID, Work: 1}}})
	equal(t, json.Unmarshal([]byte(p.next()), &ownerReq1), nil)
	equal(t, len(ownerReq1.Rows), 1)
	equal(t, reqOf(ownerReq1.Rows[0]), r1)
	firstPush := inboxDecode(t, host.next())
	var hostRows proto.Rows
	equal(t, json.Unmarshal([]byte(host.next()), &hostRows), nil)
	equal(t, len(hostRows.Rows), 2)
	r2 := reqOf(hostRows.Rows[1])
	equal(t, []any{string(r2.ID), r2.Seq, r2.Cost}, []any{string(reqID), int64(15), []proto.ReqCost{{AI: aiID, Work: 2}}})
	secondPush := inboxDecode(t, host.next())
	var ownerRows proto.Rows
	equal(t, json.Unmarshal([]byte(p.next()), &ownerRows), nil)
	equal(t, len(ownerRows.Rows), 3)
	equal(t, reqOf(ownerRows.Rows[2]), r2)
	equal(t, []any{firstPush.Items[0].Item.Code, firstPush.Items[0].Item.Entry, firstPush.Items[0].Item.Req, firstPush.Items[0].Item.Task},
		[]any{"board_stale", proto.ID(quesID), proto.ID(reqID), proto.ID("")})
	equal(t, []any{secondPush.Items[0].Item.Code, secondPush.Items[0].Item.Entry, secondPush.Items[0].Item.Req, secondPush.Items[0].Item.Task},
		[]any{"claim_released", proto.ID(claimID), proto.ID(reqID), proto.ID(t1ID)})

	// Acknowledge both items, then restart.
	w.loop.Ack(host.conn, proto.Ack{Type: "ack", Group: proto.ID(groupID), Item: firstPush.Items[0].Item.Item})
	w.loop.Ack(host.conn, proto.Ack{Type: "ack", Group: proto.ID(groupID), Item: secondPush.Items[0].Item.Item})
	w.idle()

	// After restart, in-memory stale tracking starts empty and notifies once again.
	w.loop.Close()
	w2 := runStart(t, db, tables)
	w2.clock.Store(clock + 2*thirtyMin)
	host2 := w2.attach(laptop)
	w2.loop.Inbox(host2.conn)
	w2.loop.Tick(time.UnixMilli(clock + 2*thirtyMin))
	again := inboxDecode(t, host2.next())
	equal(t, []any{len(again.Items), again.Items[0].Item.Code, again.Items[0].Item.Entry},
		[]any{1, "board_stale", proto.ID(quesID)})
	host2.quiet()
}
