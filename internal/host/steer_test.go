package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

type steerableProc struct {
	*fakeProc
	steerMu  sync.Mutex
	steered  []string
	steerErr error
	onSteer  func()
}

func (p *steerableProc) Steer(text string) error {
	p.steerMu.Lock()
	defer p.steerMu.Unlock()
	if p.steerErr != nil {
		return p.steerErr
	}
	p.steered = append(p.steered, text)
	if p.onSteer != nil {
		p.onSteer()
	}
	return nil
}

func (p *steerableProc) steeredTexts() []string {
	p.steerMu.Lock()
	defer p.steerMu.Unlock()
	return slices.Clone(p.steered)
}

type steerableDriver struct {
	mu    sync.Mutex
	procs []*steerableProc
}

func (d *steerableDriver) Start(ctx context.Context, l Launch) (Process, error) {
	p := &steerableProc{fakeProc: newFakeProc(ctx, l)}
	d.mu.Lock()
	d.procs = append(d.procs, p)
	d.mu.Unlock()
	return p, nil
}

func (d *steerableDriver) Interactive(Launch) ([]string, string, error) {
	return nil, "", errors.New("unused")
}

func (d *steerableDriver) last() *steerableProc {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.procs[len(d.procs)-1]
}

// Reproduces fault 2: a decided inbox item arriving while a steerable CLI
// (Claude Code) is mid-turn is delivered into the running turn instead of
// waiting in the held queue until TurnEnded.
func TestDecidedItemDeliveredMidTurnToClaude(t *testing.T) {
	saveRuntimeGlobals(t)
	buildFakeClaudeBinary(t)
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(t.TempDir(), "log"))
	t.Setenv("SOLODAWN_FAKE_CLAUDE_SCRIPT", writeClaudeScript(t, `[
		{"dir":"stdin","msg":{"type":"user","message":{"role":"user","content":[{"type":"text","text":"items 1"}]}}},
		{"dir":"stdout","msg":{"type":"system","subtype":"init","session_id":"$session"}},
		{"dir":"stdin","msg":{"type":"user","message":{"role":"user","content":[{"type":"text","text":"items 2"}]}}},
		{"dir":"stdout","msg":{"type":"result","subtype":"success","session_id":"$session"}},
		{"dir":"eof"}
	]`, 0))

	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "node.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	Drivers = map[string]Driver{"claude": claudeDriver{}}
	Listeners = map[string]func(*Host, SessionKey, Event){}
	Holds = map[string]func(*Host, SessionKey) (string, bool){}
	Deliver = deliverNow
	Instructions = func(Session) string { return "" }
	Compose = jumpCompose

	h, _, err := New(db, seamKey(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	h.Shim = []string{"solodawn", "mcp"}
	home := newFakeDeliverHome()
	t.Cleanup(func() {
		home.closeConn()
		h.Settle()
	})
	h.Attach(jumpHome, home)
	setSavedHomes(t, db, proto.Home{Group: runGroup1, Home: jumpHome, Name: "Website"})
	h.Rows.Put(runGroup1, "group", runGroup1, jumpGroupRow(false, 1))
	member := proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: runAI1, Seq: 2}, Group: runGroup1, Kind: "ai", Name: "Claude Code"},
		CLI:       "claude", Host: h.Key.ID(), Allow: []string{}, Approvers: []string{},
	}
	h.Rows.Put(runGroup1, "member", runAI1, json.RawMessage(marshalWire(member)))
	h.Sessions.Create(Session{SessionKey: SessionKey{Group: runGroup1, Member: runAI1}, Kind: GroupSession, Folder: dir, Agent: "claude", Home: jumpHome, Name: "Claude Code"})
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: runTask1, Seq: 3}, Group: runGroup1, Num: 1, Title: "Fix it",
		Origin: "direct", Assignee: runAI1, State: "active", Step: "work", Depends: []string{},
	}
	h.Rows.Put(runGroup1, "task", runTask1, json.RawMessage(marshalWire(task)))

	pushItem := func(it proto.Item) {
		it.AI = runAI1
		frame := proto.Inbox{Type: "inbox", Group: runGroup1, Items: []proto.InboxItem{{Item: it}}}
		h.Push(jumpHome, json.RawMessage(marshalWire(frame)))
	}

	taskKey := SessionKey{Group: runGroup1, Member: runAI1, Task: runTask1}
	pushItem(proto.Item{Item: 1, Why: "assign", Task: runTask1})
	waitForState(t, h, taskKey, Working)

	// Push decided item while the task session is still Working.
	// The fake Claude script only emits result after receiving "items 2" mid-turn.
	pushItem(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
	waitForState(t, h, taskKey, Waiting)

	if home.ackCountFor(2) != 1 {
		t.Fatalf("decided item ack count = %d, want 1", home.ackCountFor(2))
	}
	if n := h.QueuedCount(runGroup1, runAI1); n != 0 {
		t.Fatalf("queued count = %d, want 0", n)
	}
}

