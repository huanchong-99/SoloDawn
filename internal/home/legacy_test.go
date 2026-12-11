package home_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// storage.md section 7: pre-2026-12-10 rows with removed review fields,
// historical review messages, and legacy req stages (accepting, accepted)
// open without migration, keep review messages readable and exempt from
// retention, normalize legacy stages in memory, and write new stages on the
// next update.
func TestLegacyPreNoReviewDataOpensAndNormalizes(t *testing.T) {
	db := runOpen(t)
	workerID := id(140)
	reqAccepting := id(141)
	reqAccepted := id(142)
	taskID := id(143)
	briefID := id(144)
	summaryID := id(145)
	reviewID := id(146)

	seedLegacyGroup(t, db, workerID, reqAccepting, reqAccepted, taskID, briefID, summaryID, reviewID)

	w := runStart(t, db, home.NodeTables())
	p := w.attach(browser)
	host := w.attach(laptop)
	w.loop.Inbox(host.conn)

	// Sync opens the group and delivers stored rows cleanly.
	p.re++
	w.loop.Sync(p.conn, proto.Sync{Request: proto.Request{Type: "sync", ID: p.re}, Group: groupID, Since: 0})
	var synced bool
	for !synced {
		var head struct {
			Type string `json:"t"`
			Re   int64  `json:"re"`
		}
		equal(t, json.Unmarshal([]byte(p.next()), &head), nil)
		synced = head.Type == "synced" && head.Re == p.re
	}

	// Thread fetch returns the historical review message with its text and body.items;
	// fetch kind "review" is removed and refused.
	p.re++
	w.loop.Fetch(p.conn, home.Fetch{
		FetchPage: proto.FetchPage{Request: proto.Request{Type: "fetch", ID: p.re}, Group: groupID, Before: 0, Limit: 20},
		Thread:    &taskID,
	})
	var fetched proto.Fetched
	equal(t, proto.Decode([]byte(p.next()), &fetched), nil)
	equal(t, len(fetched.Rows), 1)
	var revMsg struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
		Text string `json:"text"`
		Body struct {
			Items []struct {
				Text string `json:"text"`
			} `json:"items"`
		} `json:"body"`
	}
	equal(t, json.Unmarshal(fetched.Rows[0], &revMsg), nil)
	equal(t, []any{revMsg.ID, revMsg.Kind, revMsg.Text, len(revMsg.Body.Items), revMsg.Body.Items[0].Text},
		[]any{reviewID, "review", "Looks good overall.", 1, "Add edge case test"})

	p.re++
	w.loop.Fetch(p.conn, home.Fetch{
		FetchPage: proto.FetchPage{Request: proto.Request{Type: "fetch", ID: p.re}, Group: groupID, Before: 0, Limit: 20},
		Kind:      "review",
	})
	var ledger proto.Fetched
	equal(t, proto.Decode([]byte(p.next()), &ledger), nil)
	equal(t, len(ledger.Rows), 0)

	// post kind "review" is removed and refused.
	host.fails(groupID, "post", `,"as":"`+workerID+`","thread":"`+taskID+`","kind":"review","text":"nope"`, "bad_request")

	// Retention leaves the historical review row on disk because keep = 1.
	retRun(t, db, clock+120*retDay)
	equal(t, runQuery[int](t, db, "SELECT count(*) FROM row WHERE g=? AND r='msg' AND id=?", groupID, reviewID), 1)

	// Submitting the active task of the legacy "accepting" requirement finishes
	// the task and writes the requirement row with stage "ready" (not accepting/accepted).
	host.does(groupID, "post", `,"as":"`+workerID+`","thread":"`+taskID+`","main":false,"kind":"report","text":"All done.","mentions":[],"re":null,"body":{}`)
	p.next() // drain pushed rows frame for report/task/summary/req
	var taskRow proto.TaskRow
	equal(t, proto.Decode([]byte(runQuery[string](t, db, "SELECT data FROM row WHERE g=? AND r='task' AND id=?", groupID, taskID)), &taskRow), nil)
	equal(t, taskRow.State, "done")
	var req1 proto.ReqRow
	equal(t, proto.Decode([]byte(runQuery[string](t, db, "SELECT data FROM row WHERE g=? AND r='req' AND id=?", groupID, reqAccepting)), &req1), nil)
	equal(t, req1.Stage, "ready")

	// Updating the legacy "accepted" requirement writes stage "ready" on disk.
	re := p.send(groupID, "req", `,"op":"set","id":"`+reqAccepted+`","title":"Renamed legacy req"`)
	p.next() // drain pushed rows frame for updated req
	p.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, re))
	var req2 proto.ReqRow
	equal(t, proto.Decode([]byte(runQuery[string](t, db, "SELECT data FROM row WHERE g=? AND r='req' AND id=?", groupID, reqAccepted)), &req2), nil)
	equal(t, []any{req2.Title, req2.Stage}, []any{"Renamed legacy req", "ready"})
}

