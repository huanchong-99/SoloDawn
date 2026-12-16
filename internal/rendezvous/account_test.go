package rendezvous

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// t0 is the service's clock in the tests of the account service.
var t0 = time.UnixMilli(1763600000000)

var (
	pngImage  = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{7}, 24)...)
	jpegImage = append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte{9}, 24)...)
)

// standIn is a sign-in provider for tests. It answers in the shapes of
// Google and GitHub under /google/ and /github/: a token for the code of a
// person it knows, and what it says of that person for the token. It also
// serves images. serve replaces the answer at a path.
type standIn struct {
	url    string
	mu     sync.Mutex
	people map[string]string // what the user address says, by "provider code"
	images map[string][]byte // by request URI
	serve  map[string]http.HandlerFunc
	asked  []string // what was asked of it, in order
}

func newStandIn(t *testing.T) *standIn {
	s := &standIn{people: map[string]string{}, images: map[string][]byte{}, serve: map[string]http.HandlerFunc{}}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	s.url = srv.URL
	s.people["google alice"] = `{"sub":"g-alice","name":"Alice A","email":"Alice@Example.com","email_verified":true,"picture":"` + s.url + `/google/alice.png=s96-c"}`
	s.people["github alice"] = `{"id":4242,"login":"Alice-Dev","name":null,"avatar_url":"` + s.url + `/github/alice?v=4"}`
	s.people["google bob"] = `{"sub":"g-bob","name":"Bob","email":"bob@example.com","email_verified":false,"picture":""}`
	s.people["github bob"] = `{"id":77,"login":"bob","name":"Bob B","avatar_url":""}`
	s.images["/google/alice.png=s64-c"] = pngImage
	s.images["/github/alice?s=64&v=4"] = jpegImage
	return s
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	s.mu.Lock()
	s.asked = append(s.asked, fmt.Sprintf("%s %s accept=%q type=%q auth=%q form=%s", r.Method, r.URL.RequestURI(), r.Header.Get("Accept"), r.Header.Get("Content-Type"), r.Header.Get("Authorization"), r.PostForm.Encode()))
	special, image := s.serve[r.URL.Path], s.images[r.URL.RequestURI()]
	provider, what, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	person, known := s.people[provider+" "+r.PostForm.Get("code")]
	said := s.people[provider+" "+strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer token-of-")]
	s.mu.Unlock()
	switch {
	case special != nil:
		special(w, r)
	case what == "token" && known && person != "":
		fmt.Fprintf(w, `{"access_token":"token-of-%s","token_type":"Bearer"}`, r.PostForm.Get("code"))
	case what == "token":
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
	case what == "user":
		io.WriteString(w, said)
	case image != nil:
		w.Write(image)
	default:
		http.NotFound(w, r)
	}
}

// requests returns what was asked of the stand-in since the last call.
func (s *standIn) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	asked := s.asked
	s.asked = nil
	return asked
}

func (s *standIn) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

// providers are the named providers, turned on and pointed at the stand-in.
func (s *standIn) providers(names ...string) []*provider {
	var on []*provider
	for _, p := range builtin {
		if strings.Contains(strings.Join(names, " "), p.name) {
			base := s.url + "/" + p.name
			on = append(on, p.with(providerConfig{ClientID: p.name + "-id", ClientSecret: p.name + "-secret", AuthURL: base + "/auth", TokenURL: base + "/token", UserURL: base + "/user"}))
		}
	}
	return on
}

// acctWorld is a rendezvous with accounts, its store, its clock and the
// provider its people sign in at.
type acctWorld struct {
	t     *testing.T
	store *memStore
	idp   *standIn
	a     *accounts
	url   string
	clock atomic.Int64 // Unix milliseconds
}

func newAcctWorld(t *testing.T) *acctWorld {
	t.Helper()
	w := &acctWorld{t: t, store: newMemStore(), idp: newStandIn(t)}
	w.clock.Store(t0.UnixMilli())
	w.a = newAccounts(w.store, w.idp.providers("google", "github"), "")
	w.a.now = w.now
	w.serve(&relay{accounts: w.a})
	return w
}

