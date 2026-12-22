package node

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

const (
	localClockMs = int64(1_763_600_000_000)
	localGroupID = "AAAAAAAAAAAAAAAAAAAAAQ"
)

type localRig struct {
	db     *store.Store
	owner  identity.Key
	device identity.Key
	loop   *home.Loop
	host   *host.Host
	seq    int64
}

func mustNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func mustEqual(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func testSeedKey(tag byte) identity.Key {
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = tag
	return identity.Key(ed25519.NewKeyFromSeed(seed))
}

func testNonce(n int64) string {
	var raw [16]byte
	binary.BigEndian.PutUint64(raw[8:], uint64(n))
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

func testDeviceAdd(owner identity.Key, ver int, kind, name, id string) proto.Envelope {
	entry := proto.DeviceEntry{
		PayloadHeader: proto.PayloadHeader{Type: "device", Nonce: proto.ID(testNonce(int64(ver))), Timestamp: localClockMs},
		DeviceChange:  proto.DeviceChange{User: owner.ID(), Version: ver, Op: "add", Device: id, Kind: kind, Name: name},
	}
	raw, _ := json.Marshal(entry)
	return owner.Sign(string(raw))
}

func testOwnerLog(t *testing.T, owner, dev identity.Key) *identity.Log {
	t.Helper()
	log, err := identity.Replay(owner.ID(), []proto.Envelope{
		testDeviceAdd(owner, 1, "browser", "owner", owner.ID()),
		testDeviceAdd(owner, 2, "node", "workstation", dev.ID()),
	})
	mustNoErr(t, err)
	return log
}

func testGroupCreate(s *home.State, c home.Command) (home.Result, *home.Refusal) {
	var p struct {
		Name string `json:"name"`
	}
	if ref := c.Decode(&p); ref != nil {
		return home.Result{}, ref
	}
	grp := proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: s.ID}, Name: p.Name, Created: c.Now}
	mem := proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: "m-owner"}, Group: s.ID, Kind: "human", Name: "Owner", User: s.Owner},
		Role:      "admin",
	}
	return home.Result{Rows: []home.Row{home.RowOf(grp), home.RowOf(mem)}, Answer: store.Outcome{Num: 7}, GroupsChanged: true}, nil
}

func testNoteCmd(s *home.State, c home.Command) (home.Result, *home.Refusal) {
	var p struct {
		Text string `json:"text"`
	}
	if ref := c.Decode(&p); ref != nil {
		return home.Result{}, ref
	}
	if p.Text == "refuse" {
		return home.Result{}, &home.Refusal{Code: "conflict", Msg: "note refused"}
	}
	row := proto.NoteRow{RowHeader: proto.RowHeader{Type: "note", ID: string(c.Nonce)}, Group: s.ID, Text: p.Text, By: "m-owner", Timestamp: c.Now}
	return home.Result{Rows: []home.Row{home.RowOf(row)}}, nil
}

func newLocalRig(t *testing.T, extra map[string]home.Func) *localRig {
	t.Helper()
	db, err := store.Open(":memory:")
	mustNoErr(t, err)
	t.Cleanup(func() { db.Close() })

	owner, dev := testSeedKey(1), testSeedKey(2)
	now := func() time.Time { return time.UnixMilli(localClockMs) }
	cmds := home.Table{"group/create": testGroupCreate, "note": testNoteCmd}
	for k, fn := range extra {
		cmds[k] = fn
	}
	loop, err := home.StartLoop(home.LoopConfig{
		Store:  db,
		Home:   dev.ID(),
		Owner:  owner.ID(),
		Logs:   func(user string) *identity.Log { return testLogFor(t, user, owner, dev) },
		Tables: home.Tables{Commands: cmds},
		Now:    now,
	})
	mustNoErr(t, err)
	t.Cleanup(loop.Close)

	h, _, err := host.New(db, dev, now)
	mustNoErr(t, err)
	return &localRig{db: db, owner: owner, device: dev, loop: loop, host: h}
}

func testLogFor(t *testing.T, user string, owner, dev identity.Key) *identity.Log {
	if user == owner.ID() {
		return testOwnerLog(t, owner, dev)
	}
	return nil
}

