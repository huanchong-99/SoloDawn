package rendezvous

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// reads opens the signalling connection of a device and says acct for it: the
// device belongs to user, or to nobody.
func (w *acctWorld) reads(k identity.Key, user string) *websocket.Conn {
	w.t.Helper()
	c, _ := signal(w.t, w.url, k, nil)
	send(w.t, c, proto.AcctHello{Type: "acct", User: user})
	return c
}

// still holds that nothing was sent to a connection but the answer to this
// request, which is also when the server has handled every frame the
// connection sent before.
func still(t *testing.T, c *websocket.Conn) {
	t.Helper()
	send(t, c, proto.RVFrame{Type: "ice"})
	iceFrame(t, c, "ice")
}

// gets holds that the next frame of a connection is a devlog frame with
// these entries of Alice's log.
func gets(t *testing.T, c *websocket.Conn, entries ...proto.Envelope) {
	t.Helper()
	expect(t, c, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: entries})
}

func TestAccountFramesAreUnknownWithoutAccountsAndBeforeAcct(t *testing.T) {
	entries := proto.Devlog{Type: "devlog", User: alice.ID(), Entries: aliceLog[:1]}
	// A service without accounts, and a node, know neither frame.
	for _, frame := range []any{proto.AcctHello{Type: "acct"}, entries} {
		c := login(t, fixture(t), key(1))
		send(t, c, frame)
		closed(t, c)
	}
	w, _, _ := bound(t)
	// Before acct, devlog is an unknown frame.
	c, _ := signal(t, w.url, aliceNode, nil)
	send(t, c, entries)
	closed(t, c)
	// A frame that does not read closes its connection.
	for _, frame := range []string{
		`{"t":"acct","user":7}`,
		`{"t":"acct","user":null}`,
		`{"t":"devlog","entries":[]}`,
		`{"t":"devlog","user":"` + alice.ID() + `"}`,
		`{"t":"devlog","user":"` + alice.ID() + `","entries":[{"p":"x"}]}`,
		`{"t":"devlog","user":7,"entries":[]}`,
	} {
		c := w.reads(aliceNode, alice.ID())
		gets(t, c, aliceLog[:2]...)
		write(t, c, websocket.MessageText, frame)
		closed(t, c)
	}
	if !reflect.DeepEqual(w.store.copies, map[string][]proto.Envelope{alice.ID(): aliceLog[:2]}) {
		t.Fatalf("copies %v", w.store.copies)
	}
	// A connection that another of its device replaced is served no more.
	c, _ = signal(t, w.url, aliceNode, nil)
	still(t, c)
	replaced := &client{id: aliceNode.ID(), out: make(chan frame, 8)}
	if w.a.frame(replaced, fields{}, "acct") || replaced.acct || len(replaced.out) != 0 {
		t.Fatalf("a replaced connection was served: %+v", replaced)
	}
}

func TestAcctSendsTheCopyToAConnectionOfThePerson(t *testing.T) {
	w, _, _ := bound(t)
	// Carol's account is bound to her log.
	bob := browser()
	w.bind(bob, carol, w.signIn(bob, "google", "bob"), carol.ID(), false, carolLog).state()

	// Alice's node names Alice: it is sent the whole copy.
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	still(t, node)
	// Naming a person gives nothing by itself: a device that is not in the
	// copy, a valid device that names another person or nobody, and a
	// person no account is bound to.
	for _, tc := range []struct {
		device identity.Key
		user   string
	}{{aliceTablet, alice.ID()}, {aliceNode, carol.ID()}, {alice, ""}, {carol, aliceTablet.ID()}} {
		still(t, w.reads(tc.device, tc.user))
	}
	node = w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	// The latest acct counts: the node now reads Carol's frames, as nobody of hers.
	send(t, node, proto.AcctHello{Type: "acct", User: carol.ID()})
	still(t, node)
	w.mustAppend(aliceLog[2])
	still(t, node)
	send(t, node, proto.AcctHello{Type: "acct", User: alice.ID()})
	gets(t, node, aliceLog...)

	// A store that fails sends nothing, and keeps the connection.
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	for _, method := range []string{"AccountOf", "Copy"} {
		w.store.fails(method, errors.New("no "+method))
		send(t, node, proto.AcctHello{Type: "acct", User: alice.ID()})
		still(t, node)
		w.store.fails(method, nil)
	}
	if got := logged.String(); strings.Count(got, "accounts: no AccountOf\n") != 1 || strings.Count(got, "accounts: no Copy\n") != 1 {
		t.Fatalf("logged %q", got)
	}
}

