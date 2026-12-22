package rendezvous

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// asks sends the login request of a device with what it says of itself, and
// returns the answer.
func (w *acctWorld) asks(c *http.Client, k identity.Key, device, browser, zone string) reply {
	w.t.Helper()
	return w.call(c, "/api/login", k, proto.AcctLogin{AcctPayload: header("acct.login", w.now()), Device: device, Browser: browser, Zone: zone})
}

// opened reads the answer to a login request.
func (r reply) opened() proto.AcctLoginAnswer {
	r.t.Helper()
	var opened proto.AcctLoginAnswer
	if err := proto.Decode([]byte(r.said), &opened); err != nil || r.status != http.StatusOK {
		r.t.Fatalf("answer %d %s, %v", r.status, r.said, err)
	}
	return opened
}

func (w *acctWorld) denies(c *http.Client, k identity.Key, id proto.ID) reply {
	w.t.Helper()
	return w.call(c, "/api/login/deny", k, proto.AcctDeny{AcctPayload: header("acct.deny", w.now()), ID: id})
}

func TestALoginRequestGoesToThePersonsConnections(t *testing.T) {
	w, c, account := bound(t)
	bob := browser()
	w.bind(bob, carol, w.signIn(bob, "google", "bob"), carol.ID(), false, carolLog).state()
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	browserConn := w.reads(alice, alice.ID())
	gets(t, browserConn, aliceLog[:2]...)
	carols := w.reads(carol, carol.ID())
	expect(t, carols, proto.Devlog{Type: "devlog", User: carol.ID(), Entries: carolLog})
	astray := w.reads(key(5), alice.ID()) // names Alice, and is no device of hers

	// The tablet signed in to Alice's account and asks to be added.
	tabletBrowser := w.second("alice")
	tablet := w.reads(aliceTablet, "")
	opened := w.asks(tabletBrowser, aliceTablet, "tablet", "Firefox", "Asia/Bangkok").opened()
	if opened.Deadline != t0.Add(10*time.Minute).UnixMilli() || w.a.logins[account].id != opened.ID {
		t.Fatalf("opened %+v", opened)
	}
	frame := proto.LoginAsk{Type: "login", ID: opened.ID, User: alice.ID(), Key: aliceTablet.ID(), Device: "tablet", Browser: "Firefox", Zone: "Asia/Bangkok", At: t0.UnixMilli()}
	expect(t, node, frame)
	expect(t, browserConn, frame)
	for _, conn := range []*websocket.Conn{node, browserConn, carols, astray, tablet} {
		still(t, conn)
	}
	// A connection of Alice that says acct while the request is open gets it
	// after the copy; a connection of nobody of hers does not.
	late := w.reads(aliceNode, alice.ID())
	gets(t, late, aliceLog[:2]...)
	expect(t, late, frame)
	still(t, w.reads(aliceTablet, alice.ID()))
	other := w.reads(carol, carol.ID())
	expect(t, other, proto.Devlog{Type: "devlog", User: carol.ID(), Entries: carolLog})
	still(t, other)

	// A new request replaces the one before; each thing a device says of
	// itself has at most 64 characters.
	long := strings.Repeat("界", 64)
	again := w.asks(tabletBrowser, aliceTablet, long, long, long).opened()
	if again.ID == opened.ID || len(w.a.logins) != 1 {
		t.Fatalf("again %+v after %+v", again, opened)
	}
	expect(t, late, proto.LoginAsk{Type: "login", ID: again.ID, User: alice.ID(), Key: aliceTablet.ID(), Device: long, Browser: long, Zone: long, At: t0.UnixMilli()})
	for _, said := range [][3]string{{long + "x", "b", "z"}, {"d", long + "x", "z"}, {"d", "b", long + "x"}} {
		w.asks(tabletBrowser, aliceTablet, said[0], said[1], said[2]).refused(errBadRequest)
	}
	w.denies(c, alice, opened.ID).refused(errNoRequest)
	if w.a.logins[account].id != again.ID {
		t.Fatal("a refused request replaced the open one")
	}

	// 409: the device is one of the person's already, and an account that
	// is bound to nobody has nobody to ask.
	w.asks(c, alice, "d", "b", "z").refused(errNoLogin)
	unbound := browser()
	w.signIn(unbound, "github", "bob")
	w.asks(unbound, key(6), "d", "b", "z").refused(errNoLogin)
	w.post(browser(), "/api/login", nil).refused(errUnauthorized)
	for _, method := range []string{"Bound", "Copy"} {
		w.fails(method, errors.New("boom"))
		w.asks(tabletBrowser, aliceTablet, "d", "b", "z").refused(errInternal)
		w.fails(method, nil)
	}
	if w.a.logins[account].id != again.ID || len(w.a.logins) != 1 {
		t.Fatalf("logins %v", w.a.logins)
	}
}

