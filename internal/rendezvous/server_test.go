package rendezvous

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func fixture(t *testing.T) string {
	t.Helper()
	s := httptest.NewServer(Handler(fstest.MapFS{
		"index.html": {Data: []byte("web client")},
		"install.md": {Data: []byte("install steps")},
	}))
	t.Cleanup(s.Close)
	return s.URL
}

// local is the host of the URL of every test server.
const local = "127.0.0.1"

func key(b byte) identity.Key {
	return identity.Key(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{b}, 32)))
}

func dial(t *testing.T, url string) (*websocket.Conn, string) {
	t.Helper()
	header := http.Header{"Origin": {"https://client.example"}}
	c, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(url, "http")+"/rv", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	var challenge proto.Challenge
	if _, b, err := read(t, c); err != nil || json.Unmarshal(b, &challenge) != nil {
		t.Fatalf("first frame = %s, %v", b, err)
	}
	checkChallenge(t, challenge)
	return c, challenge.Nonce
}

// read fails after 5 seconds, so that a frame that never comes fails its test.
func read(t *testing.T, c *websocket.Conn) (websocket.MessageType, []byte, error) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return c.Read(ctx)
}

func write(t *testing.T, c *websocket.Conn, typ websocket.MessageType, frame string) {
	t.Helper()
	if err := c.Write(t.Context(), typ, []byte(frame)); err != nil {
		t.Fatal(err)
	}
}

func checkChallenge(t *testing.T, challenge proto.Challenge) {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(challenge.Nonce)
	if challenge.Type != "challenge" {
		t.Fatalf("first frame = %q", challenge.Type)
	}
	if err != nil || len(b) != 16 {
		t.Fatalf("nonce bytes = %x, %v", b, err)
	}
	if base64.RawURLEncoding.EncodeToString(b) != challenge.Nonce {
		t.Fatalf("challenge = %+v", challenge)
	}
}

func send(t *testing.T, c *websocket.Conn, msg any) {
	t.Helper()
	b, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	write(t, c, websocket.MessageText, string(b))
}

func expect(t *testing.T, c *websocket.Conn, want any) {
	t.Helper()
	typ, b, err := read(t, c)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := json.Marshal(want)
	if typ != websocket.MessageText || !bytes.Equal(b, w) {
		t.Fatalf("received %d %s, want text %s", typ, b, w)
	}
}

// closed holds that the server ended the connection, not that nothing came.
func closed(t *testing.T, c *websocket.Conn) {
	t.Helper()
	if _, b, err := read(t, c); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want closed socket, got %s, %v", b, err)
	}
}

func login(t *testing.T, url string, k identity.Key) *websocket.Conn {
	t.Helper()
	c, nonce := dial(t, url)
	send(t, c, proto.Auth{Type: "auth", Key: k.ID(), Signature: k.SignChallenge(local, nonce)})
	expect(t, c, proto.ICEConfig{Type: "ready", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true})
	return c
}

func TestStaticAndUpgrade(t *testing.T) {
	url := fixture(t)
	for path, want := range map[string]string{"/": "web client", "/install.md": "install steps", "/missing": "404 page not found\n", "/rv": "WebSocket protocol violation: Connection header \"\" does not contain Upgrade\n"} {
		resp, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(data) != want {
			t.Errorf("GET %s = %q, %v, want %q", path, data, err, want)
		}
	}
}

func checkSecurityHeaders(t *testing.T, h http.Header, tls bool) {
	t.Helper()
	if got := h.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want %q", got, "DENY")
	}
	if got := h.Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
		t.Errorf("Content-Security-Policy = %q, want %q", got, "frame-ancestors 'none'")
	}
	wantHSTS := ""
	if tls {
		wantHSTS = "max-age=31536000"
	}
	if got := h.Get("Strict-Transport-Security"); got != wantHSTS {
		t.Errorf("Strict-Transport-Security = %q, want %q", got, wantHSTS)
	}
}

