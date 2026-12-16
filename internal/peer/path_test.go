package peer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

type packet struct {
	typ  websocket.MessageType
	text string
}

// challenger is a signalling server that sends challenge and, if key signs
// it, ready.
func challenger(t *testing.T, key identity.Key, challenge packet, ready string, accepted chan<- *websocket.Conn) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		accepted <- ws
		ctx := t.Context()
		ws.Write(ctx, challenge.typ, []byte(challenge.text))
		_, raw, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var auth proto.Auth
		check(t, proto.Decode(raw, &auth))
		if !identity.VerifyChallenge(auth.Key, "127.0.0.1", "test-nonce", auth.Signature) || auth.Key != key.ID() || auth.Type != "auth" {
			t.Error("wrong challenge response")
			return
		}
		ws.Write(ctx, websocket.MessageText, []byte(ready))
	}
}
func testPath(t *testing.T, challenge packet, ready string) (*Path, *websocket.Conn, error) {
	t.Helper()
	key := testKey(t)
	accepted := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(challenger(t, key, challenge, ready, accepted))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	p, err := Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), key)
	ws := recv(t, accepted)
	t.Cleanup(func() { ws.CloseNow() })
	if p != nil {
		t.Cleanup(func() { p.Close() })
	}
	return p, ws, err
}

var challenge = packet{websocket.MessageText, `{"t":"challenge","nonce":"test-nonce"}`}

const ready = `{"t":"ready","ice":[],"ttl":3600}`

func TestPathFrameLimitsAndRefresh(t *testing.T) {
	p, ws, err := testPath(t, challenge, ready)
	check(t, err)
	eq(t, p.half(), 30*time.Minute)
	eq(t, p.Route().ICE, []proto.ICEServer(nil))
	e := proto.Envelope{Payload: "<local>", Key: "peer", Signature: "sig"}
	check(t, p.Route().Send(t.Context(), "device", e))
	ty, raw, err := ws.Read(t.Context())
	check(t, err)
	eq(t, ty, websocket.MessageText)
	eq(t, string(raw), `{"t":"to","k":"device","env":{"p":"<local>","k":"peer","s":"sig"}}`)
	send := func(n int) error { return p.Write(t.Context(), json.RawMessage(`"`+strings.Repeat("a", n-2)+`"`)) }
	check(t, send(16384))
	_, data, err := ws.Read(t.Context())
	check(t, err)
	eq(t, len(data), 16384)
	eq(t, send(16385).Error(), "signalling frame exceeds 16384 bytes")
	// A to frame is forwarded as a from 2 bytes longer, so it gets 16382.
	base := len(encode(proto.Route{Type: "to", Key: "device", Env: encode(e)})) - len(e.Payload)
	to := func(n int) error {
		return p.Route().Send(t.Context(), "device", proto.Envelope{Payload: strings.Repeat("a", n-base), Key: "peer", Signature: "sig"})
	}
	check(t, to(16382))
	_, data, err = ws.Read(t.Context())
	check(t, err)
	eq(t, len(data), 16382)
	eq(t, to(16383).Error(), "signalling frame exceeds 16382 bytes")
	node := newPair(t).b
	eq(t, p.from(t.Context(), node, []byte(`{"t":"from","k":"device"}`)).Error(), "proto: a field that is always present is missing")
	sentinel := errors.New("finish")
	events := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- p.Serve(t.Context(), node, func(kind string, b []byte) error { events <- kind + ":" + string(b); return sentinel })
	}()
	for _, msg := range []string{`{"t":"from","k":"unknown","env":{}}`, `{"t":"ice","ttl":1,"ice":[{"urls":["stun:127.0.0.1"]}]}`} {
		check(t, ws.Write(t.Context(), websocket.MessageText, []byte(msg)))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	_, data, err = ws.Read(ctx)
	check(t, err)
	eq(t, string(data), `{"t":"ice"}`)
	eq(t, p.Route().ICE, []proto.ICEServer{{URLs: []string{"stun:127.0.0.1"}}})
	check(t, ws.Write(ctx, websocket.MessageText, []byte(`{"t":"presence","k":"device","on":true}`)))
	eq(t, recv(t, events), `presence:{"t":"presence","k":"device","on":true}`)
	eq(t, recv(t, done), sentinel)
}
func TestHandshakeRejectsInvalidFrames(t *testing.T) {
	for _, tc := range []struct {
		frame packet
		ready string
		msg   string
	}{
		{packet{websocket.MessageBinary, challenge.text}, ready, "signalling frame is not text"},
		{packet{websocket.MessageText, string([]byte{255})}, ready, "signalling frame is not text"},
		{packet{websocket.MessageText, `{"t":"ready"}`}, ready, "unexpected signalling frame: ready"},
		{challenge, `{"t":"ready","ICE":[],"ttl":1}`, "proto: a field that is always present is missing"},
		{challenge, `{"t":"ready","ice":[],"ttl":0}`, "invalid ICE credential lifetime"},
	} {
		p, _, err := testPath(t, tc.frame, tc.ready)
		eq(t, p, (*Path)(nil))
		eq(t, err.Error(), tc.msg)
	}
	for _, tc := range []struct {
		ttl int
		ok  bool
	}{{1, true}, {9223372036, true}, {9223372037, false}} {
		eq(t, validateTTL(tc.ttl) == nil, tc.ok)
	}
}
func TestFanoutEveryPath(t *testing.T) {
	sent := make(chan string, 3)
	paths := make([]Route, 3)
	for i, key := range []string{"first", "second", "third"} {
		paths[i].Send = func(_ context.Context, to string, e proto.Envelope) error {
			sent <- key
			if key == "second" {
				return nil
			}
			return errors.New(key)
		}
	}
	check(t, broadcast(t.Context(), paths, "", proto.Envelope{}))
	seen := map[string]int{}
	for range 3 {
		seen[recv(t, sent)]++
	}
	eq(t, seen, map[string]int{"first": 1, "second": 1, "third": 1})
	eq(t, broadcast(t.Context(), paths[:1], "", proto.Envelope{}).Error(), "first")
	eq(t, broadcast(t.Context(), nil, "", proto.Envelope{}).Error(), "no signalling path")
}

