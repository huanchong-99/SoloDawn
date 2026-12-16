package host

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func allStacks() string {
	buf := make([]byte, 1<<16)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return string(buf[:n])
		}
		buf = make([]byte, len(buf)*2)
	}
}

func waitGoroutineBlockedOnMutex(t *testing.T, fnName string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		stacks := allStacks()
		for _, g := range strings.Split(stacks, "\n\n") {
			if strings.Contains(g, "[sync.Mutex.Lock") && strings.Contains(g, fnName) {
				return
			}
		}
		last = stacks
		runtime.Gosched()
	}
	t.Fatalf("timed out waiting for %s to block on mutex; saw %d bytes of stacks", fnName, len(last))
}

func waitDoneOrBlockedOnMutex[T any](t *testing.T, done <-chan T, fnName string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		select {
		case v := <-done:
			// Put the result back on a buffered channel by using a peek-style helper?
			// Callers pass a separate signal channel closed when done.
			_ = v
			return
		default:
		}
		stacks := allStacks()
		for _, g := range strings.Split(stacks, "\n\n") {
			if strings.Contains(g, "[sync.Mutex.Lock") && strings.Contains(g, fnName) {
				return
			}
		}
		last = stacks
		runtime.Gosched()
	}
	t.Fatalf("timed out waiting for %s to finish or block on mutex; saw %d bytes of stacks", fnName, len(last))
}

func TestSyncGroupStateSettledBeforeLockDoesNotColdSync(t *testing.T) {
	rig := newJoinRig(t)
	fh := rig.addHome("home-1")
	gid := string(joinTestGroup1)
	d := deliv(rig.h)

	d.mu.Lock()
	d.startGroupJobLocked(gid, "home-1")
	d.mu.Unlock()

	errCh := make(chan error, 1)
	go func() {
		errCh <- syncGroupState(t.Context(), rig.h, fh, "home-1", gid)
	}()
	waitGroupSyncWaiters(t, d, gid, 1)

	d.mu.Lock()
	gs := d.groups[gid]
	waiters := gs.waiters
	gs.waiters = nil
	gs.syncing = false
	for _, ch := range waiters {
		close(ch)
	}
	waitGoroutineBlockedOnMutex(t, "syncGroupState")

	grp := makeGroupRow(joinTestGroup1, "home-1", "Website")
	rig.h.Rows.Put(gid, "group", gid, json.RawMessage(marshalWire(grp)))
	gs.cursor = grp.Seq
	gs.live = true
	d.mu.Unlock()

	if err := <-errCh; err != nil {
		t.Fatalf("syncGroupState = %v, want nil", err)
	}
	fh.mu.Lock()
	syncCount := len(fh.syncs)
	fh.mu.Unlock()
	if syncCount != 0 {
		t.Fatalf("got %d cold syncs after settled row, want 0", syncCount)
	}
	d.mu.Lock()
	cursor := d.groups[gid].cursor
	d.mu.Unlock()
	if cursor != grp.Seq {
		t.Fatalf("cursor = %d, want %d", cursor, grp.Seq)
	}
}

func TestStaleHomeResetAndSingleSyncIgnored(t *testing.T) {
	rig := newJoinRig(t)
	fhOld := rig.addHome("home-old")
	rig.addHome("home-new")
	gid := string(joinTestGroup1)
	d := deliv(rig.h)

	grp := makeGroupRow(joinTestGroup1, "home-new", "Website")
	rig.h.Rows.Put(gid, "group", gid, json.RawMessage(marshalWire(grp)))
	d.mu.Lock()
	gs := d.groupLocked(gid, "home-new")
	gs.cursor, gs.live = grp.Seq, true
	d.mu.Unlock()

	// A stale home calling resetGroup after replaceHome leaves rows and cursor intact.
	d.resetGroup(rig.h, "home-old", gid)
	if _, ok := joinCachedGroup(rig.h, gid); !ok {
		t.Fatal("stale resetGroup wiped new home's rows")
	}
	d.mu.Lock()
	gotCursor, gotLive := d.groups[gid].cursor, d.groups[gid].live
	d.mu.Unlock()
	if gotCursor != grp.Seq || !gotLive {
		t.Fatalf("stale resetGroup changed state: cursor=%d live=%v, want %d true", gotCursor, gotLive, grp.Seq)
	}

	// A stale home calling beginSingleGroupSync when the new home is not syncing/live starts no sync.
	d.mu.Lock()
	d.groups[gid].live = false
	d.mu.Unlock()
	if _, _, started := d.beginSingleGroupSync(rig.h, "home-old", fhOld, gid); started {
		t.Fatal("beginSingleGroupSync started sync for stale home")
	}
}

