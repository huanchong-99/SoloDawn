package home

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The parts of the run loop that are rules of arithmetic, pinned to the byte
// and to the millisecond. What the loop does as a whole is tested through
// its entries, in package home_test.

func runSame(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v; want %#v", got, want)
	}
}

// A frame takes values while they fit with the commas between them, and the
// value that does not fit starts the next frame.
func TestRunBatchesFillAFrameToTheByte(t *testing.T) {
	for _, c := range []struct{ sizes, want [][]int }{
		{nil, nil},
		{[][]int{{10}}, [][]int{{10}}},
		{[][]int{{3, 3, 2}}, [][]int{{3, 3, 2}}},
		{[][]int{{3, 3, 3}}, [][]int{{3, 3}, {3}}},
		{[][]int{{5, 4}}, [][]int{{5, 4}}},
		{[][]int{{5, 5}}, [][]int{{5}, {5}}},
		{[][]int{{10, 10, 1, 8, 1}}, [][]int{{10}, {10}, {1, 8}, {1}}},
	} {
		var list []json.RawMessage
		for _, sizes := range c.sizes {
			for _, size := range sizes {
				list = append(list, bytes.Repeat([]byte("x"), size))
			}
		}
		var got [][]int
		for _, batch := range runBatches(list, 10) {
			var sizes []int
			for _, v := range batch {
				sizes = append(sizes, len(v))
			}
			got = append(got, sizes)
		}
		runSame(t, got, c.want)
	}
}

// An item is due from the millisecond of its hold on; the next hold is the
// earliest of the others.
func TestRunDueSplitsTheQueueAtTheClock(t *testing.T) {
	queue := []store.Item{{ID: 1}, {ID: 2, NotBefore: 99}, {ID: 3, NotBefore: 100}, {ID: 4, NotBefore: 150}, {ID: 5, NotBefore: 101}, {ID: 6, NotBefore: 120}}
	due, next := runDue(queue, 100)
	runSame(t, due, queue[:3])
	runSame(t, next, int64(101))
	due, next = runDue(queue, 150)
	runSame(t, due, queue)
	runSame(t, next, int64(runNever))
	due, next = runDue(nil, 0)
	runSame(t, []any{len(due), next}, []any{0, int64(runNever)})
}

// A queue takes values up to its limit and gives them back in order; shut,
// it takes none, and gives what waits only when asked to keep it.
func TestRunQueueKeepsItsOrderAndItsLimit(t *testing.T) {
	q := runNewQueue[int](2)
	runSame(t, []bool{q.idle(), q.push(1), q.idle(), q.push(2), q.push(3)}, []bool{true, true, false, true, false})
	v, ok := q.pop()
	runSame(t, []any{v, ok, q.push(4), q.push(5)}, []any{1, true, true, false})
	q.shut(true)
	runSame(t, q.push(6), true)
	for _, want := range []int{2, 4} {
		v, ok = q.pop()
		runSame(t, []any{v, ok}, []any{want, true})
	}
	v, ok = q.pop()
	runSame(t, []any{v, ok, q.idle()}, []any{0, false, true})

	q = runNewQueue[int](2)
	q.push(1)
	q.shut(false)
	v, ok = q.pop()
	runSame(t, []any{v, ok}, []any{0, false})

	// A reader waits for a value, and for the end.
	q = runNewQueue[int](2)
	got := make(chan [2]any)
	read := func() {
		v, ok := q.pop()
		got <- [2]any{v, ok}
	}
	go read()
	q.push(7)
	runSame(t, <-got, [2]any{7, true})
	go read()
	q.shut(true)
	runSame(t, <-got, [2]any{0, false})
}

type runTestClient chan any

func (c runTestClient) Send(frame any) error  { c <- frame; return nil }
func (c runTestClient) Done() <-chan struct{} { return nil }

// The goroutine of a group that does not exist ends when it has answered,
// and the loop forgets it.
func TestRunForgetsAGroupThatDoesNotExist(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l, err := StartLoop(LoopConfig{Store: db, Home: "home", Owner: "owner", Logs: func(string) *identity.Log { return nil }, Tables: NodeTables()})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	client := make(runTestClient, 4)
	c := l.Attach("device", client)
	groups := func() int {
		l.mu.Lock()
		defer l.mu.Unlock()
		return len(l.groups)
	}
	for re := range int64(3) {
		l.Cmd(c, re, proto.Envelope{Payload: `{"g":"CQkJCQkJCQkJCQkJCQkJCQ"}`})
		runSame(t, <-client, any(proto.ErrorResponse{Re: re, Err: proto.WireError{Code: "bad_sig", Message: "the envelope of the command was refused"}}))
		for end := time.Now().Add(10 * time.Second); groups() != 0; {
			if time.Now().After(end) {
				t.Fatalf("timed out after 10s waiting for the group's goroutine to end; saw 1: %d groups", groups())
			}
			time.Sleep(time.Millisecond)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	runSame(t, len(l.views), 0)
}

func TestRunReaderChecksGroupAndAccess(t *testing.T) {
	owner := identity.Key(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, ed25519.SeedSize)))
	entry, err := json.Marshal(proto.DeviceEntry{
		PayloadHeader: proto.PayloadHeader{Type: "device", Nonce: "AAAAAAAAAAAAAAAAAAAAAQ", Timestamp: 1},
		DeviceChange:  proto.DeviceChange{User: owner.ID(), Version: 1, Op: "add", Device: owner.ID(), Kind: "browser", Name: "b"},
	})
	if err != nil {
		t.Fatal(err)
	}
	log, err := identity.Replay(owner.ID(), []proto.Envelope{owner.Sign(string(entry))})
	if err != nil {
		t.Fatal(err)
	}
	s := NewState("g", "home", owner.ID())
	s.Logs[owner.ID()] = log
	runSame(t, s.Serves(owner.ID()), true)
	runSame(t, runReader(s, owner.ID()), &Refusal{"not_found", "this node is not home to the group"})

	s.Group.ID = "g"
	runSame(t, runReader(s, "stranger"), &Refusal{"forbidden", "the connection's device may not read this group"})
	runSame(t, runReader(s, owner.ID()), (*Refusal)(nil))
	runSame(t, runErr(7, "not_found", "gone"), proto.ErrorResponse{Re: 7, Err: proto.WireError{Code: "not_found", Message: "gone"}})
}

