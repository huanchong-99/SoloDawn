package rendezvous

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestProviderConfiguration(t *testing.T) {
	dir := t.TempDir()
	read := func(content string) ([]*provider, error) {
		t.Helper()
		file := filepath.Join(dir, "oauth.json")
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return readProviders(file)
	}
	names := func(on []*provider) string {
		var names []string
		for _, p := range on {
			names = append(names, p.name)
		}
		return strings.Join(names, " ")
	}
	// A provider is on when it has a client id and a client secret.
	for content, want := range map[string]string{
		`{}`: "",
		`{"google":{"client_id":"","client_secret":""},"github":{"client_id":"","client_secret":""}}`:     "",
		`{"google":{"client_id":"a","client_secret":""},"github":{"client_id":"","client_secret":"b"}}`:   "",
		`{"google":{"client_id":"a","client_secret":"b"}}`:                                                "google",
		`{"github":{"client_id":"a","client_secret":"b"},"gitlab":{"client_id":"a","client_secret":"b"}}`: "github",
		`{"github":{"client_id":"a","client_secret":"b"},"google":{"client_id":"c","client_secret":"d"}}`: "google github",
	} {
		if on, err := read(content); err != nil || names(on) != want {
			t.Errorf("%s turns on %q, %v; want %q", content, names(on), err, want)
		}
	}
	// A file that is missing turns none on; one that does not read is an error.
	for _, file := range []string{"", filepath.Join(dir, "missing.json")} {
		if on, err := readProviders(file); on != nil || err != nil {
			t.Fatalf("%q: %v, %v", file, on, err)
		}
	}
	for _, content := range []string{``, `{"google":`, `{"google":7,"github":{"client_id":"a","client_secret":"b"}}`} {
		if _, err := read(content); err == nil {
			t.Errorf("%q read without an error", content)
		}
	}
	if _, err := readProviders(dir); err == nil {
		t.Fatal("a directory read as a configuration")
	}

	// A provider has its own addresses unless the file gives others.
	on, err := read(`{"google":{"client_id":"gid","client_secret":"gs"},"github":{"client_id":"hid","client_secret":"hs","auth_url":"http://idp.test/a","token_url":"http://idp.test/t","user_url":"http://idp.test:81/u"}}`)
	if err != nil || len(on) != 2 {
		t.Fatal(on, err)
	}
	google := providerConfig{"gid", "gs", "https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", "https://openidconnect.googleapis.com/v1/userinfo"}
	if on[0].providerConfig != google || on[0].scope != "openid email profile" || on[0].images != nil {
		t.Fatalf("google = %+v", on[0])
	}
	github := providerConfig{"hid", "hs", "http://idp.test/a", "http://idp.test/t", "http://idp.test:81/u"}
	if on[1].providerConfig != github || on[1].scope != "" || on[1].images.String() != "http://idp.test:81/u" {
		t.Fatalf("github = %+v", on[1])
	}
	own := builtin[1].with(providerConfig{ClientID: "hid", ClientSecret: "hs"})
	if own.AuthURL != "https://github.com/login/oauth/authorize" || own.TokenURL != "https://github.com/login/oauth/access_token" || own.UserURL != "https://api.github.com/user" {
		t.Fatalf("github = %+v", own)
	}
	// The built-in providers are not changed by a configuration.
	if builtin[1].ClientID != "" || builtin[1].images != nil || builtin[0].ClientID != "" {
		t.Fatalf("builtin = %+v", builtin)
	}
	// A user address that is no URL names no host.
	if p := builtin[0].with(providerConfig{UserURL: "%zz"}); p.images != nil || p.UserURL != "%zz" {
		t.Fatalf("images = %v", p.images)
	}
}

func TestAuthorizeAddress(t *testing.T) {
	google := builtin[0].with(providerConfig{ClientID: "g id", ClientSecret: "never sent here"})
	want := "https://accounts.google.com/o/oauth2/v2/auth?client_id=g+id&redirect_uri=https%3A%2F%2Frv.example%2Fauth%2Fgoogle%2Fcallback&response_type=code&scope=openid+email+profile&state=s-1"
	if got := google.authorize("https://rv.example/auth/google/callback", "s-1"); got != want {
		t.Fatalf("google: %s", got)
	}
	// GitHub is asked for no scope: the public profile.
	github := builtin[1].with(providerConfig{ClientID: "h"})
	want = "https://github.com/login/oauth/authorize?client_id=h&redirect_uri=cb&response_type=code&state=s-2"
	if got := github.authorize("cb", "s-2"); got != want {
		t.Fatalf("github: %s", got)
	}
}