func (r *localRig) payload(fields string) string {
	r.seq++
	return fmt.Sprintf(`{"n":%q,"ts":%d,"g":%q,%s}`, testNonce(100+r.seq), localClockMs, localGroupID, fields)
}

type pushCapture struct {
	resets   chan proto.Reset
	rowsRaw  chan string
	rows     chan proto.Rows
	attached chan string
}

func capturePushes(t *testing.T) *pushCapture {
	t.Helper()
	// Single reader per channel: the test that called capturePushes.
	cap := &pushCapture{
		resets:   make(chan proto.Reset, 4),
		rowsRaw:  make(chan string, 4),
		rows:     make(chan proto.Rows, 4),
		attached: make(chan string, 2),
	}
	prevReset, prevRows := host.Pushes["reset"], host.Pushes["rows"]
	host.Pushes["reset"] = func(_ *host.Host, from string, raw json.RawMessage) {
		var frame proto.Reset
		if from != "" && proto.Decode(raw, &frame) == nil {
			cap.resets <- frame
		}
	}
	host.Pushes["rows"] = func(_ *host.Host, from string, raw json.RawMessage) {
		var frame proto.Rows
		if from != "" && proto.Decode(raw, &frame) == nil {
			cap.rowsRaw <- string(raw)
			cap.rows <- frame
		}
	}
	host.Attached["local_test"] = func(_ *host.Host, device string) {
		cap.attached <- device
	}
	t.Cleanup(func() {
		host.Pushes["reset"] = prevReset
		host.Pushes["rows"] = prevRows
		delete(host.Attached, "local_test")
	})
	return cap
}

