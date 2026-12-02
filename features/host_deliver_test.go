//go:build acceptance

package features

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["host_deliver"] = hostDeliverSteps
}

const (
	accGroupID = "AAAAAAAAAAAAAAAAAAAAAQ"
	accMember1 = "BBBBBBBBBBBBBBBBBBBBBQ"
	accSecID   = "CCCCCCCCCCCCCCCCCCCCCQ"
	accTaskID  = "DDDDDDDDDDDDDDDDDDDDDQ"
	accCallID  = "EEEEEEEEEEEEEEEEEEEEEQ"
	accTask2ID = "FFFFFFFFFFFFFFFFFFFFFQ"
	accReport  = "GGGGGGGGGGGGGGGGGGGGGQ"
	accMember2 = "HHHHHHHHHHHHHHHHHHHHHQ"
	accNowMS   = int64(1763600000000)
)

type accSyncReply struct {
	raw json.RawMessage
	err error
}

type accHome struct {
	mu       sync.Mutex
	done     chan struct{}
	acks     []proto.Ack
	cmds     []string // the payloads of the commands received
	sinces   []int64
	started  chan struct{} // single reader: attachNoWait
	finished chan struct{} // single reader: attachAndFinishSync / sync steps
	reply    chan accSyncReply
}

func newAccHome() *accHome {
	return &accHome{
		done:     make(chan struct{}),
		started:  make(chan struct{}, 4),
		finished: make(chan struct{}, 4),
		reply:    make(chan accSyncReply, 4),
	}
}

func (f *accHome) Send(frame any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ack, ok := frame.(proto.Ack); ok {
		f.acks = append(f.acks, ack)
	}
	return nil
}

func (f *accHome) Path() string                 { return "local" }
func (f *accHome) PathChanged() <-chan struct{} { return nil }
func (f *accHome) Done() <-chan struct{}        { return f.done }

func (f *accHome) Request(ctx context.Context, build func(int64) any) (json.RawMessage, error) {
	frame := build(1)
	if cmd, ok := frame.(proto.Cmd); ok {
		f.mu.Lock()
		f.cmds = append(f.cmds, cmd.Env.Payload)
		f.mu.Unlock()
	}
	s, ok := frame.(proto.Sync)
	if !ok {
		return json.RawMessage(`{"re":1,"ok":true}`), nil
	}
	defer func() { f.finished <- struct{}{} }()
	f.recordSync(s.Since)
	f.started <- struct{}{}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case ans := <-f.reply:
		return ans.raw, ans.err
	}
}

func (f *accHome) recordSync(since int64) {
	f.mu.Lock()
	f.sinces = append(f.sinces, since)
	f.mu.Unlock()
}

func (f *accHome) sincesSnapshot() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sinces)
}

func (f *accHome) acksSnapshot() []proto.Ack {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.acks)
}

func (f *accHome) prependAcks(prev []proto.Ack) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acks = append(slices.Clone(prev), f.acks...)
}

func (f *accHome) ackCount(item int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.acks {
		if a.Item == item {
			n++
		}
	}
	return n
}

func (f *accHome) allAcks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.acks)
}

type accRunner struct {
	mu    sync.Mutex
	turns map[string]int
	log   []string                 // "close <task>", "exit <task>" and "turn <task> in <folder>", in order
	hold  map[string]chan struct{} // the tasks whose process exits only when the channel is closed
}

func (r *accRunner) Turn(_ context.Context, h *host.Host, key host.SessionKey, _ string, _ host.Turn) error {
	s, ok := h.Sessions.Get(key)
	if ok && s.State == host.Dormant {
		h.Sessions.Move(key, host.Dormant, host.Working)
		h.Sessions.Move(key, host.Working, host.Waiting)
	}
	r.mu.Lock()
	r.turns[key.Member]++
	r.log = append(r.log, "turn "+key.Task+" in "+s.Folder)
	r.mu.Unlock()
	return nil
}

func (r *accRunner) Answer(*host.Host, host.SessionKey, string, bool) error { return nil }

