package rendezvous

import (
	"slices"
	"strings"
	"sync"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// memStore is an AccountStore in memory. It keeps to contracts/account.md
// section 10 in what the service's tests rely on: an identity is in one
// account and a GitHub login with one identity, a session is pinned only
// while it is pinned to nobody, and the devices of a copy are replaced as a
// whole. fail makes the method of that name fail.
type memStore struct {
	mu         sync.Mutex
	fail       map[string]error
	calls      map[string]int // how often each method was called
	accounts   map[string]*memAccount
	identities []*memIdentity
	sessions   map[string]*memSession // by hash
	bound      map[string]string      // account to person
	claims     map[string]proto.Envelope
	copies     map[string][]proto.Envelope // by person
	valid      map[string][]string         // by person
	seen       map[string]int64
}

type memAccount struct {
	name, avatarType string
	avatar           []byte
	created, seen    int64
}

type memIdentity struct{ provider, subject, account, handle string }

type memSession struct {
	account, device string
	expires         int64
}

func newMemStore() *memStore {
	return &memStore{fail: map[string]error{}, calls: map[string]int{}, accounts: map[string]*memAccount{}, sessions: map[string]*memSession{}, bound: map[string]string{}, claims: map[string]proto.Envelope{}, copies: map[string][]proto.Envelope{}, valid: map[string][]string{}, seen: map[string]int64{}}
}

// fails makes a method fail with an error, or with nil succeed again.
func (m *memStore) fails(method string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fail[method] = err
}

// saw sets when devices were last connected.
func (m *memStore) saw(at map[string]int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for device, when := range at {
		m.seen[device] = when
	}
}

// begin locks the store for one method and returns its unlock and the failure
// that was asked of it.
func (m *memStore) begin(method string) (func(), error) {
	m.mu.Lock()
	m.calls[method]++
	return m.mu.Unlock, m.fail[method]
}

// called is how often a method was called since the last time this asked.
func (m *memStore) called(method string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.calls[method]
	m.calls[method] = 0
	return n
}

func (m *memStore) identity(provider, subject string) *memIdentity {
	for _, i := range m.identities {
		if i.provider == provider && i.subject == subject {
			return i
		}
	}
	return nil
}

func (m *memStore) identitiesOf(account string) []*memIdentity {
	var of []*memIdentity
	for _, i := range m.identities {
		if i.account == account {
			of = append(of, i)
		}
	}
	return of
}

func (m *memStore) SignIn(who proto.AcctIdentity, link string, now int64) (string, bool, error) {
	done, err := m.begin("SignIn")
	defer done()
	if err != nil {
		return "", false, err
	}
	held := m.identity(who.Provider, who.Subject)
	if link == "" {
		account := string(proto.NewNonce())
		if held != nil {
			account = held.account
		} else {
			m.accounts[account] = &memAccount{created: now}
		}
		a := m.accounts[account]
		a.name, a.avatar, a.avatarType, a.seen = who.Name, who.Avatar, who.AvatarType, now
		m.put(account, who)
		return account, true, nil
	}
	taken := slices.ContainsFunc(m.identitiesOf(link), func(i *memIdentity) bool { return i.provider == who.Provider })
	if taken || held != nil && m.bound[held.account] != "" {
		return link, false, nil
	}
	from := ""
	if held != nil {
		from = held.account
	}
	m.put(link, who)
	if from != "" && len(m.identitiesOf(from)) == 0 {
		delete(m.accounts, from)
		for hash, s := range m.sessions {
			if s.account == from {
				delete(m.sessions, hash)
			}
		}
	}
	return link, true, nil
}

// put puts an identity in an account with the handle the provider just said;
// another identity of the provider that held it loses it.
func (m *memStore) put(account string, who proto.AcctIdentity) {
	for _, i := range m.identities {
		if i.provider == who.Provider && i.subject != who.Subject && strings.EqualFold(i.handle, who.Handle) {
			i.handle = ""
		}
	}
	held := m.identity(who.Provider, who.Subject)
	if held == nil {
		held = &memIdentity{provider: who.Provider, subject: who.Subject}
		m.identities = append(m.identities, held)
	}
	held.account, held.handle = account, who.Handle
}

func (m *memStore) Account(id string) (proto.Account, bool, error) {
	done, err := m.begin("Account")
	defer done()
	a := m.accounts[id]
	if err != nil || a == nil {
		return proto.Account{}, false, err
	}
	account := proto.Account{ID: proto.ID(id), Name: a.name, Logins: []proto.AccountLogin{}}
	for _, provider := range []string{"google", "github"} {
		for _, i := range m.identitiesOf(id) {
			if i.provider == provider {
				account.Logins = append(account.Logins, proto.AccountLogin{Provider: provider, Handle: i.handle})
			}
		}
	}
	return account, a.avatar != nil, nil
}

func (m *memStore) Avatar(id string) ([]byte, string, error) {
	done, err := m.begin("Avatar")
	defer done()
	a := m.accounts[id]
	if err != nil || a == nil {
		return nil, "", err
	}
	return a.avatar, a.avatarType, nil
}

func (m *memStore) Find(provider, handle string) (string, error) {
	done, err := m.begin("Find")
	defer done()
	for _, i := range m.identities {
		if err == nil && i.provider == provider && handle != "" && strings.EqualFold(i.handle, handle) {
			return i.account, nil
		}
	}
	return "", err
}

func (m *memStore) OpenSession(hash []byte, account string, expires int64) error {
	done, err := m.begin("OpenSession")
	defer done()
	if err == nil {
		m.sessions[string(hash)] = &memSession{account: account, expires: expires}
	}
	return err
}

func (m *memStore) Session(hash []byte, now int64) (string, string, error) {
	done, err := m.begin("Session")
	defer done()
	s := m.sessions[string(hash)]
	if err != nil || s == nil || s.expires <= now {
		return "", "", err
	}
	return s.account, s.device, nil
}

func (m *memStore) PinSession(hash []byte, device string) (string, error) {
	done, err := m.begin("PinSession")
	defer done()
	s := m.sessions[string(hash)]
	if err != nil || s == nil {
		return "", err
	}
	if s.device == "" {
		s.device = device
	}
	return s.device, nil
}

func (m *memStore) CloseSession(hash []byte) error {
	done, err := m.begin("CloseSession")
	defer done()
	if err == nil {
		delete(m.sessions, string(hash))
	}
	return err
}

func (m *memStore) CloseSessionsOf(device, account string) error {
	done, err := m.begin("CloseSessionsOf")
	defer done()
	for hash, s := range m.sessions {
		if err == nil && s.device == device && s.account == account {
			delete(m.sessions, hash)
		}
	}
	return err
}

func (m *memStore) Bound(account string) (string, error) {
	done, err := m.begin("Bound")
	defer done()
	if err != nil {
		return "", err
	}
	return m.bound[account], nil
}

func (m *memStore) AccountOf(user string) (string, error) {
	done, err := m.begin("AccountOf")
	defer done()
	for account, bound := range m.bound {
		if err == nil && bound == user {
			return account, nil
		}
	}
	return "", err
}

func (m *memStore) Bind(account, user string, claim proto.Envelope, entries []proto.Envelope, valid []string) error {
	done, err := m.begin("Bind")
	defer done()
	if err != nil {
		return err
	}
	if was := m.bound[account]; was != "" && was != user {
		delete(m.copies, was)
		delete(m.valid, was)
	}
	m.bound[account], m.claims[account] = user, claim
	m.copies[user], m.valid[user] = append(m.copies[user], entries...), valid
	return nil
}

func (m *memStore) Copy(user string) ([]proto.Envelope, error) {
	done, err := m.begin("Copy")
	defer done()
	if err != nil {
		return nil, err
	}
	return slices.Clone(m.copies[user]), nil
}

func (m *memStore) Extend(user string, entries []proto.Envelope, valid []string) error {
	done, err := m.begin("Extend")
	defer done()
	if err == nil {
		m.copies[user], m.valid[user] = append(m.copies[user], entries...), valid
	}
	return err
}

func (m *memStore) Owners(device string) ([]string, error) {
	done, err := m.begin("Owners")
	defer done()
	var users []string
	for user, devices := range m.valid {
		if err == nil && slices.Contains(devices, device) {
			users = append(users, user)
		}
	}
	return users, err
}

func (m *memStore) Seen(device string, now int64) error {
	done, err := m.begin("Seen")
	defer done()
	if err == nil {
		m.seen[device] = now
	}
	return err
}

func (m *memStore) LastSeen(devices []string) (map[string]int64, error) {
	done, err := m.begin("LastSeen")
	defer done()
	seen := map[string]int64{}
	for _, device := range devices {
		if at, ok := m.seen[device]; ok && err == nil {
			seen[device] = at
		}
	}
	return seen, err
}