func TestClaudeSteerPreservesInterruptedAndFailsClosed(t *testing.T) {
	buildFakeClaudeBinary(t)
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(t.TempDir(), "log"))
	t.Setenv("SOLODAWN_FAKE_CLAUDE_SCRIPT", writeClaudeScript(t, `[
		{"dir":"stdin","msg":{"type":"user","message":{"role":"user","content":[{"type":"text","text":"turn 1"}]}}},
		{"dir":"stdout","msg":{"type":"system","subtype":"init","session_id":"$session"}},
		{"dir":"stdin","msg":{"type":"control_request","request_id":"req-1","request":{"subtype":"interrupt"}}},
		{"dir":"stdin","msg":{"type":"user","message":{"role":"user","content":[{"type":"text","text":"mid-turn"}]}}},
		{"dir":"stdout","msg":{"type":"result","subtype":"error_during_execution","is_error":true}},
		{"dir":"eof"}
	]`, 0))

	proc, err := Drivers["claude"].Start(t.Context(), Launch{
		Folder: t.TempDir(),
		Level:  1,
		Shim:   []string{"solodawn", "mcp"},
	})
	claudeNoErr(t, err)
	cleanupProcess(t, proc)

	steerer, ok := proc.(Steerer)
	claudeTrue(t, ok, "claudeProcess does not implement Steerer")
	claudeNoErr(t, proc.Turn("turn 1"))
	claudeEqual(t, "ready", (<-proc.Events()).Kind, Ready)
	claudeNoErr(t, proc.Interrupt())
	claudeNoErr(t, steerer.Steer("mid-turn"))
	evs := drainUntilTurnEnded(t, proc.Events())
	claudeEqual(t, "interrupted status preserved", evs[len(evs)-1].Status, "interrupted")

	claudeNoErr(t, proc.Close())
	for range proc.Events() {
	}
	claudeTrue(t, errors.Is(steerer.Steer("after close"), os.ErrClosed), "expected os.ErrClosed after Close")
}

func startPipeCodex(t *testing.T) (*codexProcess, *bufio.Reader, *os.File) {
	t.Helper()
	inR, inW, err := os.Pipe()
	codexNoErr(t, err)
	outR, outW, err := os.Pipe()
	codexNoErr(t, err)
	t.Cleanup(func() {
		inR.Close()
		inW.Close()
		outR.Close()
		outW.Close()
	})
	p := &codexProcess{
		stdin:  inW,
		events: make(chan Event, 16),
		ready:  make(chan struct{}),
		nextID: 3,
		asks:   map[string]json.RawMessage{},
		inputs: map[string]json.RawMessage{},
		files:  map[string]codexFileItem{},
		steers: map[int64]chan error{},
	}
	p.finishReady("thr-steer", nil)
	go p.readLoop(outR, func() (error, string) {
		outR.Close()
		return nil, ""
	})
	return p, bufio.NewReader(inR), outW
}

func readCodexPipeJSON(t *testing.T, r *bufio.Reader) map[string]any {
	t.Helper()
	line, err := r.ReadString('\n')
	codexNoErr(t, err)
	var m map[string]any
	codexNoErr(t, json.Unmarshal([]byte(line), &m))
	return m
}

func writeCodexPipeLine(t *testing.T, w *os.File, line string) {
	t.Helper()
	_, err := w.WriteString(line + "\n")
	codexNoErr(t, err)
}

