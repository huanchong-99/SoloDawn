package rendezvous

import (
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The account frames of contracts/rendezvous.md 2.4, and the copy of a bound
// person's device log that they keep current (contracts/account.md section
// 5). A connection of a person is one whose latest acct frame named that
// person and whose device is valid at the end of the copy of that person's
// log: naming a person gives nothing by itself, and a device's place in a
// log decides nothing about what it is shown.

// frame takes an account frame. A service without accounts has none, and
// before acct a devlog frame is none either: both are an unknown frame, which
// closes the connection.
func (a *accounts) frame(c *client, m fields, kind string) bool {
	if a == nil {
		return false
	}
	if kind == "acct" {
		return a.hello(c, m)
	}
	return c.acct && a.arrive(c, m)
}

// hello takes an acct frame: the client reads the account frames, and its
// device belongs to user, or to nobody. A connection of that person is sent
// the whole copy, and the login request that is open for the person's
// account. Any other is sent how the login request of its device ended.
func (a *accounts) hello(c *client, m fields) bool {
	var user string
	if raw, named := m["user"]; named && proto.Decode(raw, &user) != nil {
		return false
	}
	a.writer.Lock()
	defer a.writer.Unlock()
	account, copied, err := a.person(user)
	logFailure(err)
	s := a.server
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.online[c.id] != c {
		return false
	}
	c.acct, c.user = true, user
	if copied.Valid(c.id) {
		sendAll(c, logFrames(user, copied.Entries))
		a.show(c, account, user)
	} else {
		a.tellEnd(c)
	}
	return true
}

// person is the account a person is bound to and the copy of their device
// log. A person no account is bound to has neither: the log is empty.
func (a *accounts) person(user string) (string, *identity.Log, error) {
	account, err := a.store.AccountOf(user)
	if err != nil || account == "" {
		return "", &identity.Log{User: user}, err
	}
	copied, err := a.copyOf(user)
	if err != nil {
		return "", &identity.Log{User: user}, err
	}
	return account, copied, nil
}

// arrive takes a devlog frame: entries of one person's device log. Who sent
// them does not matter, an entry carries its own signature.
func (a *accounts) arrive(c *client, m fields) bool {
	var user string
	var entries []proto.Envelope
	if proto.Decode(m["user"], &user) != nil || proto.Decode(m["entries"], &entries) != nil {
		return false
	}
	a.writer.Lock()
	defer a.writer.Unlock()
	logFailure(a.extend(user, entries, c))
	return true
}

// extend judges entries against the copy of a person's log with the rules of
// the log, appends those it accepts, and passes them on. Entries of a person
// no account is bound to are dropped; a refused entry, and one the copy
// holds, changes nothing.
func (a *accounts) extend(user string, entries []proto.Envelope, from *client) error {
	account, copied, err := a.person(user)
	if err != nil || account == "" {
		return err
	}
	before := valid(copied)
	gained := gain(copied, entries)
	if len(gained) == 0 {
		return nil
	}
	if err := a.store.Extend(user, gained, valid(copied)); err != nil {
		delete(a.copies, user) // the log in memory is ahead of the store now: read it again
		return err
	}
	a.spread(account, before, copied, gained, from)
	return nil
}

// gain applies entries to a log and returns those it accepted.
func gain(l *identity.Log, entries []proto.Envelope) []proto.Envelope {
	var gained []proto.Envelope
	for _, env := range entries {
		if added, _ := l.Apply(env); added {
			gained = append(gained, env)
		}
	}
	return gained
}

// spread is what follows when the copy of a person's log gained entries
// (section 5, points 3 to 5). The entries go to every connection of the
// person but the one they came from, also to one that was a connection of
// the person before them: a device that an entry revokes gets that entry. A
// device they revoke then loses its sessions in the person's account, and
// its connection of the person; what it has in another account is not this
// person's to end. And a login request whose device the log now holds as
// valid ends. before are the devices that were valid before the entries; l
// is the log with them.
func (a *accounts) spread(account string, before []string, l *identity.Log, gained []proto.Envelope, from *client) {
	for _, device := range before {
		if !l.Valid(device) {
			logFailure(a.store.CloseSessionsOf(device, account))
		}
	}
	frames := logFrames(l.User, gained)
	s := a.server
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, device := range append(before, added(before, l)...) {
		s.hand(s.of(device, l.User), frames, from, l.Valid(device))
	}
	a.settle(account, l)
}

// added are the valid devices of a log that are not among those before.
func added(before []string, l *identity.Log) []string {
	var devices []string
	for _, device := range valid(l) {
		if !slices.Contains(before, device) {
			devices = append(devices, device)
		}
	}
	return devices
}

// hand sends the frames of gained entries to a connection of their person,
// unless they came from it, and ends the connection of a device that is no
// longer valid.
func (s *server) hand(c *client, frames []proto.Devlog, from *client, valid bool) {
	if c == nil {
		return
	}
	if c != from {
		sendAll(c, frames)
	}
	if !valid {
		c.end()
	}
}

func sendAll(c *client, frames []proto.Devlog) {
	for _, frame := range frames {
		c.send(frame)
	}
}

// logFrames puts entries of a person's device log into devlog frames, in
// order, as many in each as a frame holds.
func logFrames(user string, entries []proto.Envelope) []proto.Devlog {
	var frames []proto.Devlog
	frame := proto.Devlog{Type: "devlog", User: user}
	for _, env := range entries {
		longer := frame
		longer.Entries = append(frame.Entries, env)
		if len(frame.Entries) != 0 && len(encode(longer)) > maxBytes {
			frames = append(frames, frame)
			longer.Entries = []proto.Envelope{env}
		}
		frame = longer
	}
	if len(frame.Entries) != 0 {
		frames = append(frames, frame)
	}
	return frames
}

// seen stores that a device that is valid in a copy is connected now, or was
// until now (section 5, "Last connected"). A service without accounts stores
// nothing.
func (a *accounts) seen(device string) {
	if a == nil {
		return
	}
	owners, err := a.store.Owners(device)
	if err == nil && len(owners) != 0 {
		err = a.store.Seen(device, a.now().UnixMilli())
	}
	logFailure(err)
}