// Close waits, as the session runtime does, for the process to exit: for a
// held task, until the scenario lets it.
func (r *accRunner) Close(h *host.Host, key host.SessionKey) {
	r.mu.Lock()
	r.log = append(r.log, "close "+key.Task)
	exited, held := r.hold[key.Task]
	r.mu.Unlock()
	if held {
		<-exited
		r.note("exit " + key.Task)
	}
	if s, ok := h.Sessions.Get(key); ok && s.State != host.Dormant {
		h.Sessions.Move(key, s.State, host.Dormant)
	}
}

func (r *accRunner) note(line string) {
	r.mu.Lock()
	r.log = append(r.log, line)
	r.mu.Unlock()
}

// holdExit makes the process of a task exit only when the returned function
// is called, which may be called more than once.
func (r *accRunner) holdExit(task string) func() {
	exited := make(chan struct{})
	r.mu.Lock()
	r.hold = map[string]chan struct{}{task: exited}
	r.mu.Unlock()
	return sync.OnceFunc(func() { close(exited) })
}

func (r *accRunner) logged() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.log)
}

func (r *accRunner) count(member string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.turns[member]
}

type accDeliverEnv struct {
	dir     string
	db      *store.Store
	h       *host.Host
	hostKey identity.Key
	homeKey identity.Key
	home    *accHome
	sinces  []int64
	runner  *accRunner
	askCh   <-chan json.RawMessage
	askDone func()
	exit    func() // lets the held process exit
}

func makeAccKey(seed byte) identity.Key {
	buf := bytes.Repeat([]byte{seed}, ed25519.SeedSize)
	return identity.Key(ed25519.NewKeyFromSeed(buf))
}

func makeAccID(tag byte) proto.ID {
	var raw [16]byte
	raw[0] = tag
	return proto.ID(base64.RawURLEncoding.EncodeToString(raw[:]))
}

func (e *accDeliverEnv) setupKeysAndStore(dir string) error {
	e.dir = dir
	e.hostKey = makeAccKey(2)
	e.homeKey = makeAccKey(3)
	e.runner = &accRunner{turns: map[string]int{}}
	db, err := store.Open(filepath.Join(dir, "node.db"))
	if err != nil {
		return err
	}
	e.db = db
	if err := e.seedHomes(); err != nil {
		return err
	}
	return e.startHost()
}

func (e *accDeliverEnv) seedHomes() error {
	homes := accJSON([]proto.Home{{Group: accGroupID, Home: e.homeKey.ID(), Name: "Website"}})
	write := func(tx *store.Tx) error {
		_, err := tx.Exec("INSERT INTO setting(key, value) VALUES('homes', ?)", homes)
		return err
	}
	return e.db.Write(write)
}

func (e *accDeliverEnv) startHost() error {
	clock := func() time.Time { return time.UnixMilli(accNowMS) }
	h, _, err := host.New(e.db, e.hostKey, clock)
	e.h = h
	return err
}

func (e *accDeliverEnv) closeHome() {
	if e.home == nil {
		return
	}
	select {
	case <-e.home.done:
	default:
		close(e.home.done)
	}
}

func (e *accDeliverEnv) seedLiveGroup() {
	e.h.Rows.Put(accGroupID, "group", accGroupID, json.RawMessage(accGroupRowJSON(e.homeKey.ID(), 1)))
	e.h.Rows.Put(accGroupID, "member", accMember1, json.RawMessage(accMemberRowJSON(accMember1, "Claude Code", e.hostKey.ID(), false, 2)))
	e.h.Rows.Put(accGroupID, "member", accSecID, json.RawMessage(accMemberRowJSON(accSecID, "Sec", e.hostKey.ID(), true, 3)))
	e.attachAndFinishSync(3)
}

// joinGroupSessions writes the group session rows that host.join writes, with
// the AI's workspace.
func (e *accDeliverEnv) joinGroupSessions() {
	for id, name := range map[string]string{accMember1: "Claude Code", accSecID: "Sec"} {
		key := host.SessionKey{Group: accGroupID, Member: id}
		e.h.Sessions.Create(host.Session{SessionKey: key, Kind: host.GroupSession, Folder: handFolder, Agent: "claude", Home: e.homeKey.ID(), Name: name, Secretary: id == accSecID})
	}
}

