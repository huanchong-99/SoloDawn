package node

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/peer"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

const pairWindow = 10 * time.Minute

var (
	errNoRendezvous = errors.New("no rendezvous URL configured")
	errRoomFull     = errors.New("pairing room is full")
	errPairExpired  = errors.New("pairing code expired")
	errUnreached    = errors.New("pairing code expired: no connection to the browser could be made; check a firewall on this computer or its network")
	errNodeStopped  = errors.New("the node stopped")
	pairSchemes     = map[string]string{"wss": "https", "https": "https", "ws": "http", "http": "http"}
)

type (
	// PairLink is the answer to pair.browser and PairBrowser (flows/pairing.md C).
	PairLink struct {
		Link    string `json:"link"`
		Expires int64  `json:"expires"`
	}
	// PairResult reports the peer and path enrolled by Pair (flows/pairing.md A.13).
	PairResult struct {
		Device, Name, Fingerprint, Path string
	}
	// PairConfig configures room pairing and pair.browser on a node.
	PairConfig struct {
		Key          identity.Key
		Store        *store.Store
		Logs         *Logs
		Sessions     *Sessions
		Paths        func() []*peer.Path
		Name, WebURL func() string
		Rendezvous   func() []string
		Now          func() time.Time
		After        func(time.Duration) <-chan time.Time
	}
	// Pairer runs pairing rooms in both roles, serves pair.browser and hosts
	// the rooms of the open invitation codes.
	// Lock order: mu is a leaf lock guarding attempts, links, codes and
	// codePeers; it is never held across Store.Write, Logs, Sessions, Peer or
	// WebSocket calls. codeMu is taken before Store.Write and before mu, and
	// held while the frames about the rooms of codes are written.
	Pairer struct {
		// Peer handles WebRTC signalling on paths dialled by Pairer; N-4 sets
		// it after peer.New when Peer's callbacks reference this Pairer.
		Peer      *peer.Peer
		cfg       PairConfig
		mu        sync.Mutex
		attempts  map[*pairAttempt]bool
		links     map[string]*pairAttempt
		codeMu    sync.Mutex
		codes     map[string]*code     // the open codes, by group
		codePeers map[string]*codePeer // the joining peers of codes, by device
		// invited holds, under mu, the open invitations by person by device
		// they name, newest first, and invitedConns the joining connections of
		// those devices that are not admitted. Under codeMu: invitedKey names
		// the open invitations read last, invitedEnded is closed when they
		// change, and watched is the watch list sent for them.
		invited      map[string][]personInvite
		invitedConns map[string]*map[Ctl]bool
		invitedKey   string
		invitedEnded chan struct{}
		watched      []string
	}
	pairAttempt struct {
		role, wantRole, room, label, saveName, pathUsed string
		secret                                          identity.Secret
		link                                            PairLink
		rawSelf                                         json.RawMessage
		cancel                                          context.CancelFunc
		ownedPaths                                      []*peer.Path
		routes                                          []peer.Route
		peer                                            proto.Pair
		conn                                            Ctl
		done, used                                      bool
		pathsLeft                                       int
		outcome                                         chan error // single reader: waitPair (role "b") or watchBrowser (role "a")
		invitation                                      invitation
		joining                                         map[Ctl]bool
	}
)

// NewPairer constructs a Pairer and wires pair.browser into cfg.Sessions.
func NewPairer(cfg PairConfig) *Pairer {
	p := newPairer(cfg)
	p.bind(cfg.Sessions)
	return p
}