func seedLegacyGroup(t *testing.T, db *store.Store, workerID, reqAccepting, reqAccepted, taskID, briefID, summaryID, reviewID string) {
	t.Helper()
	insertRow := func(r, rowID string, seq int64, thread any, inMain, pending, final, keep int, data string) {
		runExec(t, db,
			`INSERT INTO row(g, r, id, seq, pos, ts, mt, thread, in_main, pending, final, keep, gone, data)
			 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
			groupID, r, rowID, seq, seq, clock, clock, thread, inMain, pending, final, keep, data)
	}

	runExec(t, db, "INSERT INTO grp(g, seq, num, purged) VALUES(?, 10, 1, 0)", groupID)

	// 1. Group row with removed pass, pass_foundation, and limits.review_rounds fields.
	insertRow("group", groupID, 1, nil, 0, 0, 0, 0,
		`{"r":"group","id":"`+groupID+`","seq":1,"name":"Legacy","home":"`+node.ID()+`","secretary":"`+aiID+`","pass":90,"pass_foundation":70,"limits":{"rounds":10,"review_rounds":3,"wakes_per_hour":12,"turn_minutes":30,"failures":3,"ask_depth":5,"ask_wait_s":300,"approval_wait_s":300,"idle_notice_minutes":10},"paused":null,"created":1763600000000,"reqs":2}`)

	// 2. Human owner member.
	insertRow("member", ownerID, 2, nil, 0, 0, 0, 0,
		`{"r":"member","id":"`+ownerID+`","seq":2,"g":"`+groupID+`","kind":"human","user":"`+browser.ID()+`","name":"Owner","last_seen":1763600000000,"role":"owner","online":true}`)

	// 3. Secretary AI member.
	insertRow("member", aiID, 3, nil, 0, 0, 0, 0,
		`{"r":"member","id":"`+aiID+`","seq":3,"g":"`+groupID+`","kind":"ai","user":"`+browser.ID()+`","name":"Secretary","last_seen":1763600000000,"cli":"claude","host":"`+laptop.ID()+`","host_name":"Laptop","workspace":"/tmp/sec","secretary":true,"account":"personal","allow":[],"approvers":[],"state":"waiting","since":1763600000000,"path":"local","usage":{},"model":"","effort":"","tier":"standard","skills":""}`)

	// 4. Working AI member.
	insertRow("member", workerID, 4, nil, 0, 0, 0, 0,
		`{"r":"member","id":"`+workerID+`","seq":4,"g":"`+groupID+`","kind":"ai","user":"`+browser.ID()+`","name":"Worker","last_seen":1763600000000,"cli":"codex","host":"`+laptop.ID()+`","host_name":"Laptop","workspace":"/tmp/work","secretary":false,"account":"personal","allow":[],"approvers":[],"state":"waiting","since":1763600000000,"path":"local","usage":{},"model":"","effort":"","tier":"standard","skills":""}`)

	// 5. Legacy req row with stage "accepting".
	insertRow("req", reqAccepting, 5, nil, 0, 0, 0, 0,
		`{"r":"req","id":"`+reqAccepting+`","seq":5,"pos":5,"g":"`+groupID+`","num":1,"title":"Legacy accepting","stage":"accepting","requester":"`+ownerID+`","cards":["`+briefID+`"],"meeting":null,"cost":[],"cap":200,"over":false,"created":1763600000000,"archived":null}`)

	// 6. Legacy req row with stage "accepted".
	insertRow("req", reqAccepted, 6, nil, 0, 0, 0, 0,
		`{"r":"req","id":"`+reqAccepted+`","seq":6,"pos":6,"g":"`+groupID+`","num":2,"title":"Legacy accepted","stage":"accepted","requester":"`+ownerID+`","cards":[],"meeting":null,"cost":[],"cap":200,"over":false,"created":1763600000000,"archived":null}`)

	// 7. Legacy brief msg with pass, tasks[].reviewer, tasks[].check.
	insertRow("msg", briefID, 7, nil, 1, 0, 0, 0,
		`{"r":"msg","id":"`+briefID+`","seq":7,"pos":7,"g":"`+groupID+`","thread":null,"main":true,"by":"`+aiID+`","kind":"brief","ts":1763600000000,"text":"","mentions":[],"re":null,"body":{"title":"Legacy brief","goal":"Ship it","criteria":["Works"],"scope":{"in":["a"],"out":[]},"tasks":[{"title":"Do work","assignee":"`+workerID+`","reviewer":"`+aiID+`","depends":[],"check":"run"}],"pass":90,"requester":"`+ownerID+`","req":"`+reqAccepting+`"},"state":{"status":"confirmed","by":"`+ownerID+`","at":1763600000000}}`)

	// 8. Legacy task row with step, reviewer, pass, foundation, review, accept, fixes, check, stuck, wait.kept.
	insertRow("task", taskID, 8, nil, 0, 0, 0, 0,
		`{"r":"task","id":"`+taskID+`","seq":8,"g":"`+groupID+`","num":1,"title":"Do work","origin":"brief","brief":"`+briefID+`","req":"`+reqAccepting+`","state":"active","step":"work","assignee":"`+workerID+`","reviewer":"`+aiID+`","pass":90,"foundation":true,"review":1,"accept":true,"fixes":["`+taskID+`"],"check":"run","stuck":{"at":1763600000000,"rounds":2},"depends":[],"wait":null,"created":1763600000000}`)

	// 9. Legacy summary msg with score and rounds.
	insertRow("msg", summaryID, 9, nil, 1, 0, 0, 0,
		`{"r":"msg","id":"`+summaryID+`","seq":9,"pos":9,"g":"`+groupID+`","thread":null,"main":true,"by":"`+aiID+`","kind":"summary","ts":1763600000000,"text":"Finished.","mentions":[],"re":null,"body":{"task":"`+taskID+`","num":1,"title":"Do work","score":95,"rounds":2},"state":null}`)

	// 10. Historical review msg on disk with keep = 1.
	insertRow("msg", reviewID, 10, taskID, 0, 0, 0, 1,
		`{"r":"msg","id":"`+reviewID+`","seq":10,"pos":10,"g":"`+groupID+`","thread":"`+taskID+`","main":false,"by":"`+aiID+`","kind":"review","ts":1763600000000,"text":"Looks good overall.","mentions":[],"re":null,"body":{"task":"`+taskID+`","num":1,"title":"Do work","report":"`+summaryID+`","round":1,"score":85,"pass":90,"ok":false,"items":[{"text":"Add edge case test","veto":false}]},"state":null}`)
}