func TestImageHosts(t *testing.T) {
	own := builtin[0].with(providerConfig{})
	standIn := builtin[0].with(providerConfig{UserURL: "http://127.0.0.1:8081/google/user"})
	secure := builtin[0].with(providerConfig{UserURL: "https://idp.example/user"})
	for _, tc := range []struct {
		p       *provider
		address string
		want    bool
	}{
		{own, "https://lh3.googleusercontent.com/a/x=s64-c", true},
		{own, "https://a.b.googleusercontent.com/x", true},
		{own, "https://avatars.githubusercontent.com/u/1?s=64", true},
		{own, "https://avatars.githubusercontent.com:443/u/1", true},
		{own, "http://lh3.googleusercontent.com/a/x", false},
		{own, "http://avatars.githubusercontent.com/u/1", false},
		{own, "https://googleusercontent.com/x", false},
		{own, "https://evilgoogleusercontent.com/x", false},
		{own, "https://lh3.googleusercontent.com.evil.example/x", false},
		{own, "https://x.avatars.githubusercontent.com/u/1", false},
		{own, "https://githubusercontent.com/u/1", false},
		{own, "https://127.0.0.1:8081/x", false},
		{own, "=s64-c", false},
		{standIn, "http://127.0.0.1:8081/pic.png", true},
		{standIn, "https://lh3.googleusercontent.com/a/x", true},
		{standIn, "https://127.0.0.1:8081/pic.png", false},
		{standIn, "http://127.0.0.1:8082/pic.png", false},
		{standIn, "http://127.0.0.1/pic.png", false},
		{standIn, "http://localhost:8081/pic.png", false},
		{secure, "https://idp.example/pic.png", true},
		{secure, "http://idp.example/pic.png", false},
	} {
		u, err := url.Parse(tc.address)
		if err != nil {
			t.Fatal(err)
		}
		if got := tc.p.serves(u); got != tc.want {
			t.Errorf("%s from %v: %v", tc.address, tc.p.images, got)
		}
	}
}

func TestWhatAProviderSays(t *testing.T) {
	for _, tc := range []struct {
		read   func([]byte) (proto.AcctIdentity, string, error)
		answer string
		who    proto.AcctIdentity
		image  string
	}{
		{readGoogle, `{"sub":"108","name":"Lin Zhou","email":"Lin.Zhou@Example.COM","email_verified":true,"picture":"https://lh3.googleusercontent.com/a/ACg8=s96-c"}`, proto.AcctIdentity{Subject: "108", Name: "Lin Zhou", Handle: "lin.zhou@example.com"}, "https://lh3.googleusercontent.com/a/ACg8=s64-c"},
		// An address Google has not verified is no handle; an image without a size suffix gets one.
		{readGoogle, `{"sub":"109","name":"Kai","email":"kai@example.com","email_verified":false,"picture":"https://lh3.googleusercontent.com/a/ACg9"}`, proto.AcctIdentity{Subject: "109", Name: "Kai"}, "https://lh3.googleusercontent.com/a/ACg9=s64-c"},
		{readGoogle, `{"sub":"110"}`, proto.AcctIdentity{Subject: "110"}, "=s64-c"},
		{readGitHub, `{"id":583231,"login":"Octo-Cat","name":"The Octocat","avatar_url":"https://avatars.githubusercontent.com/u/583231?v=4"}`, proto.AcctIdentity{Subject: "583231", Name: "The Octocat", Handle: "Octo-Cat"}, "https://avatars.githubusercontent.com/u/583231?s=64&v=4"},
		// A person without a name is called by their login.
		{readGitHub, `{"id":9007199254740993,"login":"kai-dev","name":null,"avatar_url":"https://avatars.githubusercontent.com/u/7"}`, proto.AcctIdentity{Subject: "9007199254740993", Name: "kai-dev", Handle: "kai-dev"}, "https://avatars.githubusercontent.com/u/7?s=64"},
		{readGitHub, `{"id":5,"login":"x","name":"","avatar_url":"%zz"}`, proto.AcctIdentity{Subject: "5", Name: "x", Handle: "x"}, ""},
	} {
		who, image, err := tc.read([]byte(tc.answer))
		if err != nil || !reflect.DeepEqual(who, tc.who) || image != tc.image {
			t.Errorf("%s reads %+v, %q, %v", tc.answer, who, image, err)
		}
	}
	for _, answer := range []string{``, `[]`, `{"name":"nobody","id":0}`, `{"sub":"","id":"7"}`, `{"sub":7,"id":1.5}`} {
		for _, read := range []func([]byte) (proto.AcctIdentity, string, error){readGoogle, readGitHub} {
			if who, image, err := read([]byte(answer)); !errors.Is(err, errAnswer) || image != "" || !reflect.DeepEqual(who, proto.AcctIdentity{}) {
				t.Errorf("%s reads %+v, %q, %v", answer, who, image, err)
			}
		}
	}
}