func TestLocalLinkCommandAndPushCrossLink(t *testing.T) {
	cap := capturePushes(t)
	rig := newLocalRig(t, nil)
	link := AttachLocal(rig.host, rig.loop)

	mustEqual(t, link.Path(), "local")
	mustEqual(t, link.PathChanged(), (<-chan struct{})(nil))
	homeConn, ok := rig.host.Home(rig.device.ID())
	mustEqual(t, []any{homeConn, ok}, []any{host.Home(link), true})
	mustEqual(t, recvFrame(t, cap.attached), rig.device.ID())

	ctx := context.Background()
	ans, err := rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"group","op":"create","name":"Alpha"`))
	mustNoErr(t, err)
	var created proto.CmdResult
	mustNoErr(t, proto.Decode(ans, &created))
	mustEqual(t, created.Num, 7)

	checkLocalSync(t, ctx, link, cap)

	_, err = rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"note","text":"hello <&>"`))
	mustNoErr(t, err)
	checkNotePush(t, recvFrame(t, cap.rowsRaw), recvFrame(t, cap.rows))

	_, err = rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"note","text":"refuse"`))
	var hostErr *host.Error
	mustEqual(t, errors.As(err, &hostErr), true)
	mustEqual(t, *hostErr, host.Error{Code: "conflict", Message: "note refused"})
}

func checkLocalSync(t *testing.T, ctx context.Context, link *LocalLink, cap *pushCapture) {
	t.Helper()
	ans, err := link.Request(ctx, func(id int64) any {
		return proto.Sync{Request: proto.Request{Type: "sync", ID: id}, Group: localGroupID, Since: 0, StateOnly: false}
	})
	mustNoErr(t, err)
	var synced proto.Synced
	mustNoErr(t, proto.Decode(ans, &synced))
	mustEqual(t, []any{synced.Group, synced.Seq}, []any{localGroupID, int64(2)})
	mustEqual(t, recvFrame(t, cap.resets).Group, localGroupID)
	recvFrame(t, cap.rowsRaw)
	initial := recvFrame(t, cap.rows)
	mustEqual(t, []any{initial.Group, len(initial.Rows)}, []any{localGroupID, 2})

	missAns, err := link.Request(ctx, func(id int64) any {
		return proto.Sync{Request: proto.Request{Type: "sync", ID: id}, Group: "missing-group", Since: 0, StateOnly: true}
	})
	mustNoErr(t, err)
	var missErr proto.ErrorResponse
	mustNoErr(t, proto.Decode(missAns, &missErr))
	mustEqual(t, missErr.Err.Code, "not_found")

	fetchAns, err := link.Request(ctx, func(id int64) any {
		return home.Fetch{
			FetchPage: proto.FetchPage{Request: proto.Request{Type: "fetch", ID: id}, Group: localGroupID, Before: 0, Limit: 10},
			Kind:      "note",
		}
	})
	mustNoErr(t, err)
	var fetched proto.Fetched
	mustNoErr(t, proto.Decode(fetchAns, &fetched))
	mustEqual(t, []any{fetched.Type, len(fetched.Rows), fetched.More}, []any{"fetched", 0, false})
}

func checkNotePush(t *testing.T, raw string, frame proto.Rows) {
	t.Helper()
	mustEqual(t, frame.Group, localGroupID)
	mustEqual(t, len(frame.Rows), 1)
	mustEqual(t, strings.Contains(raw, `"hello <&>"`), true)
	mustEqual(t, strings.Contains(raw, "\n"), false)
	var note proto.NoteRow
	mustNoErr(t, proto.Decode(frame.Rows[0], &note))
	mustEqual(t, note.Text, "hello <&>")
}

// jumpTable has the command jump, which adds the AI aiID to the group and
// queues one mention item for it.
func jumpTable(aiID string) map[string]home.Func {
	return map[string]home.Func{
		"jump": func(s *home.State, _ home.Command) (home.Result, *home.Refusal) {
			ai := proto.AIMemberRow{
				MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: aiID}, Group: s.ID, Kind: "ai", Name: "Coder", User: s.Owner},
				Host:      s.Home,
			}
			return home.Result{Rows: []home.Row{home.RowOf(ai)}, Items: []home.Item{{AI: aiID, Why: "mention"}}}, nil
		},
	}
}

func TestLocalLinkInboxForGroupCreatedAfterAttach(t *testing.T) {
	rig := newLocalRig(t, jumpTable("m-ai"))
	link := AttachLocal(rig.host, rig.loop)

	type pushedFrame struct {
		from string
		raw  json.RawMessage
	}
	// Single reader: this test.
	pushed := make(chan pushedFrame, 2)
	origPush := link.push
	link.push = func(from string, raw json.RawMessage) {
		origPush(from, raw)
		pushed <- pushedFrame{from: from, raw: raw}
	}

	ctx := context.Background()
	_, err := rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"group","op":"create","name":"AfterAttach"`))
	mustNoErr(t, err)
	_, err = rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"jump"`))
	mustNoErr(t, err)

	got := recvFrame(t, pushed)
	mustEqual(t, got.from, rig.device.ID())
	var inbox proto.Inbox
	mustNoErr(t, json.Unmarshal(got.raw, &inbox))
	mustEqual(t, inbox, proto.Inbox{
		Type:  "inbox",
		Group: localGroupID,
		Items: []proto.InboxItem{{Item: proto.Item{Item: 1, AI: "m-ai", Why: "mention"}}},
	})
}

func TestLocalLinkAckDeletesQueuedItem(t *testing.T) {
	aiID := testNonce(50)
	rig := newLocalRig(t, jumpTable(aiID))
	link := AttachLocal(rig.host, rig.loop)
	// Single reader: this test.
	pushed := make(chan json.RawMessage, 4)
	link.push = func(_ string, raw json.RawMessage) {
		pushed <- raw
	}

	ctx := context.Background()
	_, err := rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"group","op":"create","name":"AckGroup"`))
	mustNoErr(t, err)
	_, err = rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"jump"`))
	mustNoErr(t, err)
	recvFrame(t, pushed)

	checkLocalAckRejectsNonAckAndBadFrames(t, ctx, rig, link, pushed)
	mustNoErr(t, link.Send(proto.Ack{Type: "ack", Group: localGroupID, Item: 1}))
	syncLocalBarrier(t, ctx, link, 3)
	rig.loop.Inbox(link.conn)
	syncLocalBarrier(t, ctx, link, 3)
	mustEqual(t, len(pushed), 0)
}

// wrappedLocal is a host.Home that wraps a LocalLink, as tests that hold acks do.
type wrappedLocal struct{ *LocalLink }

// TestAttachLocalAsRegistersWrapperBeforeInbox resends a queued item on a new
// link: the host's answer to that inbox push, which looks up the home by its
// device as an ack does, finds the wrapper and not the link inside it.
func TestAttachLocalAsRegistersWrapperBeforeInbox(t *testing.T) {
	aiID := testNonce(51)
	rig := newLocalRig(t, jumpTable(aiID))
	// Single reader: this test.
	answeredBy := make(chan host.Home, 4)
	prevInbox := host.Pushes["inbox"]
	host.Pushes["inbox"] = func(h *host.Host, from string, _ json.RawMessage) {
		conn, _ := h.Home(from)
		answeredBy <- conn
	}
	t.Cleanup(func() { host.Pushes["inbox"] = prevInbox })

	first := AttachLocal(rig.host, rig.loop)
	ctx := context.Background()
	_, err := rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"group","op":"create","name":"Resend"`))
	mustNoErr(t, err)
	_, err = rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"jump"`))
	mustNoErr(t, err)
	mustEqual(t, recvFrame(t, answeredBy), host.Home(first))
	mustNoErr(t, first.Close())

	// While as runs, the home must not have been told to send its inbox: a
	// push answered then would be answered through the link, not the wrapper.
	// The wait gives such a push the time to arrive.
	var wrapper *wrappedLocal
	link := AttachLocalAs(rig.host, rig.host.Key.ID(), rig.loop, func(l *LocalLink) host.Home {
		select {
		case conn := <-answeredBy:
			t.Errorf("inbox answered through %T before the wrapper was registered", conn)
		case <-time.After(100 * time.Millisecond):
		}
		wrapper = &wrappedLocal{l}
		return wrapper
	})
	t.Cleanup(func() { link.Close() })
	mustEqual(t, wrapper.LocalLink, link)
	mustEqual(t, recvFrame(t, answeredBy), host.Home(wrapper))
}

func newTwoNodeLocalRig(t *testing.T, aiID string) (homeKey, hostKey identity.Key, homeLoop *home.Loop, hostB *host.Host, payload func(string) string) {
	t.Helper()
	homeDB, err := store.Open(":memory:")
	mustNoErr(t, err)
	t.Cleanup(func() { homeDB.Close() })
	hostDB, err := store.Open(":memory:")
	mustNoErr(t, err)
	t.Cleanup(func() { hostDB.Close() })

	owner, homeKey, hostKey := testSeedKey(1), testSeedKey(10), testSeedKey(11)
	now := func() time.Time { return time.UnixMilli(localClockMs) }
	log, err := identity.Replay(owner.ID(), []proto.Envelope{
		testDeviceAdd(owner, 1, "browser", "owner", owner.ID()),
		testDeviceAdd(owner, 2, "node", "home-a", homeKey.ID()),
		testDeviceAdd(owner, 3, "node", "host-b", hostKey.ID()),
	})
	mustNoErr(t, err)

	cmds := home.Table{
		"group/create": testGroupCreate,
		"note":         testNoteCmd,
		"jump": func(s *home.State, _ home.Command) (home.Result, *home.Refusal) {
			ai := proto.AIMemberRow{
				MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: aiID}, Group: s.ID, Kind: "ai", Name: "RemoteAI", User: s.Owner},
				Host:      hostKey.ID(),
			}
			return home.Result{Rows: []home.Row{home.RowOf(ai)}, Items: []home.Item{{AI: aiID, Why: "mention"}}}, nil
		},
	}
	homeLoop, err = home.StartLoop(home.LoopConfig{
		Store: homeDB,
		Home:  homeKey.ID(),
		Owner: owner.ID(),
		Logs: func(user string) *identity.Log {
			if user == owner.ID() {
				return log
			}
			return nil
		},
		Tables: home.Tables{Commands: cmds},
		Now:    now,
	})
	mustNoErr(t, err)
	t.Cleanup(homeLoop.Close)

	hostB, _, err = host.New(hostDB, hostKey, now)
	mustNoErr(t, err)
	var seq int64
	payload = func(fields string) string {
		seq++
		return fmt.Sprintf(`{"n":%q,"ts":%d,"g":%q,%s}`, testNonce(500+seq), localClockMs, localGroupID, fields)
	}
	return homeKey, hostKey, homeLoop, hostB, payload
}

// TestAttachLocalAsUsesHomeIDForHostAndPushes verifies a cross-node LocalLink
// attaches hostB to homeLoopA under hostB's device id, registers the host.Home
// on hostB under homeA's id before loop.Inbox, and attributes pushes to homeA.
func TestAttachLocalAsUsesHomeIDForHostAndPushes(t *testing.T) {
	homeKey, hostKey, homeLoop, hostB, payload := newTwoNodeLocalRig(t, testNonce(52))
	type pushEvent struct {
		from string
		conn host.Home
	}
	// Single reader: this test.
	inboxEvents := make(chan pushEvent, 4)
	rowsFrom := make(chan string, 4)
	prevInbox, prevRows := host.Pushes["inbox"], host.Pushes["rows"]
	host.Pushes["inbox"] = func(h *host.Host, from string, _ json.RawMessage) {
		conn, _ := h.Home(from)
		inboxEvents <- pushEvent{from: from, conn: conn}
	}
	host.Pushes["rows"] = func(_ *host.Host, from string, _ json.RawMessage) {
		rowsFrom <- from
	}
	t.Cleanup(func() {
		host.Pushes["inbox"] = prevInbox
		host.Pushes["rows"] = prevRows
	})

	first := AttachLocalAs(hostB, homeKey.ID(), homeLoop, func(l *LocalLink) host.Home { return l })
	gotHome, ok := hostB.Home(homeKey.ID())
	mustEqual(t, []any{gotHome, ok}, []any{host.Home(first), true})
	_, hasSelf := hostB.Home(hostKey.ID())
	mustEqual(t, hasSelf, false)

	ctx := context.Background()
	_, err := hostB.Command(ctx, homeKey.ID(), payload(`"t":"group","op":"create","name":"CrossNode"`))
	mustNoErr(t, err)
	_, err = first.Request(ctx, func(id int64) any {
		return proto.Sync{Request: proto.Request{Type: "sync", ID: id}, Group: localGroupID, Since: 0, StateOnly: false}
	})
	mustNoErr(t, err)
	mustEqual(t, recvFrame(t, rowsFrom), homeKey.ID())

	// jump adds an AI hosted on hostKey.ID(); receiving its inbox proves
	// homeLoop attached the link under hostKey.ID() while pushes carry homeKey.ID().
	_, err = hostB.Command(ctx, homeKey.ID(), payload(`"t":"jump"`))
	mustNoErr(t, err)
	mustEqual(t, recvFrame(t, rowsFrom), homeKey.ID())
	ev := recvFrame(t, inboxEvents)
	mustEqual(t, []any{ev.from, ev.conn}, []any{homeKey.ID(), host.Home(first)})
	mustNoErr(t, first.Close())

	// Reconnecting with a wrapper must register under homeKey.ID() before
	// homeLoop resends the unacked inbox item.
	var wrapper *wrappedLocal
	second := AttachLocalAs(hostB, homeKey.ID(), homeLoop, func(l *LocalLink) host.Home {
		select {
		case early := <-inboxEvents:
			t.Errorf("inbox arrived before wrapper registration from %s via %T", early.from, early.conn)
		case <-time.After(100 * time.Millisecond):
		}
		wrapper = &wrappedLocal{l}
		return wrapper
	})
	t.Cleanup(func() { second.Close() })
	gotWrapped, ok := hostB.Home(homeKey.ID())
	mustEqual(t, []any{gotWrapped, ok}, []any{host.Home(wrapper), true})
	resent := recvFrame(t, inboxEvents)
	mustEqual(t, []any{resent.from, resent.conn}, []any{homeKey.ID(), host.Home(wrapper)})
}

func syncLocalBarrier(t *testing.T, ctx context.Context, link *LocalLink, seq int64) {
	t.Helper()
	ans, err := link.Request(ctx, func(id int64) any {
		return proto.Sync{Request: proto.Request{Type: "sync", ID: id}, Group: localGroupID, Since: seq, StateOnly: true}
	})
	mustNoErr(t, err)
	var synced proto.Synced
	mustNoErr(t, proto.Decode(ans, &synced))
	mustEqual(t, synced.Seq, seq)
}

func checkLocalAckRejectsNonAckAndBadFrames(t *testing.T, ctx context.Context, rig *localRig, link *LocalLink, pushed <-chan json.RawMessage) {
	t.Helper()
	mustNoErr(t, link.Send(json.RawMessage(`{"t":"pad","g":"`+localGroupID+`","item":1}`)))
	mustNoErr(t, link.Send(json.RawMessage(`{"t":"ack","g":"bad","item":1}`)))
	ans, err := link.Request(ctx, func(id int64) any {
		return map[string]any{"t": "ack", "id": id, "g": localGroupID, "item": 1}
	})
	mustNoErr(t, err)
	var errResp proto.ErrorResponse
	mustNoErr(t, proto.Decode(ans, &errResp))
	mustEqual(t, errResp.Err.Code, "bad_request")
	rig.loop.Inbox(link.conn)
	var resent proto.Inbox
	mustNoErr(t, proto.Decode(recvFrame(t, pushed), &resent))
	mustEqual(t, len(resent.Items), 1)
}

func TestLocalLinkFraming(t *testing.T) {
	cap := capturePushes(t)
	rig := newLocalRig(t, nil)
	link := AttachLocal(rig.host, rig.loop)
	ctx := context.Background()

	mustEqual(t, link.Send(math.NaN()) != nil, true)
	buildNaN := func(int64) any { return math.NaN() }
	_, nanErr := link.Request(ctx, buildNaN)
	mustEqual(t, nanErr != nil, true)

	for _, raw := range []string{`"scalar"`, `{"id":"not-int"}`, `{"t":"ack","g":"` + localGroupID + `","item":1}`} {
		mustNoErr(t, link.Send(json.RawMessage(raw)))
	}

	checkBadRequests(t, rig, link)
	checkClientInbound(t, link, cap)
}

func checkBadRequests(t *testing.T, rig *localRig, link *LocalLink) {
	t.Helper()
	ctx := context.Background()
	_, err := rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"group","op":"create","name":"Gamma"`))
	mustNoErr(t, err)

	env := rig.device.Sign(rig.payload(`"t":"note","text":"x"`))
	var ids []int64
	cases := []func(int64) any{
		func(id int64) any { ids = append(ids, id); return map[string]any{"t": "cmd", "id": id} },
		func(id int64) any { ids = append(ids, id); return map[string]any{"t": "nope", "id": id, "env": env} },
		func(id int64) any { ids = append(ids, id); return map[string]any{"t": "sync", "id": id} },
		func(id int64) any {
			ids = append(ids, id)
			return map[string]any{"t": "nope", "id": id, "g": localGroupID, "since": 0, "state_only": false}
		},
		func(id int64) any {
			ids = append(ids, id)
			return map[string]any{"t": "nope", "id": id, "g": localGroupID, "before": 0, "limit": 10, "thread": nil}
		},
		func(id int64) any {
			ids = append(ids, id)
			return map[string]any{"t": "nope", "id": id, "g": localGroupID, "steps": []any{}}
		},
		func(id int64) any { ids = append(ids, id); return map[string]any{"id": id} },
	}
	for _, build := range cases {
		ans, err := link.Request(ctx, build)
		mustNoErr(t, err)
		var errResp proto.ErrorResponse
		mustNoErr(t, proto.Decode(ans, &errResp))
		mustEqual(t, errResp.Err.Code, "bad_request")
	}
	mustEqual(t, ids, []int64{3, 4, 5, 6, 7, 8, 9})
}

