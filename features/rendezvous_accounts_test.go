//go:build acceptance

package features

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// rvAccounts is what the scenarios of the account service add to a
// rendezvous world: a stand-in for the two sign-in providers, the HTTP client
// of each device, which keeps its cookies, and what the service last answered.
type rvAccounts struct {
	w        *rvWorld
	provider string // the address of the stand-in
	browsers map[string]*http.Client
	account  proto.Account
	user     string           // the person the account was bound to
	log      []proto.Envelope // that person's device log
	state    proto.AcctState  // the last answer to acct.me or acct.bind
	request  proto.ID         // the login request that is open
	found    proto.AcctPerson // the last answer to a lookup
}

// rvImage is the image the stand-in provider has of the person: a PNG by its
// first bytes.
var rvImage = append([]byte("\x89PNG\r\n\x1a\n"), "the image of Lin Zhou"...)

func accountSteps(sc *godog.ScenarioContext, w *rvWorld, device string) {
	a := &rvAccounts{w: w, browsers: map[string]*http.Client{}}
	sc.Step(`^a sign-in provider that stands in for Google and GitHub$`, a.standIn)
	sc.Step(`^the `+device+` signs in with (Google|GitHub)$`, func(name, provider string) error {
		return a.signIn(name, strings.ToLower(provider), "")
	})
	sc.Step(`^the `+device+` adds (Google|GitHub) to the account$`, func(name, provider string) error {
		return a.signIn(name, strings.ToLower(provider), "?link=1")
	})
	sc.Step(`^the `+device+` asks where it stands and is told "([^"]*)"$`, a.stands)
	sc.Step(`^the `+device+` starts a device log and binds the account to it$`, func(name string) error {
		return a.bind(name, name)
	})
	sc.Step(`^the `+device+` adds the `+device+` to that device log and binds the account again$`, func(name, added string) error {
		return a.bind(name, added)
	})
	sc.Step(`^the `+device+` is shown the (\d+) entr(?:y|ies) of that device log$`, func(_ string, n int) error {
		if a.state.User != a.user || len(a.log) != n || !reflect.DeepEqual(a.state.Entries, a.log) {
			return fmt.Errorf("shown the log of %q with %d entries; want %d of %q", a.state.User, len(a.state.Entries), n, a.user)
		}
		return nil
	})
	sc.Step(`^the account has the logins "([^"]*)" and "([^"]*)"$`, func(first, second string) error {
		var got []string
		for _, login := range a.account.Logins {
			got = append(got, login.Provider)
		}
		if !reflect.DeepEqual(got, []string{first, second}) {
			return fmt.Errorf("the account has the logins %v", got)
		}
		return nil
	})
	sc.Step(`^the `+device+` signs out$`, func(name string) error {
		status, body, err := a.post(name, "/auth/logout", nil)
		if err != nil || status != http.StatusNoContent {
			return fmt.Errorf("sign-out = %d %s, %v", status, body, err)
		}
		return nil
	})
	sc.Step(`^the `+device+` is no longer signed in$`, func(name string) error {
		status, body, err := a.signed(name, "/api/me", proto.AcctMe{AcctPayload: a.header("acct.me")}, nil)
		if err != nil || status != http.StatusUnauthorized {
			return fmt.Errorf("acct.me after the sign-out = %d %s, %v", status, body, err)
		}
		return nil
	})
	sc.Step(`^the account database was made$`, func() error {
		_, err := os.Stat(filepath.Join(w.dir, "accounts.db"))
		return err
	})
	accountFrameSteps(sc, a, device)
}