func TestCodexSteerBranches(t *testing.T) {
	proc, fromProc, toProc := startPipeCodex(t)

	var iface Process = proc
	steerer, ok := iface.(Steerer)
	codexCheck(t, ok, "codexProcess does not implement Steerer")

	// No active turn.
	codexCheck(t, errors.Is(steerer.Steer("too early"), errCodexNotSteerable), "expected errCodexNotSteerable before turn")

	// Turn started, before turnID arrives.
	codexNoErr(t, proc.Turn("work"))
	turnReq := readCodexPipeJSON(t, fromProc)
	codexCheck(t, errors.Is(steerer.Steer("no turn id yet"), errCodexNotSteerable), "expected errCodexNotSteerable before turnID")
	writeCodexPipeLine(t, toProc, fmt.Sprintf(`{"id":%d,"result":{"turn":{"id":"turn-s1"}}}`, int(turnReq["id"].(float64))))

	// Wait until turnID is recorded by sending an unrelated notification that passes through readLoop after the response.
	writeCodexPipeLine(t, toProc, `{"method":"thread/status/changed","params":{}}`)
	codexEqual(t, nextCodexEvent(t, proc.Events()), Event{Kind: Active})

	// Successful turn/steer.
	errCh := make(chan error, 1)
	go func() { errCh <- steerer.Steer("decision: A") }()
	steerReq := readCodexPipeJSON(t, fromProc)
	codexEqual(t, steerReq["method"], "turn/steer")
	codexEqual(t, steerReq["params"], map[string]any{
		"threadId":       "thr-steer",
		"expectedTurnId": "turn-s1",
		"input":          []any{map[string]any{"type": "text", "text": "decision: A"}},
	})
	writeCodexPipeLine(t, toProc, fmt.Sprintf(`{"id":%d,"result":{"turnId":"turn-s1"}}`, int(steerReq["id"].(float64))))
	codexNoErr(t, <-errCh)

	// Rejected turn/steer returns error without ending the turn.
	go func() { errCh <- steerer.Steer("rejected") }()
	steerReq2 := readCodexPipeJSON(t, fromProc)
	writeCodexPipeLine(t, toProc, fmt.Sprintf(`{"id":%d,"error":{"code":-32000,"message":"activeTurnNotSteerable"}}`, int(steerReq2["id"].(float64))))
	gotErr := <-errCh
	codexWantErr(t, gotErr)
	codexEqual(t, gotErr.Error(), "activeTurnNotSteerable")

	// Pending turn/steer aborted when turn/completed arrives first.
	go func() { errCh <- steerer.Steer("race with completion") }()
	_ = readCodexPipeJSON(t, fromProc)
	writeCodexPipeLine(t, toProc, `{"method":"turn/completed","params":{"turn":{"id":"turn-s1","status":"completed","error":null}}}`)
	codexCheck(t, errors.Is(<-errCh, errCodexNotSteerable), "expected errCodexNotSteerable on turn completion")
	codexEqual(t, nextCodexEvent(t, proc.Events()), Event{Kind: TurnEnded, Status: "completed"})

	// Pending turn/steer aborted when process exits.
	codexNoErr(t, proc.Turn("work 2"))
	turnReq2 := readCodexPipeJSON(t, fromProc)
	writeCodexPipeLine(t, toProc, fmt.Sprintf(`{"id":%d,"result":{"turn":{"id":"turn-s2"}}}`, int(turnReq2["id"].(float64))))
	writeCodexPipeLine(t, toProc, `{"method":"thread/status/changed","params":{}}`)
	codexEqual(t, nextCodexEvent(t, proc.Events()), Event{Kind: Active})

	go func() { errCh <- steerer.Steer("race with exit") }()
	_ = readCodexPipeJSON(t, fromProc)
	codexNoErr(t, proc.Close())
	toProc.Close()
	codexCheck(t, errors.Is(<-errCh, errCodexClosed), "expected errCodexClosed on exit")
	waitEventsClosed(t, proc.Events())

	// Steer after close when send fails.
	p2 := &codexProcess{closed: true, turnActive: true, turnID: "t", threadID: "thr", steers: map[int64]chan error{}}
	codexCheck(t, errors.Is(p2.Steer("closed"), errCodexClosed), "expected errCodexClosed on closed send")
}