func TestSecurityHeaders(t *testing.T) {
	web := fstest.MapFS{
		"index.html": {Data: []byte("web client")},
		"install.md": {Data: []byte("install steps")},
	}
	plain := httptest.NewServer(Handler(web))
	t.Cleanup(plain.Close)
	tlsSrv := httptest.NewTLSServer(Handler(web))
	t.Cleanup(tlsSrv.Close)

	for _, tc := range []struct {
		name   string
		url    string
		client *http.Client
		tls    bool
	}{
		{"plain", plain.URL, plain.Client(), false},
		{"tls", tlsSrv.URL, tlsSrv.Client(), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, p := range []struct {
				path string
				code int
			}{
				{"/", http.StatusOK},
				{"/install.md", http.StatusOK},
				{"/missing", http.StatusNotFound},
			} {
				resp, err := tc.client.Get(tc.url + p.path)
				if err != nil {
					t.Fatalf("GET %s: %v", p.path, err)
				}
				resp.Body.Close()
				if resp.StatusCode != p.code {
					t.Errorf("GET %s status = %d, want %d", p.path, resp.StatusCode, p.code)
				}
				checkSecurityHeaders(t, resp.Header, tc.tls)
			}
			c, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(tc.url, "http")+"/rv", &websocket.DialOptions{HTTPClient: tc.client})
			if err != nil {
				t.Fatalf("ws dial: %v", err)
			}
			t.Cleanup(func() { c.CloseNow() })
			var challenge proto.Challenge
			if _, b, err := read(t, c); err != nil || json.Unmarshal(b, &challenge) != nil {
				t.Fatalf("challenge = %s, %v", b, err)
			}
			checkChallenge(t, challenge)
			k := key(1)
			send(t, c, proto.Auth{Type: "auth", Key: k.ID(), Signature: k.SignChallenge(local, challenge.Nonce)})
			expect(t, c, proto.ICEConfig{Type: "ready", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true})
		})
	}
}

func TestHandshakeRefusals(t *testing.T) {
	url := fixture(t)
	k := key(1)
	first, n1 := dial(t, url)
	second, n2 := dial(t, url)
	if n1 == n2 {
		t.Fatal("repeated challenge")
	}
	send(t, first, proto.Auth{Type: "auth", Key: k.ID(), Signature: k.SignChallenge(local, n2)})
	send(t, second, proto.Auth{Type: "auth", Key: k.ID(), Signature: k.Sign(n2).Signature})
	closed(t, first)
	closed(t, second)
	c, n := dial(t, url)
	send(t, c, proto.Auth{Type: "to", Key: k.ID(), Signature: k.SignChallenge(local, n)})
	closed(t, c)
}

func TestChallengeDeadline(t *testing.T) {
	s := httptest.NewServer(handler(fstest.MapFS{}, 100*time.Millisecond, &relay{}))
	t.Cleanup(s.Close)
	idle, _ := dial(t, s.URL)
	active := login(t, s.URL, key(1))
	closed(t, idle)
	// The deadline is over, and it was for the answer to the challenge only.
	send(t, active, proto.RVFrame{Type: "ice"})
	expect(t, active, proto.ICEConfig{Type: "ice", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true})
}