// mustAppend appends entries to the copy of Alice's log, as a frame of a
// connection that reads the account frames does.
func (w *acctWorld) mustAppend(entries ...proto.Envelope) {
	w.t.Helper()
	c := w.reads(key(99), "")
	send(w.t, c, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: entries})
	still(w.t, c)
	c.CloseNow()
}

func TestALogGoesInAsManyFramesAsItNeeds(t *testing.T) {
	// One entry is 1,000 bytes on the wire with its comma: 16 fill a frame
	// to the byte, and a 17th starts the next.
	empty := len(encode(proto.Devlog{Type: "devlog", User: "u", Entries: []proto.Envelope{}}))
	sized := func(size int) proto.Envelope {
		env := proto.Envelope{Key: "k", Signature: "s"}
		env.Payload = strings.Repeat("p", size-len(encode(env))-1)
		return env
	}
	var entries []proto.Envelope
	for range 15 {
		entries = append(entries, sized(1000))
	}
	exact := append(entries[:15:15], sized(maxBytes-empty-15*1000+1))
	for name, tc := range map[string]struct {
		entries []proto.Envelope
		frames  []int
	}{
		"nothing":                 {nil, nil},
		"one entry":               {entries[:1], []int{1}},
		"a frame to the byte":     {exact, []int{16}},
		"one byte more":           {append(entries[:15:15], sized(maxBytes-empty-15*1000+2)), []int{15, 1}},
		"three frames":            {append(append(exact[:16:16], exact...), sized(1000)), []int{16, 16, 1}},
		"an entry of a frame":     {[]proto.Envelope{sized(1000), sized(maxBytes - empty + 1), sized(1000)}, []int{1, 1, 1}},
		"entries that fill a few": {append(append(entries[:15:15], entries...), entries...), []int{16, 16, 13}},
	} {
		frames := logFrames("u", tc.entries)
		var got []int
		var all []proto.Envelope
		for _, frame := range frames {
			if frame.Type != "devlog" || frame.User != "u" || len(encode(frame)) > maxBytes {
				t.Fatalf("%s: a frame of %d bytes: %+v", name, len(encode(frame)), frame.Type)
			}
			got, all = append(got, len(frame.Entries)), append(all, frame.Entries...)
		}
		if !reflect.DeepEqual(got, tc.frames) || !reflect.DeepEqual(all, tc.entries) {
			t.Errorf("%s: frames of %v entries, want %v", name, got, tc.frames)
		}
	}
	if got := len(encode(proto.Devlog{Type: "devlog", User: "u", Entries: exact})); got != maxBytes {
		t.Fatalf("the full frame has %d bytes", got)
	}
}

