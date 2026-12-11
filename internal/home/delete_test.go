package home_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func TestGroupDeleteRefusalsAndPermissions(t *testing.T) {
	s := grpState(t)
	s.Tasks[id(190)] = proto.TaskRow{State: "active", Assignee: grpWorkerA}

	for _, tc := range []struct {
		name string
		by   string
		env  proto.Envelope
		code string
	}{
		{"admin refused", "admin", signed(guest, "group", 180, `,"op":"delete"`), "forbidden"},
		{"member refused", "member", signed(device(6), "group", 181, `,"op":"delete"`), "forbidden"},
		{"AI refused", "ai", signed(laptop, "group", 182, `,"op":"delete","as":"`+aiID+`"`), "forbidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := home.Commands.Apply(s, disk{}, receipts{}, tc.env, now)
			equal(t, err, nil)
			equal(t, res.Answer.Code, tc.code)
			equal(t, len(res.DeletedPeople), 0)
		})
	}

	// Owner succeeds even while an AI has an active task.
	res, err := home.Commands.Apply(s, disk{}, receipts{}, signed(browser, "group", 184, `,"op":"delete"`), now)
	equal(t, err, nil)
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, res.CodeChanged, true)
	equal(t, res.GroupsChanged, true)
	equal(t, len(res.DeletedPeople), 3)
	equal(t, len(res.Writes), 1)
}