// accountFrameSteps are the steps of the account frames on a signalling
// connection (contracts/rendezvous.md 2.4), of login requests, and of the
// lookup of a person.
func accountFrameSteps(sc *godog.ScenarioContext, a *rvAccounts, device string) {
	sc.Step(`^the `+device+` reads the account frames as a device of (that person|nobody)$`, a.reads)
	sc.Step(`^the `+device+` is sent the (\d+) entr(?:y|ies) of that device log$`, func(name string, n int) error {
		if len(a.log) != n {
			return fmt.Errorf("that device log has %d entries, not %d", len(a.log), n)
		}
		return a.w.receiveFrame(name, proto.Devlog{Type: "devlog", User: a.user, Entries: a.log})
	})
	sc.Step(`^the `+device+` asks to be added as "([^"]*)" with "([^"]*)" in "([^"]*)"$`, a.asks)
	sc.Step(`^the `+device+` is sent the login request of the `+device+`, which says "([^"]*)" with "([^"]*)" in "([^"]*)"$`, a.asked)
	sc.Step(`^the `+device+` (adds|removes) the `+device+` (?:to|from) that device log and sends the entry on its connection$`, func(name, change, other string) error {
		entry, err := a.entry(name, map[string]string{"adds": "add", "removes": "revoke"}[change], other)
		if err != nil {
			return err
		}
		a.log = append(a.log, entry)
		return a.w.send(name, proto.Devlog{Type: "devlog", User: a.user, Entries: []proto.Envelope{entry}})
	})
	sc.Step(`^the `+device+` is sent that entry$`, func(name string) error {
		return a.w.receiveFrame(name, proto.Devlog{Type: "devlog", User: a.user, Entries: a.log[len(a.log)-1:]})
	})
	sc.Step(`^the `+device+` is told that it was (added|not added)$`, func(name, how string) error {
		return a.w.receiveFrame(name, proto.LoginDone{Type: "login.done", ID: a.request, OK: how == "added"})
	})
	sc.Step(`^the `+device+` refuses that login request$`, func(name string) error {
		status, body, err := a.signed(name, "/api/login/deny", proto.AcctDeny{AcctPayload: a.header("acct.deny"), ID: a.request}, nil)
		if err != nil || status != http.StatusNoContent {
			return fmt.Errorf("the refusal = %d %s, %v", status, body, err)
		}
		return nil
	})
	sc.Step(`^the `+device+` looks up the Google address "([^"]*)"$`, a.lookup)
	sc.Step(`^it finds that person, called "([^"]*)", with the `+device+` as their only browser$`, func(name, only string) error {
		want := proto.AcctPerson{User: a.user, Devs: []string{exampleKey(only).ID()}, Name: name, Provider: "google", Avatar: "/api/avatar/" + string(a.account.ID)}
		if !reflect.DeepEqual(a.found, want) {
			return fmt.Errorf("found %+v, want %+v", a.found, want)
		}
		return nil
	})
	sc.Step(`^the `+device+` reads that person's image as the provider has it$`, a.image)
}

// reads opens the signalling connection of a device and says acct on it: the
// device belongs to the person who bound the account, or to nobody.
func (a *rvAccounts) reads(name, whose string) error {
	if err := a.w.answerChallenge(name, "its signature of that challenge"); err != nil {
		return err
	}
	if err := a.w.receive(name, `{"t":"ready","ice":[],"ttl":3600,"hosts":true,"acct":true}`); err != nil {
		return err
	}
	hello := proto.AcctHello{Type: "acct"}
	if whose == "that person" {
		hello.User = a.user
	}
	return a.w.send(name, hello)
}

// asks sends the login request of a device with what it says of itself.
func (a *rvAccounts) asks(name, device, browser, zone string) error {
	status, body, err := a.signed(name, "/api/login", proto.AcctLogin{AcctPayload: a.header("acct.login"), Device: device, Browser: browser, Zone: zone}, nil)
	var opened proto.AcctLoginAnswer
	if err != nil || status != http.StatusOK || proto.Decode(body, &opened) != nil {
		return fmt.Errorf("the login request = %d %s, %v", status, body, err)
	}
	if left := time.Until(time.UnixMilli(opened.Deadline)); left <= 9*time.Minute || left > 10*time.Minute {
		return fmt.Errorf("the login request ends in %v, want 10 minutes", left)
	}
	a.request = opened.ID
	return nil
}