func newPairer(cfg PairConfig) *Pairer {
	if cfg.Name == nil {
		cfg.Name = func() string { return ReadName(cfg.Store) }
	}
	if cfg.Rendezvous == nil {
		cfg.Rendezvous = func() []string { return ReadRendezvous(cfg.Store) }
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.After == nil {
		cfg.After = time.After
	}
	return &Pairer{
		cfg: cfg, attempts: map[*pairAttempt]bool{}, links: map[string]*pairAttempt{},
		codes: map[string]*code{}, codePeers: map[string]*codePeer{},
		invited: map[string][]personInvite{}, invitedConns: map[string]*map[Ctl]bool{}, invitedEnded: make(chan struct{}),
	}
}

func (p *Pairer) bind(s *Sessions) {
	p.cfg.Sessions = s
	s.Commands["pair.browser"] = p.cmdPairBrowser
	s.Replays["pair.browser"] = p.replayPairBrowser
	s.onPairHello, s.onPairAdopt = p.onPairHello, p.onPairAdopt
}

// Close ends every open pairing attempt and discards its secret.
func (p *Pairer) Close() {
	p.mu.Lock()
	open := slices.Collect(maps.Keys(p.attempts))
	p.mu.Unlock()
	for _, a := range open {
		p.finish(a, net.ErrClosed)
	}
}

// Known reports whether device completed a room exchange on an active
// attempt or under an open code, or an open invitation by person names it.
func (p *Pairer) Known(device string) bool { return len(p.Routes(device)) > 0 || p.isInvited(device) }

// Routes returns the active signalling routes for a pairing peer, or nil.
func (p *Pairer) Routes(device string) []peer.Route {
	now := p.cfg.Now().UnixMilli()
	p.mu.Lock()
	defer p.mu.Unlock()
	if a := p.findPeerLocked(device, now); a != nil {
		return slices.Clone(a.routes)
	}
	if rec := p.codePeers[device]; rec != nil {
		return []peer.Route{rec.route}
	}
	return nil
}

// Serve runs a ctl session on Sessions, marking it paired when device matches
// an active room exchange, and joining when the exchange was for an
// invitation or under a code.
func (p *Pairer) Serve(ctx context.Context, device string, raw Ctl) {
	a, rec := p.attach(device, raw)
	switch {
	case rec != nil:
		p.serveJoining(ctx, p.codeVia(rec), device, raw)
	case a == nil:
		p.serveOther(ctx, device, raw)
	case a.invitation.group != "":
		p.serveJoining(ctx, p.inviteVia(a), device, raw)
	default:
		c := &sesConn{device: device, label: a.label, paired: true, raw: raw, staging: map[string]*identity.Log{}}
		p.cfg.Sessions.serve(ctx, c, nil)
		p.finish(a, io.EOF)
	}
}

// attach finds what the connection of a device belongs to, an attempt or
// else a code, and notes the connection there.
func (p *Pairer) attach(device string, raw Ctl) (*pairAttempt, *codePeer) {
	now := p.cfg.Now().UnixMilli()
	p.mu.Lock()
	defer p.mu.Unlock()
	a, rec := p.findPeerLocked(device, now), p.codePeers[device]
	switch {
	case a == nil && rec != nil:
		(*rec.joining)[raw] = true
		return nil, rec
	case a == nil:
	case a.invitation.group != "":
		a.joining[raw] = true
	default:
		a.conn = raw
	}
	return a, nil
}

// HandleEvent processes a non-signalling rendezvous frame ("joined", "full" or
// "room") received on path. A frame for the room of no attempt may be a pair
// message under a code; a full for the room of a code ends nothing.
func (p *Pairer) HandleEvent(ctx context.Context, path *peer.Path, kind string, data []byte) {
	var f proto.RoomID
	proto.Decode(data, &f)
	a := p.findRoom(f.Room)
	switch {
	case a == nil:
		p.onCodeMsg(path, f.Room, data)
	case kind == "joined":
		path.Write(ctx, proto.RoomData{RoomID: proto.RoomID{Type: "room", Room: f.Room}, Data: a.rawSelf})
	case kind == "full":
		p.finish(a, errRoomFull)
	case kind == "room":
		p.onPairMsg(a, data)
	}
}

// Pair joins the room of req.Secret in role "b" and waits for the browser to
// adopt this unowned node (flows/pairing.md A, B).
func (p *Pairer) Pair(ctx context.Context, req PairRequest) (PairResult, error) {
	if p.cfg.Logs.Owner() != "" {
		return PairResult{}, ErrOwned
	}
	a, err := p.openRoleB(ctx, req)
	if err != nil {
		return PairResult{}, err
	}
	if err := p.waitPair(ctx, a); err != nil {
		return PairResult{}, err
	}
	p.mu.Lock()
	res := PairResult{Device: a.peer.Key, Name: a.label, Fingerprint: p.cfg.Key.Fingerprint(), Path: a.pathUsed}
	p.mu.Unlock()
	return res, nil
}

func (p *Pairer) openRoleB(ctx context.Context, req PairRequest) (*pairAttempt, error) {
	secret, err := identity.ParseSecret(req.Secret)
	if err != nil {
		return nil, err
	}
	var shared []*peer.Path
	urls := req.Rendezvous
	if len(urls) == 0 {
		shared, urls = p.sharedPaths(), p.cfg.Rendezvous()
	}
	a := &pairAttempt{role: "b", wantRole: "a", secret: secret, label: cmp.Or(req.Name, p.cfg.Name()), saveName: req.Name}
	return a, p.openAttempt(ctx, a, shared, urls)
}

// PairBrowser creates a single-use secret, joins its room in role "a", and
// returns the 10-minute #pair=<secret> link (flows/pairing.md C).
func (p *Pairer) PairBrowser(ctx context.Context, webURL string) (PairLink, error) {
	a, err := p.startBrowser(ctx, webURL)
	if err != nil {
		return PairLink{}, err
	}
	return a.link, nil
}

func (p *Pairer) cmdPairBrowser(ctx context.Context, _ Ctl, by string, payload json.RawMessage) (any, error) {
	var cmd proto.HostCommand
	if err := proto.Decode(payload, &cmd); err != nil {
		return nil, &host.Error{Code: "bad_request", Message: err.Error()}
	}
	webURL := ""
	if p.cfg.WebURL != nil {
		webURL = p.cfg.WebURL()
	}
	a, err := p.startBrowser(ctx, webURL)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.links[by+"\x00"+string(cmd.Nonce)] = a
	p.mu.Unlock()
	return a.link, nil
}

func (p *Pairer) replayPairBrowser(_ context.Context, _ Ctl, by string, payload json.RawMessage) (any, error) {
	var cmd proto.HostCommand
	proto.Decode(payload, &cmd)
	now := p.cfg.Now().UnixMilli()
	p.mu.Lock()
	a := p.links[by+"\x00"+string(cmd.Nonce)]
	valid := pairLive(a, now)
	p.mu.Unlock()
	if !valid {
		if a != nil {
			p.finish(a, errPairExpired)
		}
		return nil, &host.Error{Code: "conflict", Message: "pairing link is no longer valid"}
	}
	return a.link, nil
}

func (p *Pairer) startBrowser(ctx context.Context, webURL string) (*pairAttempt, error) {
	if p.cfg.Logs.Owner() == "" {
		return nil, &host.Error{Code: "conflict", Message: "node has no owner"}
	}
	urls := p.cfg.Rendezvous()
	base, err := pairWebBase(webURL, urls)
	if err != nil {
		return nil, err
	}
	secret := identity.NewSecret()
	a := &pairAttempt{role: "a", wantRole: "b", secret: secret, label: p.cfg.Name(), link: PairLink{Link: base + "/#pair=" + secret.String()}}
	return a, p.openBrowser(ctx, a, urls)
}

func (p *Pairer) openBrowser(ctx context.Context, a *pairAttempt, urls []string) error {
	if err := p.openAttempt(ctx, a, p.sharedPaths(), urls); err != nil {
		return err
	}
	go p.watchBrowser(a)
	return nil
}

func (p *Pairer) sharedPaths() []*peer.Path {
	if p.cfg.Paths != nil {
		return p.cfg.Paths()
	}
	return nil
}

func (p *Pairer) watchBrowser(a *pairAttempt) {
	select {
	case <-a.outcome:
		return
	case <-p.cfg.After(pairWindow):
		p.finish(a, errPairExpired)
	}
}

func (p *Pairer) waitPair(ctx context.Context, a *pairAttempt) error {
	select {
	case err := <-a.outcome:
		return err
	case <-p.cfg.After(pairWindow):
		p.finish(a, p.expired(a))
	case <-ctx.Done():
		p.finish(a, errNodeStopped)
	}
	return <-a.outcome
}

// expired says why role b's window ended: a browser that was found but never
// connected points at the network between them.
func (p *Pairer) expired(a *pairAttempt) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if a.peer.Key != "" && a.conn == nil {
		return errUnreached
	}
	return errPairExpired
}