func (w *acctWorld) now() time.Time { return time.UnixMilli(w.clock.Load()) }

// restarted drops the copies the service keeps in memory, as a restart of
// the service does: the next use of one reads the store.
func (w *acctWorld) restarted() {
	w.a.writer.Lock()
	defer w.a.writer.Unlock()
	clear(w.a.copies)
}

// fails makes a method of the store fail, or with nil succeed again, for a
// service that has nothing of the store in memory.
func (w *acctWorld) fails(method string, err error) {
	w.store.fails(method, err)
	w.restarted()
}

// serve starts the service's handler with a relay and makes it the one the
// world's requests go to.
func (w *acctWorld) serve(r *relay) {
	srv := httptest.NewServer(handler(fstest.MapFS{"index.html": {Data: []byte("web client")}}, time.Second, r))
	w.t.Cleanup(srv.Close)
	w.url = srv.URL
}

// browser keeps cookies and follows no redirect.
func browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// do sends a request of a browser and returns the answer with its body read.
func (w *acctWorld) do(c *http.Client, method, address string, body []byte) (*http.Response, string) {
	w.t.Helper()
	if !strings.Contains(address, "://") {
		address = w.url + address
	}
	req, err := http.NewRequest(method, address, bytes.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	resp, err := c.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	said, err := io.ReadAll(resp.Body)
	if err != nil {
		w.t.Fatal(err)
	}
	return resp, string(said)
}

func (w *acctWorld) get(c *http.Client, address string) *http.Response {
	w.t.Helper()
	resp, _ := w.do(c, http.MethodGet, address, nil)
	return resp
}

// redirected holds that an answer sends the browser to an address.
func redirected(t *testing.T, resp *http.Response, to string) {
	t.Helper()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != to {
		t.Fatalf("answer %d to %q, want 302 to %q", resp.StatusCode, resp.Header.Get("Location"), to)
	}
}

// begin starts a sign-in and returns the state the browser was given.
func (w *acctWorld) begin(c *http.Client, provider, query string) string {
	w.t.Helper()
	resp := w.get(c, "/auth/"+provider+"/start"+query)
	to, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound || to.Query().Get("state") == "" {
		w.t.Fatalf("start answered %d to %q, %v", resp.StatusCode, resp.Header.Get("Location"), err)
	}
	return to.Query().Get("state")
}

// signIn signs a browser in at a provider as the person the stand-in knows
// by a code, and returns the account.
func (w *acctWorld) signIn(c *http.Client, provider, code string) string {
	w.t.Helper()
	state := w.begin(c, provider, "")
	redirected(w.t, w.get(c, "/auth/"+provider+"/callback?code="+code+"&state="+state), signedIn)
	_, account, err := w.a.session(w.carrying(c))
	if err != nil {
		w.t.Fatal(err)
	}
	return account
}

// carrying is a request with the cookies a browser would send to the service.
func (w *acctWorld) carrying(c *http.Client) *http.Request {
	r := httptest.NewRequest(http.MethodGet, w.url+"/auth/providers", nil)
	for _, cookie := range c.Jar.Cookies(r.URL) {
		r.AddCookie(cookie)
	}
	return r
}

// sessionOf is the cookie of a browser's session, and the hash it is stored under.
func (w *acctWorld) sessionOf(c *http.Client) (*http.Cookie, string) {
	w.t.Helper()
	at, _ := url.Parse(w.url)
	for _, cookie := range c.Jar.Cookies(at) {
		if cookie.Name == "solodawn" || cookie.Name == "__Host-solodawn" {
			secret, err := base64.RawURLEncoding.DecodeString(cookie.Value)
			if err != nil || len(secret) != 32 {
				w.t.Fatalf("session cookie %q: %d bytes, %v", cookie.Value, len(secret), err)
			}
			hash := sha256.Sum256(secret)
			return cookie, string(hash[:])
		}
	}
	return nil, ""
}

func sign(k identity.Key, payload any) proto.Envelope {
	p, _ := json.Marshal(payload) // a payload of the wire types always encodes
	return k.Sign(string(p))
}

func header(kind string, at time.Time) proto.AcctPayload {
	return proto.AcctPayload{Type: kind, Nonce: proto.NewNonce(), Timestamp: at.UnixMilli()}
}

// reply is the answer to a request of the account service.
type reply struct {
	t      *testing.T
	status int
	said   string
	header http.Header
}

// post sends a body to the service.
func (w *acctWorld) post(c *http.Client, path string, body []byte) reply {
	w.t.Helper()
	resp, said := w.do(c, http.MethodPost, path, body)
	return reply{w.t, resp.StatusCode, said, resp.Header}
}

// call sends a signed request.
func (w *acctWorld) call(c *http.Client, path string, k identity.Key, payload any, entries ...proto.Envelope) reply {
	w.t.Helper()
	body, _ := json.Marshal(proto.AcctRequest{Env: sign(k, payload), Entries: entries})
	return w.post(c, path, body)
}

// me asks where a device stands, as a device of user, or of nobody.
func (w *acctWorld) me(c *http.Client, k identity.Key, user string) reply {
	w.t.Helper()
	return w.call(c, "/api/me", k, proto.AcctMe{AcctPayload: header("acct.me", w.now()), User: user})
}

// bind binds an account to the person of a log, signed by a device.
func (w *acctWorld) bind(c *http.Client, k identity.Key, account, user string, replace bool, entries []proto.Envelope) reply {
	w.t.Helper()
	return w.call(c, "/api/bind", k, proto.AcctBind{AcctPayload: header("acct.bind", w.now()), Account: proto.ID(account), User: user, Replace: replace}, entries...)
}

// refused holds that the answer is the error body of a refusal.
func (r reply) refused(want refusal) {
	r.t.Helper()
	body, _ := json.Marshal(proto.AcctError{Err: proto.WireError{Code: want.code, Message: want.msg}})
	if r.status != want.status || r.said != string(body)+"\n" || r.header.Get("Content-Type") != "application/json" {
		r.t.Fatalf("answer %d %s, want %d %s", r.status, r.said, want.status, body)
	}
}

var errInternal = refusal{http.StatusInternalServerError, "internal", "The account service failed."}

// state reads the answer to acct.me or acct.bind, strictly.
func (r reply) state() proto.AcctState {
	r.t.Helper()
	var state proto.AcctState
	if err := proto.Decode([]byte(r.said), &state); err != nil || r.status != http.StatusOK || r.header.Get("Content-Type") != "application/json" {
		r.t.Fatalf("answer %d %s, %v", r.status, r.said, err)
	}
	return state
}

// entry is an entry of a person's device log, signed by one of their devices.
func entry(signer identity.Key, user string, version int, op, device, kind string) proto.Envelope {
	return sign(signer, proto.DeviceEntry{PayloadHeader: proto.PayloadHeader{Type: "device", Nonce: proto.NewNonce(), Timestamp: t0.UnixMilli()}, DeviceChange: proto.DeviceChange{User: user, Version: version, Op: op, Device: device, Kind: kind, Name: kind}})
}

// The people of these tests. Alice's browser is her first device; she has a
// node, which added her tablet. Carol has a browser.
var (
	alice, aliceNode, aliceTablet, carol = key(1), key(2), key(3), key(4)
	aliceLog                             = []proto.Envelope{
		entry(alice, alice.ID(), 1, "add", alice.ID(), "browser"),
		entry(alice, alice.ID(), 2, "add", aliceNode.ID(), "node"),
		entry(aliceNode, alice.ID(), 3, "add", aliceTablet.ID(), "browser"),
	}
	carolLog = []proto.Envelope{entry(carol, carol.ID(), 1, "add", carol.ID(), "browser")}
)

// bound is a world in which Alice signed in with Google on her browser and
// bound the account to the first two entries of her log.
func bound(t *testing.T) (*acctWorld, *http.Client, string) {
	t.Helper()
	w := newAcctWorld(t)
	c := browser()
	account := w.signIn(c, "google", "alice")
	w.bind(c, alice, account, alice.ID(), false, aliceLog[:2]).state()
	return w, c, account
}

func TestAccountsOffChangesNothing(t *testing.T) {
	url := fixture(t)
	for _, req := range []struct{ method, path string }{{"GET", "/auth/providers"}, {"GET", "/auth/google/start"}, {"GET", "/auth/google/callback"}, {"POST", "/auth/logout"}, {"POST", "/api/me"}, {"POST", "/api/bind"}} {
		r, _ := http.NewRequest(req.method, url+req.path, strings.NewReader("{}"))
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		said, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		// The answer of the file server, as before there were accounts.
		if resp.StatusCode != http.StatusNotFound || string(said) != "404 page not found\n" || len(resp.Cookies()) != 0 {
			t.Errorf("%s %s = %d %q", req.method, req.path, resp.StatusCode, said)
		}
	}
	// login holds the ready frame to the one without acct and pty.
	c := login(t, url, key(1))
	send(t, c, proto.RVFrame{Type: "ice"})
	expect(t, c, proto.ICEConfig{Type: "ice", ICE: []proto.ICEServer{}, TTL: 3600, Hosts: true})
}

func TestProvidersThatAreOn(t *testing.T) {
	w := newAcctWorld(t)
	resp, said := w.do(browser(), http.MethodGet, "/auth/providers", nil)
	if resp.StatusCode != 200 || said != `{"providers":["google","github"]}`+"\n" || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("providers = %d %s", resp.StatusCode, said)
	}
	w.a.providers = w.idp.providers("github")
	if _, said := w.do(browser(), http.MethodGet, "/auth/providers", nil); said != `{"providers":["github"]}`+"\n" {
		t.Fatalf("providers = %s", said)
	}
	// A provider that is not on, and any other name, is 404.
	for _, path := range []string{"/auth/google/start", "/auth/google/callback", "/auth/gitlab/start", "/auth/gitlab/callback?state=x"} {
		resp, said := w.do(browser(), http.MethodGet, path, nil)
		reply{t, resp.StatusCode, said, resp.Header}.refused(errProvider)
	}
	if len(w.a.states) != 0 {
		t.Fatalf("states = %v", w.a.states)
	}
}