func TestLocalLinkHandsLiveWorkToTheHome(t *testing.T) {
	aiID := testNonce(50)
	rig := newLocalRig(t, jumpTable(aiID))
	link := AttachLocal(rig.host, rig.loop)
	ctx := context.Background()
	for _, command := range []string{`"t":"group","op":"create","name":"Live"`, `"t":"jump"`} {
		_, err := rig.host.Command(ctx, rig.device.ID(), rig.payload(command))
		mustNoErr(t, err)
	}
	ans, err := link.Request(ctx, func(id int64) any {
		return proto.LivePut{Request: proto.Request{Type: "live.put", ID: id}, Group: localGroupID,
			Steps: []proto.LiveStep{{N: 1, AI: proto.ID(aiID), Kind: "say", Text: "a"}}}
	})
	mustNoErr(t, err)
	mustEqual(t, strings.HasSuffix(string(ans), `"ok":true}`), true)
	var kept int
	mustNoErr(t, rig.db.Write(func(tx *store.Tx) error { return tx.QueryRow("SELECT count(*) FROM live").Scan(&kept) }))
	mustEqual(t, kept, 1)
}

func TestLocalLinkFetchMainLineAndThread(t *testing.T) {
	threadID := testNonce(77)
	rig := newLocalRig(t, map[string]home.Func{
		"seed": func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
			mainMsg := testMsgRow("m-main", s.ID, nil, c.Now)
			thMsg := testMsgRow("m-thread", s.ID, &threadID, c.Now)
			return home.Result{Rows: []home.Row{home.RowOf(mainMsg), home.RowOf(thMsg)}}, nil
		},
	})
	link := AttachLocal(rig.host, rig.loop)
	ctx := context.Background()
	_, err := rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"group","op":"create","name":"FetchGroup"`))
	mustNoErr(t, err)
	_, err = rig.host.Command(ctx, rig.device.ID(), rig.payload(`"t":"seed"`))
	mustNoErr(t, err)

	mustEqual(t, fetchThreadRowIDs(t, ctx, link, nil), []string{"m-main"})
	mustEqual(t, fetchThreadRowIDs(t, ctx, link, &threadID), []string{"m-thread"})
}

func fetchThreadRowIDs(t *testing.T, ctx context.Context, link *LocalLink, thread *string) []string {
	t.Helper()
	ans, err := link.Request(ctx, func(id int64) any {
		return proto.FetchThread{
			FetchPage: proto.FetchPage{Request: proto.Request{Type: "fetch", ID: id}, Group: localGroupID, Before: 800, Limit: 50},
			Thread:    thread,
		}
	})
	mustNoErr(t, err)
	return fetchedRowIDs(t, ans)
}

func testMsgRow(id, group string, thread *string, ts int64) proto.MsgRow {
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: id},
		Group:     group,
		Thread:    thread,
		By:        "m-owner",
		Kind:      "text",
		Timestamp: ts,
		Text:      id,
		Mentions:  []string{},
		Body:      json.RawMessage(`{}`),
	}
}

func fetchedRowIDs(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var fetched proto.Fetched
	mustNoErr(t, proto.Decode(raw, &fetched))
	var ids []string
	for _, r := range fetched.Rows {
		var hdr proto.RowHeader
		mustNoErr(t, json.Unmarshal(r, &hdr))
		ids = append(ids, hdr.ID)
	}
	return ids
}

func checkClientInbound(t *testing.T, link *LocalLink, cap *pushCapture) {
	t.Helper()
	client := localClient{link}
	mustEqual(t, client.Done(), (<-chan struct{})(nil))
	mustNoErr(t, client.Send(map[string]any{"re": "bad", "t": "rows"}))
	mustNoErr(t, client.Send(map[string]any{"re": 999, "ok": true, "t": "rows"}))
	mustEqual(t, len(cap.rows), 0)
	mustEqual(t, client.Send(math.NaN()) != nil, true)
}

func TestLocalLinkCancellationAndClose(t *testing.T) {
	// Single reader per channel: the blocking jump command and this test.
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	rig := newLocalRig(t, map[string]home.Func{
		"jump": func(_ *home.State, _ home.Command) (home.Result, *home.Refusal) {
			entered <- struct{}{}
			<-release
			return home.Result{}, nil
		},
	})
	link := AttachLocal(rig.host, rig.loop)
	_, err := rig.host.Command(context.Background(), rig.device.ID(), rig.payload(`"t":"group","op":"create","name":"Beta"`))
	mustNoErr(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancelErr := startJumpRequest(ctx, rig, link)
	<-entered
	cancel()
	mustEqual(t, errors.Is(<-cancelErr, context.Canceled), true)
	release <- struct{}{}

	_, err = rig.host.Command(context.Background(), rig.device.ID(), rig.payload(`"t":"note","text":"after-cancel"`))
	mustNoErr(t, err)

	closeErr := startJumpRequest(context.Background(), rig, link)
	<-entered
	mustNoErr(t, link.Close())
	mustEqual(t, <-closeErr, io.EOF)
	close(release)

	checkClosedLink(t, rig, link)
}

// An answer that reached the link before it closed is returned by Request,
// not io.EOF. The answer and the close both come while Send encodes the
// frame, so both are there when Request starts to wait; with a random choice
// between them, 64 links leave no chance to pass by luck.
func TestLocalLinkAnswerBeforeClose(t *testing.T) {
	rig := newLocalRig(t, nil)
	for range 64 {
		link := AttachLocal(rig.host, rig.loop)
		var want string
		build := func(id int64) any {
			return encodeHook(func() {
				want = fmt.Sprintf(`{"re":%d,"ok":true}`, id)
				link.deliver(id, json.RawMessage(want))
				mustNoErr(t, link.Close())
			})
		}
		ans, err := link.Request(context.Background(), build)
		mustNoErr(t, err)
		mustEqual(t, string(ans), want)
	}
}

// encodeHook runs its function when it is encoded, as the frame of a
// request after Send has found the link open; the home then drops it, a
// frame without an id.
type encodeHook func()

func (f encodeHook) MarshalJSON() ([]byte, error) {
	f()
	return []byte(`{"t":"pad"}`), nil
}

// A caller that closes the link and then settles the host needs Close to be
// the end of the pushes. The loop hands a frame to the host on its own
// goroutine, and Detach does not wait for it.
func TestLocalLinkCloseEndsThePushes(t *testing.T) {
	// Single reader per channel: this test.
	entered, release := make(chan struct{}, 2), make(chan struct{})
	prevRows := host.Pushes["rows"]
	host.Pushes["rows"] = func(*host.Host, string, json.RawMessage) {
		entered <- struct{}{}
		<-release
	}
	t.Cleanup(func() { host.Pushes["rows"] = prevRows })
	rig := newLocalRig(t, nil)
	link := AttachLocal(rig.host, rig.loop)
	client, frame := localClient{link}, map[string]string{"t": "rows"}

	// The loop's send goroutine is inside the host's handler.
	go client.Send(frame)
	recvFrame(t, entered)
	closed := make(chan error, 1)
	go func() { closed <- link.Close() }()
	select {
	case <-closed:
		t.Fatal("Close returned while a push was being handed to the host")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	mustNoErr(t, recvFrame(t, closed))

	// A frame the loop took before the detach comes after Close.
	mustNoErr(t, client.Send(frame))
	mustEqual(t, len(entered), 0)
}

func startJumpRequest(ctx context.Context, rig *localRig, link *LocalLink) <-chan error {
	// Single reader: caller of startJumpRequest.
	done := make(chan error, 1)
	env := rig.device.Sign(rig.payload(`"t":"jump"`))
	go func() {
		build := func(id int64) any {
			return proto.Cmd{Request: proto.Request{Type: "cmd", ID: id}, Env: env}
		}
		_, err := link.Request(ctx, build)
		done <- err
	}()
	return done
}

func checkClosedLink(t *testing.T, rig *localRig, link *LocalLink) {
	t.Helper()
	mustEqual(t, link.isClosed(), true)
	_, open := rig.host.Home(rig.device.ID())
	mustEqual(t, open, false)
	mustEqual(t, link.Send(map[string]string{"t": "pad"}), io.EOF)
	build := func(id int64) any { return map[string]any{"t": "cmd", "id": id} }
	_, err := link.Request(context.Background(), build)
	mustEqual(t, err, io.EOF)
}

func recvFrame[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		var zero T
		t.Fatal(timedOut(5*time.Second, "a frame", nil))
		return zero
	}
}
