package rendezvous

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestSessionLivesThirtyDaysAsItsHash(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	account := w.signIn(c, "google", "alice")
	cookie, hash := w.sessionOf(c)
	// The store holds the SHA-256 of the cookie's 32 bytes and nothing else of it.
	if s := w.store.sessions[hash]; len(w.store.sessions) != 1 || s == nil || s.account != account || len(hash) != 32 {
		t.Fatalf("sessions %+v for cookie %q", w.store.sessions, cookie.Value)
	}
	w.clock.Store(t0.Add(30*24*time.Hour - time.Millisecond).UnixMilli())
	w.me(c, alice, "").state()
	w.clock.Store(t0.Add(30 * 24 * time.Hour).UnixMilli())
	w.me(c, alice, "").refused(errUnauthorized)
	w.clock.Store(t0.UnixMilli())

	// A cookie that is no session's, and one that is no base64url.
	at, _ := url.Parse(w.url)
	for _, value := range []string{"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", cookie.Value + "!", ""} {
		other := browser()
		other.Jar.SetCookies(at, []*http.Cookie{{Name: "solodawn", Value: value, Path: "/"}})
		w.me(other, alice, "").refused(errUnauthorized)
	}
	if r := w.carrying(browser()); sessionHash(r) != nil {
		t.Fatal("a request without the cookie has a session")
	}

	// Signing in again deletes the session the browser carried.
	w.signIn(c, "google", "alice")
	if _, again := w.sessionOf(c); len(w.store.sessions) != 1 || again == hash || w.store.sessions[again] == nil {
		t.Fatalf("sessions %+v", w.store.sessions)
	}
}

func TestLogout(t *testing.T) {
	w := newAcctWorld(t)
	c, other := browser(), browser()
	w.signIn(c, "google", "alice")
	w.signIn(other, "google", "alice")
	out := w.post(c, "/auth/logout", nil)
	cleared := (&http.Response{Header: out.header}).Cookies()
	if out.status != http.StatusNoContent || out.said != "" || len(cleared) != 1 || cleared[0].Name != "solodawn" || cleared[0].Value != "" || cleared[0].MaxAge != -1 || cleared[0].Path != "/" || cleared[0].Secure {
		t.Fatalf("logout %d %q %+v", out.status, out.said, cleared)
	}
	if _, kept := w.sessionOf(other); len(w.store.sessions) != 1 || w.store.sessions[kept] == nil {
		t.Fatalf("sessions %+v", w.store.sessions)
	}
	if cookie, _ := w.sessionOf(c); cookie != nil {
		t.Fatalf("the browser kept %+v", cookie)
	}
	w.me(c, alice, "").refused(errUnauthorized)
	w.me(other, alice, "").state()
	// Also without a session.
	if out := w.post(browser(), "/auth/logout", nil); out.status != http.StatusNoContent || len(w.store.sessions) != 1 {
		t.Fatalf("logout without a session: %d", out.status)
	}
}

func TestLinkAddsAProvider(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	account := w.signIn(c, "google", "alice")
	_, hash := w.sessionOf(c)
	state := w.begin(c, "github", "?link=1")
	if s := w.a.states[state]; s != (signin{"github", account}) {
		t.Fatalf("remembered %+v", s)
	}
	resp := w.get(c, "/auth/github/callback?code=alice&state="+state)
	// A link keeps the session, and the account's name and image.
	if redirected(t, resp, "/#/onboarding"); len(resp.Cookies()) != 0 || len(w.store.sessions) != 1 || w.store.sessions[hash] == nil {
		t.Fatalf("cookies %v, sessions %v", resp.Cookies(), w.store.sessions)
	}
	want := proto.Account{ID: proto.ID(account), Name: "Alice A", Logins: []proto.AccountLogin{{Provider: "google", Handle: "alice@example.com"}, {Provider: "github", Handle: "Alice-Dev"}}, Avatar: "/api/avatar/" + account}
	if got := w.me(c, alice, "").state().Account; !reflect.DeepEqual(got, want) || string(w.store.accounts[account].avatar) != string(pngImage) || len(w.store.accounts) != 1 {
		t.Fatalf("account %+v", got)
	}
	// Any other value of link is a sign-in.
	for _, query := range []string{"", "?link=0", "?link=true", "?link="} {
		if s := w.a.states[w.begin(c, "github", query)]; s != (signin{provider: "github"}) {
			t.Fatalf("%q remembered %+v", query, s)
		}
	}

	// The account has an identity of each provider now: another is refused.
	for provider, code := range map[string]string{"github": "bob", "google": "bob"} {
		if err := w.finish(c, provider, "?code="+code+"&state="+w.begin(c, provider, "?link=1")); !errors.Is(err, errRefused) {
			t.Fatalf("%s: %v", provider, err)
		}
	}
	if len(w.store.identities) != 2 || len(w.store.accounts) != 1 || w.store.accounts[account].name != "Alice A" {
		t.Fatalf("identities %+v", w.store.identities)
	}
}