func TestALoginRequestEndsAtItsDeadline(t *testing.T) {
	w, c, _ := bound(t)
	tabletBrowser := w.second("alice")
	opened := w.asks(tabletBrowser, aliceTablet, "tablet", "Firefox", "Asia/Bangkok").opened()
	// One millisecond before the deadline it is open.
	w.clock.Store(opened.Deadline - 1)
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	if _, b, err := read(t, node); err != nil || !strings.Contains(string(b), `"t":"login"`) {
		t.Fatalf("the node was sent %s, %v", b, err)
	}
	// At the deadline it is deleted, and nothing is sent.
	w.clock.Store(opened.Deadline)
	tablet := w.reads(aliceTablet, "")
	late := w.reads(aliceNode, alice.ID())
	gets(t, late, aliceLog[:2]...)
	still(t, late)
	w.denies(c, alice, opened.ID).refused(errNoRequest)
	if len(w.a.logins) != 0 {
		t.Fatalf("logins %v", w.a.logins)
	}
	// The device that asked is told nothing: it counts the time itself.
	w.mustAppend(aliceLog[2])
	still(t, tablet)
}

func TestALoginRequestIsRefusedByADeviceOfThePerson(t *testing.T) {
	w, c, account := bound(t)
	tabletBrowser := w.second("alice")
	tablet := w.reads(aliceTablet, "")
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	opened := w.asks(tabletBrowser, aliceTablet, "tablet", "Firefox", "Asia/Bangkok").opened()
	asked := proto.LoginAsk{Type: "login", ID: opened.ID, User: alice.ID(), Key: aliceTablet.ID(), Device: "tablet", Browser: "Firefox", Zone: "Asia/Bangkok", At: t0.UnixMilli()}
	expect(t, node, asked)
	// 404 for an id that is not the open request's; 403 for a signer that
	// is no valid device of the person; 401 without a session.
	w.denies(c, alice, proto.NewNonce()).refused(errNoRequest)
	w.denies(tabletBrowser, aliceTablet, opened.ID).refused(errNotADevice)
	w.post(browser(), "/api/login/deny", nil).refused(errUnauthorized)
	for _, method := range []string{"Bound", "Copy"} {
		w.fails(method, errors.New("boom"))
		w.denies(c, alice, opened.ID).refused(errInternal)
		w.fails(method, nil)
	}
	still(t, tablet)
	if w.a.logins[account] == nil {
		t.Fatal("a refused refusal ended the request")
	}
	// A device of the person refuses: the device that asked is told.
	out := w.denies(c, alice, opened.ID)
	if out.status != http.StatusNoContent || out.said != "" {
		t.Fatalf("deny %d %s", out.status, out.said)
	}
	expect(t, tablet, proto.LoginDone{Type: "login.done", ID: opened.ID, OK: false})
	w.denies(c, alice, opened.ID).refused(errNoRequest)
	still(t, node)
	// An account without an open request, and one bound to nobody.
	unbound := browser()
	w.signIn(unbound, "github", "bob")
	w.denies(unbound, key(6), opened.ID).refused(errNoRequest)
}

