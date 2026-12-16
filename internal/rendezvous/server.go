// Package rendezvous serves the web client and routes WebSocket signalling.
package rendezvous

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

type server struct {
	*relay
	wait     time.Duration // for the answer to the challenge
	mu       sync.Mutex
	online   map[string]*client
	rooms    map[string]*room
	watchers map[string]map[*client]bool // by watched device id
}

// Handler serves the same /rv protocol and static files on nodes and on the
// standalone rendezvous. Signalling alone advertises an empty ICE list.
func Handler(web fs.FS) http.Handler {
	return (&relay{}).handler(web)
}

func (r *relay) handler(web fs.FS) http.Handler {
	return handler(web, 10*time.Second, r)
}

func handler(web fs.FS, wait time.Duration, r *relay) http.Handler {
	s := &server{relay: r, wait: wait, online: make(map[string]*client), rooms: make(map[string]*room), watchers: make(map[string]map[*client]bool)}
	mux := http.NewServeMux()
	mux.HandleFunc("/rv", s.serve)
	mux.Handle("/", http.FileServerFS(web))
	if r.accounts != nil {
		r.accounts.routes(mux, s)
	}
	return webHeaders(mux)
}

// connected reports whether a device has a signalling connection.
func (s *server) connected(device string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.online[device] != nil
}

func webHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// Browsers can signal through a different origin. Authentication uses the
// challenge signature and never ambient browser credentials. The session
// cookie of a service with accounts decides only who is given relay
// credentials, and a browser does not send it from another site.
var anyOrigin = &websocket.AcceptOptions{InsecureSkipVerify: true}

const maxBytes = 16_384 // 16 KiB

type client struct {
	conn      *websocket.Conn
	out       chan frame
	id        string
	session   []byte // the stored form of the session the WebSocket request carried
	acct      bool   // the client sent acct: it reads the account frames
	user      string // the person its latest acct frame named as the device's owner
	watch     []string
	rooms     map[string]*room // the rooms this connection is in
	hosted    map[string]*room // the rooms this connection hosts
	window    [120]time.Time
	next      int
	mu        sync.Mutex     // guards queued and strangers, which the writer also changes
	queued    map[string]int // frames in out by the device they are from
	strangers int            // frames in out from devices not on the watch list
}

// frame is a frame waiting to be written, the device it is from when the
// server forwards it, and whether that device was off the receiver's watch
// list. A frame that is last holds nothing: the connection is closed in its
// place, once the frames queued before it are written.
type frame struct {
	data     []byte
	from     string
	stranger bool
	last     bool
}

// A receiver's queue holds at most maxQueued frames of one sender, and at
// most maxStrangers in all from senders off its watch list, which keeps room
// for the devices it watches.
const (
	maxQueued    = 16
	maxStrangers = 32
)

func (s *server) serve(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, anyOrigin)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxBytes)
	c := &client{conn: conn, out: make(chan frame, 128), session: sessionHash(r), rooms: make(map[string]*room), hosted: make(map[string]*room), queued: make(map[string]int)}
	go c.write()
	defer close(c.out)
	if !c.authenticate(s.wait, s.names(r)) {
		return
	}
	s.connect(c)
	defer s.disconnect(c)
	for {
		msg, kind := c.read(context.Background())
		if !s.handle(c, msg, kind) {
			return
		}
	}
}

// Only this goroutine writes to the socket. Closing the socket on write
// failure wakes the reader, which unregisters the device.
func (c *client) write() {
	defer c.conn.CloseNow()
	for f := range c.out {
		c.dequeued(f)
		if f.last || c.conn.Write(context.Background(), websocket.MessageText, f.data) != nil {
			return
		}
	}
}

// end closes the connection after the frames that are queued for it, and at
// once when its queue is full. Its callers hold the server's lock.
func (c *client) end() {
	select {
	case c.out <- frame{last: true}:
	default:
		c.conn.CloseNow()
	}
}

func (c *client) send(v any) bool { return c.sendFrom("", v) }

