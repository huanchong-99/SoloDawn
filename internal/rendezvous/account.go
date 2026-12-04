package rendezvous

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// AccountStore is the database of the account service.
// A thing that is not there is the zero value, never an error.
type AccountStore interface {
	// SignIn records what a provider said of a person (section 3, steps 4
	// and 5). With link "" it returns the account of the identity, making
	// one when it has none, and sets that account's name and image. With
	// link, an account id, it puts the identity in that account and leaves
	// name and image alone: an identity no account has is added; one in an
	// account that is bound to nobody is moved, and an account the move
	// leaves without an identity is deleted with its sessions. ok is
	// false, and nothing is written, when link is set and that account has
	// another identity of the provider, or the identity is in an account
	// that is bound to a person. A handle that another identity of the
	// provider held becomes empty there.
	SignIn(who proto.AcctIdentity, link string, now int64) (account string, ok bool, err error)
	// Account is the account without Avatar; image says whether one is stored.
	Account(id string) (account proto.Account, image bool, err error)
	Avatar(id string) (image []byte, mediaType string, err error)
	// Find is the account whose identity at provider has this handle.
	Find(provider, handle string) (account string, err error)

	OpenSession(hash []byte, account string, expires int64) error
	// Session is the account of a session that has not ended, and the
	// device it is pinned to, "" before the first signed request.
	Session(hash []byte, now int64) (account, device string, err error)
	// PinSession pins a session that is pinned to no device, and only
	// such a one, in one statement. pinned is the device the session is
	// pinned to afterwards: the caller answers 401 when it is another.
	PinSession(hash []byte, device string) (pinned string, err error)
	CloseSession(hash []byte) error
	// CloseSessionsOf deletes the sessions of account that are pinned to
	// device, and no session of another account.
	CloseSessionsOf(device, account string) error

	// Bound is the person an account is bound to; AccountOf the reverse.
	Bound(account string) (user string, err error)
	AccountOf(user string) (account string, err error)
	// Bind binds account to user with the signed claim and extends the
	// copy of user as Extend does. An account that was bound to another
	// person loses that person's copy and devices. One transaction.
	Bind(account, user string, claim proto.Envelope, entries []proto.Envelope, valid []string) error
	Copy(user string) ([]proto.Envelope, error)
	// Extend appends entries, which are only the new ones, at the versions
	// that follow the end of the stored copy of user, and replaces the
	// devices of that copy by valid. One transaction.
	Extend(user string, entries []proto.Envelope, valid []string) error
	// Owners are the bound people in whose copy device is valid.
	Owners(device string) (users []string, err error)

	Seen(device string, now int64) error
	LastSeen(devices []string) (map[string]int64, error)
}

// accounts is the account service of a rendezvous (contracts/account.md): a
// person signs in with Google or GitHub, and the service remembers which
// person, in the sense of the device log, that account belongs to. It gives
// no authority: it holds no device key and signs no entry. A service whose
// operator turned no provider on has none, and every path below is 404.
type accounts struct {
	store     AccountStore
	providers []*provider            // those that are on, google before github
	origin    string                 // https and the domain; empty with --listen alone
	client    *http.Client           // asks the providers
	now       func() time.Time       // the service's clock
	server    *server                // the signalling connections its frames go to
	life      time.Duration          // of a sign-in that was started
	mu        sync.Mutex             // guards states, logins and denied
	states    map[string]signin      // the sign-ins that were started, by their state
	logins    map[string]*asking     // the open login requests, by their account
	denied    map[string]deniedLogin // refusals waiting for the asking device to send acct
	// writer is held from the Copy that entries are judged against to the
	// Bind or Extend that stores the outcome, and until what follows from
	// them is sent, so that one request or frame at a time writes a person's
	// copy (section 10). It is one lock for everybody: a bind that takes an
	// account from another person writes for two. The server's lock is
	// taken after it, never before.
	writer sync.Mutex
	// copies are the device logs of bound people as the service verified
	// them, by person: each is what the store holds as that person's copy,
	// read and judged once and then kept in step with every Bind and
	// Extend. They and the logs in them are guarded by writer.
	copies map[string]*identity.Log
}

func newAccounts(store AccountStore, on []*provider, origin string) *accounts {
	return &accounts{store: store, providers: on, origin: origin, client: providerClient(), now: time.Now, life: stateLife, states: map[string]signin{}, logins: map[string]*asking{}, denied: map[string]deniedLogin{}, copies: map[string]*identity.Log{}}
}