// ends ends the login request of the device k as a device of the person: it
// adds k with an entry at version, or refuses the request.
func (w *acctWorld) ends(c *http.Client, k identity.Key, id proto.ID, version int, ok bool) {
	w.t.Helper()
	if ok {
		w.mustAppend(entry(alice, alice.ID(), version, "add", k.ID(), "browser"))
	} else if out := w.denies(c, alice, id); out.status != http.StatusNoContent {
		w.t.Fatalf("deny %d %s", out.status, out.said)
	}
}

func TestTheEndOfALoginRequestIsToldAfterEachAcctUntilItsDeadline(t *testing.T) {
	for _, ok := range []bool{true, false} {
		t.Run(map[bool]string{true: "added", false: "refused"}[ok], func(t *testing.T) {
			w, c, _ := bound(t)
			tabletBrowser := w.second("alice")
			opened := w.asks(tabletBrowser, aliceTablet, "tablet", "Firefox", "Asia/Bangkok").opened()
			told := proto.LoginDone{Type: "login.done", ID: opened.ID, OK: ok}

			// The tablet connects and asks where it stands, the request ends,
			// and only then does the service read the tablet's acct.
			tablet, _ := signal(t, w.url, aliceTablet, nil)
			if got := w.me(tabletBrowser, aliceTablet, "").state(); got.Kind != "pending" {
				t.Fatalf("state %+v", got)
			}
			w.ends(c, aliceTablet, opened.ID, 3, ok)
			still(t, tablet)
			send(t, tablet, proto.AcctHello{Type: "acct"})
			expect(t, tablet, told)
			still(t, tablet)

			// A page that opens another connection may have read nothing of
			// the one before, so that one is told too; another device is not.
			next := w.reads(aliceTablet, "")
			expect(t, next, told)
			still(t, next)
			still(t, w.reads(carol, ""))

			// One millisecond before the deadline it is still told; at the
			// deadline it is not.
			w.clock.Store(opened.Deadline - 1)
			expect(t, w.reads(aliceTablet, ""), told)
			w.clock.Store(opened.Deadline)
			still(t, w.reads(aliceTablet, ""))
		})
	}
}

func TestARefusalToldToAConnectionThatIsGoneIsToldToTheNext(t *testing.T) {
	w, c, _ := bound(t)
	tabletBrowser := w.second("alice")
	// The tablet's page was reloaded, or its network went away, and the
	// service has not noticed: the refusal goes to a connection nobody reads.
	w.reads(aliceTablet, "")
	opened := w.asks(tabletBrowser, aliceTablet, "tablet", "Firefox", "Asia/Bangkok").opened()
	w.ends(c, aliceTablet, opened.ID, 0, false)
	expect(t, w.reads(aliceTablet, ""), proto.LoginDone{Type: "login.done", ID: opened.ID, OK: false})
}

func TestWhatForgetsTheEndOfALoginRequest(t *testing.T) {
	w, c, _ := bound(t)
	tabletBrowser, sixBrowser := w.second("alice"), w.second("alice")
	// A device that asks again is not told of the request before.
	refused := w.asks(tabletBrowser, aliceTablet, "d", "b", "z").opened()
	w.ends(c, aliceTablet, refused.ID, 0, false)
	again := w.asks(tabletBrowser, aliceTablet, "d", "b", "z").opened()
	still(t, w.reads(aliceTablet, ""))
	// A device that is in the person's log and says so has adopted the
	// person: it is sent the log and nothing of its request.
	w.ends(c, aliceTablet, again.ID, 3, true)
	tablet := w.reads(aliceTablet, alice.ID())
	gets(t, tablet, w.store.copies[alice.ID()]...)
	still(t, tablet)
	// The end of a request is kept until its deadline and not longer, also
	// when the device that asked never comes back.
	w.clock.Store(again.Deadline - 1)
	six := w.asks(sixBrowser, key(6), "d", "b", "z").opened()
	w.ends(c, key(6), six.ID, 0, false)
	if len(w.a.ended) != 2 {
		t.Fatalf("ended %v", w.a.ended)
	}
	w.clock.Store(again.Deadline)
	six = w.asks(sixBrowser, key(6), "d", "b", "z").opened()
	w.ends(c, key(6), six.ID, 0, false)
	if len(w.a.ended) != 1 || w.a.ended[key(6).ID()].done.ID != six.ID {
		t.Fatalf("ended %v", w.a.ended)
	}
}