func TestRoutePresenceAndReplacement(t *testing.T) {
	url := fixture(t)
	a, b := key(1), key(2)
	from := login(t, url, a)
	send(t, from, proto.Watch{Type: "watch", Keys: []string{b.ID()}})
	expect(t, from, proto.Presence{Type: "presence", Key: b.ID(), On: false})
	// The application owning the envelope is the only one that reads it.
	// Even unknown keys, an out-of-range number and an invalid payload survive.
	env := json.RawMessage(`{"Unknown":9e999,"p":"  not JSON","s":null}`)
	to := proto.Route{Type: "to", Key: b.ID(), Env: env}
	send(t, from, to)
	expect(t, from, proto.Offline{Type: "offline", Key: b.ID()})
	old := login(t, url, b)
	expect(t, from, proto.Presence{Type: "presence", Key: b.ID(), On: true})
	newConn := login(t, url, b)
	if _, _, err := read(t, old); websocket.CloseStatus(err) != statusReplaced {
		t.Fatalf("replaced connection ended with %v, want status %d", err, statusReplaced)
	}
	send(t, from, to)
	expect(t, newConn, proto.Route{Type: "from", Key: a.ID(), Env: env})
	newConn.CloseNow()
	expect(t, from, proto.Presence{Type: "presence", Key: b.ID(), On: false})
	send(t, from, proto.Watch{Type: "watch", Keys: []string{}})
	ice := proto.RVFrame{Type: "ice"}
	send(t, from, ice)
	emptyICE := proto.ICEConfig{Type: "ice", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true}
	expect(t, from, emptyICE)
	_ = login(t, url, b)
	send(t, from, ice)
	expect(t, from, emptyICE)
}

func TestInvalidFrames(t *testing.T) {
	url := fixture(t)
	// A device id is 32 bytes in canonical base64url and no weak key.
	id := key(2).ID()
	noncanonical := id[:42] + string(id[42]+1)
	weak := strings.Repeat("A", 43)
	for _, msg := range []string{`{}`, `null`, `{"T":"ice"}`, `{"t":"ready"}`, `[]`, `{}{}`, `{"t":"to","k":5,"env":{}}`, `{"t":"to","env":{}}`, fmt.Sprintf(`{"t":"to","k":%q}`, key(2).ID()), fmt.Sprintf(`{"t":"to","k":%q,"env":null}`, key(2).ID()), `{"t":"watch"}`, `{"t":"watch","k":[null]}`, `{"t":"watch","k":"device"}`, `{"t":"to","k":"","env":{}}`, `{"t":"to","k":"no device id","env":{}}`, `{"t":"to","k":"\ud800","env":{}}`, `{"t":"to","k":"` + strings.Repeat("\u2028", 5000) + `","env":{}}`, fmt.Sprintf(`{"t":"to","k":%q,"env":{}}`, noncanonical), fmt.Sprintf(`{"t":"to","k":%q,"env":{}}`, weak), `{"t":"watch","k":["no device id"]}`, fmt.Sprintf(`{"t":"watch","k":[%q,"\ud800"]}`, key(2).ID()), fmt.Sprintf(`{"t":"watch","k":[%q]}`, weak), `{"t":"join","room":"AB"}`, `{"t":"leave","room":"AB"}`, `{"t":"leave"}`, `{"t":"room","room":"00000000000000000000000000000000","data":[]}`, "{\"t\":\"ice\",\"x\":\"\xff\"}"} {
		t.Run(msg, func(t *testing.T) {
			c := login(t, url, key(1))
			write(t, c, websocket.MessageText, msg)
			closed(t, c)
		})
	}
	t.Run("binary", func(t *testing.T) {
		c := login(t, url, key(1))
		write(t, c, websocket.MessageBinary, `{"t":"ice"}`)
		closed(t, c)
	})
}

func TestLimits(t *testing.T) {
	url := fixture(t)
	c := login(t, url, key(1))
	msg := fmt.Sprintf("%-*s", 16384, `{"t":"ice"}`)
	write(t, c, websocket.MessageText, msg)
	ice := proto.ICEConfig{Type: "ice", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true}
	expect(t, c, ice)
	write(t, c, websocket.MessageText, msg+" ")
	closed(t, c)
	c = login(t, url, key(1))
	for range 119 {
		send(t, c, proto.RVFrame{Type: "ice"})
		expect(t, c, ice)
	}
	send(t, c, proto.RVFrame{Type: "ice"})
	closed(t, c)

	c = login(t, url, key(1))
	keys := make([]string, 64)
	for i := range keys {
		keys[i] = key(byte(i + 1)).ID()
	}
	send(t, c, proto.Watch{Type: "watch", Keys: keys})
	for _, k := range keys {
		expect(t, c, proto.Presence{Type: "presence", Key: k, On: k == key(1).ID()})
	}
	send(t, c, proto.Watch{Type: "watch", Keys: append(keys, key(65).ID())})
	closed(t, c)
}