// cookieOf is a cookie an answer sets, by its name.
func cookieOf(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestSignInAtEachProvider(t *testing.T) {
	for provider, want := range map[string]struct {
		scope, image string
		who          proto.AcctIdentity
	}{
		"google": {"openid email profile", "/google/alice.png=s64-c", proto.AcctIdentity{Provider: "google", Subject: "g-alice", Handle: "alice@example.com", Name: "Alice A", Avatar: pngImage, AvatarType: "image/png"}},
		"github": {"", "/github/alice?s=64&v=4", proto.AcctIdentity{Provider: "github", Subject: "4242", Handle: "Alice-Dev", Name: "Alice-Dev", Avatar: jpegImage, AvatarType: "image/jpeg"}},
	} {
		t.Run(provider, func(t *testing.T) {
			w := newAcctWorld(t)
			c := browser()
			callback := w.url + "/auth/" + provider + "/callback"

			// The browser is sent to the provider with a state it also gets in a cookie.
			resp := w.get(c, "/auth/"+provider+"/start")
			to, err := url.Parse(resp.Header.Get("Location"))
			if err != nil || resp.StatusCode != http.StatusFound {
				t.Fatal(resp.StatusCode, err)
			}
			q := to.Query()
			state := q.Get("state")
			if raw, err := proto.NewNonce(), error(nil); len(state) != len(raw) || err != nil {
				t.Fatalf("state %q", state)
			}
			wantQuery := url.Values{"client_id": {provider + "-id"}, "redirect_uri": {callback}, "response_type": {"code"}, "state": {state}}
			if want.scope != "" {
				wantQuery.Set("scope", want.scope)
			}
			if to.Scheme+"://"+to.Host+to.Path != w.idp.url+"/"+provider+"/auth" || !reflect.DeepEqual(q, wantQuery) {
				t.Fatalf("sent to %s", to)
			}
			given := cookieOf(resp, "solodawn-state")
			if given == nil || given.Value != state || given.Path != "/" || given.MaxAge != 600 || !given.HttpOnly || given.Secure || given.SameSite != http.SameSiteLaxMode || len(resp.Cookies()) != 1 {
				t.Fatalf("state cookie %+v", resp.Cookies())
			}
			if s := w.a.states[state]; s != (signin{provider: provider}) || len(w.a.states) != 1 {
				t.Fatalf("remembered %+v", w.a.states)
			}
			if len(w.idp.requests()) != 0 || len(w.store.sessions) != 0 {
				t.Fatal("the start asked the provider or opened a session")
			}

			// The provider sends the browser back with a code.
			resp = w.get(c, "/auth/"+provider+"/callback?code=alice&state="+state)
			redirected(t, resp, "/#/onboarding")
			form := url.Values{"client_id": {provider + "-id"}, "client_secret": {provider + "-secret"}, "code": {"alice"}, "grant_type": {"authorization_code"}, "redirect_uri": {callback}}
			asked := []string{
				`POST /` + provider + `/token accept="application/json" type="application/x-www-form-urlencoded" auth="" form=` + form.Encode(),
				`GET /` + provider + `/user accept="" type="" auth="Bearer token-of-alice" form=`,
				`GET ` + want.image + ` accept="" type="" auth="" form=`,
			}
			if got := w.idp.requests(); !reflect.DeepEqual(got, asked) {
				t.Fatalf("asked the provider\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(asked, "\n"))
			}
			// The store got what the provider said, and the session only as its hash.
			account := w.store.identity(provider, want.who.Subject).account
			a := w.store.accounts[account]
			if got := (proto.AcctIdentity{Provider: provider, Subject: want.who.Subject, Handle: w.store.identity(provider, want.who.Subject).handle, Name: a.name, Avatar: a.avatar, AvatarType: a.avatarType}); !reflect.DeepEqual(got, want.who) || a.seen != t0.UnixMilli() {
				t.Fatalf("stored %+v at %d", got, a.seen)
			}
			set := cookieOf(resp, "solodawn")
			if set == nil || set.Path != "/" || set.MaxAge != 30*24*3600 || !set.HttpOnly || set.Secure || set.SameSite != http.SameSiteLaxMode || len(resp.Cookies()) != 1 {
				t.Fatalf("session cookie %+v", resp.Cookies())
			}
			_, hash := w.sessionOf(c)
			if s := w.store.sessions[hash]; len(w.store.sessions) != 1 || s == nil || *s != (memSession{account: account, expires: t0.Add(30 * 24 * time.Hour).UnixMilli()}) {
				t.Fatalf("sessions %+v", w.store.sessions)
			}
			if len(w.a.states) != 0 {
				t.Fatalf("still remembered %+v", w.a.states)
			}
			// The state was used: the same callback again fails, and signs nobody in.
			redirected(t, w.get(c, "/auth/"+provider+"/callback?code=alice&state="+state), "/?auth=failed#/onboarding")
			if len(w.idp.requests()) != 0 || len(w.store.sessions) != 1 {
				t.Fatal("a used state asked the provider or changed the sessions")
			}
			if got := w.me(c, alice, "").state(); got.Kind != "new" || got.Account.Name != want.who.Name {
				t.Fatalf("state %+v", got)
			}
		})
	}
}

func TestSignInOverTLS(t *testing.T) {
	w := newAcctWorld(t)
	w.a.origin = "https://rv.example"
	srv := httptest.NewTLSServer(handler(nil, time.Second, &relay{accounts: w.a}))
	t.Cleanup(srv.Close)
	w.url = srv.URL
	c := browser()
	c.Transport = srv.Client().Transport

	resp := w.get(c, "/auth/google/start")
	to, _ := url.Parse(resp.Header.Get("Location"))
	if got := to.Query().Get("redirect_uri"); got != "https://rv.example/auth/google/callback" {
		t.Fatalf("redirect_uri %q", got)
	}
	// Over HTTPS the state is in __Host-solodawn-state, with Secure and Path=/.
	given := cookieOf(resp, "__Host-solodawn-state")
	if given == nil || given.Value != to.Query().Get("state") || !given.Secure || !given.HttpOnly || given.Path != "/" || given.SameSite != http.SameSiteLaxMode || given.MaxAge != 600 || len(resp.Cookies()) != 1 {
		t.Fatalf("state cookie %+v", resp.Cookies())
	}
	// The plain name is no state there.
	plain := browser()
	plain.Transport = c.Transport
	at, _ := url.Parse(w.url)
	plain.Jar.SetCookies(at, []*http.Cookie{{Name: "solodawn-state", Value: given.Value, Path: "/"}})
	redirected(t, w.get(plain, "/auth/google/callback?code=alice&state="+given.Value), failed)
	if len(w.idp.requests()) != 0 || len(w.a.states) != 1 {
		t.Fatal("a state under the plain name was taken over HTTPS")
	}
	resp = w.get(c, "/auth/google/callback?code=alice&state="+to.Query().Get("state"))
	redirected(t, resp, signedIn)
	if got := w.idp.requests()[0]; !strings.Contains(got, "redirect_uri=https%3A%2F%2Frv.example%2Fauth%2Fgoogle%2Fcallback") {
		t.Fatalf("token asked with %s", got)
	}
	// Over HTTPS the cookie is __Host-solodawn with Secure.
	set := cookieOf(resp, "__Host-solodawn")
	if set == nil || !set.Secure || !set.HttpOnly || set.Path != "/" || set.SameSite != http.SameSiteLaxMode || set.MaxAge != 2592000 || len(resp.Cookies()) != 1 {
		t.Fatalf("cookies %+v", resp.Cookies())
	}
	if got := w.me(c, alice, "").state(); got.Kind != "new" {
		t.Fatalf("state %+v", got)
	}
	// The plain name is no session there.
	other := browser()
	other.Transport = c.Transport
	other.Jar.SetCookies(at, []*http.Cookie{{Name: "solodawn", Value: set.Value, Path: "/"}})
	w.me(other, alice, "").refused(errUnauthorized)
	// Signing out clears the cookie of that name.
	out := w.post(c, "/auth/logout", nil)
	if cleared := (&http.Response{Header: out.header}).Cookies(); out.status != http.StatusNoContent || len(cleared) != 1 || cleared[0].Name != "__Host-solodawn" || !cleared[0].Secure {
		t.Fatalf("logout %d %+v", out.status, cleared)
	}
}

// finish runs the callback of a sign-in that a browser started, and returns
// why it failed.
func (w *acctWorld) finish(c *http.Client, provider, query string) error {
	w.t.Helper()
	r := w.carrying(c)
	r.URL, _ = url.Parse(w.url + "/auth/" + provider + "/callback" + query)
	at, _ := url.Parse(w.url + "/auth/")
	r.Header.Del("Cookie")
	for _, cookie := range c.Jar.Cookies(at) {
		r.AddCookie(cookie)
	}
	for _, p := range w.a.providers {
		if p.name == provider {
			return w.a.finish(httptest.NewRecorder(), r, p)
		}
	}
	w.t.Fatal("no provider " + provider)
	return nil
}

func TestCallbackHoldsTheState(t *testing.T) {
	w := newAcctWorld(t)
	c := browser()
	state := w.begin(c, "google", "")
	refused := func(err error) {
		t.Helper()
		if !errors.Is(err, errState) || len(w.idp.requests()) != 0 || len(w.store.sessions) != 0 || len(w.store.accounts) != 0 {
			t.Fatalf("callback: %v; sessions %v", err, w.store.sessions)
		}
	}
	// A state that is not the browser's cookie leaves the remembered one unused.
	other := w.begin(browser(), "google", "")
	refused(w.finish(c, "google", "?code=alice&state="+other))
	refused(w.finish(c, "google", "?code=alice"))
	refused(w.finish(browser(), "google", "?code=alice&state="+state))
	refused(w.finish(browser(), "google", "?code=alice"))
	if len(w.a.states) != 2 {
		t.Fatalf("remembered %v", w.a.states)
	}
	// A state made for another provider is no state here, and is used up.
	refused(w.finish(c, "github", "?code=alice&state="+state))
	refused(w.finish(c, "google", "?code=alice&state="+state))
	// One the service does not remember.
	at, _ := url.Parse(w.url + "/auth/")
	c.Jar.SetCookies(at, []*http.Cookie{{Name: "solodawn-state", Value: "made-up"}})
	refused(w.finish(c, "google", "?code=alice&state=made-up"))
	// Over HTTP, as a browser sends it.
	redirected(t, w.get(c, "/auth/google/callback?code=alice&state=made-up"), failed)

	// A state is remembered for ten minutes.
	if w.a.life != 10*time.Minute {
		t.Fatalf("life %v", w.a.life)
	}
	w.a.life = 20 * time.Millisecond
	late := w.begin(c, "google", "")
	eventually(t, func() bool {
		w.a.mu.Lock()
		defer w.a.mu.Unlock()
		_, there := w.a.states[late]
		return !there
	})
	refused(w.finish(c, "google", "?code=alice&state="+late))
}

func TestCallbackFailsWithTheProvider(t *testing.T) {
	// over fills an answer to one byte more than a provider's answer may have.
	over := func(answer string) []byte {
		return append(bytes.Repeat([]byte(" "), 64<<10+1-len(answer)), answer...)
	}
	for name, tc := range map[string]struct {
		path  string
		serve http.HandlerFunc
		code  string
	}{
		"the person declined":           {code: ""},
		"a code the provider refuses":   {code: "mallory"},
		"an error in a 200, as GitHub":  {path: "/google/token", serve: func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"error":"bad_verification_code"}`) }},
		"a token answer that is a form": {path: "/google/token", serve: func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `access_token=x&token_type=bearer`) }},
		"a token with another status": {path: "/google/token", serve: func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(201)
			fmt.Fprint(w, `{"access_token":"x"}`)
		}},
		"a token answer over the limit": {path: "/google/token", serve: func(w http.ResponseWriter, _ *http.Request) { w.Write(over(`{"access_token":"x"}`)) }},
		"a token answer that is cut": {path: "/google/token", serve: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "64")
			w.Write([]byte("{"))
		}},
		"a redirect at the token": {path: "/google/token", serve: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/google/moved", http.StatusTemporaryRedirect)
		}},
		"a user address that refuses": {path: "/google/user", serve: func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"sub":"g-alice"}`, http.StatusUnauthorized)
		}},
		"a user answer without a person": {path: "/google/user", serve: func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"name":"nobody"}`) }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newAcctWorld(t)
			code := "alice"
			if tc.serve == nil {
				code = tc.code
			} else {
				w.idp.serve[tc.path] = tc.serve
				w.idp.serve["/google/moved"] = func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"access_token":"x"}`) }
			}
			c := browser()
			state := w.begin(c, "google", "")
			if err := w.finish(c, "google", "?code="+code+"&state="+state); !errors.Is(err, errAnswer) {
				t.Fatalf("callback: %v", err)
			}
			for _, asked := range w.idp.requests() {
				if strings.Contains(asked, "/google/moved") {
					t.Fatal("followed a redirect")
				}
			}
			if len(w.store.accounts) != 0 || len(w.store.sessions) != 0 {
				t.Fatalf("signed in: %v", w.store.sessions)
			}
			// As a browser sees it: sent to the failure address, with no session.
			state = w.begin(c, "google", "")
			resp := w.get(c, "/auth/google/callback?code="+code+"&state="+state)
			if redirected(t, resp, "/?auth=failed#/onboarding"); len(resp.Cookies()) != 0 {
				t.Fatalf("cookies %v", resp.Cookies())
			}
		})
	}
	// The limit itself is an answer.
	w := newAcctWorld(t)
	w.idp.serve["/google/token"] = func(w http.ResponseWriter, _ *http.Request) {
		w.Write(over(`{"access_token":"token-of-alice"}`)[1:])
	}
	w.signIn(browser(), "google", "alice")
}