// asked reads the login frame a device of the person is sent.
func (a *rvAccounts) asked(name, asking, device, browser, zone string) error {
	_, b, err := rvRead(a.w.conns[name])
	if err != nil {
		return err
	}
	var got proto.LoginAsk
	if err := proto.Decode(b, &got); err != nil {
		return fmt.Errorf("the %s was sent %s: %w", name, b, err)
	}
	want := proto.LoginAsk{Type: "login", ID: a.request, User: a.user, Key: exampleKey(asking).ID(), Device: device, Browser: browser, Zone: zone, At: got.At}
	if got != want || time.Since(time.UnixMilli(got.At)).Abs() > time.Minute {
		return fmt.Errorf("the %s was sent %+v, want %+v", name, got, want)
	}
	return nil
}

// lookup asks for the person of a Google address.
func (a *rvAccounts) lookup(name, address string) error {
	body, err := json.Marshal(proto.AcctLookup{Provider: "google", Handle: address})
	if err != nil {
		return err
	}
	status, said, err := a.post(name, "/api/lookup", body)
	a.found = proto.AcctPerson{}
	if err != nil || status != http.StatusOK || proto.Decode(said, &a.found) != nil {
		return fmt.Errorf("the lookup = %d %s, %v", status, said, err)
	}
	return nil
}

// image reads the stored image of the person that a lookup found.
func (a *rvAccounts) image(name string) error {
	resp, err := a.browser(name).Get(a.w.http + a.found.Avatar)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	said, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(said, rvImage) || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		return fmt.Errorf("the image = %d %q %v, %v", resp.StatusCode, said, resp.Header, err)
	}
	return nil
}