func (e *accDeliverEnv) attachNoWait() {
	e.closeHome()
	e.home = newAccHome()
	e.h.Attach(e.homeKey.ID(), e.home)
	<-e.home.started
}

func (e *accDeliverEnv) attachAndFinishSync(seq int64) {
	e.attachNoWait()
	ans := accJSON(proto.Synced{Type: "synced", Success: proto.Success{Re: 1, OK: true}, Group: accGroupID, Seq: seq})
	e.home.reply <- accSyncReply{raw: json.RawMessage(ans)}
	<-e.home.finished
	e.sinces = append(e.sinces, e.home.sincesSnapshot()...)
}

func (e *accDeliverEnv) waitCondition(desc string, ok func() bool) error {
	return waitUntil(2*time.Second, desc, func() error {
		if ok() {
			return nil
		}
		return fmt.Errorf("acks=%d ai turns=%d secretary turns=%d sinces=%v", e.home.allAcks(), e.runner.count(accMember1), e.runner.count(accSecID), e.home.sincesSnapshot())
	})
}

func accGroupRowJSON(homeID string, seq int64) string {
	return accJSON(proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: accGroupID, Seq: seq},
		Name:      "Website",
		Home:      homeID, Secretary: accSecID,
	})
}

func accMemberRowJSON(id, name, hostID string, sec bool, seq int64) string {
	return accJSON(proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id, Seq: seq}, Group: accGroupID, Kind: "ai", User: "u", Name: name},
		CLI:       "claude", Host: hostID, HostName: "host", Secretary: sec, Account: "personal", Allow: []string{}, Approvers: []string{}, State: "dormant", Path: "local",
	})
}

func accTaskRowJSON(state string, seq int64) string {
	return accJSON(accTaskRow(accTaskID, 1, state, seq))
}

func accTaskRow(id string, num int, state string, seq int64) proto.TaskRow {
	return proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id, Seq: seq},
		Group:     accGroupID, Num: num, Title: "Fix", Origin: "brief",
		State: state, Step: "work", Assignee: accMember1, Depends: []string{},
	}
}

func accJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

func (e *accDeliverEnv) pushSignedItem(_ identity.Key, connDev string, it proto.Item, msg *proto.MsgRow) {
	wire := proto.InboxItem{Item: it}
	if msg != nil {
		wire.Msg = json.RawMessage(accJSON(msg))
	}
	frame := accJSON(proto.Inbox{Type: "inbox", Group: accGroupID, Items: []proto.InboxItem{wire}})
	e.h.Push(connDev, json.RawMessage(frame))
}

func hostDeliverSteps(sc *godog.ScenarioContext, f fixtures) {
	cleanup := afterScenario(sc)
	prevRunner, prevCompose := host.Runner, host.Compose
	env := &accDeliverEnv{}
	installHooks := func() {
		host.Runner = env.runner
		host.Compose = func(_ *host.Host, _ host.Session, kind host.TurnKind, items []json.RawMessage) (string, host.Turn, error) {
			return fmt.Sprintf("items=%d", len(items)), host.Turn{Kind: kind}, nil
		}
		cleanup(func() {
			host.Runner = prevRunner
			host.Compose = prevCompose
		})
	}
	registerDeliverGivenSteps(sc, f, cleanup, env, installHooks)
	registerDeliverWhenSteps(sc, env)
	registerDeliverThenSteps(sc, env)
	registerDeliverSessionSteps(sc, env)
	registerSharedFolderSteps(sc, cleanup, env)
}