func TestCallbackFailsWithoutAProviderOrAStore(t *testing.T) {
	// An address that is none, and one nothing listens at.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	for _, address := range []string{"://none", "http://" + l.Addr().String() + "/token"} {
		w := newAcctWorld(t)
		w.a.providers[0].TokenURL = address
		c := browser()
		var failure *url.Error
		if err := w.finish(c, "google", "?code=alice&state="+w.begin(c, "google", "")); !errors.As(err, &failure) || errors.Is(err, errState) {
			t.Fatalf("%s: %v", address, err)
		}
		if len(w.idp.requests()) != 0 || len(w.store.sessions) != 0 {
			t.Fatalf("%s: asked the provider or signed in", address)
		}
	}
	w := newAcctWorld(t)
	w.a.providers[0].UserURL = "://none"
	c := browser()
	if err := w.finish(c, "google", "?code=alice&state="+w.begin(c, "google", "")); err == nil || len(w.idp.requests()) != 1 {
		t.Fatalf("user address: %v", err)
	}
	// A store that fails: nobody is signed in, and the cookie is not set.
	boom := errors.New("boom")
	for _, method := range []string{"SignIn", "CloseSession", "OpenSession"} {
		w := newAcctWorld(t)
		c := browser()
		w.fails(method, boom)
		if err := w.finish(c, "google", "?code=alice&state="+w.begin(c, "google", "")); !errors.Is(err, boom) {
			t.Fatalf("%s: %v", method, err)
		}
		resp := w.get(c, "/auth/google/callback?code=alice&state="+w.begin(c, "google", ""))
		if redirected(t, resp, failed); len(resp.Cookies()) != 0 || len(w.store.sessions) != 0 {
			t.Fatalf("%s: cookies %v, sessions %v", method, resp.Cookies(), w.store.sessions)
		}
	}
}

