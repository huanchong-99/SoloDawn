package rendezvous

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// providerConfig is one provider in the file of --oauth
// (contracts/account.md section 2). The three addresses replace the
// provider's own; tests set them to a stand-in.
type providerConfig struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	AuthURL      string `json:"auth_url"`
	TokenURL     string `json:"token_url"`
	UserURL      string `json:"user_url"`
}

// provider is a sign-in provider: its name, google or github, its addresses
// and the operator's credentials, the scope it is asked for, and how its
// answer at the user address reads. images is the user address when the file
// gave one: images may come from its host too.
type provider struct {
	name string
	providerConfig
	scope  string
	images *url.URL
	read   func(answer []byte) (who proto.AcctIdentity, image string, err error)
}

// builtin are the providers with their own addresses, in the order they are
// listed in.
var builtin = []provider{
	{name: "google", providerConfig: providerConfig{AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token", UserURL: "https://openidconnect.googleapis.com/v1/userinfo"}, scope: "openid email profile", read: readGoogle},
	{name: "github", providerConfig: providerConfig{AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token", UserURL: "https://api.github.com/user"}, read: readGitHub},
}

// readProviders reads the provider configuration and returns the providers
// that are on: those with a client id and a client secret. A file that is
// missing turns none on.
func readProviders(file string) ([]*provider, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var config map[string]providerConfig
	if err == nil {
		err = json.Unmarshal(data, &config)
	}
	var on []*provider
	for _, p := range builtin {
		if c := config[p.name]; c.ClientID != "" && c.ClientSecret != "" {
			on = append(on, p.with(c))
		}
	}
	return on, err
}

// with is the provider as an operator configured it.
func (p provider) with(c providerConfig) *provider {
	if c.UserURL != "" {
		p.images, _ = url.Parse(c.UserURL) // no URL: no host
	}
	c.AuthURL, c.TokenURL, c.UserURL = cmp.Or(c.AuthURL, p.AuthURL), cmp.Or(c.TokenURL, p.TokenURL), cmp.Or(c.UserURL, p.UserURL)
	p.providerConfig = c
	return &p
}

// authorize is the address a browser is sent to, to sign in at the provider.
func (p *provider) authorize(redirect, state string) string {
	q := url.Values{"client_id": {p.ClientID}, "redirect_uri": {redirect}, "response_type": {"code"}, "state": {state}}
	if p.scope != "" {
		q.Set("scope", p.scope)
	}
	return p.AuthURL + "?" + q.Encode()
}

// serves reports whether a person's image may be fetched from an address:
// over HTTPS from the image hosts of the two providers, or from the
// configured user address's own scheme and host.
func (p *provider) serves(u *url.URL) bool {
	if p.images != nil && u.Scheme == p.images.Scheme && u.Host == p.images.Host {
		return true
	}
	host := u.Hostname()
	return u.Scheme == "https" && (host == "avatars.githubusercontent.com" || strings.HasSuffix(host, ".googleusercontent.com"))
}

var errAnswer = errors.New("accounts: the provider's answer is not what a sign-in needs")

// readGoogle reads Google's answer at its user address. The handle is the
// address only when Google verified it. The image is asked for at 64 pixels:
// the size suffix of its address is replaced.
func readGoogle(answer []byte) (proto.AcctIdentity, string, error) {
	var u struct {
		Subject  string `json:"sub"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
		Picture  string `json:"picture"`
	}
	if json.Unmarshal(answer, &u) != nil || u.Subject == "" {
		return proto.AcctIdentity{}, "", errAnswer
	}
	who := proto.AcctIdentity{Subject: u.Subject, Name: u.Name}
	if u.Verified {
		who.Handle = strings.ToLower(u.Email)
	}
	picture, _, _ := strings.Cut(u.Picture, "=")
	return who, picture + "=s64-c", nil
}

// readGitHub reads GitHub's answer at its user address. A person who set no
// name is called by their login. The image is asked for at 64 pixels: s=64 is
// added to its address.
func readGitHub(answer []byte) (proto.AcctIdentity, string, error) {
	var u struct {
		ID     int64  `json:"id"`
		Login  string `json:"login"`
		Name   string `json:"name"`
		Avatar string `json:"avatar_url"`
	}
	if json.Unmarshal(answer, &u) != nil || u.ID == 0 {
		return proto.AcctIdentity{}, "", errAnswer
	}
	who := proto.AcctIdentity{Subject: strconv.FormatInt(u.ID, 10), Name: cmp.Or(u.Name, u.Login), Handle: u.Login}
	image, err := url.Parse(u.Avatar)
	if err != nil {
		return who, "", nil
	}
	q := image.Query()
	q.Set("s", "64")
	image.RawQuery = q.Encode()
	return who, image.String(), nil
}

// A sign-in that was started is remembered for stateLife, in memory.
const stateLife = 10 * time.Minute

// maxStates is how many sign-ins the service remembers at a time. Starting
// one needs no session, so without a bound anyone could fill the memory of
// the process, which also signals and relays.
const maxStates = 4096

// Where a callback sends the browser, and nowhere else.
const (
	signedIn = "/#/onboarding"
	failed   = "/?auth=failed#/onboarding"
)

// signin is a sign-in that was started and has not come back: the provider
// it was made for and, for a link, the account of the session that started
// it. A sign-in that is no link has no account.
type signin struct {
	provider, account string
}

var errState = errors.New("accounts: the state of the callback is not one this browser was given for this provider, or was used")

var errRefused = errors.New("accounts: the identity cannot be put in the account")

// remember makes the state of a sign-in, 16 random bytes in base64url, and
// keeps it until it is used or its time is over. While maxStates are kept it
// makes none.
func (a *accounts) remember(s signin) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.states) == maxStates {
		return "", false
	}
	state := string(proto.NewNonce())
	a.states[state] = s
	time.AfterFunc(a.life, func() { a.take(state) })
	return state, true
}

// take returns a remembered sign-in and forgets it: a state is used once.
func (a *accounts) take(state string) (signin, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.states[state]
	delete(a.states, state)
	return s, ok
}

func (a *accounts) list(w http.ResponseWriter, _ *http.Request) {
	on := proto.Providers{Providers: []string{}}
	for _, p := range a.providers {
		on.Providers = append(on.Providers, p.name)
	}
	answer(w, on, nil)
}

// at serves a request under /auth/<provider>/ for a provider that is on; any
// other is 404.
func (a *accounts) at(serve func(http.ResponseWriter, *http.Request, *provider)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		for _, p := range a.providers {
			if p.name == r.PathValue("provider") {
				serve(w, r, p)
				return
			}
		}
		answer(w, nil, errProvider)
	}
}

// redirect is the address a provider sends the person back to: the service's
// origin, which without a domain is http and the Host of the request, and the
// provider's callback.
func (a *accounts) redirect(r *http.Request, p *provider) string {
	return cmp.Or(a.origin, "http://"+r.Host) + "/auth/" + p.name + "/callback"
}

// start sends the browser to the provider with a new state, which it also
// gets in a cookie. With link=1 the sign-in adds the provider to the account
// of the live session; without one it fails as a callback does, and so does
// any start while the service remembers as many sign-ins as it may.
func (a *accounts) start(w http.ResponseWriter, r *http.Request, p *provider) {
	s := signin{provider: p.name}
	if r.URL.Query().Get("link") == "1" {
		var err error
		if _, s.account, err = a.session(r); err != nil {
			http.Redirect(w, r, failed, http.StatusFound)
			return
		}
	}
	state, ok := a.remember(s)
	if !ok {
		http.Redirect(w, r, failed, http.StatusFound)
		return
	}
	setCookie(w, r, stateCookie, state, int(a.life/time.Second))
	http.Redirect(w, r, p.authorize(a.redirect(r, p), state), http.StatusFound)
}

// callback finishes a sign-in and sends the browser on. A failure after the
// state was accepted is logged in one line: the provider, the step, and the
// HTTP status the provider answered with. One before that is not, because
// anyone can make it; and no line has the code or a token.
func (a *accounts) callback(w http.ResponseWriter, r *http.Request, p *provider) {
	to := signedIn
	if err := a.finish(w, r, p); err != nil {
		to = failed
		var f failure
		if errors.As(err, &f) {
			log.Printf("accounts: sign-in at %s failed at the %s, provider status %d", p.name, f.step, f.status)
		}
	}
	http.Redirect(w, r, to, http.StatusFound)
}

// failure is a sign-in that failed after its state was accepted: the step
// it failed at, and the HTTP status of the provider's answer, 0 where there
// was none.
type failure struct {
	step   string
	status int
	cause  error
}

func (f failure) Error() string { return f.step + ": " + f.cause.Error() }
func (f failure) Unwrap() error { return f.cause }

// finish is the callback of contracts/account.md section 3, steps 1 to 6.
// Every error is a sign-in that failed, and the browser is told no more.
func (a *accounts) finish(w http.ResponseWriter, r *http.Request, p *provider) error {
	s, err := a.returned(r, p)
	if err != nil {
		return err
	}
	who, err := a.identify(r.Context(), p, a.redirect(r, p), r.URL.Query().Get("code"))
	if err != nil {
		return err
	}
	if err := a.enter(w, r, who, s.account); err != nil {
		return failure{"store write", 0, err}
	}
	return nil
}

// enter records what the provider said and, unless the sign-in is a link,
// which keeps the session, opens a session.
func (a *accounts) enter(w http.ResponseWriter, r *http.Request, who proto.AcctIdentity, link string) error {
	account, ok, err := a.store.SignIn(who, link, a.now().UnixMilli())
	if err != nil || !ok {
		return errors.Join(err, errRefused)
	}
	if link != "" {
		return nil
	}
	return a.signIn(w, r, account)
}

// returned takes the sign-in that a callback finishes: its state equals the
// browser's cookie, is remembered for this provider and was not used before.
func (a *accounts) returned(r *http.Request, p *provider) (signin, error) {
	state := r.URL.Query().Get("state")
	if c, err := r.Cookie(cookieName(r, stateCookie)); err != nil || c.Value != state {
		return signin{}, errState
	}
	s, ok := a.take(state)
	if !ok || s.provider != p.name || !a.holds(r, s.account) {
		return s, errState
	}
	return s, nil
}

// holds reports whether a request may finish a sign-in: a link only under a
// live session of the account that started it.
func (a *accounts) holds(r *http.Request, account string) bool {
	if account == "" {
		return true
	}
	_, live, err := a.session(r)
	return err == nil && live == account
}

// identify asks a provider who signed in: it exchanges the code for an access
// token, reads the user address once with it, and fetches the person's
// image. The token ends with this call: it is neither stored nor logged.
func (a *accounts) identify(ctx context.Context, p *provider, redirect, code string) (proto.AcctIdentity, error) {
	var who proto.AcctIdentity
	var image string
	token, status, err := a.token(ctx, p, redirect, code)
	if err != nil {
		return who, failure{"token exchange", status, err}
	}
	said, status, err := a.ask(ctx, http.MethodGet, p.UserURL, "", http.Header{"Authorization": {"Bearer " + token}})
	if err == nil {
		who, image, err = p.read(said)
	}
	if err != nil {
		return who, failure{"profile read", status, err}
	}
	who.Provider = p.name
	who.Avatar, who.AvatarType = a.image(ctx, p, image)
	return who, nil
}

// token exchanges the code of a callback for an access token, and returns
// the status of the provider's answer too. The token address is asked for
// JSON: without that GitHub answers a form.
func (a *accounts) token(ctx context.Context, p *provider, redirect, code string) (string, int, error) {
	form := url.Values{"client_id": {p.ClientID}, "client_secret": {p.ClientSecret}, "code": {code}, "redirect_uri": {redirect}, "grant_type": {"authorization_code"}}
	said, status, err := a.ask(ctx, http.MethodPost, p.TokenURL, form.Encode(), http.Header{"Content-Type": {"application/x-www-form-urlencoded"}, "Accept": {"application/json"}})
	var granted struct {
		Token string `json:"access_token"`
	}
	if err != nil || json.Unmarshal(said, &granted) != nil || granted.Token == "" {
		return "", status, errors.Join(err, errAnswer)
	}
	return granted.Token, status, nil
}

// maxAnswer is the most bytes an answer of a provider may have; so a
// person's image is at most 64 KiB.
const maxAnswer = 64 << 10

// providerClient asks a provider: it waits 5 seconds for the whole answer and
// follows no redirect.
func providerClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// ask sends one request to a provider and returns the body of a 200 answer,
// and the HTTP status of the answer, 0 when there was none.
func (a *accounts) ask(ctx context.Context, method, address, body string, header http.Header) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, strings.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	maps.Copy(req.Header, header)
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	said, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil || resp.StatusCode != http.StatusOK || len(said) > maxAnswer {
		return nil, resp.StatusCode, errors.Join(err, errAnswer)
	}
	return said, resp.StatusCode, nil
}

// image fetches a person's image (contracts/account.md section 3, step 3):
// only from an address that serves reports, and only a PNG or a JPEG.
// Anything else leaves the account without an image and fails nothing.
func (a *accounts) image(ctx context.Context, p *provider, address string) ([]byte, string) {
	u, err := url.Parse(address)
	if err != nil || !p.serves(u) {
		return nil, ""
	}
	data, _, _ := a.ask(ctx, http.MethodGet, address, "", nil)
	if kind := http.DetectContentType(data); kind == "image/png" || kind == "image/jpeg" {
		return data, kind
	}
	return nil, ""
}