func registerDeliverGivenSteps(sc *godog.ScenarioContext, f fixtures, cleanup func(func()), env *accDeliverEnv, installHooks func()) {
	initStore := func() error {
		if err := env.setupKeysAndStore(f.t.TempDir()); err != nil {
			return err
		}
		installHooks()
		cleanup(func() {
			env.closeHome()
			if env.h != nil {
				env.h.Settle()
			}
			if env.db != nil {
				env.db.Close()
			}
		})
		env.joinGroupSessions()
		return nil
	}
	sc.Step(`^a paired host on disk with AI "Claude Code" in group "Website" homed on "home-1"$`, func() error {
		if err := initStore(); err != nil {
			return err
		}
		env.seedLiveGroup()
		return nil
	})
	sc.Step(`^a paired host on disk configured for group "Website" on "home-1"$`, initStore)
	sc.Step(`^a paired host on disk with AI "Claude Code" working on a turn in group "Website" on "home-1"$`, func() error {
		if err := initStore(); err != nil {
			return err
		}
		env.seedLiveGroup()
		return env.h.Sessions.Move(host.SessionKey{Group: accGroupID, Member: accMember1}, host.Dormant, host.Working)
	})
	sc.Step(`^"Claude Code" has an open ask waiting on call "call-1"$`, func() {
		env.askCh, env.askDone = env.h.Await(env.homeKey.ID(), accGroupID, accCallID, nil)
	})
}

func registerDeliverWhenSteps(sc *godog.ScenarioContext, env *accDeliverEnv) {
	registerBasicPushSteps(sc, env)
	registerSyncFlowSteps(sc, env)
}

func registerBasicPushSteps(sc *godog.ScenarioContext, env *accDeliverEnv) {
	sc.Step(`^"home-1" pushes mention item (\d+) for "Claude Code" twice$`, func(num int) error {
		env.pushMention(int64(num))
		firstAck := func() bool { return env.home.ackCount(int64(num)) == 1 }
		if err := env.waitCondition("first mention delivery", firstAck); err != nil {
			return err
		}
		env.pushMention(int64(num))
		return nil
	})
	sc.Step(`^the host restarts on its store and "home-1" pushes mention item (\d+) again$`, func(num int) error {
		prevAcks := env.home.acksSnapshot()
		if err := env.startHost(); err != nil {
			return err
		}
		env.seedLiveGroup()
		env.home.prependAcks(prevAcks)
		env.pushMention(int64(num))
		return nil
	})
	sc.Step(`^"home-1" pushes reply item (\d+) answering "call-1" and mention item (\d+) for "Claude Code"$`, func(rNum, mNum int) {
		replyID := makeAccID(31)
		callRef := accCallID
		msg := &proto.MsgRow{
			RowHeader: proto.RowHeader{Type: "msg", ID: string(replyID), Seq: 20},
			Pos:       20, Group: accGroupID, Main: false, By: accSecID, Kind: "reply", Timestamp: accNowMS,
			Text: "answer", Mentions: []string{}, Re: &callRef, Body: json.RawMessage(`{}`),
		}
		it := proto.Item{Item: int64(rNum), AI: accMember1, Why: "reply", Msg: replyID}
		env.pushSignedItem(env.homeKey, env.homeKey.ID(), it, msg)
		env.pushMention(int64(mNum))
	})
	sc.Step(`^the running turn of "Claude Code" finishes and calls Deliver$`, func() error {
		if env.askDone != nil {
			env.askDone()
		}
		key := host.SessionKey{Group: accGroupID, Member: accMember1}
		if err := env.h.Sessions.Move(key, host.Working, host.Waiting); err != nil {
			return err
		}
		host.Deliver(env.h, accGroupID, accMember1)
		return nil
	})
}

func (e *accDeliverEnv) pushMention(itemNum int64) {
	msgID := makeAccID(byte(40 + itemNum))
	msg := &proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: string(msgID), Seq: 10 + itemNum},
		Pos:       10 + itemNum, Group: accGroupID, Main: true, By: accSecID, Kind: "text", Timestamp: accNowMS,
		Text: "hi", Mentions: []string{accMember1}, Body: json.RawMessage(`{}`),
	}
	it := proto.Item{Item: itemNum, AI: accMember1, Why: "mention", Msg: msgID}
	e.pushSignedItem(e.homeKey, e.homeKey.ID(), it, msg)
}