func TestProviderClient(t *testing.T) {
	c := providerClient()
	if c.Timeout != 5*time.Second || c.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatalf("client %+v", c)
	}
	// A request ends with the browser's.
	w := newAcctWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, status, err := w.a.ask(ctx, http.MethodGet, w.idp.url+"/google/user", "", nil); !errors.Is(err, context.Canceled) || status != 0 {
		t.Fatal(err)
	}
}

func TestImageOfAPerson(t *testing.T) {
	w := newAcctWorld(t)
	p := w.a.providers[0]
	full := append(append([]byte{}, pngImage...), bytes.Repeat([]byte{1}, 64<<10-len(pngImage))...)
	w.idp.set(func() {
		w.idp.images["/full.png"] = full
		w.idp.images["/over.png"] = append(append([]byte{}, full...), 1)
		w.idp.images["/animated.gif"] = []byte("GIF89a\x01\x00\x01\x00")
		w.idp.images["/page.html"] = []byte("<html><body>\x89PNG</body></html>")
		w.idp.serve["/moved.png"] = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/google/alice.png=s64-c", http.StatusFound)
		}
		w.idp.serve["/gone.png"] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusGone); w.Write(pngImage) }
	})
	elsewhere := strings.Replace(w.idp.url, "127.0.0.1", "localhost", 1)
	for _, tc := range []struct {
		address, kind string
		image         []byte
		asked         int
	}{
		{w.idp.url + "/google/alice.png=s64-c", "image/png", pngImage, 1},
		{w.idp.url + "/github/alice?s=64&v=4", "image/jpeg", jpegImage, 1},
		{w.idp.url + "/full.png", "image/png", full, 1},
		{w.idp.url + "/over.png", "", nil, 1},
		{w.idp.url + "/animated.gif", "", nil, 1},
		{w.idp.url + "/page.html", "", nil, 1},
		{w.idp.url + "/missing.png", "", nil, 1},
		{w.idp.url + "/gone.png", "", nil, 1},
		// No redirect is followed.
		{w.idp.url + "/moved.png", "", nil, 1},
		// Another host, another scheme and no address at all are not asked.
		{elsewhere + "/google/alice.png=s64-c", "", nil, 0},
		{strings.Replace(w.idp.url, "http:", "https:", 1) + "/google/alice.png=s64-c", "", nil, 0},
		{"%zz=s64-c", "", nil, 0},
		{"", "", nil, 0},
	} {
		image, kind := w.a.image(t.Context(), p, tc.address)
		if asked := w.idp.requests(); !bytes.Equal(image, tc.image) || kind != tc.kind || len(asked) != tc.asked {
			t.Errorf("%s: %d bytes of %q, asked %v", tc.address, len(image), kind, asked)
		}
	}
	if !strings.HasPrefix(elsewhere, "http://localhost:") {
		t.Fatal(elsewhere)
	}

	// A sign-in without an image, or with one that is refused, is a sign-in.
	w.idp.set(func() {
		w.idp.people["google alice"] = `{"sub":"g-alice","name":"Alice A","picture":"` + elsewhere + `/google/alice.png"}`
	})
	account := w.signIn(browser(), "google", "alice")
	if a := w.store.accounts[account]; a.avatar != nil || a.avatarType != "" || a.name != "Alice A" {
		t.Fatalf("account %+v", a)
	}
}