func TestForwardedFrameSize(t *testing.T) {
	url := fixture(t)
	a, b := key(1), key(2)
	sender, receiver := login(t, url, a), login(t, url, b)
	receiver.SetReadLimit(16_384)
	to := fmt.Sprintf(`{"t":"to","k":"%s","env":{"p":"`, b.ID())
	from := fmt.Sprintf(`{"t":"from","k":"%s","env":{"p":"`, a.ID())
	p := strings.Repeat("&", 16_384-len(from)-3)
	write(t, sender, websocket.MessageText, to+p+`"}}`)
	typ, data, err := read(t, receiver)
	if err != nil || typ != websocket.MessageText || string(data) != from+p+`"}}` {
		t.Fatalf("forwarded boundary frame: type %d, length %d, error %v", typ, len(data), err)
	}
	write(t, sender, websocket.MessageText, to+p+`&"}}`)
	closed(t, sender)
	// The target never gets a partial or oversized frame and stays connected.
	send(t, receiver, proto.RVFrame{Type: "ice"})
	expect(t, receiver, proto.ICEConfig{Type: "ice", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true})
}

func TestInvalidServerFramePanics(t *testing.T) {
	defer func() {
		got := recover()
		if fmt.Sprint(got) != "json: unsupported type: chan int" {
			t.Errorf("panic = %v", got)
		}
	}()
	new(client).send(make(chan int))
}

func TestRollingWindow(t *testing.T) {
	var c client
	start := time.Unix(123, 0)
	for i := range 120 {
		if !c.admit(start.Add(time.Duration(i) * time.Millisecond)) {
			t.Fatalf("refused %d", i)
		}
	}
	for _, tc := range []struct {
		offset time.Duration
		want   bool
	}{
		{10*time.Second - time.Nanosecond, false},
		{10 * time.Second, true},
		{10 * time.Second, false},
		{10*time.Second + time.Millisecond, true},
	} {
		if got := c.admit(start.Add(tc.offset)); got != tc.want {
			t.Errorf("admit(%s) = %v, want %v", tc.offset, got, tc.want)
		}
	}
}

// A receiver too slow to take a frame loses that frame and stays connected.
func TestFullSendQueueDropsTheFrame(t *testing.T) {
	conn, _ := dial(t, fixture(t))
	c := client{conn: conn, out: make(chan frame, 1), queued: map[string]int{}}
	if !c.send("first") || !c.sendFrom("device", "second") {
		t.Fatal("send refused a frame within the wire limit")
	}
	if got := <-c.out; string(got.data) != `"first"` || got.from != "" || len(c.out) != 0 || len(c.queued) != 0 {
		t.Fatalf("queue = %s, then %d more, shares %v", got.data, len(c.out), c.queued)
	}
	if err := conn.Write(context.Background(), websocket.MessageText, []byte(`{}`)); err != nil {
		t.Fatalf("connection closed for a full queue: %v", err)
	}
}

