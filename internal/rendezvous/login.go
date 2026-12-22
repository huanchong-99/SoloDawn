package rendezvous

import (
	"cmp"
	"io"
	"maps"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// A login request is open for loginLife (contracts/account.md section 6).
const loginLife = 10 * time.Minute

// maxSaid is the most characters each thing may have that a device says of
// itself in a login request.
const maxSaid = 64

// asking is an open login request: a device that signed in to an account
// asks the devices of the account's person to add it. An account has one,
// in memory; a new one replaces it.
type asking struct {
	id     proto.ID
	device string          // the device that asks
	said   proto.AcctLogin // what it says of itself; the service checks none of it
	at     int64           // when it asked, by the service's clock
}

// deadline is when the request ends if nobody answers it.
func (q *asking) deadline() int64 { return q.at + loginLife.Milliseconds() }

// endedLogin is how a login request ended that was answered before its
// deadline.
type endedLogin struct {
	done     proto.LoginDone // what the device that asked is told
	deadline int64           // of the request
}

// frame is the login frame of the request for the devices of user.
func (q *asking) frame(user string) proto.LoginAsk {
	return proto.LoginAsk{Type: "login", ID: q.id, User: user, Key: q.device, Device: q.said.Device, Browser: q.said.Browser, Zone: q.said.Zone, At: q.at}
}

// asked is the login request of an account that is open: at its deadline a
// request is deleted, and nothing is sent.
func (a *accounts) asked(account string) *asking {
	a.mu.Lock()
	defer a.mu.Unlock()
	q := a.logins[account]
	if q != nil && a.past(q.deadline()) {
		delete(a.logins, account)
		return nil
	}
	return q
}

// past reports whether the deadline of a request has come.
func (a *accounts) past(deadline int64) bool { return a.now().UnixMilli() >= deadline }

// keep makes a request the open one of its account, in place of the one
// before, and forgets how an earlier request of its device ended.
func (a *accounts) keep(account string, q *asking) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logins[account] = q
	delete(a.ended, q.device)
}

// end deletes the open request of an account and remembers how it ended,
// until the request's deadline.
func (a *accounts) end(account string, q *asking, done proto.LoginDone) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.logins, account)
	maps.DeleteFunc(a.ended, func(_ string, e endedLogin) bool { return a.past(e.deadline) })
	a.ended[q.device] = endedLogin{done, q.deadline()}
}

// tellEnd tells a device that sent acct how its login request ended. Its
// callers hold the server's lock.
func (a *accounts) tellEnd(c *client) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if e, ok := a.ended[c.id]; ok && !a.past(e.deadline) {
		c.send(e.done)
	}
}

// show sends a connection of a person the login request that is open for
// the person's account. Its callers hold the server's lock.
func (a *accounts) show(c *client, account, user string) {
	if q := a.asked(account); q != nil {
		c.send(q.frame(user))
	}
}

// settle ends the login request of an account whose device the person's log
// now holds as valid. Its callers hold the server's lock.
func (a *accounts) settle(account string, l *identity.Log) {
	if q := a.asked(account); q != nil && l.Valid(q.device) {
		a.done(account, q, true)
	}
}

// done ends a login request and tells the device that asked how. No frame can
// be known to have been read: the device may not have sent acct yet, the
// connection may be one its page has left, and the acct.me it sent beside its
// acct may have been answered before the end. So the end is remembered, and
// tellEnd says it again after each acct. Its callers hold the server's lock.
func (a *accounts) done(account string, q *asking, ok bool) {
	done := proto.LoginDone{Type: "login.done", ID: q.id, OK: ok}
	a.end(account, q, done)
	if c := a.server.online[q.device]; c != nil && c.acct {
		c.send(done)
	}
}

func (a *accounts) login(w http.ResponseWriter, r *http.Request) {
	var p proto.AcctLogin
	var opened proto.AcctLoginAnswer
	req, err := a.open(w, r, "acct.login", maxBody, &p)
	if err == nil {
		opened, err = a.request(req, p)
	}
	answer(w, opened, err)
}

// request opens the login request of a device: its account is bound, and
// the device is not valid at the end of the copy of that person's log. The
// request goes to every connection of the person.
func (a *accounts) request(req request, p proto.AcctLogin) (proto.AcctLoginAnswer, error) {
	if !short(p.Device, p.Browser, p.Zone) {
		return proto.AcctLoginAnswer{}, errBadRequest
	}
	a.writer.Lock()
	defer a.writer.Unlock()
	copied, err := a.owner(req.account)
	if err != nil {
		return proto.AcctLoginAnswer{}, err
	}
	if copied.User == "" || copied.Valid(req.Env.Key) {
		return proto.AcctLoginAnswer{}, errNoLogin
	}
	q := &asking{id: proto.NewNonce(), device: req.Env.Key, said: p, at: a.now().UnixMilli()}
	a.keep(req.account, q)
	a.tell(copied, q)
	return proto.AcctLoginAnswer{ID: q.id, Deadline: q.deadline()}, nil
}