func TestSignedRequestChecksInOrder(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	w.signIn(c, "google", "alice")
	good := proto.AcctMe{AcctPayload: header("acct.me", t0)}
	stale := proto.AcctMe{AcctPayload: header("acct.me", t0.Add(-2*time.Minute-time.Millisecond))}
	forged := func(payload any) proto.Envelope {
		env := sign(alice, payload)
		env.Signature = alice.Sign("another text").Signature
		return env
	}
	body := func(env proto.Envelope) []byte {
		b, _ := json.Marshal(proto.AcctRequest{Env: env})
		return b
	}
	pinned := func() string {
		_, hash := w.sessionOf(c)
		return w.store.sessions[hash].device
	}
	// 1 before 2: without a live session nothing of the body is read.
	w.post(browser(), "/api/me", []byte("no json")).refused(errUnauthorized)
	// 2: the body, the payload and its type.
	for name, raw := range map[string][]byte{
		"no JSON":                []byte("no json"),
		"no envelope":            []byte(`{}`),
		"a payload that is none": body(alice.Sign("no json")),
		"a payload without n":    body(alice.Sign(`{"t":"acct.me","ts":1763600000000}`)),
		"a ts that is no number": body(alice.Sign(`{"t":"acct.me","n":"dxR4rQv0JT1f4Gjp1hyqWg","ts":"now"}`)),
		"a user that is null":    body(alice.Sign(`{"t":"acct.me","n":"dxR4rQv0JT1f4Gjp1hyqWg","ts":1763600000000,"user":null}`)),
		// 2 before 3: the type is judged before the signature.
		"another type, forged": body(forged(proto.AcctMe{AcctPayload: header("acct.login", t0)})),
	} {
		t.Run(name, func(t *testing.T) {
			r := w.post(c, "/api/me", raw)
			r.t = t
			r.refused(errBadRequest)
		})
	}
	// 3 before 4: a forged request that is stale too.
	w.post(c, "/api/me", body(forged(stale))).refused(errBadSig)
	w.post(c, "/api/me", body(forged(good))).refused(errBadSig)
	if got := pinned(); got != "" {
		t.Fatalf("a refused request pinned the session to %q", got)
	}
	// 4 before 5: a stale request by a device the session is not pinned to.
	w.post(c, "/api/me", body(sign(alice, good))).state()
	w.post(c, "/api/me", body(sign(carol, stale))).refused(errStale)
	// 5: the session is pinned to the first device that signed under it.
	w.post(c, "/api/me", body(sign(carol, good))).refused(errPinned)
	w.post(c, "/api/me", body(sign(alice, good))).state()
	if got := pinned(); got != alice.ID() {
		t.Fatalf("pinned to %q", got)
	}
	if got := error(errPinned).Error(); got != "The session belongs to another device." {
		t.Fatalf("a refusal reads %q", got)
	}
	// A payload may hold what the service does not read.
	w.post(c, "/api/me", body(alice.Sign(`{"t":"acct.me","n":"dxR4rQv0JT1f4Gjp1hyqWg","ts":1763600000000,"to":"nobody","g":7,"more":null}`))).state()
}