// expireAt ends role b's window at the expiry of the code's creator.
func (p *Pairer) expireAt(a *pairAttempt, left time.Duration) {
	<-p.cfg.After(left)
	p.finish(a, p.expired(a))
}

func (p *Pairer) saveLabel(name string) error {
	raw := string(dvlMustEncode(name))
	write := func(tx *store.Tx) error {
		_, err := tx.Exec("INSERT INTO setting(key, value) VALUES('name', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", raw)
		return err
	}
	return p.cfg.Store.Write(write)
}

func (p *Pairer) openAttempt(dialCtx context.Context, a *pairAttempt, shared []*peer.Path, urls []string) error {
	paths, dialed, err := shared, len(shared) == 0, error(nil)
	if dialed {
		paths, err = p.dialPaths(dialCtx, urls)
		if len(paths) == 0 {
			return cmp.Or(err, errNoRendezvous)
		}
	}
	runCtx, cancel := context.WithCancel(context.Background())
	p.registerAttempt(a, cancel, dialed, paths)
	for _, path := range paths {
		path.Write(runCtx, proto.RoomID{Type: "join", Room: a.room})
		if dialed {
			go p.servePath(runCtx, a, path)
		}
	}
	return nil
}

func (p *Pairer) registerAttempt(a *pairAttempt, cancel context.CancelFunc, dialed bool, paths []*peer.Path) {
	routes := make([]peer.Route, len(paths))
	for i, path := range paths {
		routes[i] = path.Route()
	}
	a.room, a.link.Expires = a.secret.Room(), p.cfg.Now().Add(pairWindow).UnixMilli()
	self := proto.Pair{Type: "pair", Key: p.cfg.Key.ID(), Kind: "node", Name: a.label, Role: a.role, Expires: a.link.Expires}
	self.MAC = a.secret.MAC(self)
	a.rawSelf, a.cancel, a.routes, a.outcome = dvlMustEncode(self), cancel, routes, make(chan error, 1)
	if dialed {
		a.ownedPaths, a.pathsLeft = paths, len(paths)
	}
	p.mu.Lock()
	p.attempts[a] = true
	if key := a.invitation.key; key != "" {
		p.links[key] = a
	}
	p.mu.Unlock()
}