// A path ends when its connection ends or the node fails at something other
// than an envelope check; a refused ICE lifetime ends it too.
func TestPathEnds(t *testing.T) {
	_, err := Dial(t.Context(), "ws://127.0.0.1:1/rv", testKey(t))
	eq(t, err == nil, false)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ws, err := websocket.Accept(w, r, nil); err == nil {
			ws.CloseNow()
		}
	}))
	t.Cleanup(srv.Close)
	_, err = Dial(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http"), testKey(t))
	eq(t, err == nil, false)

	p, ws, err := testPath(t, challenge, ready)
	check(t, err)
	f := newPair(t)
	eq(t, p.handle(t.Context(), "ice", []byte(`{"t":"ice","ice":[],"ttl":0}`), f.b, nil).Error(), "invalid ICE credential lifetime")
	done := make(chan error, 1)
	go func() { done <- p.Serve(t.Context(), f.b, nil) }()
	check(t, ws.CloseNow())
	eq(t, recv(t, done) == nil, false)
}
func TestMustStopsOnError(t *testing.T) {
	must(nil)
	defer func() { eq(t, recover(), any(errors.New("mistake"))) }()
	must(errors.New("mistake"))
}

// One rendezvous connection carries at most 90 frames in any 11 seconds; the
// rest wait their turn, in order, and a frame given up on takes no turn.
func TestPathPacesFrames(t *testing.T) {
	p, ws, err := testPath(t, challenge, ready)
	check(t, err)
	eq(t, p.pace.next, 1) // auth, counted on the real clock: start the fake one afresh
	p.pace = pacer{}
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		for i := range 90 {
			check(t, p.Write(context.Background(), i))
		}
		eq(t, time.Since(start), time.Duration(0))
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		eq(t, p.Write(canceled, "given up"), context.Canceled)
		time.Sleep(time.Second)
		check(t, p.Write(context.Background(), 90))
		eq(t, time.Since(start), 11*time.Second)
	})
	for i := range 91 {
		_, data, err := ws.Read(t.Context())
		check(t, err)
		eq(t, string(data), fmt.Sprint(i))
	}
}