func TestSignedRequestWindowAndSize(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	account := w.signIn(c, "google", "alice")
	for _, off := range []time.Duration{-2 * time.Minute, 0, 2 * time.Minute} {
		w.call(c, "/api/me", alice, proto.AcctMe{AcctPayload: header("acct.me", t0.Add(off))}).state()
	}
	for _, off := range []time.Duration{-2*time.Minute - time.Millisecond, 2*time.Minute + time.Millisecond, -25 * time.Hour, 25 * time.Hour} {
		w.call(c, "/api/me", alice, proto.AcctMe{AcctPayload: header("acct.me", t0.Add(off))}).refused(errStale)
	}
	// A body holds 64 KiB, and that of a bind 1 MiB: white space fills these.
	sized := func(payload any, size int) []byte {
		body, _ := json.Marshal(proto.AcctRequest{Env: sign(alice, payload), Entries: aliceLog[:1]})
		return append(bytes.Repeat([]byte(" "), size-len(body)), body...)
	}
	me := proto.AcctMe{AcctPayload: header("acct.me", t0)}
	bind := proto.AcctBind{AcctPayload: header("acct.bind", t0), Account: proto.ID(account), User: alice.ID()}
	w.post(c, "/api/me", sized(me, 64<<10)).state()
	w.post(c, "/api/me", sized(me, 64<<10+1)).refused(errBadRequest)
	w.post(c, "/api/bind", sized(bind, 64<<10+1)).state()
	w.post(c, "/api/bind", sized(bind, 1<<20)).state()
	w.post(c, "/api/bind", sized(bind, 1<<20+1)).refused(errBadRequest)
}

