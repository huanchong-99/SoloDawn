package host

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"
)

func waitGoroutineBlockedOnMutex(t *testing.T, fnName string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	buf := make([]byte, 1<<16)
	var last string
	for time.Now().Before(deadline) {
		n := runtime.Stack(buf, true)
		stacks := string(buf[:n])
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

func TestSweepKeysCapturesBusyHeldAndPreemptedAtomically(t *testing.T) {
	rig := newJoinRig(t)
	d := deliv(rig.h)
	kBusy := aiGroupKey{group: string(joinTestGroup1), member: "ai-busy"}
	kHeld := aiGroupKey{group: string(joinTestGroup1), member: "ai-held"}
	kPre := aiGroupKey{group: string(joinTestGroup1), member: "ai-pre"}

	d.mu.Lock()
	d.busy[kBusy] = true
	d.held[kHeld] = []verifiedItem{{group: kHeld.group}}
	d.pre[kPre] = []*preemption{{session: SessionKey{Group: kPre.group, Member: kPre.member}}}
	d.mu.Unlock()

	got := d.sweepKeys()
	want := []aiGroupKey{kBusy, kHeld, kPre}
	if len(got) != len(want) {
		t.Fatalf("sweepKeys() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sweepKeys()[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}