func TestLinkNeedsTheSessionThatStartedIt(t *testing.T) {
	w := newAcctWorld(t)
	// Without a live session a link fails where it starts.
	resp := w.get(browser(), "/auth/github/start?link=1")
	if redirected(t, resp, "/?auth=failed#/onboarding"); len(resp.Cookies()) != 0 || len(w.a.states) != 0 {
		t.Fatalf("cookies %v, remembered %v", resp.Cookies(), w.a.states)
	}
	w.store.fail["Session"] = errors.New("boom")
	redirected(t, w.get(browser(), "/auth/github/start?link=1"), failed)
	delete(w.store.fail, "Session")

	// The callback of a link is taken only under a live session of the account.
	c := browser()
	w.signIn(c, "google", "alice")
	state := w.begin(c, "github", "?link=1")
	w.post(c, "/auth/logout", nil)
	w.idp.requests()
	if err := w.finish(c, "github", "?code=alice&state="+state); !errors.Is(err, errState) {
		t.Fatal(err)
	}
	// Bob's session in the browser that started the link for Alice's account.
	w.signIn(c, "google", "alice")
	state = w.begin(c, "github", "?link=1")
	bob := browser()
	w.signIn(bob, "google", "bob")
	bobs, _ := w.sessionOf(bob)
	at, _ := url.Parse(w.url)
	c.Jar.SetCookies(at, []*http.Cookie{bobs})
	w.idp.requests()
	if err := w.finish(c, "github", "?code=alice&state="+state); !errors.Is(err, errState) {
		t.Fatal(err)
	}
	if len(w.idp.requests()) != 0 || w.store.identity("github", "4242") != nil || len(w.a.states) != 0 {
		t.Fatal("a refused link asked the provider, or kept its state")
	}
}

func TestLinkMovesAnIdentityOnlyFromAnAccountOfNobody(t *testing.T) {
	w := newAcctWorld(t)
	c, bob := browser(), browser()
	account := w.signIn(c, "google", "alice")
	bobs := w.signIn(bob, "github", "bob")
	link := func() error {
		t.Helper()
		return w.finish(c, "github", "?code=bob&state="+w.begin(c, "github", "?link=1"))
	}
	// Bob's account is bound to a person: his identity stays where it is.
	w.bind(bob, carol, bobs, carol.ID(), false, carolLog).state()
	if err := link(); !errors.Is(err, errRefused) || w.store.identity("github", "77").account != bobs || len(w.store.identitiesOf(account)) != 1 {
		t.Fatalf("link: %v; identities %+v", err, w.store.identities)
	}
	w.me(bob, carol, "").state()

	// Bound to nobody, it moves; the account it leaves empty goes with its sessions.
	delete(w.store.bound, bobs)
	if err := link(); err != nil {
		t.Fatal(err)
	}
	if w.store.identity("github", "77").account != account || w.store.accounts[bobs] != nil || len(w.store.sessions) != 1 {
		t.Fatalf("identities %+v, accounts %v, sessions %v", w.store.identities, w.store.accounts, w.store.sessions)
	}
	w.me(bob, carol, "").refused(errUnauthorized)
	logins := []proto.AccountLogin{{Provider: "google", Handle: "alice@example.com"}, {Provider: "github", Handle: "bob"}}
	if got := w.me(c, alice, "").state().Account; !reflect.DeepEqual(got.Logins, logins) || got.Name != "Alice A" {
		t.Fatalf("account %+v", got)
	}
}

func TestAGitHubLoginIsHeldByOneIdentity(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	w.signIn(c, "github", "bob")
	// GitHub gave the login to another user, who signs in.
	w.idp.set(func() { w.idp.people["github rob"] = `{"id":78,"login":"BOB","name":"Rob"}` })
	w.signIn(browser(), "github", "rob")
	if got := w.me(c, alice, "").state().Account.Logins; !reflect.DeepEqual(got, []proto.AccountLogin{{Provider: "github", Handle: ""}}) {
		t.Fatalf("logins %+v", got)
	}
	// The handle is what the provider said last.
	w.idp.set(func() { w.idp.people["github bob"] = `{"id":77,"login":"bobby","name":"Bob B"}` })
	w.signIn(c, "github", "bob")
	if got := w.me(c, alice, "").state().Account.Logins; !reflect.DeepEqual(got, []proto.AccountLogin{{Provider: "github", Handle: "bobby"}}) {
		t.Fatalf("logins %+v", got)
	}
}