// Item 1: cancelled waiter after forget must not panic in removeGroupWaiter.
func TestRemoveGroupWaiterAfterForgetDoesNotPanic(t *testing.T) {
	rig := newJoinRig(t)
	fh := rig.addHome("home-1")
	gid := string(joinTestGroup1)
	d := deliv(rig.h)

	d.mu.Lock()
	d.startGroupJobLocked(gid, "home-1")
	d.mu.Unlock()

	ctx, cancel := context.WithCancel(t.Context())
	errCh := make(chan error, 1)
	go func() {
		errCh <- syncGroupState(ctx, rig.h, fh, "home-1", gid)
	}()
	waitGroupSyncWaiters(t, d, gid, 1)

	d.mu.Lock()
	cancel()
	waitGoroutineBlockedOnMutex(t, "removeGroupWaiter")
	if gs := d.groups[gid]; gs != nil {
		d.dropLocked(gid, gs)
		delete(d.groups, gid)
	}
	d.mu.Unlock()

	if err := <-errCh; !errors.Is(err, errHomeUnreachable) {
		t.Fatalf("syncGroupState = %v, want errHomeUnreachable", err)
	}
}

// Item 2: stale saved homes passed to beginHomeSync must not clobber a group moved to a new home.
func TestBeginHomeSyncIgnoresStaleSavedHomeAfterMove(t *testing.T) {
	rig := newJoinRig(t)
	fhOld := rig.addHome("home-old")
	rig.addHome("home-new")
	gid := string(joinTestGroup1)
	d := deliv(rig.h)

	d.mu.Lock()
	newJob := d.startGroupJobLocked(gid, "home-new")
	d.mu.Unlock()

	staleHomes := []proto.Home{{Group: joinTestGroup1, Home: "home-old"}}
	_, jobs := d.beginHomeSync(rig.h, "home-old", fhOld, staleHomes)
	if len(jobs) != 0 {
		t.Fatalf("beginHomeSync started %d jobs for moved group, want 0", len(jobs))
	}
	d.mu.Lock()
	gs := d.groups[gid]
	gotHome, gotToken, gotSyncing := gs.home, gs.token, gs.syncing
	d.mu.Unlock()
	if gotHome != "home-new" || gotToken != newJob.token || !gotSyncing {
		t.Fatalf("group state = (home=%q token=%d syncing=%v), want (home=%q token=%d syncing=true)",
			gotHome, gotToken, gotSyncing, "home-new", newJob.token)
	}
}

// Item 3: waiter for old home waking after replaceHome must not claim a sync for old home.
func TestPlanGroupSyncIgnoresStaleHomeWaiterAfterMove(t *testing.T) {
	rig := newJoinRig(t)
	fhOld := rig.addHome("home-old")
	gid := string(joinTestGroup1)
	d := deliv(rig.h)

	d.mu.Lock()
	d.startGroupJobLocked(gid, "home-old")
	d.mu.Unlock()

	errCh := make(chan error, 1)
	go func() {
		errCh <- syncGroupState(t.Context(), rig.h, fhOld, "home-old", gid)
	}()
	waitGroupSyncWaiters(t, d, gid, 1)

	d.mu.Lock()
	gs := d.groups[gid]
	d.dropLocked(gid, gs)
	*gs = groupSync{home: "home-new"}
	waitGoroutineBlockedOnMutex(t, "planGroupSync")
	d.mu.Unlock()

	if err := <-errCh; err != nil {
		t.Fatalf("syncGroupState = %v, want nil", err)
	}
	fhOld.mu.Lock()
	syncCount := len(fhOld.syncs)
	fhOld.mu.Unlock()
	if syncCount != 0 {
		t.Fatalf("old home got %d syncs after move, want 0", syncCount)
	}
	d.mu.Lock()
	gotHome, gotSyncing := d.groups[gid].home, d.groups[gid].syncing
	d.mu.Unlock()
	if gotHome != "home-new" || gotSyncing {
		t.Fatalf("group state = (home=%q syncing=%v), want (home=%q syncing=false)", gotHome, gotSyncing, "home-new")
	}
}

