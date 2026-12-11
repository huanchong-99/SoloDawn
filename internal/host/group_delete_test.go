package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestGroupDeletedPushStopsBusyAIFreesFolderAndKeepsFiles(t *testing.T) {
	r := newDeliverRig(t, false)
	homeID := r.homeKey.ID()
	keepFile := filepath.Join(r.folder, "keep.txt")
	if err := os.WriteFile(keepFile, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.seedGroupAndMembers()
	key := SessionKey{Group: testGroup1, Member: testAI1}
	joinAssertEqual(t, "move working", r.h.Sessions.Move(key, Dormant, Working), nil)

	// An unrelated home reporting deleted must be ignored.
	r.h.Push(r.ownerKey.ID(), json.RawMessage(marshalWire(proto.Groups{Type: "groups", Groups: []proto.GroupSummary{}, Deleted: []string{testGroup1}})))
	joinAssertEqual(t, "unrelated home ignored", len(r.h.Sessions.All()), 3)

	// The group's home reports deleted: busy AI is closed, folder freed, files untouched, home forgotten.
	r.h.Push(homeID, json.RawMessage(marshalWire(proto.Groups{Type: "groups", Groups: []proto.GroupSummary{}, Deleted: []string{testGroup1}})))
	// leaveGroup ends the sessions first and resets the rows last, in the background goroutine of the push.
	r.waitUntil("group left", func() bool {
		return len(r.h.Sessions.All()) == 0 && len(r.h.Rows.Of(testGroup1, "member")) == 0
	})

	joinAssertEqual(t, "runner closed busy session", slices.Contains(r.runtime.closedKeys(), key), true)
	joinAssertEqual(t, "folder freed for another group", joinFolderFree(r.h, testGroup2, r.folder), nil)
	gotFile, err := os.ReadFile(keepFile)
	joinAssertEqual(t, "file still readable", err, nil)
	joinAssertEqual(t, "file untouched", string(gotFile), "untouched")
	homes, err := joinSavedHomes(r.h.Store)
	joinAssertEqual(t, "read homes", err, nil)
	joinAssertEqual(t, "homes emptied", len(homes), 0)
	joinAssertEqual(t, "rows reset", len(r.h.Rows.Of(testGroup1, "member")), 0)
}

// The turn that a group deletion ends fires a Deliver when its CLI exits
// (finishTurnProcessExit). leaveGroup forgets what delivery holds of the
// group before it ends the sessions, so that Deliver finds nothing; an item
// held during the turn would otherwise start the CLI again in a group that
// no longer exists.
func TestGroupDeletedTurnExitDeliversNothingHeld(t *testing.T) {
	jumpTest(t, func(t *testing.T, r *jumpRig) {
		task := r.work(1, runTask1, "work")
		r.push(proto.Item{Item: 2, Why: "mention", Msg: testMsg1})
		r.wantHeld(2)

		// Each close waits until the exit's Deliver has run, the widest window
		// of the race.
		prev := Runner
		Runner = settleAfterClose{prev}
		leaveGroup(r.h, deliv(r.h), runGroup1)
		Runner = prev
		synctest.Wait()

		r.wantTurns(task, "items 1")
		if n := r.drv.count(); n != 1 {
			t.Fatalf("%d CLIs started, want 1: the held item started a CLI in the deleted group", n)
		}
		joinAssertEqual(t, "no session of the deleted group", len(r.h.Sessions.All()), 0)
		r.wantSettled()
	})
}

// settleAfterClose is a session runtime whose Close returns only when every
// goroutine of the synctest bubble that it woke has run.
type settleAfterClose struct{ Runtime }

func (r settleAfterClose) Close(h *Host, key SessionKey) {
	r.Runtime.Close(h, key)
	synctest.Wait()
}

func TestGroupsDeletedHandlesOfflineReconnectAndSyncRefusal(t *testing.T) {
	r := newDeliverRig(t, false)
	homeID := r.homeKey.ID()
	keepFile := filepath.Join(r.folder, "notes.txt")
	if err := os.WriteFile(keepFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := SessionKey{Group: testGroup1, Member: testAI1}
	joinAssertEqual(t, "create session", r.h.Sessions.Create(Session{
		SessionKey: key, Kind: GroupSession, Folder: r.folder, Agent: "claude", Home: homeID, Name: "Claude",
	}), nil)
	joinAssertEqual(t, "remember home", r.h.RecordHome(proto.Home{Group: testGroup1, Home: homeID, Name: "Project"}, nil), nil)

	// Simulate reconnect welcome.deleted before Attach/sync: GroupsDeleted cleans up synchronously.
	r.h.GroupsDeleted(r.ownerKey.ID(), []string{testGroup1})
	joinAssertEqual(t, "unrelated home ignored", len(r.h.Sessions.All()), 1)

	r.h.GroupsDeleted(homeID, []string{testGroup1})
	joinAssertEqual(t, "session ended on reconnect", len(r.h.Sessions.All()), 0)
	joinAssertEqual(t, "folder freed", joinFolderFree(r.h, testGroup2, r.folder), nil)
	got, err := os.ReadFile(keepFile)
	joinAssertEqual(t, "file kept", err, nil)
	joinAssertEqual(t, "file content kept", string(got), "keep")

	// Also cover settleRefusedSync answering "deleted".
	joinAssertEqual(t, "recreate session", r.h.Sessions.Create(Session{
		SessionKey: key, Kind: GroupSession, Folder: r.folder, Agent: "claude", Home: homeID, Name: "Claude",
	}), nil)
	joinAssertEqual(t, "remember home again", r.h.RecordHome(proto.Home{Group: testGroup1, Home: homeID, Name: "Project"}, nil), nil)
	d := deliv(r.h)
	d.groupLocked(testGroup1, homeID)
	answer := json.RawMessage(marshalWire(proto.ErrorResponse{
		Re: 1, Err: proto.WireError{Code: "deleted", Message: "group deleted"},
	}))
	joinAssertEqual(t, "sync deleted leaves group", settleRefusedSync(r.h, d, homeID, testGroup1, answer), true)
	joinAssertEqual(t, "session ended after sync deleted", len(r.h.Sessions.All()), 0)
}

func TestGroupDeletedWakesExternalWait(t *testing.T) {
	r := newExternalRig(t, false)
	h := r.h
	homeID := r.homeKey.ID()
	key := aiGroupKey{group: testGroup1, member: testAI1}
	waited := make(chan error, 1)
	extWake(h, key)
	go func() {
		_, _, err := h.ExternalWait(t.Context(), testAI1, nil)
		waited <- err
	}()
	r.waitUntil("external wait sleeping", func() bool {
		ep := extOf(h)
		ep.mu.Lock()
		defer ep.mu.Unlock()
		return ep.open[key] > 0 && ep.wake[key] != nil
	})
	r.h.Push(homeID, json.RawMessage(marshalWire(proto.Groups{Type: "groups", Groups: []proto.GroupSummary{}, Deleted: []string{testGroup1}})))
	if err := <-waited; err != errNotExternal {
		t.Fatalf("external wait returned %v; want %v", err, errNotExternal)
	}
}