func TestDecidedItemMidTurnDeliveryBranches(t *testing.T) {
	t.Run("steerable running session receives decided mid-turn", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()

			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
			if got := proc.steeredTexts(); !slices.Equal(got, []string{"items 2"}) {
				t.Fatalf("steered = %q, want [items 2]", got)
			}
			r.wantAcked(1, 2)
			r.wantHeld()
			r.wantTurns(proc.fakeProc, "items 1")

			r.end(proc.fakeProc, "completed")
			r.wantTurns(proc.fakeProc, "items 1")
			r.wantSettled()
		})
	})

	t.Run("non-steerable driver holds decided until turn ends", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			task := r.work(1, runTask1, "work")
			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
			r.wantHeld(2)
			r.end(task, "completed")
			r.wantTurns(task, "items 1", "items 2")
			r.wantAcked(1, 2)
		})
	})

	t.Run("decided for another session or non-decided stays held", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()

			// Decided for group session (empty task) while task session is running.
			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1})
			// Non-decided mention for running task session.
			r.push(jumpMention(3, testMsg2, runTask1, false))
			if len(proc.steeredTexts()) != 0 {
				t.Fatalf("unexpected steer: %v", proc.steeredTexts())
			}
			r.wantHeld(2, 3)

			r.end(proc.fakeProc, "completed")
			r.wantAcked(2)
		})
	})

	t.Run("steer error keeps item held for normal delivery on turn end", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()
			proc.steerErr = errors.New("turn just ended")

			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
			r.wantHeld(2)

			r.end(proc.fakeProc, "completed")
			r.wantTurns(proc.fakeProc, "items 1", "items 2")
			r.wantAcked(1, 2)
		})
	})

	t.Run("compose error keeps item held", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()

			Compose = func(*Host, Session, TurnKind, []json.RawMessage) (string, Turn, error) {
				Compose = jumpCompose
				return "", Turn{}, errors.New("compose failed")
			}
			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
			r.wantHeld(2)
			if len(proc.steeredTexts()) != 0 {
				t.Fatalf("unexpected steer after compose error: %v", proc.steeredTexts())
			}

			r.end(proc.fakeProc, "completed")
			r.wantTurns(proc.fakeProc, "items 1", "items 2")
			r.wantAcked(2)
		})
	})

	t.Run("already seen decided item is acked without steering", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()

			// Pre-record item 2 in audit, then inject directly into held queue.
			if err := recordAudit(r.h, AuditRow{Group: runGroup1, Agent: "claude", What: AuditDelivered, Item: 2, Home: jumpHome}); err != nil {
				t.Fatal(err)
			}
			key := aiGroupKey{group: runGroup1, member: runAI1}
			d := deliv(r.h)
			d.mu.Lock()
			d.held[key] = append(d.held[key], verifiedItem{home: jumpHome, group: runGroup1, item: proto.Item{Item: 2, AI: runAI1, Why: "decided", Msg: testMsg1, Task: runTask1}})
			d.mu.Unlock()
			r.deliver()

			if len(proc.steeredTexts()) != 0 {
				t.Fatalf("seen item was steered: %v", proc.steeredTexts())
			}
			r.wantAcked(2)
			r.wantHeld()
		})
	})

	t.Run("stopped AI wakes normally for decided item", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()
			r.end(proc.fakeProc, "completed")

			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
			r.wantTurns(proc.fakeProc, "items 1", "items 2")
			if len(proc.steeredTexts()) != 0 {
				t.Fatalf("stopped session was steered instead of woken: %v", proc.steeredTexts())
			}
			r.wantAcked(1, 2)
		})
	})

	t.Run("paused group or open preemption blocks steering", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()

			r.putGroup(true)
			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
			if len(proc.steeredTexts()) != 0 {
				t.Fatalf("steered while group paused: %v", proc.steeredTexts())
			}
			r.wantHeld(2)

			// Jump interrupts running turn; decided must not steer into interrupted turn.
			r.putGroup(false)
			r.push(jumpMention(3, testMsg2, runTask1, true))
			if len(proc.steeredTexts()) != 0 {
				t.Fatalf("steered into jump-interrupted turn: %v", proc.steeredTexts())
			}
		})
	})

	t.Run("commit error after steer logs without acking", func(t *testing.T) {
		jumpTest(t, func(t *testing.T, r *jumpRig) {
			sd := &steerableDriver{}
			Drivers["claude"] = sd
			r.putTask(runTask1, "active", "work", "")
			r.push(proto.Item{Item: 1, Why: "assign", Task: runTask1})
			proc := sd.last()
			proc.onSteer = func() {
				_ = r.h.Store.Write(func(tx *store.Tx) error {
					_, err := tx.Exec("DROP TABLE audit")
					return err
				})
			}

			r.push(proto.Item{Item: 2, Why: "decided", Msg: testMsg1, Task: runTask1})
			if got := proc.steeredTexts(); !slices.Equal(got, []string{"items 2"}) {
				t.Fatalf("steered = %q, want [items 2]", got)
			}
			r.wantAcked(1)
			r.wantHeld()
		})
	})

	t.Run("steerSessionTurn refuses missing or inactive proc", func(t *testing.T) {
		saveRuntimeGlobals(t)
		synctest.Test(t, func(t *testing.T) {
			r := newJumpRig(t, t.TempDir())
			defer r.close()
			key := SessionKey{Group: runGroup1, Member: runAI1, Task: runTask1}
			if err := steerSessionTurn(r.h, key, "hi"); !errors.Is(err, errNotSteerable) {
				t.Fatalf("got %v, want errNotSteerable", err)
			}
		})
	})
}