func TestEntriesArriveAndGoToThePersonsConnections(t *testing.T) {
	w, _, _ := bound(t)
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	browserConn := w.reads(alice, alice.ID())
	gets(t, browserConn, aliceLog[:2]...)
	tablet := w.reads(aliceTablet, alice.ID()) // names Alice, and is not in her log yet
	stranger := w.reads(carol, "")
	elsewhere := w.reads(key(5), carol.ID())
	stored := func(entries []proto.Envelope, valid ...string) {
		t.Helper()
		if !reflect.DeepEqual(w.store.copies, map[string][]proto.Envelope{alice.ID(): entries}) || !reflect.DeepEqual(w.store.valid[alice.ID()], valid) {
			t.Fatalf("copy of %d entries, valid %v; want %d, %v", len(w.store.copies[alice.ID()]), w.store.valid[alice.ID()], len(entries), valid)
		}
	}

	// The node adds the tablet. The entry goes to every connection of Alice
	// but the node's, also to the tablet's, which is one now.
	send(t, node, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: aliceLog[2:]})
	still(t, node)
	stored(aliceLog, alice.ID(), aliceNode.ID(), aliceTablet.ID())
	gets(t, browserConn, aliceLog[2])
	gets(t, tablet, aliceLog[2])
	for _, c := range []*websocket.Conn{browserConn, tablet, stranger, elsewhere} {
		still(t, c)
	}

	// Entries the copy holds, entries it refuses and entries of a person no
	// account is bound to change nothing. Who sends them does not matter.
	forged := entry(carol, alice.ID(), 4, "add", carol.ID(), "browser")
	gap := entry(alice, alice.ID(), 6, "add", carol.ID(), "browser")
	for _, frame := range []proto.Devlog{
		{Type: "devlog", User: alice.ID(), Entries: aliceLog},
		{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{forged, gap}},
		{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{}},
		{Type: "devlog", User: alice.ID(), Entries: carolLog},
		{Type: "devlog", User: carol.ID(), Entries: carolLog},
		{Type: "devlog", User: carol.ID(), Entries: aliceLog},
	} {
		send(t, stranger, frame)
		still(t, stranger)
		stored(aliceLog, alice.ID(), aliceNode.ID(), aliceTablet.ID())
	}
	for _, c := range []*websocket.Conn{node, browserConn, tablet, elsewhere} {
		still(t, c)
	}

	// Of a frame, the entries the copy accepts are appended, in order.
	fourth := entry(aliceTablet, alice.ID(), 4, "add", carol.ID(), "browser")
	fifth := entry(carol, alice.ID(), 5, "add", key(5).ID(), "node")
	send(t, stranger, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{aliceLog[2], forged, fourth, gap, fifth}})
	still(t, stranger)
	grown := append(append([]proto.Envelope{}, aliceLog...), fourth, fifth)
	stored(grown, alice.ID(), aliceNode.ID(), aliceTablet.ID(), carol.ID(), key(5).ID())
	// The stranger's device is Alice's now, and its connection names nobody:
	// it is sent nothing. Nor is the other new device, which names Carol.
	for _, c := range []*websocket.Conn{node, browserConn, tablet} {
		gets(t, c, fourth, fifth)
	}
	for _, c := range []*websocket.Conn{node, browserConn, tablet, stranger, elsewhere} {
		still(t, c)
	}

	// A store that fails keeps the connection, and what it has.
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	sixth := entry(alice, alice.ID(), 6, "add", key(6).ID(), "node")
	for _, method := range []string{"AccountOf", "Copy", "Extend"} {
		w.store.fails(method, errors.New("no "+method))
		send(t, node, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{sixth}})
		still(t, node)
		w.store.fails(method, nil)
		stored(grown, alice.ID(), aliceNode.ID(), aliceTablet.ID(), carol.ID(), key(5).ID())
		still(t, browserConn)
	}
	if got := logged.String(); !strings.Contains(got, "accounts: no AccountOf\n") || !strings.Contains(got, "accounts: no Copy\n") || !strings.Contains(got, "accounts: no Extend\n") {
		t.Fatalf("logged %q", got)
	}
}

func TestBindPassesOnWhatTheCopyGains(t *testing.T) {
	w, c, account := bound(t)
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	tablet := w.reads(aliceTablet, alice.ID())
	// The same log again gains nothing; a longer one its new entries.
	w.bind(c, alice, account, alice.ID(), false, aliceLog[:2]).state()
	still(t, node)
	w.bind(c, alice, account, alice.ID(), false, aliceLog).state()
	gets(t, node, aliceLog[2])
	gets(t, tablet, aliceLog[2])
	// A first bind passes the whole log to the devices that named the person.
	carols := w.reads(carol, carol.ID())
	bob := browser()
	w.bind(bob, carol, w.signIn(bob, "google", "bob"), carol.ID(), false, carolLog).state()
	expect(t, carols, proto.Devlog{Type: "devlog", User: carol.ID(), Entries: carolLog})
	for _, conn := range []*websocket.Conn{node, tablet, carols} {
		still(t, conn)
	}
}