// second is another browser signed in to the account of the first one, whose
// session is pinned to no device yet.
func (w *acctWorld) second(code string) *http.Client {
	w.t.Helper()
	c := browser()
	w.signIn(c, "google", code)
	return c
}

func TestMeSaysWhereADeviceStands(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	account := w.signIn(c, "google", "alice")
	profile := proto.Account{ID: proto.ID(account), Name: "Alice A", Logins: []proto.AccountLogin{{Provider: "google", Handle: "alice@example.com"}}, Avatar: "/api/avatar/" + account}
	empty := proto.AcctState{Account: profile, Entries: []proto.Envelope{}, Devices: []proto.AcctDevice{}}
	check := func(got reply, kind string, want proto.AcctState) {
		t.Helper()
		want.Kind = kind
		if state := got.state(); !reflect.DeepEqual(state, want) {
			t.Fatalf("%s: state %+v, want %+v", kind, state, want)
		}
	}
	// The account is bound to nobody.
	check(w.me(c, alice, ""), "new", empty)
	check(w.me(c, alice, alice.ID()), "bind", empty)
	// Bob's account is bound to nobody too, and Alice's devices to hers.
	bob := browser()
	w.signIn(bob, "google", "bob")
	w.bind(c, alice, account, alice.ID(), false, aliceLog[:2]).state()
	w.me(bob, aliceNode, alice.ID()).refused(errOtherAccount)
	// The account is bound to Alice.
	in := empty
	in.User, in.Entries = alice.ID(), aliceLog[:2]
	in.Devices = []proto.AcctDevice{{Device: alice.ID()}, {Device: aliceNode.ID()}}
	check(w.me(c, alice, alice.ID()), "in", in)
	check(w.me(w.second("alice"), aliceNode, carol.ID()), "in", in) // a valid device, whatever it says
	check(w.me(w.second("alice"), aliceTablet, ""), "pending", in)
	check(w.me(w.second("alice"), aliceTablet, alice.ID()), "pending", in)
	check(w.me(w.second("alice"), carol, carol.ID()), "conflict", in)
}