func registerSyncFlowSteps(sc *godog.ScenarioContext, env *accDeliverEnv) {
	sc.Step(`^the host attaches to "home-1" while sync is in flight$`, func() {
		env.attachNoWait()
	})
	sc.Step(`^"home-1" pushes assign item (\d+) for "Claude Code" on task "T-1" and notice item (\d+) for secretary "Sec"$`, func(aNum, nNum int) {
		aIt := proto.Item{Item: int64(aNum), AI: accMember1, Why: "assign", Task: accTaskID}
		nIt := proto.Item{Item: int64(nNum), AI: accSecID, Why: "notice", Task: accTaskID, Code: "task_done"}
		env.pushSignedItem(env.homeKey, env.homeKey.ID(), aIt, nil)
		env.pushSignedItem(env.homeKey, env.homeKey.ID(), nIt, nil)
	})
	sc.Step(`^"home-1" completes sync at sequence (\d+) with task "T-1" already done$`, func(seq int) error {
		rows := []json.RawMessage{
			json.RawMessage(accGroupRowJSON(env.homeKey.ID(), 1)),
			json.RawMessage(accMemberRowJSON(accMember1, "Claude Code", env.hostKey.ID(), false, 2)),
			json.RawMessage(accMemberRowJSON(accSecID, "Sec", env.hostKey.ID(), true, 3)),
			json.RawMessage(accTaskRowJSON("done", int64(seq))),
		}
		env.h.Push(env.homeKey.ID(), json.RawMessage(accJSON(proto.Rows{Type: "rows", Group: accGroupID, Rows: rows})))
		ans := accJSON(proto.Synced{Type: "synced", Success: proto.Success{Re: 1, OK: true}, Group: accGroupID, Seq: int64(seq)})
		env.home.reply <- accSyncReply{raw: json.RawMessage(ans)}
		<-env.home.finished
		return env.waitCondition("2 acks and secretary turn", func() bool {
			return env.home.allAcks() == 2 && env.runner.count(accSecID) == 1
		})
	})
	sc.Step(`^the host attaches to "home-1" and an initial reset breaks off after row sequence (\d+)$`, func(seq int) error {
		env.attachNoWait()
		env.h.Push(env.homeKey.ID(), json.RawMessage(accJSON(proto.Reset{Type: "reset", Group: accGroupID})))
		rows := []json.RawMessage{json.RawMessage(accGroupRowJSON(env.homeKey.ID(), int64(seq)))}
		env.h.Push(env.homeKey.ID(), json.RawMessage(accJSON(proto.Rows{Type: "rows", Group: accGroupID, Rows: rows})))
		env.home.reply <- accSyncReply{err: errors.New("eof")}
		<-env.home.finished
		gotSince := func() bool { return len(env.home.sincesSnapshot()) == 1 }
		if err := env.waitCondition("initial sync request", gotSince); err != nil {
			return err
		}
		env.sinces = append(env.sinces, env.home.sincesSnapshot()...)
		return nil
	})
	sc.Step(`^the host reconnects to "home-1" and completes sync at sequence (\d+)$`, func(seq int) {
		env.attachAndFinishSync(int64(seq))
	})
	sc.Step(`^"home-1" pushes live row sequence (\d+) and a reconnect delta breaks off before synced$`, func(seq int) {
		rows := []json.RawMessage{json.RawMessage(accMemberRowJSON(accMember1, "Claude Code", env.hostKey.ID(), false, int64(seq)))}
		env.h.Push(env.homeKey.ID(), json.RawMessage(accJSON(proto.Rows{Type: "rows", Group: accGroupID, Rows: rows})))
		env.attachNoWait()
		rows2 := []json.RawMessage{json.RawMessage(accMemberRowJSON(accSecID, "Sec", env.hostKey.ID(), true, int64(seq+1)))}
		env.h.Push(env.homeKey.ID(), json.RawMessage(accJSON(proto.Rows{Type: "rows", Group: accGroupID, Rows: rows2})))
		env.home.reply <- accSyncReply{err: errors.New("eof")}
		<-env.home.finished
		env.sinces = append(env.sinces, env.home.sincesSnapshot()...)
	})
}