// Item 4: RecordHome with moved=true when new home is already live must reset gs alongside h.Rows.
func TestRecordHomeMovedResetsLiveAndCursorAtomically(t *testing.T) {
	rig := newJoinRig(t)
	gid := string(joinTestGroup1)
	d := deliv(rig.h)

	// Session still points to home-old, while delivery already thinks home-new is live.
	rig.h.Sessions.Create(Session{
		SessionKey: SessionKey{Group: gid, Member: "ai-1"},
		Kind:       GroupSession,
		Home:       "home-old",
		Folder:     t.TempDir(),
	})
	grp := makeGroupRow(joinTestGroup1, "home-new", "Website")
	rig.h.Rows.Put(gid, "group", gid, json.RawMessage(marshalWire(grp)))
	d.mu.Lock()
	gs := d.groupLocked(gid, "home-new")
	gs.cursor, gs.live = grp.Seq, true
	d.mu.Unlock()

	if err := rig.h.RecordHome(proto.Home{Group: joinTestGroup1, Home: "home-new"}, nil); err != nil {
		t.Fatalf("RecordHome = %v, want nil", err)
	}
	d.mu.Lock()
	gotCursor, gotLive := d.groups[gid].cursor, d.groups[gid].live
	d.mu.Unlock()
	if gotLive || gotCursor != 0 {
		t.Fatalf("after RecordHome with moved=true: cursor=%d live=%v, want cursor=0 live=false", gotCursor, gotLive)
	}
}

// Item 7b: drainOpenWaits and ExternalTake must not both hand out the same inbox item.
func TestExternalTakeAndDrainOpenWaitsDoNotDuplicateItem(t *testing.T) {
	r := newExternalRig(t, false)
	h := r.h
	d := deliv(h)
	key := aiGroupKey{group: testGroup1, member: testAI1}

	callRef := testCall1
	replyMsg := &proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: testMsg2, Seq: 30},
		Pos:       30, Group: testGroup1, By: testSec, Kind: "reply", Timestamp: testStartMS,
		Text: "done", Mentions: []string{}, Re: &callRef, Body: json.RawMessage(`{}`),
	}
	woken := extWaker(h, key)
	r.pushItem(r.homeKey, r.homeKey.ID(), testGroup1, proto.Item{Item: 5, AI: testAI1, Why: "reply", Msg: testMsg2}, replyMsg)
	<-woken

	entered := make(chan struct{})
	release := make(chan struct{})
	waitCh, cancel := h.Await(r.homeKey.ID(), testGroup1, testCall1, func(json.RawMessage) error {
		close(entered)
		<-release
		return nil
	})
	defer cancel()

	stepDone := make(chan struct{})
	go func() {
		stepAI(h, d, key)
		close(stepDone)
	}()
	<-entered

	type takeResult struct {
		ho  proto.Handout
		ok  bool
		err error
	}
	extDone := make(chan struct{})
	var res takeResult
	go func() {
		res.ho, res.ok, res.err = h.ExternalTake(testGroup1, testAI1)
		close(extDone)
	}()
	waitDoneOrBlockedOnMutex(t, extDone, "ExternalTake")

	close(release)
	<-stepDone
	<-extDone

	if res.err != nil {
		t.Fatalf("ExternalTake err = %v", res.err)
	}
	gotWait := false
	select {
	case <-waitCh:
		gotWait = true
	default:
	}
	if gotWait && res.ok {
		t.Fatalf("item %d delivered twice: both open wait and ExternalTake received it", res.ho.Run)
	}
	if !gotWait && !res.ok {
		t.Fatal("item 5 was delivered to neither open wait nor ExternalTake")
	}
}

// Item 7a: settleRefusedSync checks and forgets the group under one lock so a stale home cannot drop a moved group.
func TestForgetHomeAndSettleRefusedSyncGuardMovedGroup(t *testing.T) {
	rig := newJoinRig(t)
	gid := string(joinTestGroup1)
	d := deliv(rig.h)

	// Unrecorded group: forgetHome returns false.
	if d.forgetHome(gid, "home-old") {
		t.Fatal("forgetHome returned true for unrecorded group")
	}

	// Group moved to home-new: refused sync from home-old leaves home-new intact.
	d.mu.Lock()
	gs := d.groupLocked(gid, "home-new")
	gs.live, gs.cursor = true, 7
	d.mu.Unlock()
	forbidden := json.RawMessage(marshalWire(proto.ErrorResponse{Re: 1, Err: proto.WireError{Code: "forbidden", Message: "gone"}}))
	if settleRefusedSync(rig.h, d, "home-old", gid, forbidden) {
		t.Fatal("settleRefusedSync forgot group for stale home")
	}
	if got := d.groupHome(gid); got != "home-new" {
		t.Fatalf("groupHome = %q, want %q", got, "home-new")
	}

	// Refused sync from the current home forgets the group and returns true.
	if !settleRefusedSync(rig.h, d, "home-new", gid, forbidden) {
		t.Fatal("settleRefusedSync returned false for current home")
	}
	if got := d.groupHome(gid); got != "" {
		t.Fatalf("groupHome after forget = %q, want empty", got)
	}
}