// routes adds the requests of the account service to the service's mux, and
// gives the service the signalling server whose connections it sends to.
func (a *accounts) routes(mux *http.ServeMux, s *server) {
	a.server = s
	mux.HandleFunc("GET /auth/providers", a.list)
	mux.HandleFunc("GET /auth/{provider}/start", a.at(a.start))
	mux.HandleFunc("GET /auth/{provider}/callback", a.at(a.callback))
	mux.HandleFunc("POST /auth/logout", a.logout)
	mux.HandleFunc("POST /api/me", a.me)
	mux.HandleFunc("POST /api/bind", a.bind)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/login/deny", a.deny)
	mux.HandleFunc("POST /api/lookup", a.lookup)
	mux.HandleFunc("GET /api/avatar/{account}", a.avatar)
}

// refusal is an error of the account service as it goes on the wire
// (contracts/account.md section 4): the HTTP status, the code, and an English
// sentence for logs.
type refusal struct {
	status    int
	code, msg string
}

func (r refusal) Error() string { return r.msg }

var (
	errUnauthorized = refusal{http.StatusUnauthorized, "unauthorized", "The request has no live session."}
	errPinned       = refusal{http.StatusUnauthorized, "unauthorized", "The session belongs to another device."}
	errBadRequest   = refusal{http.StatusBadRequest, "bad_request", "The request does not read as its contract says."}
	errBadSig       = refusal{http.StatusBadRequest, "bad_sig", "The signature does not verify."}
	errStale        = refusal{http.StatusBadRequest, "stale", "The request was signed more than two minutes from now."}
	errAccount      = refusal{http.StatusForbidden, "forbidden", "The request names another account than the session's."}
	errLog          = refusal{http.StatusForbidden, "forbidden", "The entries are no device log of the person in which the signer is valid."}
	errProvider     = refusal{http.StatusNotFound, "not_found", "No such sign-in provider is on."}
	errNoRequest    = refusal{http.StatusNotFound, "not_found", "The account has no open login request of this id."}
	errNobody       = refusal{http.StatusNotFound, "not_found", "No account with this login is bound to a person."}
	errNoImage      = refusal{http.StatusNotFound, "not_found", "The account has no image."}
	errNotADevice   = refusal{http.StatusForbidden, "forbidden", "The signer is no valid device of the account's person."}
	errNoLogin      = refusal{http.StatusConflict, "conflict", "The account is bound to nobody, or the device is one of its person's already."}
	errOtherAccount = refusal{http.StatusConflict, "conflict", "These devices belong to another account."}
	errOtherPerson  = refusal{http.StatusConflict, "conflict", "The account is bound to another person."}
	errForked       = refusal{http.StatusConflict, "conflict", "The stored copy of the device log is not the beginning of this one."}
)