func TestALoginRequestEndsWhenTheLogHoldsTheDevice(t *testing.T) {
	w, c, account := bound(t)
	tabletBrowser := w.second("alice")
	tablet := w.reads(aliceTablet, "")
	node := w.reads(aliceNode, alice.ID())
	gets(t, node, aliceLog[:2]...)
	opened := w.asks(tabletBrowser, aliceTablet, "tablet", "Firefox", "Asia/Bangkok").opened()
	expect(t, node, proto.LoginAsk{Type: "login", ID: opened.ID, User: alice.ID(), Key: aliceTablet.ID(), Device: "tablet", Browser: "Firefox", Zone: "Asia/Bangkok", At: t0.UnixMilli()})
	// An entry that adds another device ends nothing.
	other := entry(alice, alice.ID(), 3, "add", carol.ID(), "browser")
	w.mustAppend(other)
	gets(t, node, other)
	still(t, tablet)
	// A device of the person adds the tablet: the tablet is told, once.
	add := entry(aliceNode, alice.ID(), 4, "add", aliceTablet.ID(), "browser")
	send(t, node, proto.Devlog{Type: "devlog", User: alice.ID(), Entries: []proto.Envelope{add}})
	expect(t, tablet, proto.LoginDone{Type: "login.done", ID: opened.ID, OK: true})
	if got := w.me(tabletBrowser, aliceTablet, "").state(); got.Kind != "in" || len(got.Entries) != 4 || len(w.a.logins) != 0 {
		t.Fatalf("state %+v, logins %v", got, w.a.logins)
	}
	w.mustAppend(entry(alice, alice.ID(), 5, "add", key(5).ID(), "node"))
	still(t, tablet)
	w.denies(c, alice, opened.ID).refused(errNoRequest)

	// A bind ends a request the same way; a device that reads no account
	// frames is told nothing.
	sixBrowser, sevenBrowser := w.second("alice"), w.second("alice")
	silent, _ := signal(t, w.url, key(6), nil)
	asked := w.asks(sixBrowser, key(6), "d", "b", "z").opened()
	grown := append(append([]proto.Envelope{}, w.store.copies[alice.ID()]...), entry(alice, alice.ID(), 6, "add", key(6).ID(), "browser"))
	w.bind(c, alice, account, alice.ID(), false, grown).state()
	still(t, silent)
	seven := w.reads(key(7), "")
	asked = w.asks(sevenBrowser, key(7), "d", "b", "z").opened()
	w.bind(c, alice, account, alice.ID(), false, append(grown[:6:6], entry(alice, alice.ID(), 7, "add", key(7).ID(), "browser"))).state()
	expect(t, seven, proto.LoginDone{Type: "login.done", ID: asked.ID, OK: true})
	if len(w.a.logins) != 0 {
		t.Fatalf("logins %v", w.a.logins)
	}
}