// standIn starts a provider that answers in the shapes of Google and GitHub
// (contracts/account.md section 2) and writes the configuration that turns
// both on and points their addresses at it. It gives a token for the code
// "granted" and says who signed in for that token.
func (a *rvAccounts) standIn() error {
	people := map[string]string{
		"/google/user": `{"sub":"108","name":"Lin Zhou","email":"LinZhou@example.com","email_verified":true,"picture":"http://%s/google/lin=s96-c"}`,
		"/github/user": `{"id":583231,"login":"linzhou-dev","name":"Lin Zhou"}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		person, user := people[r.URL.Path]
		switch {
		case strings.HasSuffix(r.URL.Path, "/token") && r.FormValue("code") == "granted" && r.Header.Get("Accept") == "application/json":
			io.WriteString(w, `{"access_token":"token","token_type":"Bearer"}`)
		case user && r.Header.Get("Authorization") == "Bearer token":
			io.WriteString(w, strings.Replace(person, "%s", r.Host, 1))
		case r.URL.Path == "/google/lin=s64-c":
			w.Write(rvImage)
		default:
			http.Error(w, `{"error":"refused"}`, http.StatusBadRequest)
		}
	}))
	a.w.addCleanup(srv.Close)
	a.provider = srv.URL
	config := map[string]map[string]string{}
	for _, name := range []string{"google", "github"} {
		base := srv.URL + "/" + name
		config[name] = map[string]string{"client_id": name + "-id", "client_secret": name + "-secret", "auth_url": base + "/auth", "token_url": base + "/token", "user_url": base + "/user"}
	}
	content, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return a.w.configure(string(content))
}

// browser is the HTTP client of a device: it keeps cookies and follows no
// redirect, so that a step reads where the service sends it.
func (a *rvAccounts) browser(name string) *http.Client {
	if a.browsers[name] == nil {
		jar, _ := cookiejar.New(nil) // no options: no error
		a.browsers[name] = &http.Client{Jar: jar, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	return a.browsers[name]
}

// signIn takes a device through a sign-in: the service sends it to the
// provider with a state, and the provider sends it back with a code.
func (a *rvAccounts) signIn(name, provider, query string) error {
	c := a.browser(name)
	resp, err := c.Get(a.w.http + "/auth/" + provider + "/start" + query)
	if err != nil {
		return err
	}
	resp.Body.Close()
	to, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound || !strings.HasPrefix(to.String(), a.provider+"/"+provider+"/auth?") {
		return fmt.Errorf("the start answered %d to %q, %v", resp.StatusCode, resp.Header.Get("Location"), err)
	}
	if got, want := to.Query().Get("redirect_uri"), a.w.http+"/auth/"+provider+"/callback"; got != want {
		return fmt.Errorf("the provider is to send the browser back to %q, want %q", got, want)
	}
	resp, err = c.Get(a.w.http + "/auth/" + provider + "/callback?code=granted&state=" + url.QueryEscape(to.Query().Get("state")))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/#/onboarding" {
		return fmt.Errorf("the callback answered %d to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	return nil
}

func (a *rvAccounts) header(kind string) proto.AcctPayload {
	return proto.AcctPayload{Type: kind, Nonce: proto.NewNonce(), Timestamp: time.Now().UnixMilli()}
}

func (a *rvAccounts) post(name, path string, body []byte) (int, []byte, error) {
	resp, err := a.browser(name).Post(a.w.http+path, "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	said, err := io.ReadAll(resp.Body)
	return resp.StatusCode, said, err
}

// signed sends a request that the device signs with its key.
func (a *rvAccounts) signed(name, path string, payload any, entries []proto.Envelope) (int, []byte, error) {
	p, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	body, err := json.Marshal(proto.AcctRequest{Env: exampleKey(name).Sign(string(p)), Entries: entries})
	if err != nil {
		return 0, nil, err
	}
	return a.post(name, path, body)
}

// answered reads the state that acct.me and acct.bind answer.
func (a *rvAccounts) answered(status int, body []byte, err error) error {
	if err != nil || status != http.StatusOK {
		return fmt.Errorf("the service answered %d %s, %v", status, body, err)
	}
	a.state = proto.AcctState{}
	if err := proto.Decode(body, &a.state); err != nil {
		return fmt.Errorf("the answer %s: %w", body, err)
	}
	a.account = a.state.Account
	return nil
}

// stands asks where a device stands, as a device of the person it belongs
// to: the one who bound the account, for the device that did, and nobody for
// any other.
func (a *rvAccounts) stands(name, kind string) error {
	user := ""
	if exampleKey(name).ID() == a.user {
		user = a.user
	}
	if err := a.answered(a.signed(name, "/api/me", proto.AcctMe{AcctPayload: a.header("acct.me"), User: user}, nil)); err != nil {
		return err
	}
	if a.state.Kind != kind {
		return fmt.Errorf("the %s stands as %q, want %q", name, a.state.Kind, kind)
	}
	return nil
}

// entry is the next entry of the device log of a device's person, signed by
// that device: it adds or revokes a device.
func (a *rvAccounts) entry(name, op, other string) (proto.Envelope, error) {
	key := exampleKey(name)
	change := proto.DeviceChange{User: a.user, Version: len(a.log) + 1, Op: op, Device: exampleKey(other).ID()}
	if op == "add" {
		change.Kind, change.Name = "browser", other
	}
	p, err := json.Marshal(proto.DeviceEntry{PayloadHeader: proto.PayloadHeader{Type: "device", Nonce: proto.NewNonce(), Timestamp: time.Now().UnixMilli()}, DeviceChange: change})
	return key.Sign(string(p)), err
}

// bind appends to the device log of a device's person an entry that adds a
// device, entry 1 when the device starts the log for itself, and binds the
// account of its session to that person with the whole log
// (contracts/account.md 4.2).
func (a *rvAccounts) bind(name, added string) error {
	if len(a.log) == 0 {
		a.user = exampleKey(name).ID()
	}
	entry, err := a.entry(name, "add", added)
	if err != nil {
		return err
	}
	a.log = append(a.log, entry)
	claim := proto.AcctBind{AcctPayload: a.header("acct.bind"), Account: a.account.ID, User: a.user}
	if err := a.answered(a.signed(name, "/api/bind", claim, a.log)); err != nil {
		return err
	}
	if a.state.Kind != "in" || a.state.User != a.user || !reflect.DeepEqual(a.state.Entries, a.log) {
		return fmt.Errorf("the bind answered %q for %q with %d entries", a.state.Kind, a.state.User, len(a.state.Entries))
	}
	return nil
}