func TestMeListsTheValidDevices(t *testing.T) {
	w, c, _ := bound(t)
	// The copy: Alice's browser, her node, the tablet, the node again under
	// another name, and the tablet removed.
	log := append(append([]proto.Envelope{}, aliceLog...),
		entry(alice, alice.ID(), 4, "add", aliceNode.ID(), "node"),
		entry(aliceNode, alice.ID(), 5, "revoke", aliceTablet.ID(), ""),
		entry(aliceNode, alice.ID(), 6, "add", carol.ID(), "browser"))
	w.bind(c, alice, string(w.me(c, alice, "").state().Account.ID), alice.ID(), false, log).state()
	// The node is connected; the store knows when three of them last were.
	conn, _ := signal(t, w.url, aliceNode, nil)
	still(t, conn)
	w.store.saw(map[string]int64{alice.ID(): 5, aliceNode.ID(): 6, aliceTablet.ID(): 7})
	want := []proto.AcctDevice{{Device: alice.ID(), Seen: 5}, {Device: aliceNode.ID(), Online: true, Seen: 6}, {Device: carol.ID()}}
	if got := w.me(c, alice, alice.ID()).state(); !reflect.DeepEqual(got.Devices, want) || !reflect.DeepEqual(got.Entries, log) {
		t.Fatalf("devices %+v, want %+v", got.Devices, want)
	}
	conn.CloseNow()
	eventually(t, func() bool { return !w.a.server.connected(aliceNode.ID()) })
}

// signal opens the signalling connection of a device, with the cookies of a
// browser when it is one, and returns its ready frame.
func signal(t *testing.T, url string, k identity.Key, cookies []*http.Cookie) (*websocket.Conn, proto.ICEConfig) {
	t.Helper()
	header := http.Header{}
	for _, cookie := range cookies {
		header.Add("Cookie", cookie.String())
	}
	c, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(url, "http")+"/rv", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	var challenge proto.Challenge
	if _, b, err := read(t, c); err != nil || json.Unmarshal(b, &challenge) != nil {
		t.Fatalf("first frame = %s, %v", b, err)
	}
	send(t, c, proto.Auth{Type: "auth", Key: k.ID(), Signature: k.SignChallenge(local, challenge.Nonce)})
	return c, iceFrame(t, c, "ready")
}

// iceFrame reads a ready frame or an answer to ice.
func iceFrame(t *testing.T, c *websocket.Conn, kind string) proto.ICEConfig {
	t.Helper()
	var frame proto.ICEConfig
	if _, b, err := read(t, c); err != nil || proto.Decode(b, &frame) != nil || frame.Type != kind {
		t.Fatalf("frame = %s, %v, want %s", b, err, kind)
	}
	return frame
}