// A frame whose context has ended takes no turn and is not written, also when
// the pacer has room: the library would close the whole connection for it.
func TestCancelledFrameKeepsThePath(t *testing.T) {
	p, ws, err := testPath(t, challenge, ready)
	check(t, err)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for range 40 {
		eq(t, p.Write(canceled, "given up"), context.Canceled)
	}
	eq(t, p.pace.next, 1)
	check(t, p.Write(t.Context(), "kept"))
	_, data, err := ws.Read(t.Context())
	check(t, err)
	eq(t, string(data), `"kept"`)
}

// Each path keeps only the ICE entries that pion accepts, on ready and on
// refresh; a signal the node cannot take does not end the path.
func TestICEEntriesCheckedPerPath(t *testing.T) {
	good := proto.ICEServer{URLs: []string{"stun:127.0.0.1:3478", "turn:127.0.0.1:3478?transport=udp"}, Username: "u", Credential: "c"}
	entries := `[{"urls":["stun:127.0.0.1:3478","turn:127.0.0.1:3478?transport=udp"],"username":"u","credential":"c"},` +
		`{"urls":["bogus"]},{"urls":["turns:127.0.0.1:443?transport=tcp"]}]`
	p, ws, err := testPath(t, challenge, `{"t":"ready","ice":`+entries+`,"ttl":3600}`)
	check(t, err)
	eq(t, p.Route().ICE, []proto.ICEServer{good})
	f := newPair(t)
	done, events := make(chan error, 1), make(chan string, 1)
	go func() {
		done <- p.Serve(t.Context(), f.b, func(kind string, _ []byte) error { events <- kind; return nil })
	}()
	check(t, ws.Write(t.Context(), websocket.MessageText, []byte(`{"t":"ice","ice":[{"urls":["bogus"]},{"urls":["stun:127.0.0.1:1"]}],"ttl":3600}`)))
	check(t, ws.Write(t.Context(), websocket.MessageText, []byte(`{"t":"presence","k":"device","on":true}`)))
	eq(t, recv(t, events), "presence")
	eq(t, p.Route().ICE, []proto.ICEServer{{URLs: []string{"stun:127.0.0.1:1"}}})
	f.b.paths = func(string) []Route { return []Route{{ICE: []proto.ICEServer{{URLs: []string{"bogus"}}}}} }
	offer := f.a.sign(proto.Offer{SignalHeader: f.a.header(link{f.b.key.ID(), randomID()}, "offer"), SDP: "v=0\r\no=- 1 1 IN IP4 0.0.0.0\r\ns=-\r\nt=0 0\r\n"})
	check(t, p.from(t.Context(), f.b, encode(frame(offer))))
	check(t, ws.CloseNow())
	eq(t, recv(t, done) == nil, false)
}

// Fresh ICE servers are asked for at half their ttl, and again every 10
// seconds until they come.
func TestRenewalAtHalfTTL(t *testing.T) {
	p, ws, err := testPath(t, challenge, `{"t":"ready","ice":[],"ttl":60}`)
	check(t, err)
	p.pace = pacer{}
	asked := func() int { p.pace.mu.Lock(); defer p.pace.mu.Unlock(); return p.pace.next }
	synctest.Test(t, func(t *testing.T) {
		p.startRenewal(context.Background())
		for _, step := range []struct {
			wait  time.Duration
			asked int
		}{{30*time.Second - time.Nanosecond, 0}, {time.Nanosecond, 1}, {10*time.Second - time.Nanosecond, 1}, {time.Nanosecond, 2}} {
			time.Sleep(step.wait)
			synctest.Wait()
			eq(t, asked(), step.asked)
		}
		check(t, p.refresh([]byte(`{"t":"ice","ice":[],"ttl":40}`)))
		time.Sleep(20*time.Second - time.Nanosecond)
		synctest.Wait()
		eq(t, asked(), 2)
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		eq(t, asked(), 3)
		p.renew.Stop()
	})
	for range 3 {
		_, data, err := ws.Read(t.Context())
		check(t, err)
		eq(t, string(data), `{"t":"ice"}`)
	}
}

// Asking stops once a request cannot be written: the path has ended.
func TestRenewalStopsWithThePath(t *testing.T) {
	p, _, err := testPath(t, challenge, `{"t":"ready","ice":[],"ttl":60}`)
	check(t, err)
	p.pace = pacer{}
	check(t, p.Close())
	synctest.Test(t, func(t *testing.T) {
		p.startRenewal(context.Background())
		time.Sleep(time.Hour)
		synctest.Wait()
		eq(t, p.pace.next, 1)
	})
}