// short reports whether each thing a device says of itself has at most
// maxSaid characters.
func short(said ...string) bool {
	for _, text := range said {
		if utf8.RuneCountInString(text) > maxSaid {
			return false
		}
	}
	return true
}

// tell sends a login request to every connection of the person of a log.
func (a *accounts) tell(l *identity.Log, q *asking) {
	s := a.server
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, device := range valid(l) {
		if c := s.of(device, l.User); c != nil {
			c.send(q.frame(l.User))
		}
	}
}

// owner is the copy of the device log of the person an account is bound to.
// An account that is bound to nobody has the empty log of nobody.
func (a *accounts) owner(account string) (*identity.Log, error) {
	user, err := a.store.Bound(account)
	if err != nil {
		return nil, err
	}
	return a.copyOf(user)
}

func (a *accounts) deny(w http.ResponseWriter, r *http.Request) {
	var p proto.AcctDeny
	req, err := a.open(w, r, "acct.deny", maxBody, &p)
	if err == nil {
		err = a.refuse(req, p.ID)
	}
	if err != nil {
		answer(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// refuse ends the open login request of the session's account, for a valid
// device of the account's person: 404 for an id that is not that request's,
// 403 for any other signer. The device that asked is told.
func (a *accounts) refuse(req request, id proto.ID) error {
	a.writer.Lock()
	defer a.writer.Unlock()
	q := a.asked(req.account)
	if q == nil || q.id != id {
		return errNoRequest
	}
	copied, err := a.owner(req.account)
	if err != nil {
		return err
	}
	if !copied.Valid(req.Env.Key) {
		return errNotADevice
	}
	a.server.mu.Lock()
	defer a.server.mu.Unlock()
	a.done(req.account, q, false)
	return nil
}

// lookup finds the person of a Google address or a GitHub login, matched
// whole, for a request with a live session (contracts/account.md section 8).
func (a *accounts) lookup(w http.ResponseWriter, r *http.Request) {
	var q proto.AcctLookup
	var found proto.AcctPerson
	_, _, err := a.session(r)
	if err == nil {
		err = readBody(w, r, &q)
	}
	if err == nil {
		found, err = a.find(q)
	}
	answer(w, found, err)
}

// readBody reads the JSON body of a request that is not signed.
func readBody(w http.ResponseWriter, r *http.Request, v any) error {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil || proto.Decode(data, v) != nil {
		return errBadRequest
	}
	return nil
}

// find is the person the account of a login is bound to: 404 when no
// identity has the login, and when its account is bound to nobody.
func (a *accounts) find(q proto.AcctLookup) (proto.AcctPerson, error) {
	found := proto.AcctPerson{Provider: q.Provider}
	account, err := a.store.Find(q.Provider, q.Handle)
	if err != nil {
		return found, err
	}
	a.writer.Lock()
	defer a.writer.Unlock()
	copied, err := a.owner(account)
	if err != nil {
		return found, err
	}
	if copied.User == "" {
		return found, errNobody
	}
	found.User = copied.User
	if found.Devs, err = a.lastFirst(browsers(copied)); err != nil {
		return found, err
	}
	return a.described(found, account)
}

// described adds to a person what their account says: the name, the image,
// and for GitHub the login as GitHub spells it. A Google address is left
// out: the asker typed it.
func (a *accounts) described(found proto.AcctPerson, account string) (proto.AcctPerson, error) {
	profile, err := a.profile(account)
	found.Name, found.Avatar = profile.Name, profile.Avatar
	for _, login := range profile.Logins {
		if login.Provider == "github" && found.Provider == "github" {
			found.Handle = login.Handle
		}
	}
	return found, err
}

// lastFirst orders devices by when they were last connected, the latest
// first.
func (a *accounts) lastFirst(devices []string) ([]string, error) {
	seen, err := a.store.LastSeen(devices)
	slices.SortStableFunc(devices, func(x, y string) int { return cmp.Compare(seen[y], seen[x]) })
	return devices, err
}

// browsers are the valid devices of a log whose latest add calls them a
// browser.
func browsers(l *identity.Log) []string {
	kind := map[string]string{}
	for _, env := range l.Entries {
		var e struct {
			Op     string `json:"op"`
			Device string `json:"dev"`
			Kind   string `json:"kind,omitempty"`
		}
		if proto.Decode([]byte(env.Payload), &e) == nil && e.Op == "add" {
			kind[e.Device] = e.Kind
		}
	}
	devices := []string{}
	for _, device := range valid(l) {
		if kind[device] == "browser" {
			devices = append(devices, device)
		}
	}
	return devices
}

// avatar answers the stored image of an account with its own type, for a
// request with a live session.
func (a *accounts) avatar(w http.ResponseWriter, r *http.Request) {
	var image []byte
	var kind string
	_, _, err := a.session(r)
	if err == nil {
		image, kind, err = a.store.Avatar(r.PathValue("account"))
	}
	if err == nil && len(image) == 0 {
		err = errNoImage
	}
	if err != nil {
		answer(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(image)
}