// eventually waits for what another goroutine brings about.
func eventually(t *testing.T, came func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !came(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("waited 5 seconds in vain")
		}
	}
}

func TestBindStoresTheClaimAndTheLog(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	account := w.signIn(c, "google", "alice")
	// A new person: the browser wrote entry 1 for itself.
	req := proto.AcctBind{AcctPayload: header("acct.bind", t0), Account: proto.ID(account), User: alice.ID()}
	got := w.call(c, "/api/bind", alice, req, aliceLog[:1]...).state()
	if got.Kind != "in" || got.User != alice.ID() || !reflect.DeepEqual(got.Entries, aliceLog[:1]) || !reflect.DeepEqual(got.Devices, []proto.AcctDevice{{Device: alice.ID()}}) {
		t.Fatalf("state %+v", got)
	}
	claimed := func(by proto.AcctBind) {
		t.Helper()
		if w.store.bound[account] != alice.ID() || w.store.claims[account] != sign(alice, by) {
			t.Fatalf("bound to %q with claim %+v", w.store.bound[account], w.store.claims[account])
		}
	}
	stored := func(entries []proto.Envelope, valid ...string) {
		t.Helper()
		if !reflect.DeepEqual(w.store.copies[alice.ID()], entries) || !reflect.DeepEqual(w.store.valid[alice.ID()], valid) {
			t.Fatalf("copy of %d entries, valid %v; want %d, %v", len(w.store.copies[alice.ID()]), w.store.valid[alice.ID()], len(entries), valid)
		}
	}
	claimed(req)
	stored(aliceLog[:1], alice.ID())

	// The same person again: only what the copy lacks is appended, and the
	// claim is the request's.
	req.Nonce = proto.NewNonce()
	w.call(c, "/api/bind", alice, req, aliceLog[:1]...).state()
	claimed(req)
	stored(aliceLog[:1], alice.ID())
	w.bind(c, alice, account, alice.ID(), false, aliceLog).state()
	stored(aliceLog, alice.ID(), aliceNode.ID(), aliceTablet.ID())
	// replace is not read for the same person.
	removed := append(append([]proto.Envelope{}, aliceLog...), entry(alice, alice.ID(), 4, "revoke", aliceTablet.ID(), ""))
	req.Nonce, req.Replace = proto.NewNonce(), true
	w.call(c, "/api/bind", alice, req, removed...).state()
	claimed(req)
	stored(removed, alice.ID(), aliceNode.ID())

	// A log that the copy is not the beginning of changes nothing: one that
	// is shorter, and one that differs at a version the copy holds.
	forked := append(append([]proto.Envelope{}, aliceLog...), entry(alice, alice.ID(), 4, "add", carol.ID(), "browser"), entry(alice, alice.ID(), 5, "add", key(9).ID(), "node"))
	for _, entries := range [][]proto.Envelope{aliceLog, aliceLog[:1], forked} {
		w.bind(c, alice, account, alice.ID(), true, entries).refused(errForked)
		claimed(req)
		stored(removed, alice.ID(), aliceNode.ID())
	}
}