func TestRunIdleChecksEveryResultOutput(t *testing.T) {
	runSame(t, runIdle(Result{}), true)
	nonIdle := []struct {
		name string
		res  Result
	}{
		{"rows", Result{Rows: []Row{RowOf(proto.GroupRow{})}}},
		{"items", Result{Items: []Item{{}}}},
		{"retire", Result{Retire: []int64{1}}},
		{"jump", Result{Jump: []int64{1}}},
		{"writes", Result{Writes: []Write{wpushDrop{device: "d"}}}},
		{"deleted people", Result{DeletedPeople: []string{"u"}}},
		{"groups changed", Result{GroupsChanged: true}},
		{"two equal-length lists", Result{Rows: []Row{RowOf(proto.GroupRow{})}, Items: []Item{{}}}},
	}
	for _, tc := range nonIdle {
		t.Run(tc.name, func(t *testing.T) {
			runSame(t, runIdle(tc.res), false)
		})
	}
}

// Repeated ticks while a group is busy coalesce to one waiting job, Ack waits
// for the group so one connection adds one ack at a time, and another group on
// the same loop still answers while the first is busy.
func TestRunTickCoalescingAndSyncAck(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l, err := StartLoop(LoopConfig{Store: db, Home: "home", Owner: "owner", Logs: func(string) *identity.Log { return nil }, Tables: NodeTables()})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	client := make(runTestClient, 16)
	c := l.Attach("device", client)

	groupA := "CQkJCQkJCQkJCQkJCQkJCQ"
	groupB := "CgoKCgoKCgoKCgoKCgoKCg"
	envB := proto.Envelope{Payload: `{"g":"` + groupB + `"}`}

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unlock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unlock()
	l.route(groupA, func(*runGroup) {
		close(entered)
		<-release
	})
	<-entered

	// Repeated ticks while groupA is blocked enqueue at most one waiting tick.
	l.mu.Lock()
	a := l.groups[groupA]
	beforeTick := len(a.jobs.items)
	l.mu.Unlock()
	l.Tick(time.Unix(1, 0))
	l.Tick(time.Unix(2, 0))
	l.Tick(time.Unix(3, 0))
	l.mu.Lock()
	afterTick := len(l.groups[groupA].jobs.items)
	tickPending := l.groups[groupA].tickPending
	l.mu.Unlock()
	runSame(t, tickPending, true)
	runSame(t, afterTick-beforeTick, 1)

	// Ack waits for groupA to run it, so one connection cannot queue a flood of acks.
	ackDone := make(chan struct{})
	go func() {
		l.Ack(c, proto.Ack{Type: "ack", Group: proto.ID(groupA), Item: 1})
		close(ackDone)
	}()
	for end := time.Now().Add(5 * time.Second); ; {
		l.mu.Lock()
		n := len(l.groups[groupA].jobs.items)
		l.mu.Unlock()
		if n == afterTick+1 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("timed out after 5s waiting for Ack job to queue; saw %d jobs", n)
		}
		runtime.Gosched()
	}
	select {
	case <-ackDone:
		t.Fatal("Ack returned before groupA ran it")
	default:
	}

	// A command queued for blocked groupA increments Pending until it finishes.
	l.Cmd(c, 998, proto.Envelope{Payload: `{"g":"` + groupA + `"}`})
	runSame(t, c.Pending(), int64(1))

	// Another group on the same loop still answers while groupA is blocked.
	l.Cmd(c, 999, envB)
	runSame(t, <-client, any(proto.ErrorResponse{
		Re:  999,
		Err: proto.WireError{Code: "bad_sig", Message: "the envelope of the command was refused"},
	}))

	unlock()
	select {
	case <-ackDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out after 5s waiting for Ack to finish; saw ack still blocked")
	}
	runSame(t, <-client, any(proto.ErrorResponse{
		Re:  998,
		Err: proto.WireError{Code: "bad_sig", Message: "the envelope of the command was refused"},
	}))

	// After draining, tickPending is cleared and Pending is back to 0. A command
	// is counted down after its answer, so both groups must have done their
	// jobs; ask runs nothing for a group that has ended, which has none left.
	l.ask(groupA, func(*runGroup) {})
	l.ask(groupB, func(*runGroup) {})
	l.mu.Lock()
	tickPending = a.tickPending
	l.mu.Unlock()
	runSame(t, tickPending, false)
	runSame(t, c.Pending(), int64(0))
}
