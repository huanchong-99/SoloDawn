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
}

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
		return a.bind(name, name, "browser")
	})
	sc.Step(`^the `+device+` adds the `+device+` to that device log and binds the account again$`, func(name, added string) error {
		return a.bind(name, added, "browser")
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
}

// standIn starts a provider that answers in the shapes of Google and GitHub
// (contracts/account.md section 2) and writes the configuration that turns
// both on and points their addresses at it. It gives a token for the code
// "granted" and says who signed in for that token.
func (a *rvAccounts) standIn() error {
	people := map[string]string{
		"/google/user": `{"sub":"108","name":"Lin Zhou","email":"LinZhou@example.com","email_verified":true}`,
		"/github/user": `{"id":583231,"login":"linzhou-dev","name":"Lin Zhou"}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		person, user := people[r.URL.Path]
		switch {
		case strings.HasSuffix(r.URL.Path, "/token") && r.FormValue("code") == "granted" && r.Header.Get("Accept") == "application/json":
			io.WriteString(w, `{"access_token":"token","token_type":"Bearer"}`)
		case user && r.Header.Get("Authorization") == "Bearer token":
			io.WriteString(w, person)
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

// bind appends to the device log of a device's person an entry that adds a
// device, entry 1 when the device starts the log for itself, and binds the
// account of its session to that person with the whole log
// (contracts/account.md 4.2).
func (a *rvAccounts) bind(name, added, kind string) error {
	key := exampleKey(name)
	entry, err := json.Marshal(proto.DeviceEntry{
		PayloadHeader: proto.PayloadHeader{Type: "device", Nonce: proto.NewNonce(), Timestamp: time.Now().UnixMilli()},
		DeviceChange:  proto.DeviceChange{User: key.ID(), Version: len(a.log) + 1, Op: "add", Device: exampleKey(added).ID(), Kind: kind, Name: added},
	})
	if err != nil {
		return err
	}
	a.user, a.log = key.ID(), append(a.log, key.Sign(string(entry)))
	claim := proto.AcctBind{AcctPayload: a.header("acct.bind"), Account: a.account.ID, User: a.user}
	if err := a.answered(a.signed(name, "/api/bind", claim, a.log)); err != nil {
		return err
	}
	if a.state.Kind != "in" || a.state.User != a.user || !reflect.DeepEqual(a.state.Entries, a.log) {
		return fmt.Errorf("the bind answered %q for %q with %d entries", a.state.Kind, a.state.User, len(a.state.Entries))
	}
	return nil
}