func TestBindIsRefused(t *testing.T) {
	w, c, account := bound(t)
	unchanged := func() {
		t.Helper()
		if len(w.store.bound) != 1 || w.store.bound[account] != alice.ID() || !reflect.DeepEqual(w.store.copies, map[string][]proto.Envelope{alice.ID(): aliceLog[:2]}) {
			t.Fatalf("bound %v, copies of %d people", w.store.bound, len(w.store.copies))
		}
	}
	// 403: the account is not the session's.
	w.bind(c, alice, string(proto.NewNonce()), alice.ID(), false, aliceLog[:2]).refused(errAccount)
	// 403: the entries are no log of the person in which the signer is valid.
	bad := append([]proto.Envelope{}, aliceLog...)
	bad[1].Signature = bad[2].Signature
	revoked := append(append([]proto.Envelope{}, aliceLog[:2]...), entry(aliceNode, alice.ID(), 3, "revoke", alice.ID(), ""))
	for name, entries := range map[string][]proto.Envelope{"no entries": nil, "from entry 2": aliceLog[1:], "a forged entry": bad, "another person's log": carolLog, "the signer was removed": revoked} {
		t.Run(name, func(t *testing.T) {
			r := w.bind(c, alice, account, alice.ID(), false, entries)
			r.t = t
			r.refused(errLog)
		})
		unchanged()
	}
	w.bind(w.second("alice"), aliceTablet, account, alice.ID(), false, aliceLog[:2]).refused(errLog)
	// 409: the person is bound to another account.
	bob := browser()
	bobs := w.signIn(bob, "google", "bob")
	w.bind(bob, aliceNode, bobs, alice.ID(), true, aliceLog[:2]).refused(errOtherAccount)
	// 409: the account is bound to another person, and replace is not true.
	carols := w.second("alice")
	w.bind(carols, carol, account, carol.ID(), false, carolLog).refused(errOtherPerson)
	unchanged()

	// With replace the account moves: the other person's copy and devices go.
	got := w.bind(carols, carol, account, carol.ID(), true, carolLog).state()
	if got.Kind != "in" || got.User != carol.ID() || !reflect.DeepEqual(got.Entries, carolLog) {
		t.Fatalf("state %+v", got)
	}
	if w.store.bound[account] != carol.ID() || !reflect.DeepEqual(w.store.copies, map[string][]proto.Envelope{carol.ID(): carolLog}) || !reflect.DeepEqual(w.store.valid, map[string][]string{carol.ID(): {carol.ID()}}) {
		t.Fatalf("bound %v, copies %v, valid %v", w.store.bound, w.store.copies, w.store.valid)
	}
	// The devices of the person it left keep their log, and read a conflict.
	if got := w.me(c, alice, alice.ID()).state(); got.Kind != "conflict" || got.User != carol.ID() {
		t.Fatalf("state %+v", got)
	}
}

func TestAStoreThatFailsIsAnswered500(t *testing.T) {
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	boom := errors.New("boom")
	me := func(w *acctWorld, c *http.Client, _ string) reply { return w.me(c, alice, alice.ID()) }
	bind := func(w *acctWorld, c *http.Client, account string) reply {
		return w.bind(c, alice, account, alice.ID(), false, aliceLog)
	}
	logout := func(w *acctWorld, c *http.Client, _ string) reply { return w.post(c, "/auth/logout", nil) }
	type request func(*acctWorld, *http.Client, string) reply
	// The account is bound to Alice.
	asked := 0
	for method, requests := range map[string][]request{"Session": {me}, "PinSession": {me}, "Account": {me}, "Bound": {me, bind}, "Copy": {me, bind}, "LastSeen": {me}, "AccountOf": {bind}, "Bind": {bind}, "CloseSession": {logout}} {
		for _, ask := range requests {
			w, c, account := bound(t)
			w.fails(method, boom)
			ask(w, c, account).refused(errInternal)
			w.fails(method, nil)
			if got := w.me(c, alice, "").state(); got.Kind != "in" || len(got.Entries) != 2 {
				t.Fatalf("%s: afterwards %+v", method, got)
			}
			asked++
		}
	}
	if got := strings.Count(logged.String(), "accounts: boom\n"); got != asked {
		t.Fatalf("logged %d of %d: %s", got, asked, logged.String())
	}
	// The account is bound to nobody.
	for method, ask := range map[string]request{"AccountOf": me, "Bind": bind} {
		w := newAcctWorld(t)
		c := browser()
		account := w.signIn(c, "google", "alice")
		w.fails(method, boom)
		ask(w, c, account).refused(errInternal)
	}
	// A copy that is no log is the store's failure, not the device's.
	w, c, _ := bound(t)
	w.store.copies[alice.ID()] = aliceLog[1:]
	w.restarted()
	w.me(c, alice, "").refused(errInternal)
	if len(w.a.copies) != 0 {
		t.Fatal("a copy that is no log was kept")
	}
}
