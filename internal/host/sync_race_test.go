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
		d.dropLocked(gid, gs, true)
		delete(d.groups, gid)
	}
	d.mu.Unlock()

	if err := <-errCh; !errors.Is(err, errHomeUnreachable) {
		t.Fatalf("syncGroupState = %v, want errHomeUnreachable", err)
	}
}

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
	d.dropLocked(gid, gs, true)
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

func TestRecordHomeMovedResetsLiveAndPreservesSameHomeHeld(t *testing.T) {
	rig := newJoinRig(t)
	gid := string(joinTestGroup1)
	d := deliv(rig.h)
	key := aiGroupKey{group: gid, member: "ai-1"}

	// Session still points to home-old, while delivery already tracks home-new with a held item.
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
	d.held[key] = []verifiedItem{{group: gid, home: "home-new", item: proto.Item{Item: 11}}}
	d.mu.Unlock()

	// Same home with moved=true: resets rows, cursor, and live, but preserves held items of home-new.
	if err := rig.h.RecordHome(proto.Home{Group: joinTestGroup1, Home: "home-new"}, nil); err != nil {
		t.Fatalf("RecordHome(same) = %v, want nil", err)
	}
	d.mu.Lock()
	gotCursor, gotLive := d.groups[gid].cursor, d.groups[gid].live
	keptCount := len(d.held[key])
	d.mu.Unlock()
	if gotLive || gotCursor != 0 {
		t.Fatalf("after RecordHome(same, moved=true): cursor=%d live=%v, want cursor=0 live=false", gotCursor, gotLive)
	}
	if keptCount != 1 {
		t.Fatalf("held count after same-home moved RecordHome = %d, want 1", keptCount)
	}

	// Different home: drops held items from the previous home.
	if err := rig.h.RecordHome(proto.Home{Group: joinTestGroup1, Home: "home-other"}, nil); err != nil {
		t.Fatalf("RecordHome(other) = %v, want nil", err)
	}
	d.mu.Lock()
	droppedCount := len(d.held[key])
	d.mu.Unlock()
	if droppedCount != 0 {
		t.Fatalf("held count after other-home RecordHome = %d, want 0", droppedCount)
	}
}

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

	extDone := make(chan struct{})
	var ho proto.Handout
	var ok bool
	var err error
	go func() {
		ho, ok, err = h.ExternalTake(testGroup1, testAI1)
		close(extDone)
	}()
	waitGoroutineBlockedOnMutex(t, "takeEligibleBatch")
	close(release)
	<-stepDone
	<-extDone

	if err != nil {
		t.Fatalf("ExternalTake err = %v", err)
	}
	gotWait := false
	select {
	case <-waitCh:
		gotWait = true
	default:
	}
	if gotWait && ok {
		t.Fatalf("item %d delivered twice: both open wait and ExternalTake received it", ho.Run)
	}
	if !gotWait && !ok {
		t.Fatal("item 5 was delivered to neither open wait nor ExternalTake")
	}
}

func TestStuckExternalStatusDoesNotBlockOtherAITurn(t *testing.T) {
	r := newExternalRig(t, false)
	h := r.h
	d := deliv(h)
	key1 := aiGroupKey{group: testGroup1, member: testAI1}
	key2 := aiGroupKey{group: testGroup1, member: testAI2}

	// Hold both AIs' items first and wait until testAI2's push-spawned deliver has seen the hold.
	heldSeen := make(chan struct{})
	r.setHold(func(_ *Host, key SessionKey) (string, bool) {
		if key.Member == testAI2 {
			select {
			case <-heldSeen:
			default:
				close(heldSeen)
			}
		}
		return "test", true
	})

	r.pushItem(r.homeKey, r.homeKey.ID(), testGroup1, proto.Item{Item: 7, AI: testAI2, Why: "mention", Msg: testMsg1}, r.makeTextMsg(testMsg1, nil, "work"))
	<-heldSeen
	r.waitUntil("testAI2 held and idle", func() bool {
		d.mu.Lock()
		busy := d.busy[key2]
		d.mu.Unlock()
		return !busy && h.QueuedCount(testGroup1, testAI2) == 1
	})

	woken := extWaker(h, key1)
	r.pushItem(r.homeKey, r.homeKey.ID(), testGroup1, proto.Item{Item: 5, AI: testAI1, Why: "mention", Msg: testMsg1}, r.makeTextMsg(testMsg1, nil, "hi"))
	<-woken

	if len(r.runtime.recorded()) != 0 {
		t.Fatalf("got %d turns while held, want 0", len(r.runtime.recorded()))
	}

	// Allow testAI1 to take item 5 (blocking on member status) while testAI2 stays held.
	r.setHold(func(_ *Host, key SessionKey) (string, bool) {
		if key.Member == testAI2 {
			return "test", true
		}
		return "", false
	})

	statusEntered := make(chan struct{})
	releaseStatus := make(chan struct{})
	r.home.mu.Lock()
	r.home.onCmd = func(ctx context.Context, cmd proto.Cmd) (json.RawMessage, error) {
		if strings.Contains(cmd.Env.Payload, `"t":"member"`) && strings.Contains(cmd.Env.Payload, testAI1) {
			select {
			case <-statusEntered:
			default:
				close(statusEntered)
			}
			select {
			case <-releaseStatus:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return json.RawMessage(`{"type":"ok","re":1}`), nil
	}
	r.home.mu.Unlock()

	takeDone := make(chan error, 1)
	go func() {
		_, _, err := h.ExternalTake(testGroup1, testAI1)
		takeDone <- err
	}()
	<-statusEntered

	// Put a second held item on testAI1 without spawning a separate deliver goroutine,
	// lift the hold, and run a single Deliver(h, "", "") which visits testAI1 before testAI2.
	d.mu.Lock()
	d.held[key1] = append(d.held[key1], verifiedItem{group: testGroup1, home: r.homeKey.ID(), item: proto.Item{Item: 6, AI: testAI1, Why: "mention", Msg: testMsg2}})
	d.mu.Unlock()

	r.setHold(func(*Host, SessionKey) (string, bool) { return "", false })

	sweepDone := make(chan struct{})
	go func() {
		Deliver(h, "", "")
		close(sweepDone)
	}()

	select {
	case <-sweepDone:
	case <-time.After(2 * time.Second):
		turns := len(r.runtime.recorded())
		close(releaseStatus)
		<-sweepDone
		t.Fatalf("timed out waiting for Deliver while external member status was blocked; saw %d recorded turns", turns)
	}

	r.waitUntil("managed AI received turn", func() bool {
		for _, turn := range r.runtime.recorded() {
			if turn.key.Member == testAI2 {
				return true
			}
		}
		return false
	})

	close(releaseStatus)
	if err := <-takeDone; err != nil {
		t.Fatalf("ExternalTake err = %v", err)
	}
}