func TestLookupFindsThePersonOfALogin(t *testing.T) {
	w, c, account := bound(t)
	// Alice has Google and GitHub; her log holds two browsers and a node.
	redirected(t, w.get(c, "/auth/github/callback?code=alice&state="+w.begin(c, "github", "?link=1")), signedIn)
	log := append(append([]proto.Envelope{}, aliceLog...), entry(alice, alice.ID(), 4, "add", carol.ID(), "browser"), entry(alice, alice.ID(), 5, "add", key(5).ID(), "browser"), entry(alice, alice.ID(), 6, "revoke", key(5).ID(), ""))
	w.bind(c, alice, account, alice.ID(), false, log).state()
	bob := browser()
	w.signIn(bob, "github", "bob")
	lookup := func(who *http.Client, body string) reply {
		t.Helper()
		return w.post(who, "/api/lookup", []byte(body))
	}
	found := func(r reply) proto.AcctPerson {
		t.Helper()
		var person proto.AcctPerson
		if err := proto.Decode([]byte(r.said), &person); err != nil || r.status != http.StatusOK {
			t.Fatalf("answer %d %s, %v", r.status, r.said, err)
		}
		return person
	}
	// GitHub: the login without regard to case, answered as GitHub spells it.
	// The devices are the valid browsers, the one last connected first.
	want := proto.AcctPerson{User: alice.ID(), Devs: []string{alice.ID(), aliceTablet.ID(), carol.ID()}, Name: "Alice A", Provider: "github", Handle: "Alice-Dev", Avatar: "/api/avatar/" + account}
	if got := found(lookup(bob, `{"provider":"github","handle":"alice-dev"}`)); !reflect.DeepEqual(got, want) {
		t.Fatalf("found %+v", got)
	}
	w.store.saw(map[string]int64{aliceTablet.ID(): 7, carol.ID(): 9, aliceNode.ID(): 11, key(5).ID(): 13})
	want.Devs = []string{carol.ID(), aliceTablet.ID(), alice.ID()}
	if got := found(lookup(bob, `{"provider":"github","handle":"ALICE-DEV"}`)); !reflect.DeepEqual(got, want) {
		t.Fatalf("found %+v", got)
	}
	// Google: the address, which is not answered; the asker typed it.
	want.Provider, want.Handle = "google", ""
	if got := lookup(bob, `{"provider":"google","handle":"alice@example.com"}`); !reflect.DeepEqual(found(got), want) || strings.Contains(got.said, "handle") {
		t.Fatalf("found %s", got.said)
	}
	// 404: no identity has the login, a part of one is no login, and Bob's
	// account is bound to nobody.
	for _, body := range []string{
		`{"provider":"github","handle":"alice"}`,
		`{"provider":"github","handle":"alice@example.com"}`,
		`{"provider":"google","handle":"Alice-Dev"}`,
		`{"provider":"gitlab","handle":"Alice-Dev"}`,
		`{"provider":"github","handle":""}`,
		`{"provider":"github","handle":"bob"}`,
	} {
		lookup(c, body).refused(errNobody)
	}
	// 400: a body that does not read, and one over 64 KiB. 401: no session.
	for _, body := range []string{``, `{"provider":"github"}`, `{"provider":"github","handle":7}`, `[]`, strings.Repeat(" ", 64<<10) + `{"provider":"github","handle":"alice-dev"}`} {
		lookup(bob, body).refused(errBadRequest)
	}
	found(lookup(bob, strings.Repeat(" ", 64<<10-len(`{"provider":"github","handle":"alice-dev"}`))+`{"provider":"github","handle":"alice-dev"}`))
	lookup(browser(), `{"provider":"github","handle":"alice-dev"}`).refused(errUnauthorized)
	// A lookup is not signed: a session that is pinned to no device asks.
	if _, hash := w.sessionOf(bob); w.store.sessions[hash].device != "" {
		t.Fatal("a lookup pinned the session")
	}
	for _, method := range []string{"Session", "Find", "Bound", "Copy", "LastSeen", "Account"} {
		w.fails(method, errors.New("boom"))
		lookup(bob, `{"provider":"github","handle":"alice-dev"}`).refused(errInternal)
		w.fails(method, nil)
	}
}