// While routing, a stalled socket must not hold up other devices: a frame for
// a receiver whose queue is full, or that already holds the sender's share
// (maxQueued, maxStrangers), is dropped, and both connections stay open. The
// sender's offer timeout and back-off cover the loss. The receiver's watch
// list is read for a frame with a sender only, whose callers hold the
// server's lock. sendFrom returns false when the frame would exceed the wire
// limit. In particular, the authenticated "from" wrapper is longer than "to".
func (c *client) sendFrom(from string, v any) bool {
	data := encode(v)
	if len(data) > maxBytes {
		return false
	}
	f := frame{data: data, from: from, stranger: from != "" && !slices.Contains(c.watch, from)}
	if c.enqueued(f) {
		select {
		case c.out <- f:
		default:
			c.dequeued(f)
		}
	}
	return true
}

// encode is a frame as it goes on the wire.
func encode(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err) // All outbound frames contain validated JSON.
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
}

// enqueued counts a frame of a sender in the queue, if the sender has room.
// The server's own frames are from nobody and have no share.
func (c *client) enqueued(f frame) bool {
	if f.from == "" {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.queued[f.from] == maxQueued || f.stranger && c.strangers == maxStrangers {
		return false
	}
	c.queued[f.from]++
	if f.stranger {
		c.strangers++
	}
	return true
}

func (c *client) dequeued(f frame) {
	if f.from == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	decrement(c.queued, f.from)
	if f.stranger {
		c.strangers--
	}
}

func (c *client) admit(now time.Time) bool {
	if now.Sub(c.window[c.next]) < 10*time.Second {
		return false
	}
	c.window[c.next] = now
	c.next = (c.next + 1) % len(c.window)
	return true
}

type fields map[string]json.RawMessage

// Split only the outer object. Decode the members we read with proto.Decode;
// passing env or data through a decoder could change another peer's object.
func (c *client) read(ctx context.Context) (fields, string) {
	t, b, err := c.conn.Read(ctx)
	if err != nil || t != websocket.MessageText || !utf8.Valid(b) || !c.admit(time.Now()) {
		return nil, ""
	}
	var m fields
	if json.Unmarshal(b, &m) != nil {
		return nil, ""
	}
	return m, m.text("t")
}

func (m fields) text(name string) string {
	var value string
	// A missing, null, or wrongly typed string leaves the value empty.
	// The fields read this way all require nonempty strings.
	_ = proto.Decode(m[name], &value)
	return value
}

// names are the hosts by which a device can have dialled the connection of r
// (contracts/rendezvous.md 2.1): the domain of a service that has one, and
// otherwise this computer, by the address the connection reached or by its
// own name. localhost is this computer only to itself: an answer for it that
// comes over the network was given to another server. The Host of r is none of
// them: whoever opens the connection chooses it.
func (s *server) names(r *http.Request) []string {
	if s.domain != "" {
		return []string{s.domain}
	}
	address := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	reached, _ := netip.ParseAddrPort(address.String()) // a TCP address
	hostname, _ := os.Hostname()
	names := append(computerNames(hostname), identity.Host(reached.Addr().String()))
	if reached.Addr().IsLoopback() {
		names = append(names, "localhost")
	}
	return names
}

// computerNames are the names of a computer on its network: what its system
// calls it, which may be a full domain name, and the first label of that,
// alone and under .local. A system without a name of its own says nothing, or
// localhost, which is no name on a network.
func computerNames(hostname string) []string {
	full := identity.Host(hostname)
	label, _, _ := strings.Cut(full, ".")
	if label == "" || label == "localhost" {
		return nil
	}
	return []string{full, label, label + ".local"}
}

// authenticate takes an answer that names this server by one of names, and
// until v3.0.0 also the old one, which names none. A connection that does not
// answer its challenge in time is closed: until then it holds a socket without
// having proved a key.
func (c *client) authenticate(wait time.Duration, names []string) bool {
	var b [16]byte
	rand.Read(b[:])
	nonce := base64.RawURLEncoding.EncodeToString(b[:])
	c.send(proto.Challenge{Type: "challenge", Nonce: nonce, Named: true})
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	m, kind := c.read(ctx)
	c.id = m.text("k")
	signature := m.text("s")
	named := func(host string) bool { return identity.VerifyChallenge(c.id, host, nonce, signature) }
	return kind == "auth" && (slices.ContainsFunc(names, named) || identity.VerifyOldChallenge(c.id, nonce, signature))
}

// statusReplaced closes a connection that a newer one of the same device
// replaced, so that the device does not count it as lost
// (contracts/rendezvous.md 2.1).
const statusReplaced websocket.StatusCode = 4000

func (s *server) connect(c *client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.online[c.id]
	s.online[c.id] = c
	c.send(s.ice("ready", c.id, c.session))
	s.accounts.seen(c.id)
	if old != nil {
		s.leaveRooms(old)
		s.unwatch(old)
		// The close handshake waits for the peer, so it does not hold the lock.
		go old.conn.Close(statusReplaced, "replaced")
	} else {
		s.notify(c.id, true)
	}
}

func (s *server) disconnect(c *client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.online[c.id] == c {
		delete(s.online, c.id)
		s.leaveRooms(c)
		s.unwatch(c)
		s.notify(c.id, false)
		s.accounts.seen(c.id)
	}
}

// handle takes one frame of a connection. The account frames are not
// handled under the server's lock: the account service takes it after its
// own, when it sends what follows from them.
func (s *server) handle(c *client, m fields, kind string) bool {
	if kind == "acct" || kind == "devlog" {
		return s.accounts.frame(c, m, kind)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.online[c.id] == c && s.dispatch(c, m, kind)
}

// of is the connection of a person for one of their devices: the device's
// connection, when its latest acct frame named that person. Its callers hold
// the server's lock.
func (s *server) of(device, user string) *client {
	if c := s.online[device]; c != nil && c.acct && c.user == user {
		return c
	}
	return nil
}

func (s *server) dispatch(c *client, m fields, kind string) bool {
	switch kind {
	case "ice":
		c.send(s.ice("ice", c.id, c.session))
	case "quota":
		c.send(s.quota(s.alias(c.id)))
	case "to":
		return s.route(c, m)
	case "watch":
		return s.watch(c, m)
	case "join", "leave", "room":
		return s.roomFrame(c, m, kind)
	default:
		return false
	}
	return true
}

func (m fields) object(name string) bool {
	raw := m[name]
	return len(raw) != 0 && raw[0] == '{'
}

// A target must be a device id; anything else is bad input.
func (s *server) route(c *client, m fields) bool {
	var key string
	if proto.Decode(m["k"], &key) != nil || !identity.IsDevice(key) || !m.object("env") {
		return false
	}
	if target := s.online[key]; target != nil {
		return target.sendFrom(c.id, proto.Route{Type: "from", Key: c.id, Env: m["env"]})
	}
	c.send(proto.Offline{Type: "offline", Key: key})
	return true
}

func (s *server) watch(c *client, m fields) bool {
	var keys []string
	if proto.Decode(m["k"], &keys) != nil || len(keys) > 64 || slices.ContainsFunc(keys, notDevice) {
		return false
	}
	s.unwatch(c)
	c.watch = keys
	for _, key := range keys {
		s.index(key, c)
		c.send(proto.Presence{Type: "presence", Key: key, On: s.online[key] != nil})
	}
	return true
}

// The server keeps, for each watched device, who watches it, so that a
// change of presence does not look at every connection.
func (s *server) index(key string, c *client) {
	set := s.watchers[key]
	if set == nil {
		set = make(map[*client]bool)
		s.watchers[key] = set
	}
	set[c] = true
}

func (s *server) unwatch(c *client) {
	for _, key := range c.watch {
		set := s.watchers[key]
		if delete(set, c); len(set) == 0 {
			delete(s.watchers, key)
		}
	}
}

func notDevice(id string) bool { return !identity.IsDevice(id) }

func (s *server) notify(key string, online bool) {
	for c := range s.watchers[key] {
		c.send(proto.Presence{Type: "presence", Key: key, On: online})
	}
}