// turnEntries is how many relay entries a ready frame or an answer to ice has.
// With accounts both say acct.
func turnEntries(t *testing.T, frame proto.ICEConfig) int {
	t.Helper()
	if !frame.Acct || frame.PTY || !frame.Hosts || len(frame.ICE) == 0 || !reflect.DeepEqual(frame.ICE[0], proto.ICEServer{URLs: []string{"stun:rv.example:3478"}}) {
		t.Fatalf("frame %+v", frame)
	}
	for _, server := range frame.ICE[1:] {
		if server.Username == "" || server.Credential == "" || !reflect.DeepEqual(server.URLs, []string{"turn:rv.example:3478?transport=udp"}) {
			t.Fatalf("frame %+v", frame)
		}
	}
	return len(frame.ICE) - 1
}

func TestRelayCredentialsGoToThoseSignedInOrBound(t *testing.T) {
	w, c, account := bound(t)
	w.serve(&relay{stun: "stun:rv.example:3478", urls: []string{"turn:rv.example:3478?transport=udp"}, secret: "secret", accounts: w.a})
	at, _ := url.Parse(w.url)
	// connect opens the connection of a device, with the cookies of a browser
	// when it is given one. It returns how many relay entries the ready frame
	// has, and how to ask for the ICE servers again.
	connect := func(k identity.Key, session *http.Client) (int, func() int) {
		t.Helper()
		var cookies []*http.Cookie
		if session != nil {
			cookies = session.Jar.Cookies(at)
		}
		conn, ready := signal(t, w.url, k, cookies)
		return turnEntries(t, ready), func() int {
			t.Helper()
			send(t, conn, proto.RVFrame{Type: "ice"})
			return turnEntries(t, iceFrame(t, conn, "ice"))
		}
	}
	// A device of nobody without a session; a node of a bound person, which
	// has no cookie; and the browser of somebody who signed in and whose
	// device is in no log.
	stranger, askStranger := connect(carol, nil)
	node, askNode := connect(aliceNode, nil)
	bob := browser()
	w.signIn(bob, "google", "bob")
	signedIn, askSignedIn := connect(key(7), bob)
	if stranger != 0 || node != 1 || signedIn != 1 {
		t.Fatalf("ready: %d, %d and %d relay entries", stranger, node, signedIn)
	}
	if a, b, c := askStranger(), askNode(), askSignedIn(); a != 0 || b != 1 || c != 1 {
		t.Fatalf("ice: %d, %d and %d relay entries", a, b, c)
	}

	// It is judged when the frame is built: the node leaves Alice's log and
	// the stranger's device enters it; Bob signs out.
	log := append(append([]proto.Envelope{}, aliceLog[:2]...), entry(alice, alice.ID(), 3, "revoke", aliceNode.ID(), ""), entry(alice, alice.ID(), 4, "add", carol.ID(), "browser"))
	w.bind(c, alice, account, alice.ID(), false, log).state()
	w.post(bob, "/auth/logout", nil)
	if a, b, c := askStranger(), askNode(), askSignedIn(); a != 1 || b != 0 || c != 0 {
		t.Fatalf("ice afterwards: %d, %d and %d relay entries", a, b, c)
	}

	// A session that has ended is none; a device of a bound person needs none.
	w.signIn(bob, "google", "bob")
	again, askAgain := connect(key(7), bob)
	w.clock.Store(t0.Add(30 * 24 * time.Hour).UnixMilli())
	if a, b := askAgain(), askStranger(); again != 1 || a != 0 || b != 1 {
		t.Fatalf("after 30 days: %d, then %d and %d relay entries", again, a, b)
	}
	w.clock.Store(t0.UnixMilli())
	// A store that fails gives nobody the relay.
	w.store.fail["Session"] = errors.New("boom")
	if a, b := askAgain(), askStranger(); a != 0 || b != 1 {
		t.Fatalf("without sessions: %d and %d relay entries", a, b)
	}
	w.store.fail["Owners"] = errors.New("boom")
	if a := askStranger(); a != 0 {
		t.Fatalf("without owners: %d relay entries", a)
	}
}

func TestRelayTerminalMark(t *testing.T) {
	// A service started with --relay-terminal says pty in ready and in every
	// answer to ice; login holds the frame of one that was not to no pty.
	for _, o := range []Options{{RelayTerminal: true}, {}} {
		l := listenLocal(t)
		go o.serve(fstest.MapFS{}, l, nil)
		conn, ready := signal(t, "http://"+l.Addr().String(), key(1), nil)
		send(t, conn, proto.RVFrame{Type: "ice"})
		want := proto.ICEConfig{Type: "ready", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true, PTY: o.RelayTerminal}
		if answer := iceFrame(t, conn, "ice"); !reflect.DeepEqual(ready, want) || answer.PTY != o.RelayTerminal || answer.Acct {
			t.Fatalf("%+v: ready %+v, ice %+v", o, ready, answer)
		}
	}
	// So does one with a relay.
	for _, on := range []bool{true, false} {
		r, s, err := Options{Domain: "localhost", TurnDomain: "turn.localhost", RelayTerminal: on}.start(udpLocal(t), listenLocal(t), 443)
		if err != nil {
			t.Fatal(err)
		}
		if frame := r.ice("ready", "device", nil); frame.PTY != on || frame.Acct || len(frame.ICE) != 2 {
			t.Fatalf("relay terminal %v: %+v", on, frame)
		}
		s.Close()
	}
}