func (p *Pairer) dialPaths(ctx context.Context, urls []string) ([]*peer.Path, error) {
	var paths []*peer.Path
	var firstErr error
	for _, u := range urls {
		path, err := peer.Dial(ctx, u, p.cfg.Key)
		if err != nil {
			firstErr = cmp.Or(firstErr, err)
			continue
		}
		paths = append(paths, path)
	}
	return paths, firstErr
}

func (p *Pairer) servePath(ctx context.Context, a *pairAttempt, path *peer.Path) {
	event := func(kind string, data []byte) error {
		p.HandleEvent(ctx, path, kind, data)
		return nil
	}
	err := path.Serve(ctx, p.Peer, event)
	p.mu.Lock()
	a.pathsLeft--
	fail := a.pathsLeft == 0 && a.conn == nil && len(a.joining) == 0
	p.mu.Unlock()
	if fail {
		p.finish(a, err)
	}
}

func (p *Pairer) findRoom(room string) *pairAttempt {
	now := p.cfg.Now().UnixMilli()
	p.mu.Lock()
	defer p.mu.Unlock()
	for a := range p.attempts {
		if pairLive(a, now) && a.room == room {
			return a
		}
	}
	return nil
}

func (p *Pairer) onPairMsg(a *pairAttempt, data []byte) {
	if m, ok := roomPair(data); ok {
		p.acceptPair(a, m)
	}
}