// A backlog leaves at most 90 frames in any 11 seconds, so no 121 consecutive
// frames, the server's limit, span less than 11 seconds: a second of margin
// over its 10 for the latency between the bursts.
func TestPacedBacklogKeepsAMargin(t *testing.T) {
	p, ws, err := testPath(t, challenge, ready)
	check(t, err)
	p.pace = pacer{} // auth was counted on the real clock
	var sent []time.Time
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		for i := range 200 {
			check(t, p.Write(context.Background(), i))
			sent = append(sent, time.Now())
		}
		eq(t, []time.Duration{sent[89].Sub(start), sent[90].Sub(start), sent[179].Sub(start), sent[180].Sub(start)},
			[]time.Duration{0, 11 * time.Second, 11 * time.Second, 22 * time.Second})
	})
	for i := range len(sent) - 120 {
		if span := sent[i+120].Sub(sent[i]); span < 11*time.Second {
			t.Fatalf("frames %d to %d span %v", i, i+120, span)
		}
	}
	for i := range 200 {
		_, data, err := ws.Read(t.Context())
		check(t, err)
		eq(t, string(data), fmt.Sprint(i))
	}
}

// Whether the server has hosted rooms is what its ready said and then what
// each answer to ice says: an answer replaces what the path kept of ready.
func TestPathHostsIsTheServersLatestWord(t *testing.T) {
	old, _, err := testPath(t, challenge, ready)
	check(t, err)
	eq(t, old.Hosts(), false)
	p, _, err := testPath(t, challenge, `{"t":"ready","ice":[],"ttl":3600,"hosts":true}`)
	check(t, err)
	eq(t, p.Hosts(), true)
	p.startRenewal(t.Context())
	defer p.renew.Stop()
	check(t, p.refresh([]byte(`{"t":"ice","ice":[],"ttl":3600}`)))
	eq(t, p.Hosts(), false)
	check(t, p.refresh([]byte(`{"t":"ice","ice":[],"ttl":3600,"hosts":true}`)))
	eq(t, p.Hosts(), true)
}

func TestPathAccountAndPTYAreTheServersLatestWord(t *testing.T) {
	p, _, err := testPath(t, challenge, `{"t":"ready","ice":[],"ttl":3600,"acct":true,"pty":true}`)
	check(t, err)
	eq(t, []bool{p.Acct(), p.PTY()}, []bool{true, true})
	p.startRenewal(t.Context())
	defer p.renew.Stop()
	check(t, p.refresh([]byte(`{"t":"ice","ice":[],"ttl":3600,"acct":true}`)))
	eq(t, []bool{p.Acct(), p.PTY()}, []bool{true, false})
	check(t, p.refresh([]byte(`{"t":"ice","ice":[],"ttl":3600}`)))
	eq(t, []bool{p.Acct(), p.PTY()}, []bool{false, false})
}

func readFrame(t *testing.T, ws *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	_, raw, err := ws.Read(ctx)
	check(t, err)
	return string(raw)
}