func TestLoopGroupDeleteFlowRestartAndReimport(t *testing.T) {
	db := runOpen(t)
	var codeChanged, groupDeleted []string
	strangerKey := device(6)
	baseLogs := runLogs(t)
	hooks := func(cfg *home.LoopConfig) {
		cfg.CodeChanged = func(g string) { codeChanged = append(codeChanged, g) }
		cfg.GroupDeleted = func(g string) { groupDeleted = append(groupDeleted, g) }
		cfg.Logs = func(user string) *identity.Log {
			if user == strangerKey.ID() {
				return logOf(t, strangerKey)
			}
			return baseLogs(user)
		}
	}
	w := runStart(t, db, home.NodeTables(), hooks)

	owner := w.attach(browser)
	owner.re++
	w.loop.Cmd(owner.conn, owner.re, browser.Sign(fmt.Sprintf(`{"t":"group","n":%q,"ts":%d,"g":%q,"op":"create","name":"G","member_name":"owner"}`, groupID, clock, groupID)))
	owner.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, owner.re))
	owner.next()

	// Guest joins groupID.
	member := w.attach(guest)
	member.conn.SetJoining(func() *home.Joining {
		return &home.Joining{Group: groupID, By: grpOwnerID(groupID), Open: true, Log: logOf(t, guest)}
	})
	member.does(groupID, "join", `,"name":"guest"`)
	member.conn.SetJoining(nil)
	member.next()
	owner.next()

	// Save push subscriptions for owner and guest to verify orphan cleanup in memory and DB.
	runExec(t, db, `INSERT INTO push_sub(device, user, sub, vapid, events) VALUES(?, ?, '{"endpoint":"https://push.example/o","keys":{"p256dh":"a","auth":"b"}}', '{"public":"p","private":"k"}', '["mention"]')`, browser.ID(), browser.ID())
	runExec(t, db, `INSERT INTO push_sub(device, user, sub, vapid, events) VALUES(?, ?, '{"endpoint":"https://push.example/g","keys":{"p256dh":"a","auth":"b"}}', '{"public":"p","private":"k"}', '["mention"]')`, guest.ID(), guest.ID())

	// Export a backup copy before deleting so we can test re-import clearing deleted.
	exportPath := filepath.Join(t.TempDir(), "backup.solodawn-group")
	equal(t, w.loop.ExportGroup(groupID, exportPath, ""), nil)

	// Attach a known non-member who was never in groupID.
	stranger := w.attach(strangerKey)
	equal(t, w.loop.ServesAny(guest.ID()), true)
	equal(t, w.loop.ServesAny(strangerKey.ID()), false)

	// Watch groupID on owner and member to ensure NO rows are pushed on delete.
	owner.watch(groupID, false)
	member.watch(groupID, false)

	// Owner deletes groupID.
	owner.does(groupID, "group", `,"op":"delete"`)

	var ownerGroups, memberGroups, strangerGroups proto.Groups
	equal(t, json.Unmarshal([]byte(owner.next()), &ownerGroups), nil)
	equal(t, json.Unmarshal([]byte(member.next()), &memberGroups), nil)
	equal(t, json.Unmarshal([]byte(stranger.next()), &strangerGroups), nil)

	equal(t, ownerGroups.Groups, []proto.GroupSummary{})
	equal(t, ownerGroups.Deleted, []string{groupID})
	equal(t, memberGroups.Groups, []proto.GroupSummary{})
	equal(t, memberGroups.Deleted, []string{groupID})
	equal(t, strangerGroups.Groups, []proto.GroupSummary{})
	equal(t, strangerGroups.Deleted, ([]string)(nil))

	equal(t, groupDeleted, []string{groupID})
	equal(t, codeChanged[len(codeChanged)-1], groupID)
	equal(t, w.loop.ServesAny(guest.ID()), false)
	equal(t, runQuery[int](t, db, "SELECT count(*) FROM push_sub"), 1)

	// Later cmd, sync, fetch (valid and invalid) answer deleted to former members;
	// a non-member gets unknown_device on cmd (non-existent group only loads owner's log)
	// and not_found on sync/fetch.
	owner.fails(groupID, "note", `,"text":"after"`, "deleted")
	member.fails(groupID, "note", `,"text":"after"`, "deleted")
	stranger.fails(groupID, "note", `,"text":"after"`, "unknown_device")

	owner.syncRefused(groupID, "deleted")
	member.syncRefused(groupID, "deleted")
	stranger.syncRefused(groupID, "not_found")

	fetchCode := func(p *runPeer, limit int) string {
		p.re++
		w.loop.Fetch(p.conn, home.Fetch{
			FetchPage: proto.FetchPage{Request: proto.Request{Type: "fetch", ID: p.re}, Group: groupID, Limit: limit},
		})
		var er proto.ErrorResponse
		equal(t, json.Unmarshal([]byte(p.next()), &er), nil)
		return er.Err.Code
	}
	equal(t, fetchCode(member, 10), "deleted")
	equal(t, fetchCode(member, 0), "deleted")
	equal(t, fetchCode(stranger, 10), "not_found")
	equal(t, fetchCode(stranger, 0), "bad_request")

	// Restart reloads deleted setting and serves it in Welcome.
	w.loop.Close()
	w = runStart(t, db, home.NodeTables(), hooks)
	lateMember := wpushAttachRaw(w, guest)
	w.loop.Welcome(lateMember.conn, runWelcome)
	var lateWelcome proto.Groups
	equal(t, json.Unmarshal([]byte(lateMember.next()), &lateWelcome), nil)
	equal(t, lateWelcome.Groups, []proto.GroupSummary{})
	equal(t, lateWelcome.Deleted, []string{groupID})

	// Re-importing the group clears deleted.
	equal(t, w.loop.ImportGroup(groupID, exportPath, func(*store.Tx) error { return nil }, func() {}), nil)
	var afterImport proto.Groups
	equal(t, json.Unmarshal([]byte(lateMember.next()), &afterImport), nil)
	equal(t, len(afterImport.Groups), 1)
	equal(t, afterImport.Deleted, ([]string)(nil))
}

func TestStartLoopFailsOnCorruptDeletedSetting(t *testing.T) {
	db := runOpen(t)
	runExec(t, db, "INSERT INTO setting(key, value) VALUES('deleted', 'not-json')")
	if _, err := home.StartLoop(home.LoopConfig{Store: db, Home: node.ID(), Owner: browser.ID(), Logs: runLogs(t), Tables: runTables()}); err == nil {
		t.Fatal("expected StartLoop to fail on corrupt deleted setting")
	}
}
