package host

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

const (
	bvGroupID = "rZNvy-1jH6Z-BcPqA5U5BQ"
	bvReq3ID  = "w_e99TfEZyQ5LEQo5H4EwQ"
	bvReq4ID  = "x_e99TfEZyQ5LEQo5H4EwQ"
	bvAtlasID = "1PC8WineBrUQ-apCjx7tug"
	bvBirchID = "LXCZmuGAXkvO-bSrOkuCfw"
	bvCedarID = "2PC8WineBrUQ-apCjx7tug"
	bvAlexID  = "4xq2Q8RPeg7IJLWdEZTWDQ"
	bvBobID   = "5xq2Q8RPeg7IJLWdEZTWDQ"
	bvAlexUsr = "userAlex0000000000000A"
	bvBobUsr  = "userBob00000000000000A"
)

func putBVRow(t *testing.T, h *Host, r, id string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	h.Rows.Put(bvGroupID, r, id, raw)
}

func seedBVFixture(t *testing.T) *Host {
	t.Helper()
	h, _ := seamHost(t, seamStore(t))
	putBVRow(t, h, "group", bvGroupID, proto.GroupRow{
		RowHeader:      proto.RowHeader{Type: "group", ID: bvGroupID, Seq: 1},
		Name:           "Team",
		Home:           "home-1",
		Secretary:      bvCedarID,
		Pass:           90,
		PassFoundation: 70,
		Limits:         proto.Limits{Rounds: 10, ReviewRounds: 5, WakesPerHour: 20, TurnMinutes: 60, Failures: 3, AskDepth: 4, AskWaitS: 45, ApprovalWaitS: 600, IdleNoticeMinutes: 30},
		Created:        1_763_600_000_000,
		Reqs:           4,
	})
	putBVRow(t, h, "member", bvAlexID, proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: bvAlexID, Seq: 2}, Group: bvGroupID, Kind: "human", User: bvAlexUsr, Name: "Alex", LastSeen: 1},
		Role:      "owner",
		Online:    true,
	})
	putBVRow(t, h, "member", bvBobID, proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: bvBobID, Seq: 3}, Group: bvGroupID, Kind: "human", User: bvBobUsr, Name: "Bob", LastSeen: 1},
		Role:      "member",
		Online:    true,
	})
	// AI members share bvAlexUsr as owner to verify humanUser mapping ignores AIs.
	putBVRow(t, h, "member", bvAtlasID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: bvAtlasID, Seq: 4}, Group: bvGroupID, Kind: "ai", User: bvAlexUsr, Name: "Atlas", LastSeen: 1},
		CLI:       "claude", Host: "host-a", HostName: "mac", Workspace: "/repo/a", Allow: []string{}, Approvers: []string{bvAlexUsr}, State: "working", Path: "local",
	})
	putBVRow(t, h, "member", bvBirchID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: bvBirchID, Seq: 5}, Group: bvGroupID, Kind: "ai", User: bvAlexUsr, Name: "Birch", LastSeen: 1},
		CLI:       "codex", Host: "host-a", HostName: "mac", Workspace: "/repo/b", Allow: []string{}, Approvers: []string{bvAlexUsr}, State: "waiting", Path: "local",
	})
	putBVRow(t, h, "member", bvCedarID, proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: bvCedarID, Seq: 6}, Group: bvGroupID, Kind: "ai", User: bvBobUsr, Name: "Cedar", LastSeen: 1},
		CLI:       "claude", Host: "host-a", HostName: "mac", Workspace: "/repo/a", Allow: []string{}, Approvers: []string{bvBobUsr}, State: "dormant", Path: "local",
	})
	putBVRow(t, h, "req", bvReq3ID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: bvReq3ID, Seq: 7},
		Pos:       100, Group: bvGroupID, Num: 3, Title: "Show the connection path", Stage: "working",
		Requester: bvAlexID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1,
	})
	return h
}

func bvBaseTask(id string, num int) proto.TaskRow {
	return proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id, Seq: int64(100 + num)},
		Group:     bvGroupID,
		Num:       num,
		Title:     "Node: report path changes",
		Origin:    "brief",
		Brief:     "brief1________________A",
		State:     "active",
		Step:      "work",
		Assignee:  bvAtlasID,
		Reviewer:  bvBirchID,
		Pass:      90,
		Depends:   []string{},
		Stats:     proto.TaskStats{Started: 1},
		Created:   1,
		Req:       bvReq3ID,
	}
}