func registerDeliverThenSteps(sc *godog.ScenarioContext, env *accDeliverEnv) {
	sc.Step(`^the delivery audit records (\d+) "refused" row and (\d+) "delivered" rows?$`, func(wantRef, wantDel int) error {
		var gotRef, gotDel int
		read := func(tx *store.Tx) error {
			tx.QueryRow("SELECT count(*) FROM audit WHERE what = 'refused'").Scan(&gotRef)
			return tx.QueryRow("SELECT count(*) FROM audit WHERE what = 'delivered'").Scan(&gotDel)
		}
		if err := env.db.Write(read); err != nil {
			return err
		}
		if gotRef != wantRef || gotDel != wantDel {
			return fmt.Errorf("audit refused=%d delivered=%d, want refused=%d delivered=%d", gotRef, gotDel, wantRef, wantDel)
		}
		return nil
	})
	sc.Step(`^"Claude Code" has received (\d+) turns? and "home-1" has received (\d+) acknowledgements? for item (\d+)$`, func(wantTurns, wantAcks, item int) error {
		err := env.waitCondition("turns and acknowledgements", func() bool {
			return env.runner.count(accMember1) == wantTurns && env.home.ackCount(int64(item)) == wantAcks
		})
		if err != nil {
			return fmt.Errorf("%w: turns=%d acks=%d, want turns=%d acks=%d", err, env.runner.count(accMember1), env.home.ackCount(int64(item)), wantTurns, wantAcks)
		}
		return nil
	})
	sc.Step(`^"Claude Code" has received (\d+) turns? and "home-1" has received 0 acknowledgements$`, func(wantTurns int) error {
		if env.runner.count(accMember1) != wantTurns || env.home.allAcks() != 0 {
			return fmt.Errorf("turns=%d acks=%d", env.runner.count(accMember1), env.home.allAcks())
		}
		return nil
	})
	sc.Step(`^"Sec" has received (\d+) turn and "Claude Code" has received (\d+) turns$`, func(wantSec, wantAI int) error {
		secReady := func() bool { return env.runner.count(accSecID) == wantSec }
		if err := env.waitCondition("secretary turn", secReady); err != nil {
			return err
		}
		if env.runner.count(accSecID) != wantSec || env.runner.count(accMember1) != wantAI {
			return fmt.Errorf("sec=%d ai=%d, want sec=%d ai=%d", env.runner.count(accSecID), env.runner.count(accMember1), wantSec, wantAI)
		}
		return nil
	})
	sc.Step(`^the sync requests asked for since "([^"]+)"$`, func(want string) error {
		parts := make([]string, len(env.sinces))
		for i, v := range env.sinces {
			parts[i] = strconv.FormatInt(v, 10)
		}
		if got := strings.Join(parts, ","); got != want {
			return fmt.Errorf("got since %q, want %q", got, want)
		}
		return nil
	})
	sc.Step(`^the open ask receives item (\d+) and "Claude Code" has received (\d+) new turns$`, func(wantItem, wantTurns int) error {
		gotReply := func() bool { return len(env.askCh) == 1 }
		if err := env.waitCondition("open ask reply", gotReply); err != nil {
			return err
		}
		if env.runner.count(accMember1) != wantTurns {
			return fmt.Errorf("turns=%d, want %d", env.runner.count(accMember1), wantTurns)
		}
		raw := <-env.askCh
		var wire proto.InboxItem
		proto.Decode(raw, &wire)
		if int(wire.Item.Item) != wantItem {
			return fmt.Errorf("got item %d, want %d", wire.Item.Item, wantItem)
		}
		return nil
	})
	sc.Step(`^"Claude Code" has received (\d+) new turn and "home-1" has received (\d+) acknowledgement for item (\d+)$`, func(wantTurns, wantAcks, item int) error {
		return env.waitCondition("post-turn delivery", func() bool {
			return env.runner.count(accMember1) == wantTurns && env.home.ackCount(int64(item)) == wantAcks
		})
	})
}