func TestPathHelloNamesTheOwnerAndSendsTheLog(t *testing.T) {
	ctx := t.Context()
	p, ws, err := testPath(t, challenge, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	check(t, err)
	frame := proto.Devlog{Type: "devlog", User: "u1", Entries: []proto.Envelope{{Payload: "p", Key: "k", Signature: "s"}}}
	check(t, p.Upload(ctx, []proto.Devlog{frame}))
	check(t, p.Hello(ctx, "u1", func() []proto.Devlog { return []proto.Devlog{frame} }))
	check(t, p.Upload(ctx, []proto.Devlog{frame, frame}))
	want := `{"t":"devlog","user":"u1","entries":[{"p":"p","k":"k","s":"s"}]}`
	eq(t, []string{readFrame(t, ws), readFrame(t, ws), readFrame(t, ws), readFrame(t, ws)},
		[]string{`{"t":"acct","user":"u1"}`, want, want, want})
	check(t, p.Hello(ctx, "", func() []proto.Devlog { return nil }))
	check(t, p.Upload(ctx, []proto.Devlog{frame}))
	check(t, p.Write(ctx, proto.RVFrame{Type: "mark"}))
	eq(t, []string{readFrame(t, ws), readFrame(t, ws)}, []string{`{"t":"acct"}`, `{"t":"mark"}`})
}

func TestPathWithoutAccountsSendsNoAccountFrame(t *testing.T) {
	ctx := t.Context()
	p, ws, err := testPath(t, challenge, ready)
	check(t, err)
	frame := proto.Devlog{Type: "devlog", User: "u1", Entries: []proto.Envelope{}}
	check(t, p.Hello(ctx, "u1", func() []proto.Devlog { t.Error("log read"); return nil }))
	check(t, p.Upload(ctx, []proto.Devlog{frame}))
	check(t, p.Write(ctx, proto.RVFrame{Type: "mark"}))
	eq(t, readFrame(t, ws), `{"t":"mark"}`)
}

func TestPathAccountWritesReportAClosedPath(t *testing.T) {
	ctx := t.Context()
	frame := proto.Devlog{Type: "devlog", User: "u1", Entries: []proto.Envelope{}}
	p, _, err := testPath(t, challenge, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	check(t, err)
	err = p.Hello(ctx, "u1", func() []proto.Devlog { p.Close(); return []proto.Devlog{frame} })
	eq(t, err != nil, true)
	eq(t, p.Upload(ctx, []proto.Devlog{frame}) != nil, true)
	eq(t, p.Hello(ctx, "u1", func() []proto.Devlog { return nil }) != nil, true)
}

func TestPathPassesOnlyTheNamedPersonsAccountFrames(t *testing.T) {
	ctx := t.Context()
	p, _, err := testPath(t, challenge, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	check(t, err)
	var got []string
	event := func(kind string, data []byte) error { got = append(got, kind+" "+string(data)); return nil }
	frames := [][2]string{
		{"devlog", `{"t":"devlog","user":"u1","entries":[]}`},
		{"login", `{"t":"login","user":"u1"}`},
	}
	// Before a person is named, no frame passes, not even one for no person.
	for _, f := range append(frames,
		[2]string{"devlog", `{"t":"devlog","user":"","entries":[]}`},
		[2]string{"login", `{"t":"login"}`},
	) {
		check(t, p.handle(ctx, f[0], []byte(f[1]), nil, event))
	}
	eq(t, got, []string(nil))
	check(t, p.Hello(ctx, "u1", func() []proto.Devlog { return nil }))
	for _, f := range append(frames,
		[2]string{"devlog", `{"t":"devlog","user":"u2","entries":[]}`},
		[2]string{"login", `{"t":"login","user":"u2"}`},
		[2]string{"login", `{"t":"login","user":`},
		[2]string{"login.done", `{"t":"login.done","id":"r","ok":true}`},
	) {
		check(t, p.handle(ctx, f[0], []byte(f[1]), nil, event))
	}
	eq(t, got, []string{
		`devlog {"t":"devlog","user":"u1","entries":[]}`,
		`login {"t":"login","user":"u1"}`,
		`login.done {"t":"login.done","id":"r","ok":true}`,
	})
}

// The answer names the host the device dialled, whatever the challenge says.
// Only the official service can have the form that names no server, and only
// while it does not say named.
func TestAnswerNamesTheDialledHost(t *testing.T) {
	key := testKey(t)
	for _, tc := range []struct{ address, host string }{
		{Official, "app.solodawn.ai"},
		{"ws://App.SoloDawn.ai.:80/rv", "app.solodawn.ai"},
		{"wss://rv.example/rv", "rv.example"},
		{"ws://192.0.2.10:47800/rv", "192.0.2.10"},
		{"ws://[2001:0db8::0001]:47800/rv", "2001:db8::1"},
	} {
		for _, named := range []bool{true, false} {
			s := answer(key, tc.address, proto.Challenge{Type: "challenge", Nonce: "q0J", Named: named})
			old := tc.address == Official && !named
			eq(t, identity.VerifyChallenge(key.ID(), tc.host, "q0J", s), !old)
			eq(t, identity.VerifyOldChallenge(key.ID(), "q0J", s), old)
		}
	}
}