func TestFailedWriteEndsTheWriter(t *testing.T) {
	conn, _ := dial(t, fixture(t))
	c := client{conn: conn, out: make(chan frame, 1)}
	conn.CloseNow()
	// A failed write must return even when the queue remains open.
	c.out <- frame{data: []byte(`"after close"`)}
	done := make(chan struct{})
	go func() { c.write(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out after 1s waiting for the writer to return after a failed write; saw 0: ")
	}
}

func TestSupersededSocketCannotDispatch(t *testing.T) {
	s := server{online: map[string]*client{}}
	old := &client{id: "device"}
	current := &client{id: "device", out: make(chan frame, 1)}
	s.online["device"] = current
	if s.handle(old, nil, "ice") {
		t.Fatal("replaced socket still active")
	}
	s.disconnect(old)
	if !reflect.DeepEqual(s.online, map[string]*client{"device": current}) {
		t.Fatal("disconnect removed replacement")
	}
}

// One sender holds at most 16 frames in a receiver's queue; the server's own
// frames and other senders' frames still go in, and a frame written out gives
// its sender's place back.
func TestSenderShareOfAQueue(t *testing.T) {
	c := client{out: make(chan frame, 19), queued: map[string]int{}}
	for range maxQueued + 1 {
		c.sendFrom("a", "x")
	}
	c.sendFrom("b", "y")
	c.send("presence")
	if len(c.out) != maxQueued+2 || !reflect.DeepEqual(c.queued, map[string]int{"a": maxQueued, "b": 1}) {
		t.Fatal(len(c.out), c.queued)
	}
	for range 2 {
		c.sendFrom("b", "y")
	}
	// The full queue drops the frame and keeps no place for it.
	if len(c.out) != 19 || c.queued["b"] != 2 {
		t.Fatal(len(c.out), c.queued)
	}
	f := <-c.out
	c.dequeued(f)
	c.dequeued(frame{})
	c.sendFrom("a", "x")
	if c.queued["a"] != maxQueued || len(c.out) != 19 {
		t.Fatal(c.queued, len(c.out))
	}
	for len(c.out) != 0 {
		c.dequeued(<-c.out)
	}
	if len(c.queued) != 0 {
		t.Fatal(c.queued)
	}
}

// The server knows who watches each device: a new watch list replaces the
// old one, and a connection that is replaced or leaves watches nothing.
func TestWatcherIndex(t *testing.T) {
	s := &server{relay: &relay{}, online: map[string]*client{}, rooms: map[string]*room{}, watchers: map[string]map[*client]bool{}}
	a, b := key(1).ID(), key(2).ID()
	conn, _ := dial(t, fixture(t)) // closed when the watcher is replaced
	watcher := &client{id: a, conn: conn, out: make(chan frame, 16), rooms: map[string]*room{}}
	s.connect(watcher)
	watch := func(c *client, keys ...string) {
		t.Helper()
		raw, _ := json.Marshal(keys)
		if !s.watch(c, fields{"k": raw}) {
			t.Fatal("watch refused")
		}
	}
	watch(watcher, b, a)
	watch(watcher, b)
	if !reflect.DeepEqual(s.watchers, map[string]map[*client]bool{b: {watcher: true}}) {
		t.Fatal(s.watchers)
	}
	replacement := &client{id: a, out: make(chan frame, 16), rooms: map[string]*room{}}
	s.connect(replacement)
	if len(s.watchers) != 0 {
		t.Fatal("a replaced connection still watches", s.watchers)
	}
	watch(replacement, b)
	s.disconnect(replacement)
	if len(s.watchers) != 0 {
		t.Fatal("a closed connection still watches", s.watchers)
	}
}

// Senders off the receiver's watch list share at most 32 places of its queue,
// so devices it watches still find room.
func TestQueueRoomForWatchedDevices(t *testing.T) {
	c := client{out: make(chan frame, 128), queued: map[string]int{}, watch: []string{"w"}}
	for _, from := range []string{"x", "y", "z"} {
		for range maxQueued {
			c.sendFrom(from, "f")
		}
	}
	for range maxQueued {
		c.sendFrom("w", "f")
	}
	c.send("presence")
	if len(c.out) != maxStrangers+maxQueued+1 || c.strangers != maxStrangers || !reflect.DeepEqual(c.queued, map[string]int{"x": 16, "y": 16, "w": 16}) {
		t.Fatal(len(c.out), c.strangers, c.queued)
	}
	// A stranger's frame written out frees a place for strangers.
	c.dequeued(<-c.out)
	c.sendFrom("z", "f")
	if c.strangers != maxStrangers || c.queued["z"] != 1 {
		t.Fatal(c.strangers, c.queued)
	}
	for len(c.out) != 0 {
		c.dequeued(<-c.out)
	}
	if c.strangers != 0 || len(c.queued) != 0 {
		t.Fatal(c.strangers, c.queued)
	}
}