// answer writes the JSON answer of a request: v, or the error body for err.
// A failure of the service itself is 500, and logged.
func answer(w http.ResponseWriter, v any, err error) {
	status := http.StatusOK
	if err != nil {
		var refused refusal
		if !errors.As(err, &refused) {
			logFailure(err)
			refused = refusal{http.StatusInternalServerError, "internal", "The account service failed."}
		}
		status, v = refused.status, proto.AcctError{Err: proto.WireError{Code: refused.code, Message: refused.msg}}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// logFailure logs a failure of the service itself, where one happened.
func logFailure(err error) {
	if err != nil {
		log.Printf("accounts: %v", err)
	}
}

// The body of a signed request is at most maxBody, that of acct.bind, which
// carries a whole device log, maxBind.
const (
	maxBody = 64 << 10
	maxBind = 1 << 20
)

// window is how far the ts of a signed request may be from the service's
// clock, in milliseconds either way.
const window = 2 * 60 * 1000

// request is a signed request that passed the checks of contracts/account.md
// section 4: the account of its session, and its body.
type request struct {
	account string
	proto.AcctRequest
}

// open makes the five checks of a signed request in the contract's order, and
// reads its payload, of the type kind, into payload. The fifth pins the
// session to the signing device when it is pinned to none.
func (a *accounts) open(w http.ResponseWriter, r *http.Request, kind string, limit int64, payload any) (request, error) {
	hash, account, err := a.session(r)
	if err != nil {
		return request{}, err
	}
	body, err := signed(w, r, kind, limit, payload, a.now())
	if err != nil {
		return request{}, err
	}
	pinned, err := a.store.PinSession(hash, body.Env.Key)
	if err == nil && pinned != body.Env.Key {
		err = errPinned
	}
	return request{account, body}, err
}

// signed reads the body of a signed request and makes checks 2 to 4: the body
// and the payload read as the contract says and t is the type of the request;
// the signature verifies; ts is at most two minutes from now.
func signed(w http.ResponseWriter, r *http.Request, kind string, limit int64, payload any, now time.Time) (proto.AcctRequest, error) {
	var body proto.AcctRequest
	var head proto.AcctPayload
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || proto.Decode(data, &body) != nil || proto.Decode([]byte(body.Env.Payload), &head) != nil || head.Type != kind || proto.Decode([]byte(body.Env.Payload), payload) != nil {
		return body, errBadRequest
	}
	return body, verify(body.Env, head.Timestamp, now)
}

// verify makes check 1 of contracts/envelope.md section 3 and holds ts to the
// window. identity.OpenCommand makes that check first and answers BadSig for
// it alone; nothing else it checks is asked of a payload for this service,
// which has no device id, and whose session stands for check 2.
func verify(env proto.Envelope, ts int64, now time.Time) error {
	if _, err := identity.OpenCommand(env, "", anyDevice, now); err == identity.BadSig {
		return errBadSig
	}
	if age := now.UnixMilli() - ts; age > window || age < -window {
		return errStale
	}
	return nil
}

// anyDevice is the known-device check of an envelope for this service.
func anyDevice(string) bool { return true }

func (a *accounts) me(w http.ResponseWriter, r *http.Request) {
	var p proto.AcctMe
	var state proto.AcctState
	req, err := a.open(w, r, "acct.me", maxBody, &p)
	if err == nil {
		state, err = a.state(req.account, req.Env.Key, p.User)
	}
	answer(w, state, err)
}

func (a *accounts) bind(w http.ResponseWriter, r *http.Request) {
	var p proto.AcctBind
	var state proto.AcctState
	req, err := a.open(w, r, "acct.bind", maxBind, &p)
	if err == nil {
		err = a.rebind(req, p)
	}
	if err == nil {
		state, err = a.state(req.account, req.Env.Key, p.User)
	}
	answer(w, state, err)
}

// state is where a device stands with an account (contracts/account.md 4.1):
// the answer to acct.me, and to acct.bind once it is stored. user is the
// person the device says it belongs to, empty for nobody.
func (a *accounts) state(account, device, user string) (proto.AcctState, error) {
	state := proto.AcctState{Entries: []proto.Envelope{}, Devices: []proto.AcctDevice{}}
	var err error
	if state.Account, err = a.profile(account); err != nil {
		return state, err
	}
	if state.User, err = a.store.Bound(account); err != nil {
		return state, err
	}
	if state.User == "" {
		state.Kind, err = a.unbound(user)
		return state, err
	}
	return a.bound(state, device, user)
}

// profile is an account as its own person reads it.
func (a *accounts) profile(id string) (proto.Account, error) {
	account, image, err := a.store.Account(id)
	if image {
		account.Avatar = "/api/avatar/" + id
	}
	return account, err
}

// unbound is the kind of a device before an account that is bound to nobody.
// A device whose person is bound to another account has none: 409.
func (a *accounts) unbound(user string) (string, error) {
	if user == "" {
		return "new", nil
	}
	other, err := a.store.AccountOf(user)
	if err == nil && other != "" {
		err = errOtherAccount
	}
	return "bind", err
}

// bound completes the state of an account that is bound to state.User, from
// the copy of that person's device log.
func (a *accounts) bound(state proto.AcctState, device, user string) (proto.AcctState, error) {
	a.writer.Lock()
	defer a.writer.Unlock()
	copied, err := a.copyOf(state.User)
	if err != nil {
		return state, err
	}
	state.Kind = standing(copied, device, user)
	state.Entries = append(state.Entries, copied.Entries...)
	state.Devices, err = a.devices(valid(copied))
	return state, err
}

// copyOf is the copy of a person's device log: the one in memory, or else
// the stored one, judged from entry 1 and then kept, so that the store is
// read and the signatures are verified once for a person and not for every
// request and frame. A person without a copy has an empty log, which is not
// kept: only bound people have one, so the accounts bound what is kept. Its
// callers hold writer.
func (a *accounts) copyOf(user string) (*identity.Log, error) {
	if copied := a.copies[user]; copied != nil {
		return copied, nil
	}
	entries, err := a.store.Copy(user)
	if err != nil {
		return nil, err
	}
	copied, err := identity.Replay(user, entries)
	if err == nil && len(entries) != 0 {
		a.copies[user] = copied
	}
	return copied, err
}

// standing is the kind of a device before an account that is bound to the
// person of a log.
func standing(copied *identity.Log, device, user string) string {
	if copied.Valid(device) {
		return "in"
	}
	if user != "" && user != copied.User {
		return "conflict"
	}
	return "pending"
}

// devices says of each device whether it is connected now, and when it last
// was.
func (a *accounts) devices(ids []string) ([]proto.AcctDevice, error) {
	seen, err := a.store.LastSeen(ids)
	devices := []proto.AcctDevice{}
	for _, id := range ids {
		devices = append(devices, proto.AcctDevice{Device: id, Online: a.server.connected(id), Seen: seen[id]})
	}
	return devices, err
}

// valid lists the devices that are valid at the end of a log, in the order of
// the entries that made them so. It reads of an entry what the log's rules
// read, its dev, and nothing else.
func valid(l *identity.Log) []string {
	devices := []string{}
	for _, env := range l.Entries {
		var e struct {
			Device string `json:"dev"`
		}
		_ = proto.Decode([]byte(env.Payload), &e) // an accepted entry names a device
		if l.Valid(e.Device) && !slices.Contains(devices, e.Device) {
			devices = append(devices, e.Device)
		}
	}
	return devices
}

// rebind makes the checks of an acct.bind and stores its outcome
// (contracts/account.md 4.2).
func (a *accounts) rebind(req request, p proto.AcctBind) error {
	if string(p.Account) != req.account {
		return errAccount
	}
	l, err := identity.Replay(p.User, req.Entries)
	if err != nil || !l.Valid(req.Env.Key) {
		return errLog
	}
	a.writer.Lock()
	defer a.writer.Unlock()
	return a.write(req, p, l)
}

// write binds the account of a request to the person of a verified log, as
// the one writer of that person's copy. An account leaves another person only
// with replace.
func (a *accounts) write(req request, p proto.AcctBind, l *identity.Log) error {
	bound, err := a.bindable(req.account, l.User)
	if err != nil {
		return err
	}
	if bound != "" && bound != l.User && !p.Replace {
		return errOtherPerson
	}
	return a.put(req, l, bound)
}

// put stores the claim of a request and the entries of its log that the
// copy lacks, and passes those on as any entry the copy gains. The claim
// that is stored is this request's, also when the account was bound to the
// person before. was is the person the account was bound to, who has no copy
// any more when that is another.
func (a *accounts) put(req request, l *identity.Log, was string) error {
	copied, err := a.lacking(l)
	if err != nil {
		return err
	}
	held := len(copied.Entries)
	if err := a.store.Bind(req.account, l.User, req.Env, l.Entries[held:], valid(l)); err != nil {
		return err
	}
	delete(a.copies, was)
	a.copies[l.User] = l
	a.spread(req.account, valid(copied), l, l.Entries[held:], nil)
	return nil
}

// bindable holds that a person is bound to no other account, and returns the
// person the account is bound to.
func (a *accounts) bindable(account, user string) (string, error) {
	owner, err := a.store.AccountOf(user)
	if err != nil {
		return "", err
	}
	if owner != "" && owner != account {
		return "", errOtherAccount
	}
	return a.store.Bound(account)
}

// lacking is the copy of a person's log, which must be the beginning of the
// log they send: at every version it holds, the same envelope. The entries
// after it are those the copy lacks: all of them for a person without one.
func (a *accounts) lacking(l *identity.Log) (*identity.Log, error) {
	copied, err := a.copyOf(l.User)
	if err != nil {
		return nil, err
	}
	if held := copied.Entries; len(held) > len(l.Entries) || !slices.Equal(held, l.Entries[:len(held)]) {
		return nil, errForked
	}
	return copied, nil
}