func assertBVTaskCase(t *testing.T, h *Host, req string, includeClosed bool, wantGroup, wantWords, wantText string) {
	t.Helper()
	got := boardEntries(h, bvGroupID, req)
	if includeClosed {
		got = boardEntriesAll(h, bvGroupID, req)
	}
	e, ok := byEntryID(got)["T-12"]
	if !ok {
		t.Fatalf("T-12 missing from %+v", got)
	}
	bvAssertEq(t, "group", e.Group, wantGroup)
	bvAssertEq(t, "words", e.Words, wantWords)
	if wantText != "" {
		bvAssertEq(t, "text", e.Text, wantText)
	}
}

func TestBoardMappingCasesM1ToM23(t *testing.T) {
	runCase := func(name string, setup func(t *testing.T, h *Host), req string, includeClosed bool, wantGroup, wantWords, wantText string) {
		t.Run(name, func(t *testing.T) {
			h := seedBVFixture(t)
			setup(t, h)
			assertBVTaskCase(t, h, req, includeClosed, wantGroup, wantWords, wantText)
		})
	}

	runCase("M1_done_passed", func(t *testing.T, h *Host) {
		task := bvBaseTask("t12___________________A", 12)
		task.State, task.Step = "done", "review"
		task.Review = &proto.Review{Round: 1, Score: 94, OK: true, By: bvBirchID, Report: "r1", At: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, bvReq3ID, false, "Done", "passed 94 of 90", "")

	runCase("M2_done_branch_commit", func(t *testing.T, h *Host) {
		task := bvBaseTask("t12___________________A", 12)
		task.State, task.Step, task.Branch, task.Commit = "done", "review", "t11-proto", "9f2c1ab"
		task.Review = &proto.Review{Round: 1, Score: 94, OK: true, By: bvBirchID, Report: "r1", At: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, bvReq3ID, false, "Done", "passed 94 of 90 · branch t11-proto, commit 9f2c1ab", "")

	runCase("M3_done_accept", func(t *testing.T, h *Host) {
		task := bvBaseTask("t12___________________A", 12)
		task.State, task.Step, task.Accept = "done", "review", true
		task.Review = &proto.Review{Round: 1, Score: 95, OK: true, By: bvBirchID, Report: "r1", At: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, bvReq3ID, false, "Done", "REQ-3 accepted", "")

	runCase("M4_cancelled", func(t *testing.T, h *Host) {
		task := bvBaseTask("t12___________________A", 12)
		task.State = "cancelled"
		putBVRow(t, h, "task", task.ID, task)
	}, bvReq3ID, true, "Claims", "cancelled", "")

	runCase("M5_cancelled_accept_failed", func(t *testing.T, h *Host) {
		task := bvBaseTask("t12___________________A", 12)
		task.State, task.Accept = "cancelled", true
		task.Review = &proto.Review{Round: 1, Failed: 1, Score: 62, OK: false, By: bvBirchID, Report: "r1", At: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, bvReq3ID, true, "Claims", "not passed, 62 of 90", "")

	runCase("M6_cancelled_non_accept_failed_review", func(t *testing.T, h *Host) {
		task := bvBaseTask("t12___________________A", 12)
		task.State = "cancelled"
		task.Review = &proto.Review{Round: 1, Failed: 1, Score: 62, OK: false, By: bvBirchID, Report: "r1", At: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, bvReq3ID, true, "Claims", "cancelled", "")

	runCase("M7_queued_depends_sorted", func(t *testing.T, h *Host) {
		t9 := bvBaseTask("t09___________________A", 9)
		t9.State = "done"
		t10 := bvBaseTask("t10___________________A", 10)
		t10.State, t10.Wait = "queued", &proto.TaskWait{Kind: "busy", Since: 1}
		t11 := bvBaseTask("t11___________________A", 11)
		t11.State = "active"
		t12 := bvBaseTask("t12___________________A", 12)
		t12.State, t12.Wait = "queued", &proto.TaskWait{Kind: "depends", Since: 1}
		t12.Depends = []string{t9.ID, t11.ID, t10.ID, "missingTask___________A"}
		putBVRow(t, h, "task", t9.ID, t9)
		putBVRow(t, h, "task", t10.ID, t10)
		putBVRow(t, h, "task", t11.ID, t11)
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", "waits for T-10, T-11", "")

	runCase("M8_queued_accept", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.State, t12.Accept = "queued", true
		t12.Wait = &proto.TaskWait{Kind: "depends", Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", "waits for the other tasks", "")

	runCase("M9_queued_busy", func(t *testing.T, h *Host) {
		t9 := bvBaseTask("t09___________________A", 9)
		t9.State, t9.Assignee = "active", bvAtlasID
		t12 := bvBaseTask("t12___________________A", 12)
		t12.State, t12.Assignee = "queued", bvAtlasID
		t12.Wait = &proto.TaskWait{Kind: "busy", Since: 1}
		putBVRow(t, h, "task", t9.ID, t9)
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", `waits for the folder: T-9 ("Atlas")`, "")

	runCase("M10_failed", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.State = "failed"
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", "stopped; waits for a person", "")

	runCase("M11_paused_manual", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.State, t12.Wait = "paused", &proto.TaskWait{Kind: "manual", By: bvAlexID, Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", `paused by "Alex"`, "")

	runCase("M12_paused_rounds", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.State, t12.Wait = "paused", &proto.TaskWait{Kind: "rounds", Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", "paused after 10 rounds", "")

	runCase("M13_paused_preempted", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.State, t12.Wait = "paused", &proto.TaskWait{Kind: "preempted", Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", "interrupted by its owner", "")

	runCase("M14_active_wait_approval", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Wait = &proto.TaskWait{Kind: "approval", Who: []string{bvAlexUsr}, Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", `waits for "Alex" (approval)`, "")

	runCase("M15_active_wait_decision", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Wait = &proto.TaskWait{Kind: "decision", Who: []string{bvAlexUsr, bvBobUsr}, Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", `waits for "Alex", "Bob" (decision)`, "")

	runCase("M16_active_wait_confirm", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Wait = &proto.TaskWait{Kind: "confirm", Who: []string{bvBobUsr}, Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", `waits for "Bob" (confirm)`, "")

	runCase("M17_active_wait_reviewer", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Step, t12.Reviewer = "review", ""
		t12.Wait = &proto.TaskWait{Kind: "reviewer", Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", "waits for a reviewer", "")

	runCase("M18_active_in_review", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Step, t12.Wait = "review", nil
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Claims", `submitted · in review by "Birch"`, "")

	runCase("M19_active_sent_back", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Review = &proto.Review{Round: 2, Failed: 2, Score: 62, OK: false, By: bvBirchID, Report: "r2", At: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Claims", "sent back · 62 of 90 · round 2 of 5", "")

	runCase("M20_active_working", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Claims", "working", "")

	runCase("M21_active_sent_back_plus_wait", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Review = &proto.Review{Round: 1, Failed: 1, Score: 62, OK: false, By: bvBirchID, Report: "r1", At: 1}
		t12.Wait = &proto.TaskWait{Kind: "approval", Who: []string{bvAlexUsr}, Since: 1}
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Blocked", `waits for "Alex" (approval)`, "")

	runCase("M22_general_section", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Req = ""
		putBVRow(t, h, "task", t12.ID, t12)
	}, "", false, "Claims", "working", "")

	runCase("M23_no_reviewer", func(t *testing.T, h *Host) {
		t12 := bvBaseTask("t12___________________A", 12)
		t12.Reviewer = ""
		putBVRow(t, h, "task", t12.ID, t12)
	}, bvReq3ID, false, "Claims", "working", `T-12 "Node: report path changes" · "Atlas" · working`)
}

func TestBoardOutOf23MappingFallbacksAndQuoting(t *testing.T) {
	runFallback := func(name string, setup func(*Host, proto.TaskRow), wantGroup, wantKind, wantStatus, wantState string) {
		t.Run(name, func(t *testing.T) {
			h := seedBVFixture(t)
			task := bvBaseTask("t12___________________A", 12)
			setup(h, task)
			got := byEntryID(boardEntriesAll(h, bvGroupID, bvReq3ID))["T-12"]
			bvAssertEq(t, "group", got.Group, wantGroup)
			bvAssertEq(t, "kind", got.Kind, wantKind)
			bvAssertEq(t, "status", got.Status, wantStatus)
			bvAssertEq(t, "words", got.Words, wantState)
			wantLine := "T-12 Node: report path changes · " + wantState
			bvAssertEq(t, "text", got.Text, wantLine)
			bvAssertEq(t, "boardTaskLine", boardTaskLine(got, bvAtlasID), wantLine)
			bvAssertEq(t, "plain", got.Plain, true)
		})
	}

	runFallback("1_done_without_review", func(h *Host, task proto.TaskRow) {
		task.State, task.Step = "done", "review"
		putBVRow(t, h, "task", task.ID, task)
	}, "Done", "done", "open", "done")

	runFallback("2a_done_accept_missing_req", func(h *Host, task proto.TaskRow) {
		task.State, task.Step, task.Accept, task.Req = "done", "review", true, "missingReq____________A"
		putBVRow(t, h, "task", task.ID, task)
		got := byEntryID(boardEntriesAll(h, bvGroupID, "missingReq____________A"))["T-12"]
		bvAssertEq(t, "missing req text", got.Text, "T-12 Node: report path changes · done")
		task.Req = bvReq3ID
		task.State = "queued"
		task.Wait = nil
		// Keep a valid T-12 in bvReq3ID so runFallback checks the General case below.
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "queued")

	t.Run("2_done_accept_missing_or_general_req", func(t *testing.T) {
		h := seedBVFixture(t)
		t1 := bvBaseTask("t01___________________A", 1)
		t1.State, t1.Step, t1.Accept, t1.Req = "done", "review", true, "missingReq____________A"
		putBVRow(t, h, "task", t1.ID, t1)
		e1 := byEntryID(boardEntries(h, bvGroupID, "missingReq____________A"))["T-1"]
		bvAssertEq(t, "missing req fallback", e1.Text, "T-1 Node: report path changes · done")
		bvAssertEq(t, "missing req words", e1.Words, "done")

		putBVRow(t, h, "req", bvGroupID, proto.ReqRow{
			RowHeader: proto.RowHeader{Type: "req", ID: bvGroupID, Seq: 99},
			Pos:       5, Group: bvGroupID, Num: 0, Title: "General", Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}, Created: 1,
		})
		t2 := bvBaseTask("t02___________________A", 2)
		t2.State, t2.Step, t2.Accept, t2.Req = "done", "review", true, bvGroupID
		putBVRow(t, h, "task", t2.ID, t2)
		e2 := byEntryID(boardEntries(h, bvGroupID, ""))["T-2"]
		bvAssertEq(t, "general req fallback", e2.Text, "T-2 Node: report path changes · done")
		bvAssertEq(t, "general req words", e2.Words, "done")
	})

	runFallback("3_queued_depends_all_done", func(h *Host, task proto.TaskRow) {
		t9 := bvBaseTask("t09___________________A", 9)
		t9.State = "done"
		putBVRow(t, h, "task", t9.ID, t9)
		task.State, task.Wait, task.Depends = "queued", &proto.TaskWait{Kind: "depends", Since: 1}, []string{t9.ID}
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "queued")

	runFallback("4_queued_busy_no_started_task", func(h *Host, task proto.TaskRow) {
		task.State, task.Wait = "queued", &proto.TaskWait{Kind: "busy", Since: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "queued")

	runFallback("5_queued_unknown_wait", func(h *Host, task proto.TaskRow) {
		task.State, task.Wait = "queued", &proto.TaskWait{Kind: "other", Since: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "queued")

	runFallback("6_paused_unknown_wait", func(h *Host, task proto.TaskRow) {
		task.State, task.Wait = "paused", &proto.TaskWait{Kind: "other", Since: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "paused")

	runFallback("7a_active_card_wait_empty_who", func(h *Host, task proto.TaskRow) {
		task.Wait = &proto.TaskWait{Kind: "approval", Since: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "active")

	runFallback("7b_active_unknown_wait_kind", func(h *Host, task proto.TaskRow) {
		task.Wait = &proto.TaskWait{Kind: "unknown", Since: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "active")

	runFallback("8_unknown_task_state", func(h *Host, task proto.TaskRow) {
		task.State = "retired"
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "retired")

	runFallback("9_active_review_without_reviewer", func(h *Host, task proto.TaskRow) {
		task.Step, task.Reviewer = "review", ""
		putBVRow(t, h, "task", task.ID, task)
	}, "Claims", "claim", "open", "active")

	runFallback("10_active_unknown_step", func(h *Host, task proto.TaskRow) {
		task.Step = "other"
		putBVRow(t, h, "task", task.ID, task)
	}, "Claims", "claim", "open", "active")

	runFallback("11_paused_manual_without_by", func(h *Host, task proto.TaskRow) {
		task.State, task.Wait = "paused", &proto.TaskWait{Kind: "manual", Since: 1}
		putBVRow(t, h, "task", task.ID, task)
	}, "Blocked", "blocked", "open", "paused")

	t.Run("raw_quotes_without_backslash_and_raw_id_for_gone_member", func(t *testing.T) {
		h := seedBVFixture(t)
		putBVRow(t, h, "member", "aiQuote_______________A", proto.AIMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: "aiQuote_______________A", Seq: 9}, Group: bvGroupID, Kind: "ai", User: bvAlexUsr, Name: `Atlas "Q"`, LastSeen: 1},
			CLI:       "claude", Host: "host-a", HostName: "mac", Workspace: "/repo/q", Allow: []string{}, Approvers: []string{bvAlexUsr}, State: "working", Path: "local",
		})
		task := bvBaseTask("t12___________________A", 12)
		task.Title = `Fix "path" event`
		task.Assignee = "aiQuote_______________A"
		task.Reviewer = "goneReviewer__________A"
		putBVRow(t, h, "task", task.ID, task)
		got := byEntryID(boardEntries(h, bvGroupID, bvReq3ID))["T-12"]
		bvAssertEq(t, "unescaped quotes and raw member", got.Text, `T-12 "Fix "path" event" · "Atlas "Q"", review "goneReviewer__________A" · working`)
	})
}

func TestBoardOrderGeneralWrittenEntriesAndHelpers(t *testing.T) {
	h := seedBVFixture(t)
	putBVRow(t, h, "req", bvReq4ID, proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: bvReq4ID, Seq: 8},
		Pos:       110, Group: bvGroupID, Num: 4, Title: "Other", Stage: "working",
		Requester: bvAlexID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: 1,
	})
	seedBVOrderEntries(t, h)

	open := boardEntries(h, bvGroupID, bvReq3ID)
	gotIDs := entryIDs(open)
	wantOpen := []string{"E-825", "E-830", "E-822", "T-13", "E-820", "T-12", "T-14", "E-812", "E-813", "T-11"}
	if !slices.Equal(gotIDs, wantOpen) {
		t.Fatalf("open order = %v, want %v", gotIDs, wantOpen)
	}
	verifyBVMetadata(t, open)

	all := boardEntriesAll(h, bvGroupID, bvReq3ID)
	wantAll := []string{"E-825", "E-830", "E-832", "E-822", "T-13", "E-820", "T-10", "T-12", "T-14", "E-700", "E-812", "E-813", "T-11"}
	if !slices.Equal(entryIDs(all), wantAll) {
		t.Fatalf("all order = %v, want %v", entryIDs(all), wantAll)
	}

	generalEmpty := boardEntries(h, bvGroupID, "")
	generalGroup := boardEntries(h, bvGroupID, bvGroupID)
	if !slices.Equal(entryIDs(generalEmpty), []string{"T-15", "E-900"}) || !slices.Equal(entryIDs(generalGroup), []string{"T-15", "E-900"}) {
		t.Fatalf("general entries = %v / %v", entryIDs(generalEmpty), entryIDs(generalGroup))
	}

	fetched := boardEntriesWithBoards(h, bvGroupID, bvReq3ID, []proto.BoardRow{{
		RowHeader: proto.RowHeader{Type: "board", ID: "bdArch________________A", Seq: 999},
		Pos:       950, Group: bvGroupID, Req: bvReq3ID, Kind: "agreement", Status: "open", Rev: 1,
		Text: "Archived agreement", By: bvAtlasID, Timestamp: 1, Ed: bvAtlasID, At: 1, Refs: []string{}, To: []string{},
	}}, false)
	if !slices.Equal(entryIDs(fetched), []string{"E-950", "T-13", "T-12", "T-14", "T-11"}) {
		t.Fatalf("fetched order = %v", entryIDs(fetched))
	}
}

func seedBVOrderEntries(t *testing.T, h *Host) {
	t.Helper()
	t10 := bvBaseTask("t10___________________A", 10)
	t10.State = "cancelled"
	t11 := bvBaseTask("t11___________________A", 11)
	t11.State, t11.Step = "done", "review"
	t11.Review = &proto.Review{Round: 1, Score: 94, OK: true, By: bvBirchID, Report: "r11", At: 1}
	t12 := bvBaseTask("t12___________________A", 12)
	t13 := bvBaseTask("t13___________________A", 13)
	t13.State, t13.Wait = "queued", &proto.TaskWait{Kind: "depends", Since: 1}
	t13.Depends = []string{t12.ID}
	t14 := bvBaseTask("t14___________________A", 14)
	t14.Fixes = t12.ID
	t15 := bvBaseTask("t15___________________A", 15)
	t15.Req = ""
	for _, task := range []proto.TaskRow{t10, t11, t12, t13, t14, t15} {
		putBVRow(t, h, "task", task.ID, task)
	}
	h.Rows.Put(bvGroupID, "task", "goneTask", json.RawMessage(`{"r":"task","id":"goneTask","seq":99,"gone":true}`))
	h.Rows.Put(bvGroupID, "member", "goneMem", json.RawMessage(`{"r":"member","id":"goneMem","seq":99,"gone":true}`))
	h.Rows.Put(bvGroupID, "board", "goneBrd", json.RawMessage(`{"r":"board","id":"goneBrd","seq":99,"gone":true}`))
	h.Rows.Put(bvGroupID, "req", "goneReq", json.RawMessage(`{"r":"req","id":"goneReq","seq":99,"gone":true}`))

	rows := []proto.BoardRow{
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd812_________________A", Seq: 930}, Pos: 812, Group: bvGroupID, Req: bvReq3ID, Kind: "claim", Status: "open", Rev: 2, Text: "Switch.", By: bvAtlasID, Ed: bvAtlasID, At: 2, Refs: []string{}, To: []string{}, Task: t12.ID, What: "switch.go"},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd813_________________A", Seq: 931}, Pos: 813, Group: bvGroupID, Req: bvReq3ID, Kind: "claim", Status: "waiting", Rev: 1, Text: "Wait.", By: bvBirchID, Ed: bvBirchID, At: 2, Refs: []string{}, To: []string{}, What: "switch.go", Wait: "bd812_________________A"},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd700_________________A", Seq: 920}, Pos: 700, Group: bvGroupID, Req: bvReq3ID, Kind: "claim", Status: "closed", Rev: 2, Text: "Released.", By: bvBirchID, Ed: "system", At: 2, Refs: []string{}, To: []string{}, Task: t12.ID, What: "old.go", Why: "released"},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd820_________________A", Seq: 932}, Pos: 820, Group: bvGroupID, Req: bvReq3ID, Kind: "blocked", Status: "open", Rev: 1, Text: "Blocked.", By: bvBirchID, Ed: bvBirchID, At: 2, Refs: []string{"bd812_________________A", t12.ID, "missingRef"}, To: []string{}},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd822_________________A", Seq: 933}, Pos: 822, Group: bvGroupID, Req: bvReq3ID, Kind: "question", Status: "open", Rev: 1, Text: "Fields?", By: bvBirchID, Ed: bvBirchID, At: 2, Refs: []string{}, To: []string{bvAtlasID}},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd825_________________A", Seq: 934}, Pos: 825, Group: bvGroupID, Req: bvReq3ID, Kind: "agreement", Status: "open", Rev: 3, Text: "Fields.", By: bvAtlasID, Ed: bvAlexID, At: 3, Refs: []string{}, To: []string{bvAtlasID, bvBirchID}, OK: &proto.BoardApproval{By: bvAlexID, At: 3}},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd830_________________A", Seq: 935}, Pos: 830, Group: bvGroupID, Req: bvReq3ID, Kind: "decision", Status: "open", Rev: 1, Text: "Top bar.", By: bvCedarID, Ed: bvCedarID, At: 2, Refs: []string{"bd822_________________A"}, To: []string{}, OK: &proto.BoardApproval{By: bvAlexID, At: 2, Card: "card1"}},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd832_________________A", Seq: 936}, Pos: 832, Group: bvGroupID, Req: bvReq3ID, Kind: "decision", Status: "vetoed", Rev: 2, Text: "Hidden.", By: bvAtlasID, Ed: bvAlexID, At: 4, Refs: []string{}, To: []string{}, Veto: &proto.BoardVetoInfo{By: bvAlexID, At: 4, Text: "Too hidden"}},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd900_________________A", Seq: 937}, Pos: 900, Group: bvGroupID, Req: bvGroupID, Kind: "claim", Status: "open", Rev: 1, Text: "General claim.", By: bvAtlasID, Ed: bvAtlasID, At: 2, Refs: []string{}, To: []string{}, What: "README"},
		{RowHeader: proto.RowHeader{Type: "board", ID: "bd901_________________A", Seq: 938}, Pos: 901, Group: bvGroupID, Req: bvReq4ID, Kind: "question", Status: "open", Rev: 1, Text: "Other req.", By: bvAtlasID, Ed: bvAtlasID, At: 2, Refs: []string{}, To: []string{}},
	}
	for _, r := range rows {
		putBVRow(t, h, "board", r.ID, r)
	}
}

func bvAssertEq[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: got %v, want %v", name, got, want)
	}
}

func bvAssertSliceEq(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s: got %v, want %v", name, got, want)
	}
}

func verifyBVMetadata(t *testing.T, entries []boardEntry) {
	t.Helper()
	byID := byEntryID(entries)
	e825 := byID["E-825"]
	bvAssertEq(t, "E-825.Approved", e825.Approved, "Alex")
	bvAssertSliceEq(t, "E-825.To", e825.To, []string{"Atlas", "Birch"})
	bvAssertSliceEq(t, "E-820.Refs", byID["E-820"].Refs, []string{"E-812", "T-12", "missingRef"})
	bvAssertEq(t, "E-813.Wait", byID["E-813"].Wait, "E-812")
	bvAssertEq(t, "E-813.WaitHolder", byID["E-813"].WaitHolder, "Atlas")
	bvAssertEq(t, "T-12 as Atlas", boardTaskLine(byID["T-12"], bvAtlasID), `T-12 "Node: report path changes" · you, review "Birch" · working`)
	bvAssertEq(t, "T-12 as Birch", boardTaskLine(byID["T-12"], bvBirchID), `T-12 "Node: report path changes" · "Atlas", review you · working`)
	bvAssertEq(t, "T-14.Fixes", byID["T-14"].Fixes, "T-12")
	bvAssertEq(t, "T-14.Status", byID["T-14"].Status, "open")
	verifyBVReviewAndClosed(t, byID)
}

func verifyBVReviewAndClosed(t *testing.T, byID map[string]boardEntry) {
	t.Helper()
	t11 := byID["T-11"]
	if t11.Review == nil {
		t.Fatal("T-11 missing review")
	}
	bvAssertEq(t, "T-11.Score", t11.Review.Score, 94)
	bvAssertEq(t, "T-11.Pass", t11.Review.Pass, 90)
	bvAssertEq(t, "T-11.Round", t11.Review.Round, 1)
	bvAssertEq(t, "T-11.Status", t11.Status, "open")
	_, hasVetoed := byID["E-832"]
	bvAssertEq(t, "has E-832", hasVetoed, false)
}

func TestBoardViewEdgeCasesAndCoverage(t *testing.T) {
	verifyDoneAndCancelledEdges(t)
	verifyBusyFolderEdges(t)
	verifyLimitsEdges(t)
	verifyMissingWaitHolderEdge(t)
}

func verifyDoneAndCancelledEdges(t *testing.T) {
	t.Helper()
	h, _ := seamHost(t, seamStore(t))
	t1 := bvBaseTask("t01___________________A", 1)
	t1.State, t1.Step, t1.Branch = "done", "review", "b1"
	t1.Review = &proto.Review{Round: 1, Score: 92, OK: true, By: bvBirchID, Report: "r1", At: 1}
	t2 := bvBaseTask("t02___________________A", 2)
	t2.State, t2.Step, t2.Commit = "done", "review", "abc1234"
	t2.Review = &proto.Review{Round: 1, Score: 95, OK: true, By: bvBirchID, Report: "r2", At: 1}
	t4 := bvBaseTask("t04___________________A", 4)
	t4.State, t4.Accept = "cancelled", true
	t5 := bvBaseTask("t05___________________A", 5)
	t5.State, t5.Accept = "cancelled", true
	t5.Review = &proto.Review{Round: 1, Score: 95, OK: true, By: bvBirchID, Report: "r5", At: 1}
	t6 := bvBaseTask("t06___________________A", 6)
	t6.State = "active"
	t6.Review = &proto.Review{Round: 1, Score: 92, OK: true, By: bvBirchID, Report: "r6", At: 1}
	for _, task := range []proto.TaskRow{t1, t2, t4, t5, t6} {
		putBVRow(t, h, "task", task.ID, task)
	}

	got := byEntryID(boardEntriesAll(h, bvGroupID, bvReq3ID))
	bvAssertEq(t, "T-1", got["T-1"].Words, "passed 92 of 90 · branch b1")
	bvAssertEq(t, "T-2", got["T-2"].Words, "passed 95 of 90 · commit abc1234")
	bvAssertEq(t, "T-4", got["T-4"].Words, "cancelled")
	bvAssertEq(t, "T-5", got["T-5"].Words, "cancelled")
	bvAssertEq(t, "T-6", got["T-6"].Words, "working")
	bvAssertEq(t, "reqLabel 0", reqLabel(0), "General")
}

func verifyBusyFolderEdges(t *testing.T) {
	t.Helper()
	h := seedBVFixture(t)
	putBVRow(t, h, "member", "aiDiffHost____________A", proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: "aiDiffHost____________A", Seq: 9}, Group: bvGroupID, Kind: "ai", User: bvAlexUsr, Name: "DiffHost", LastSeen: 1},
		CLI:       "claude", Host: "host-b", HostName: "b", Workspace: "/repo/a", Allow: []string{}, Approvers: []string{bvAlexUsr}, State: "working", Path: "local",
	})
	t1 := bvBaseTask("t01___________________A", 1)
	t1.State, t1.Step, t1.Assignee = "done", "review", bvCedarID
	t2 := bvBaseTask("t02___________________A", 2)
	t2.State, t2.Assignee = "active", bvBirchID
	t3 := bvBaseTask("t03___________________A", 3)
	t3.State, t3.Assignee = "active", "aiDiffHost____________A"
	t8 := bvBaseTask("t08___________________A", 8)
	t8.State, t8.Assignee, t8.Wait = "paused", bvCedarID, &proto.TaskWait{Kind: "preempted", Since: 1}
	t12 := bvBaseTask("t12___________________A", 12)
	t12.State, t12.Assignee, t12.Wait = "queued", bvAtlasID, &proto.TaskWait{Kind: "busy", Since: 1}
	t13 := bvBaseTask("t13___________________A", 13)
	t13.State, t13.Assignee, t13.Wait = "queued", "missingMember_________A", &proto.TaskWait{Kind: "busy", Since: 1}
	for _, task := range []proto.TaskRow{t1, t2, t3, t8, t12, t13} {
		putBVRow(t, h, "task", task.ID, task)
	}

	got := byEntryID(boardEntries(h, bvGroupID, bvReq3ID))
	bvAssertEq(t, "T-12 busy", got["T-12"].Words, `waits for the folder: T-8 ("Cedar")`)
	bvAssertEq(t, "T-13 busy", got["T-13"].Words, "queued")
}

func verifyLimitsEdges(t *testing.T) {
	t.Helper()
	h, _ := seamHost(t, seamStore(t))
	putBVRow(t, h, "group", bvGroupID, proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: bvGroupID, Seq: 3},
		Name:      "Team", Home: "h1", Pass: 90, PassFoundation: 70, Limits: proto.Limits{Rounds: 7, ReviewRounds: 3}, Created: 1,
	})
	t1 := bvBaseTask("t01___________________A", 1)
	t1.State, t1.Wait = "paused", &proto.TaskWait{Kind: "rounds", Since: 1}
	t2 := bvBaseTask("t02___________________A", 2)
	t2.Review = &proto.Review{Round: 1, Failed: 1, Score: 50, OK: false, By: bvBirchID, Report: "r2", At: 1}
	putBVRow(t, h, "task", t1.ID, t1)
	putBVRow(t, h, "task", t2.ID, t2)

	gotCustom := byEntryID(boardEntries(h, bvGroupID, bvReq3ID))
	bvAssertEq(t, "custom rounds", gotCustom["T-1"].Words, "paused after 7 rounds")
	bvAssertEq(t, "custom review_rounds", gotCustom["T-2"].Words, "sent back · 50 of 90 · round 1 of 3")

	hEmpty, _ := seamHost(t, seamStore(t))
	if got := loadBoardLimits(hEmpty.Rows, bvGroupID); got != (proto.Limits{}) {
		t.Fatalf("missing group limits = %+v", got)
	}
	hEmpty.Rows.Put(bvGroupID, "group", bvGroupID, json.RawMessage(`{"r":"group","id":"`+bvGroupID+`","seq":1,"gone":true}`))
	if got := loadBoardLimits(hEmpty.Rows, bvGroupID); got != (proto.Limits{}) {
		t.Fatalf("gone group limits = %+v", got)
	}
}

func verifyMissingWaitHolderEdge(t *testing.T) {
	t.Helper()
	h, _ := seamHost(t, seamStore(t))
	putBVRow(t, h, "board", "bdW___________________A", proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: "bdW___________________A", Seq: 9},
		Pos:       500, Group: bvGroupID, Req: bvReq3ID, Kind: "claim", Status: "waiting", Rev: 1,
		Text: "Waiting", By: "unknownAuthor", Ed: "unknownAuthor", At: 1, Refs: []string{}, To: []string{}, What: "f.go", Wait: "missingHolder",
	})
	all := byEntryID(boardEntriesAll(h, bvGroupID, bvReq3ID))
	bvAssertEq(t, "E-500.Wait", all["E-500"].Wait, "missingHolder")
	bvAssertEq(t, "E-500.WaitHolder", all["E-500"].WaitHolder, "")
	bvAssertEq(t, "E-500.By", all["E-500"].By, "unknownAuthor")
}

func entryIDs(entries []boardEntry) []string {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}
	return ids
}

func byEntryID(entries []boardEntry) map[string]boardEntry {
	out := make(map[string]boardEntry, len(entries))
	for _, e := range entries {
		out[e.ID] = e
	}
	return out
}