// registerDeliverSessionSteps covers a review session that keeps the report it
// was given.
func registerDeliverSessionSteps(sc *godog.ScenarioContext, env *accDeliverEnv) {
	sc.Step(`^"home-1" pushes review item (\d+) for "Claude Code" of report "R-1" on task "T-1"$`, func(num int) {
		task := accTaskRow(accTaskID, 1, "active", 4)
		task.Assignee, task.Reviewer, task.Step, task.Report = accSecID, accMember1, "review", accReport
		env.pushRows(task)
		thread := accTaskID
		report := &proto.MsgRow{
			RowHeader: proto.RowHeader{Type: "msg", ID: accReport, Seq: 5}, Pos: 5, Group: accGroupID, Thread: &thread,
			By: accSecID, Kind: "report", Timestamp: accNowMS, Text: "Done in this folder.", Mentions: []string{}, Body: json.RawMessage(`{}`),
		}
		env.pushSignedItem(env.homeKey, env.homeKey.ID(), proto.Item{Item: int64(num), AI: accMember1, Why: "review", Task: accTaskID, Msg: accReport}, report)
	})
	sc.Step(`^the host restarts on its store and "Claude Code" calls submit_review with score (\d+)$`, env.reviewAfterRestart)
	sc.Step(`^"home-1" received a review post in the thread of "T-1" naming report "R-1" with score (\d+)$`, env.checkReviewPost)
}

func (e *accDeliverEnv) pushRows(rows ...proto.TaskRow) {
	raw := make([]json.RawMessage, len(rows))
	for i, row := range rows {
		raw[i] = json.RawMessage(accJSON(row))
	}
	e.h.Push(e.homeKey.ID(), json.RawMessage(accJSON(proto.Rows{Type: "rows", Group: accGroupID, Rows: raw})))
}

// reviewAfterRestart opens a host on the same store, as after a restart of
// the node, and submits the review from the session the item made.
func (e *accDeliverEnv) reviewAfterRestart(score int) error {
	if err := e.startHost(); err != nil {
		return err
	}
	e.seedLiveGroup()
	key := host.SessionKey{Group: accGroupID, Member: accMember1, Task: accTaskID}
	caller, ok := e.h.Sessions.Caller(e.h.Sessions.Admit(key, 3, false))
	if !ok || caller.Kind != host.ReviewSession {
		return fmt.Errorf("no review session after the restart: %+v", caller)
	}
	_, err := host.Tools["submit_review"].Call(context.Background(), e.h, caller, json.RawMessage(fmt.Sprintf(`{"score":%d,"items":[]}`, score)))
	return err
}

func (e *accDeliverEnv) checkReviewPost(score int) error {
	posts := e.home.posts()
	if len(posts) != 1 {
		return fmt.Errorf("the home received %d posts, want one", len(posts))
	}
	p := posts[0]
	got := fmt.Sprintf("%s|%s|%s|%s|%d", p.Kind, threadOf(p.Thread), p.Body.Task, p.Body.Report, p.Body.Score)
	if want := fmt.Sprintf("review|%s|%s|%s|%d", accTaskID, accTaskID, accReport, score); got != want {
		return fmt.Errorf("the home received the post %s, want %s", got, want)
	}
	return nil
}

// posts are the posts among the commands the home received.
func (f *accHome) posts() []proto.Post[proto.ReviewSigned] {
	f.mu.Lock()
	defer f.mu.Unlock()
	var posts []proto.Post[proto.ReviewSigned]
	for _, cmd := range f.cmds {
		var post proto.Post[proto.ReviewSigned]
		if proto.Decode([]byte(cmd), &post) == nil && post.Type == "post" {
			posts = append(posts, post)
		}
	}
	return posts
}

// registerSharedFolderSteps covers two AIs added with one folder: the first
// turn of the next task waits for the process of the task before it to exit
// (A5.24).
func registerSharedFolderSteps(sc *godog.ScenarioContext, cleanup func(func()), env *accDeliverEnv) {
	sc.Step(`^"Codex" was added to the group with the folder of "Claude Code"$`, env.addSecondAI)
	sc.Step(`^"Claude Code" is still running the turn in which it submitted task "T-1"$`, func() error {
		env.exit = env.runner.holdExit(accTaskID)
		cleanup(env.exit)
		return env.runSubmittedTurn()
	})
	sc.Step(`^the review of "T-1" passes and "home-1" pushes assign item (\d+) for "Codex" on task "T-2"$`, env.passAndAssign)
	sc.Step(`^the host is closing the session of "T-1" and no turn of "T-2" has started$`, env.checkClosing)
	sc.Step(`^the process of "Claude Code" exits$`, func() { env.exit() })
	sc.Step(`^the first turn of "T-2" started after that exit, in the folder the two AIs share, and the session of "T-1" is gone$`, env.checkStartedAfterExit)
}