func TestAvatarAnswersTheStoredImage(t *testing.T) {
	w := newAcctWorld(t)
	c, bob := browser(), browser()
	account := w.signIn(c, "google", "alice")
	bobs := w.signIn(bob, "google", "bob")
	// Any signed-in browser reads the image of an account, with its own type.
	resp, said := w.do(bob, http.MethodGet, "/api/avatar/"+account, nil)
	if resp.StatusCode != 200 || said != string(pngImage) || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("avatar %d %q %v", resp.StatusCode, said, resp.Header)
	}
	w.signIn(c, "github", "alice")
	github := w.store.identity("github", "4242").account
	if resp, said := w.do(bob, http.MethodGet, "/api/avatar/"+github, nil); said != string(jpegImage) || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("avatar %d %q", resp.StatusCode, said)
	}
	answered := func(who *http.Client, id string) reply {
		t.Helper()
		resp, said := w.do(who, http.MethodGet, "/api/avatar/"+id, nil)
		return reply{t, resp.StatusCode, said, resp.Header}
	}
	// 404: an account without an image, and no such account. 401: no session.
	answered(c, bobs).refused(errNoImage)
	answered(c, string(proto.NewNonce())).refused(errNoImage)
	answered(browser(), account).refused(errUnauthorized)
	for _, method := range []string{"Session", "Avatar"} {
		w.fails(method, errors.New("boom"))
		answered(bob, account).refused(errInternal)
		w.fails(method, nil)
	}
}

func TestACallbackThatFailsAfterItsStateIsLogged(t *testing.T) {
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	log.SetFlags(0)
	defer log.SetFlags(log.LstdFlags)
	w := newAcctWorld(t)
	c := browser()
	callback := func(provider, code string, state string) {
		t.Helper()
		redirected(t, w.get(c, "/auth/"+provider+"/callback?code="+code+"&state="+state), failed)
	}
	// Before or at the state: nothing, anyone can make these.
	callback("google", "secret-code-1", "made-up")
	state := w.begin(c, "google", "")
	callback("github", "secret-code-2", state)
	if logged.Len() != 0 {
		t.Fatalf("logged %q", logged.String())
	}
	// After it: the provider, the step and the provider's status.
	callback("google", "secret-code-3", w.begin(c, "google", ""))
	w.idp.serve["/github/token"] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }
	callback("github", "secret-code-4", w.begin(c, "github", ""))
	delete(w.idp.serve, "/github/token")
	w.idp.serve["/github/user"] = func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "token-of-alice is no token", http.StatusForbidden)
	}
	callback("github", "alice", w.begin(c, "github", ""))
	w.idp.serve["/github/user"] = func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"login":"nobody"}`)) }
	callback("github", "alice", w.begin(c, "github", ""))
	delete(w.idp.serve, "/github/user")
	w.a.providers[0].TokenURL = "://none"
	callback("google", "alice", w.begin(c, "google", ""))
	w.fails("SignIn", errors.New("secret-store-detail"))
	callback("github", "alice", w.begin(c, "github", ""))
	want := []string{
		"accounts: sign-in at google failed at the token exchange, provider status 400",
		"accounts: sign-in at github failed at the token exchange, provider status 503",
		"accounts: sign-in at github failed at the profile read, provider status 403",
		"accounts: sign-in at github failed at the profile read, provider status 200",
		"accounts: sign-in at google failed at the token exchange, provider status 0",
		"accounts: sign-in at github failed at the store write, provider status 0",
		"",
	}
	if got := strings.Split(logged.String(), "\n"); !reflect.DeepEqual(got, want) {
		t.Fatalf("logged\n%s", logged.String())
	}
	for _, secret := range []string{"secret", "token-of", "alice", "code"} {
		if strings.Contains(logged.String(), secret) {
			t.Fatalf("the log has %q", secret)
		}
	}
	// What a failure wraps stays readable for the service's own use.
	err := failure{"profile read", 403, errAnswer}
	if got, _ := json.Marshal(err.Error()); string(got) != `"profile read: accounts: the provider's answer is not what a sign-in needs"` || !errors.Is(err, errAnswer) {
		t.Fatalf("failure reads %s", got)
	}
}