func TestOptionsTurnAccountsOn(t *testing.T) {
	dir := t.TempDir()
	oauth, db := filepath.Join(dir, "oauth.json"), filepath.Join(dir, "accounts.db")
	var opened []string
	store := newMemStore()
	open := func(file string) (AccountStore, error) {
		opened = append(opened, file)
		return store, nil
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(oauth, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Off: no flags, a missing file, a file in which no provider is on. The
	// database is not opened, so no file is made.
	o := Options{Accounts: db, OAuth: oauth}
	for _, off := range []Options{{}, o} {
		if a, err := off.accounts(open); a != nil || err != nil {
			t.Fatalf("%+v: %v, %v", off, a, err)
		}
	}
	write(`{"google":{"client_id":"only an id","client_secret":""},"github":{"client_id":"","client_secret":""}}`)
	if a, err := o.accounts(open); a != nil || err != nil || opened != nil {
		t.Fatalf("no provider on: %v, %v, opened %v", a, err, opened)
	}
	// On: the database of --accounts is opened. The origin is https and the
	// domain, and without a domain it is read from each request.
	write(`{"github":{"client_id":"id","client_secret":"secret"}}`)
	a, err := o.accounts(open)
	if err != nil || a.store != store || !reflect.DeepEqual(opened, []string{db}) || a.origin != "" || len(a.providers) != 1 || a.providers[0].name != "github" {
		t.Fatalf("on: %+v, %v, opened %v", a, err, opened)
	}
	if a.life != 10*time.Minute || a.now().Sub(time.Now()).Abs() > time.Minute || a.client.Timeout != 5*time.Second {
		t.Fatalf("on: %+v", a)
	}
	o.Domain = "Rv.Example."
	if a, err := o.accounts(open); err != nil || a.origin != "https://rv.example" {
		t.Fatalf("origin: %+v, %v", a, err)
	}
	// A database that does not open, and a file that does not read, are errors.
	failing := func(string) (AccountStore, error) { return nil, errors.New("no database") }
	if a, err := o.accounts(failing); a != nil || err == nil || err.Error() != "no database" {
		t.Fatalf("a failing database: %v, %v", a, err)
	}
	if err := (Options{Accounts: db, OAuth: oauth, Listen: "bad"}).Serve(fstest.MapFS{}, failing); err == nil || err.Error() != "no database" {
		t.Fatalf("Serve: %v", err)
	}
	write(`{"github":`)
	if a, err := o.accounts(open); a != nil || err == nil {
		t.Fatalf("a file that does not read: %v, %v", a, err)
	}
	// One flag without the other is refused.
	for _, half := range []Options{{Accounts: db}, {OAuth: oauth}} {
		if err := half.Serve(fstest.MapFS{}, open); err == nil || err.Error() != "--accounts and --oauth must be supplied together" {
			t.Fatalf("%+v: %v", half, err)
		}
	}
	if _, err := os.Stat(db); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the database file: %v", err)
	}
}

func TestStandaloneServesAccounts(t *testing.T) {
	w := newAcctWorld(t)
	providers := func(c *http.Client, address string) {
		t.Helper()
		resp, err := c.Get(address + "/auth/providers")
		if err != nil {
			t.Fatal(err)
		}
		said, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || string(said) != `{"providers":["google","github"]}`+"\n" {
			t.Fatalf("%s: %d %s", address, resp.StatusCode, said)
		}
	}
	// With --listen alone, over plain HTTP.
	l := listenLocal(t)
	go Options{}.serve(fstest.MapFS{}, l, w.a)
	providers(http.DefaultClient, "http://"+l.Addr().String())
	if _, ready := signal(t, "http://"+l.Addr().String(), key(1), nil); !ready.Acct || ready.PTY {
		t.Fatalf("ready %+v", ready)
	}
	// With a domain, over TLS, beside STUN.
	o, roots := testCert(t)
	l = listenLocal(t)
	done := make(chan error, 1)
	go func() { done <- o.serveICE(fstest.MapFS{}, l, w.a) }()
	tr := &http.Transport{TLSClientConfig: &tls.Config{ServerName: o.Domain, RootCAs: roots}}
	providers(&http.Client{Transport: tr, Timeout: 5 * time.Second}, "https://"+l.Addr().String())
	tr.CloseIdleConnections()
	l.Close()
	if err := <-done; !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
}