func TestStartRemembersAtMostSoManySignIns(t *testing.T) {
	var logged bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logged)
	w := newAcctWorld(t)
	remembered := func() int {
		w.a.mu.Lock()
		defer w.a.mu.Unlock()
		return len(w.a.states)
	}
	// One short of as many sign-ins as the service remembers were started.
	w.a.mu.Lock()
	for i := range 4095 {
		w.a.states[fmt.Sprint("started ", i)] = signin{provider: "google"}
	}
	w.a.mu.Unlock()
	c := browser()
	state := w.begin(c, "google", "")
	if remembered() != 4096 || maxStates != 4096 {
		t.Fatalf("remembered %d of %d", remembered(), maxStates)
	}
	// Now a start fails as a callback does: nothing is remembered, no cookie
	// is set, and nothing is logged. A link is no exception.
	for _, who := range []*http.Client{browser(), c} {
		for _, path := range []string{"/auth/google/start", "/auth/github/start", "/auth/github/start?link=1"} {
			resp := w.get(who, path)
			if redirected(t, resp, "/?auth=failed#/onboarding"); len(resp.Cookies()) != 0 || remembered() != 4096 {
				t.Fatalf("%s: cookies %v, remembered %d", path, resp.Cookies(), remembered())
			}
		}
	}
	// A sign-in that was started goes on, and makes room for one more.
	redirected(t, w.get(c, "/auth/google/callback?code=alice&state="+state), signedIn)
	if remembered() != 4095 {
		t.Fatalf("remembered %d", remembered())
	}
	w.begin(browser(), "github", "")
	redirected(t, w.get(browser(), "/auth/github/start"), failed)
	if remembered() != 4096 || logged.Len() != 0 {
		t.Fatalf("remembered %d; logged %q", remembered(), logged.String())
	}
}