func TestARevokedDeviceGetsTheEntryAndLosesItsSessionsAndItsConnection(t *testing.T) {
	w, c, account := bound(t)
	w.bind(c, alice, account, alice.ID(), false, aliceLog).state()
	// The tablet is signed in, and connected with that session.
	tabletBrowser := w.second("alice")
	if got := w.me(tabletBrowser, aliceTablet, alice.ID()).state(); got.Kind != "in" {
		t.Fatalf("the tablet stands as %q", got.Kind)
	}
	nodeBrowser := w.second("alice")
	w.me(nodeBrowser, aliceNode, alice.ID()).state()
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog...)
	tablet := w.reads(aliceTablet, alice.ID())
	gets(t, tablet, aliceLog...)
	browserConn := w.reads(alice, alice.ID())
	gets(t, browserConn, aliceLog...)

	// Alice's browser removes the tablet.
	removed := entry(alice, alice.ID(), 4, "revoke", aliceTablet.ID(), "")
	send(t, browserConn, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{removed}})
	still(t, browserConn)
	gets(t, node, removed)
	gets(t, tablet, removed)
	closed(t, tablet)
	if got := w.store.valid[alice.ID()]; !reflect.DeepEqual(got, []string{alice.ID(), aliceNode.ID()}) {
		t.Fatalf("valid %v", got)
	}
	// Its sessions are gone; those of the other devices are not.
	w.me(tabletBrowser, aliceTablet, alice.ID()).refused(errUnauthorized)
	w.me(c, alice, alice.ID()).state()
	w.me(nodeBrowser, aliceNode, alice.ID()).state()
	if len(w.store.sessions) != 2 {
		t.Fatalf("sessions %v", w.store.sessions)
	}
	still(t, node)

	// A device that removes itself is sent nothing back, and goes the same way.
	gone := entry(aliceNode, alice.ID(), 5, "revoke", aliceNode.ID(), "")
	send(t, node, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{gone}})
	closed(t, node)
	gets(t, browserConn, gone)
	w.me(nodeBrowser, aliceNode, alice.ID()).refused(errUnauthorized)

	// The last valid device is never revoked: the log refuses the entry.
	last := entry(alice, alice.ID(), 6, "revoke", alice.ID(), "")
	send(t, browserConn, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{last}})
	still(t, browserConn)
	w.me(c, alice, alice.ID()).state()
	if len(w.store.copies[alice.ID()]) != 5 || len(w.store.sessions) != 1 {
		t.Fatalf("copy of %d entries, sessions %v", len(w.store.copies[alice.ID()]), w.store.sessions)
	}

	// A revoke through a bind does the same.
	bob := browser()
	bobs := w.signIn(bob, "google", "bob")
	carolsLog := append(append([]proto.Envelope{}, carolLog...), entry(carol, carol.ID(), 2, "add", key(5).ID(), "browser"))
	w.bind(bob, carol, bobs, carol.ID(), false, carolsLog).state()
	fifthBrowser := w.second("bob")
	w.me(fifthBrowser, key(5), carol.ID()).state()
	fifth := w.reads(key(5), carol.ID())
	expect(t, fifth, proto.Devlog{Type: "devlog", User: carol.ID(), Entries: carolsLog})
	out := entry(carol, carol.ID(), 3, "revoke", key(5).ID(), "")
	w.bind(bob, carol, bobs, carol.ID(), false, append(carolsLog[:2:2], out)).state()
	expect(t, fifth, proto.Devlog{Type: "devlog", User: carol.ID(), Entries: []proto.Envelope{out}})
	closed(t, fifth)
	w.me(fifthBrowser, key(5), carol.ID()).refused(errUnauthorized)
}