// addSecondAI writes the member row of a Codex AI and the group session that
// host.join writes for it, in the folder of Claude Code's group session.
func (e *accDeliverEnv) addSecondAI() error {
	var row proto.AIMemberRow
	proto.Decode([]byte(accMemberRowJSON(accMember2, "Codex", e.hostKey.ID(), false, 4)), &row)
	row.CLI = "codex"
	e.h.Rows.Put(accGroupID, "member", accMember2, json.RawMessage(accJSON(row)))
	first, _ := e.h.Sessions.Get(host.SessionKey{Group: accGroupID, Member: accMember1})
	key := host.SessionKey{Group: accGroupID, Member: accMember2}
	return e.h.Sessions.Create(host.Session{SessionKey: key, Kind: host.GroupSession, Folder: first.Folder, Agent: "codex", Home: e.homeKey.ID(), Name: "Codex"})
}

// runSubmittedTurn leaves T-1 at step review, its report submitted, while the
// turn of Claude Code's task session still runs.
func (e *accDeliverEnv) runSubmittedTurn() error {
	task := accTaskRow(accTaskID, 1, "active", 5)
	task.Step, task.Reviewer, task.Report = "review", accSecID, accReport
	e.h.Rows.Put(accGroupID, "task", accTaskID, json.RawMessage(accJSON(task)))
	key := host.SessionKey{Group: accGroupID, Member: accMember1, Task: accTaskID}
	if err := e.h.Sessions.Create(host.Session{SessionKey: key, Kind: host.TaskSession, Folder: handFolder, Agent: "claude", Home: e.homeKey.ID(), Name: "Claude Code"}); err != nil {
		return err
	}
	return e.h.Sessions.Move(key, host.Dormant, host.Working)
}

// passAndAssign writes the rows of the passed review straight into the host's
// copy, not as a rows push, which would close the session of T-1 by itself:
// what is under test is the start of T-2. Then the home pushes T-2's assign
// item for Codex.
func (e *accDeliverEnv) passAndAssign(num int) {
	done := accTaskRow(accTaskID, 1, "done", 6)
	next := accTaskRow(accTask2ID, 2, "active", 7)
	next.Assignee = accMember2
	for _, row := range []proto.TaskRow{done, next} {
		e.h.Rows.Put(accGroupID, "task", row.ID, json.RawMessage(accJSON(row)))
	}
	e.pushSignedItem(e.homeKey, e.homeKey.ID(), proto.Item{Item: int64(num), AI: accMember2, Why: "assign", Task: accTask2ID}, nil)
}

func (e *accDeliverEnv) checkClosing() error {
	err := waitUntil(2*time.Second, "the host to act on T-2's assign item", func() error {
		if len(e.runner.logged()) == 0 {
			return errors.New("the runner did nothing")
		}
		return nil
	})
	if got, want := e.runner.logged(), []string{"close " + accTaskID}; err == nil && !slices.Equal(got, want) {
		err = fmt.Errorf("before the process of T-1 exited the runner did %q, want %q", got, want)
	}
	return err
}

func (e *accDeliverEnv) checkStartedAfterExit() error {
	shared, _ := e.h.Sessions.Get(host.SessionKey{Group: accGroupID, Member: accMember2})
	want := []string{"close " + accTaskID, "exit " + accTaskID, "turn " + accTask2ID + " in " + shared.Folder}
	err := waitUntil(2*time.Second, "the first turn of T-2", func() error {
		if got := e.runner.logged(); !slices.Equal(got, want) || e.runner.count(accMember2) != 1 {
			return fmt.Errorf("the runner did %q, Codex had %d turns; want %q", got, e.runner.count(accMember2), want)
		}
		return nil
	})
	if _, open := e.h.Sessions.Get(host.SessionKey{Group: accGroupID, Member: accMember1, Task: accTaskID}); err == nil && open {
		err = errors.New("the session of T-1 is still there")
	}
	return err
}