// roomPair reads the pair message of a room frame; no other frame has one.
func roomPair(data []byte) (proto.Pair, bool) {
	var rd proto.RoomData
	var m proto.Pair
	ok := proto.Decode(data, &rd) == nil && proto.Decode(rd.Data, &m) == nil
	return m, ok
}

func (p *Pairer) acceptPair(a *pairAttempt, m proto.Pair) {
	now := p.cfg.Now().UnixMilli()
	p.mu.Lock()
	defer p.mu.Unlock()
	if a.peer.Key != "" && a.invitation.group == "" {
		return
	}
	if pairLive(a, now) && a.secret.Verify(m, a.wantRole) {
		a.peer = m
		p.takeExpiry(a, m.Expires, now)
	}
}

// takeExpiry shortens role b's window to the creator's, under p.mu.
func (p *Pairer) takeExpiry(a *pairAttempt, expires, now int64) {
	if a.role == "b" && expires != 0 && expires < a.link.Expires {
		a.link.Expires = expires
		go p.expireAt(a, time.Duration(expires-now)*time.Millisecond)
	}
}

func (p *Pairer) onPairHello(c *sesConn) {
	now := p.cfg.Now().UnixMilli()
	a := p.takeRole("a", c.device, "", now)
	if a == nil {
		return
	}
	if err := p.cfg.Logs.dvlAppendAdd(p.cfg.Key, a.peer.Key, a.peer.Kind, a.peer.Name, now, c); err != nil {
		p.cfg.Sessions.cfg.Report(err)
	}
}

func (p *Pairer) onPairAdopt(c *sesConn) {
	if c != nil {
		p.takeRole("b", c.device, c.raw.Path(), p.cfg.Now().UnixMilli())
	}
}

func (p *Pairer) takeRole(role, device, pathUsed string, now int64) *pairAttempt {
	p.mu.Lock()
	a := p.findPeerLocked(device, now)
	if a == nil || a.role != role || a.invitation.group != "" {
		p.mu.Unlock()
		return nil
	}
	a.pathUsed = pathUsed
	p.mu.Unlock()
	p.finish(a, nil)
	return a
}

func (p *Pairer) findPeerLocked(device string, now int64) *pairAttempt {
	for a := range p.attempts {
		if pairLive(a, now) && a.peer.Key == device {
			return a
		}
	}
	return nil
}

func pairLive(a *pairAttempt, now int64) bool {
	return a != nil && !a.done && !a.used && now < a.link.Expires
}

func (p *Pairer) finish(a *pairAttempt, err error) {
	paths, joining, ok := p.claimFinish(a)
	if !ok {
		return
	}
	if err == nil && a.saveName != "" {
		err = p.saveLabel(a.saveName)
	}
	a.cancel()
	closeJoining(joining)
	for _, path := range paths {
		path.Close()
	}
	a.outcome <- err
}

func closeJoining(joining map[Ctl]bool) {
	for ctl := range joining {
		ctl.Finish()
	}
}

func (p *Pairer) claimFinish(a *pairAttempt) ([]*peer.Path, map[Ctl]bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if a.done {
		return nil, nil, false
	}
	a.done, a.secret = true, ""
	delete(p.attempts, a)
	paths := a.ownedPaths
	a.ownedPaths, a.routes = nil, nil
	delete(p.links, a.invitation.key)
	joining := a.joining
	a.joining = nil
	return paths, joining, true
}

func pairWebBase(webURL string, rvURLs []string) (string, error) {
	if webURL != "" {
		return strings.TrimRight(webURL, "/"), nil
	}
	if len(rvURLs) == 0 {
		return "", errNoRendezvous
	}
	u, err := url.Parse(rvURLs[0])
	if err != nil || u.Host == "" {
		return "", errors.New("invalid rendezvous URL")
	}
	scheme, ok := pairSchemes[u.Scheme]
	if !ok {
		return "", errors.New("unsupported rendezvous URL scheme")
	}
	return scheme + "://" + u.Host, nil
}