func TestARevokeReachesOnlyAConnectionOfThatPerson(t *testing.T) {
	w, _, _ := bound(t)
	// Carol writes Alice's node into her own log, and removes it there. The
	// node's connection names Alice: it is no connection of Carol.
	bob := browser()
	bobs := w.signIn(bob, "google", "bob")
	w.bind(bob, carol, bobs, carol.ID(), false, append(carolLog[:1:1], entry(carol, carol.ID(), 2, "add", aliceNode.ID(), "node"))).state()
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	carols := w.reads(carol, carol.ID())
	if _, b, err := read(t, carols); err != nil || !strings.HasPrefix(string(b), `{"t":"devlog","user":"`+carol.ID()+`"`) {
		t.Fatalf("carol was sent %s, %v", b, err)
	}
	// The node has a session in Alice's account, and one in Carol's.
	inAlices, inCarols := w.second("alice"), w.second("bob")
	if a, c := w.me(inAlices, aliceNode, alice.ID()).state(), w.me(inCarols, aliceNode, alice.ID()).state(); a.Kind != "in" || c.Kind != "in" || len(w.store.sessions) != 4 {
		t.Fatalf("the node stands as %q and %q, with %d sessions", a.Kind, c.Kind, len(w.store.sessions))
	}
	send(t, carols, proto.Devlog{Type: "devlog", User: carol.ID(), Entries: []proto.Envelope{entry(carol, carol.ID(), 3, "revoke", aliceNode.ID(), "")}})
	still(t, carols)
	still(t, node)
	if got := w.store.valid[carol.ID()]; !reflect.DeepEqual(got, []string{carol.ID()}) {
		t.Fatalf("valid %v", got)
	}
	// The revoke in Carol's log ends the node's session in Carol's account,
	// and not the one in Alice's: that is not Carol's to end.
	w.me(inCarols, aliceNode, alice.ID()).refused(errUnauthorized)
	if got := w.me(inAlices, aliceNode, alice.ID()).state(); got.Kind != "in" || len(w.store.sessions) != 3 {
		t.Fatalf("in Alice's account the node stands as %q, with %d sessions", got.Kind, len(w.store.sessions))
	}
	// A revoke of a device that never was in the log removes nothing.
	sessions := len(w.store.sessions)
	send(t, carols, proto.Devlog{Type: "devlog", User: carol.ID(), Entries: []proto.Envelope{entry(carol, carol.ID(), 4, "revoke", alice.ID(), "")}})
	still(t, carols)
	if len(w.store.sessions) != sessions || len(w.store.copies[carol.ID()]) != 4 {
		t.Fatalf("sessions %d of %d, copy of %d", len(w.store.sessions), sessions, len(w.store.copies[carol.ID()]))
	}
	// A store that cannot delete the sessions is logged; the entry stays.
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	w.store.fails("CloseSessionsOf", errors.New("no sessions"))
	removed := entry(alice, alice.ID(), 3, "revoke", aliceNode.ID(), "")
	w.mustAppend(removed)
	gets(t, node, removed)
	closed(t, node)
	if got := logged.String(); got == "" || !strings.HasSuffix(got, "accounts: no sessions\n") {
		t.Fatalf("logged %q", got)
	}
}

func TestAConnectionWhoseQueueIsFullIsEndedAtOnce(t *testing.T) {
	accepted, done := make(chan *websocket.Conn, 1), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := websocket.Accept(w, r, nil); err == nil {
			accepted <- c
			<-done
		}
	}))
	defer srv.Close()
	defer close(done)
	peer, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.CloseNow()
	// Nothing takes from this queue, so it has no room.
	c := &client{conn: <-accepted, out: make(chan frame)}
	c.end()
	closed(t, peer)
}

func TestLastConnected(t *testing.T) {
	w, _, _ := bound(t)
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	at := func(device identity.Key) int64 {
		w.store.mu.Lock()
		defer w.store.mu.Unlock()
		return w.store.seen[device.ID()]
	}
	// A device that is valid in a copy: when it authenticates, and when its
	// connection ends.
	w.clock.Store(t0.Add(time.Minute).UnixMilli())
	node, _ := signal(t, w.url, aliceNode, nil)
	still(t, node)
	if got := at(aliceNode); got != t0.Add(time.Minute).UnixMilli() {
		t.Fatalf("seen at %d", got)
	}
	w.clock.Store(t0.Add(time.Hour).UnixMilli())
	node.CloseNow()
	eventually(t, func() bool { return at(aliceNode) == t0.Add(time.Hour).UnixMilli() })
	// A device of nobody is not stored.
	stranger, _ := signal(t, w.url, carol, nil)
	stranger.CloseNow()
	eventually(t, func() bool { return !w.a.server.connected(carol.ID()) })
	if at(carol) != 0 || at(aliceNode) != t0.Add(time.Hour).UnixMilli() || logged.Len() != 0 {
		t.Fatalf("seen %v, logged %q", w.store.seen, logged.String())
	}
	// A store that fails is logged, and the connection is served.
	for _, method := range []string{"Owners", "Seen"} {
		w.store.fails(method, errors.New("no "+method))
		c, _ := signal(t, w.url, aliceNode, nil)
		still(t, c)
		w.store.fails(method, nil)
		if !strings.Contains(logged.String(), "accounts: no "+method+"\n") {
			t.Fatalf("%s: logged %q", method, logged.String())
		}
	}
}
