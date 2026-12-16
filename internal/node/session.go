package node

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Ctl is an authenticated ctl data channel; *peer.Connection satisfies it.
type Ctl interface {
	host.Owner
	Read(ctx context.Context) (json.RawMessage, error)
	Close() error
	Finish() // closes ctl and ends the connection within 1 s
}

type (
	// RequestHandler answers a ctl request; Async handlers write their own reply.
	RequestHandler struct {
		Async bool
		Type  string
		Run   func(ctx context.Context, conn *home.Conn, from Ctl, by string, id int64, data json.RawMessage) (any, error)
	}
	// PushHandler handles a ctl push after enrolment.
	PushHandler func(ctx context.Context, conn *home.Conn, from Ctl, by string, data json.RawMessage)
	// CmdFunc executes a host command after envelope checks and receipt lookup.
	CmdFunc func(ctx context.Context, from Ctl, by string, payload json.RawMessage) (any, error)
)

// SessionConfig configures the ctl session hub of a node.
type SessionConfig struct {
	ID, Version   string
	Store         *store.Store
	Logs          *Logs
	Home          *home.Loop
	Host          *host.Host
	Name          func() string
	Addrs         func() []string
	Now           func() time.Time
	Report        func(error)
	Known         func(device string) bool // whether device may be connected; nil: any device
	RemembersHome func(device string) bool // whether this node remembers device as a home
	OnAdopt       func(owner string)
	// OnLog is told of the entries a device log gained, after the sessions
	// were; adopted is true for the log of a new owner, and from is where
	// the entries came from (see dvlReceive).
	OnLog func(user string, entries []proto.Envelope, adopted bool, from any)
	Spawn func(func())
}

// Sessions serves ctl connections, dispatches home and host surfaces, forwards
// device logs and records receipts for host commands.
// Lock order: cmdMu -> Store.Write; sesConn.sendMu -> mu -> Logs.mu; mu is a
// leaf lock guarding conns and sesConn.welcomed.
type Sessions struct {
	Requests    map[string]RequestHandler
	Pushes      map[string]PushHandler
	Commands    map[string]CmdFunc
	Replays     map[string]CmdFunc
	cfg         SessionConfig
	cmdMu, mu   sync.Mutex
	inflight    map[string]chan struct{}
	conns       map[*sesConn]bool
	onPairHello func(*sesConn)
	onPairAdopt func(*sesConn)
}

// sesMaxPending is how many unanswered commands one connection may have in
// flight at once.
const sesMaxPending = 64

type sesConn struct {
	device, label    string // label: the node's name in the pairing that this connection belongs to
	paired, welcomed bool
	raw              Ctl
	hub              *Sessions // set by serve
	sendMu           sync.Mutex
	pendMu           sync.Mutex
	pending          int
	homePending      map[int64]struct{}
	home             *home.Conn
	staging          map[string]*identity.Log
	joining          *joinConn
}

type sesWelcome struct {
	welcome    proto.Welcome
	onSent     func() []proto.Devlog
	sent       chan struct{} // single reader: sesHello
	closeAfter bool
}

// NewSessions constructs a ctl session hub and wires device-log notifications.
func NewSessions(cfg SessionConfig) *Sessions {
	s := &Sessions{
		Requests: map[string]RequestHandler{}, Pushes: map[string]PushHandler{},
		Commands: map[string]CmdFunc{}, Replays: map[string]CmdFunc{},
		cfg: sesDefaultConfig(cfg), inflight: map[string]chan struct{}{}, conns: map[*sesConn]bool{},
	}
	s.Requests["sync"] = RequestHandler{Async: true, Run: s.sesSync}
	s.Requests["fetch"] = RequestHandler{Async: true, Run: s.sesFetch}
	s.Commands["home.add"] = s.cmdHomeAdd
	cfg.Logs.mu.Lock()
	cfg.Logs.onChange = s.sesLogChanged
	cfg.Logs.mu.Unlock()
	return s
}

func (s *Sessions) sesConns() []*sesConn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Collect(maps.Keys(s.conns))
}

func sesDefaultConfig(cfg SessionConfig) SessionConfig {
	cfg.Version = cmp.Or(cfg.Version, Version)
	if cfg.Name == nil {
		cfg.Name = func() string { return "" }
	}
	if cfg.Addrs == nil {
		cfg.Addrs = func() []string { return []string{} }
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return sesDefaultHooks(cfg)
}

func sesDefaultHooks(cfg SessionConfig) SessionConfig {
	if cfg.Report == nil {
		cfg.Report = func(err error) { log.Printf("node: %v", err) }
	}
	if cfg.Spawn == nil {
		cfg.Spawn = func(fn func()) { go fn() }
	}
	if cfg.OnLog == nil {
		cfg.OnLog = func(string, []proto.Envelope, bool, any) {}
	}
	return cfg
}

// Serve runs the ctl session of raw until ctx ends or raw closes.
func (s *Sessions) Serve(ctx context.Context, device string, paired bool, raw Ctl) {
	c := &sesConn{device: device, paired: paired, raw: raw, staging: map[string]*identity.Log{}}
	s.serve(ctx, c, nil)
}

func (s *Sessions) serve(ctx context.Context, c *sesConn, joining func() *home.Joining) {
	c.hub = s
	c.homePending = map[int64]struct{}{}
	c.home = s.cfg.Home.Attach(c.device, c)
	c.home.SetJoining(joining)
	s.mu.Lock()
	s.conns[c] = true
	s.mu.Unlock()
	defer s.sesLeave(c)
	for {
		data, err := c.raw.Read(ctx)
		if err != nil {
			return
		}
		s.sesDispatch(ctx, c, data)
	}
}

func (s *Sessions) sesLeave(c *sesConn) {
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
	s.cfg.Home.Detach(c.home)
	c.raw.Close()
}

func (s *Sessions) statusLines() []string {
	s.mu.Lock()
	var lines []string
	for c := range s.conns {
		if c.welcomed {
			lines = append(lines, fmt.Sprintf("connection %s %s", c.device, cmp.Or(c.raw.Path(), "unknown")))
		}
	}
	s.mu.Unlock()
	slices.Sort(lines)
	return lines
}

func sesOpenFrame(c *sesConn, data json.RawMessage) (string, *int64, bool) {
	var f struct {
		Type *string `json:"t,omitempty"`
		ID   *int64  `json:"id,omitempty"`
		Re   *int64  `json:"re,omitempty"`
	}
	if proto.Decode(data, &f) != nil || f.Type == nil || f.Re != nil {
		c.sesRefuse(data)
		return "", nil, false
	}
	return *f.Type, f.ID, true
}

func (s *Sessions) sesDispatch(ctx context.Context, c *sesConn, data json.RawMessage) {
	typ, id, ok := sesOpenFrame(c, data)
	if !ok {
		return
	}
	if id == nil {
		s.sesPush(ctx, c, typ, data)
		return
	}
	if c.homePendingID(*id) {
		c.sendErr(*id, "bad_request", "request id is already in flight")
		return
	}
	s.sesRequest(ctx, c, *id, typ, data)
}

func (s *Sessions) sesPush(ctx context.Context, c *sesConn, typ string, data json.RawMessage) {
	if typ == "devlog" {
		s.sesDevlog(c, data)
		return
	}
	if !s.sesEnrolled(c) {
		return
	}
	if typ == "ack" {
		s.sesAck(c, data)
		return
	}
	if h := s.Pushes[typ]; h != nil && s.cfg.Logs.IsOwner(c.device) {
		h(ctx, c.home, c.raw, c.device, data)
	}
}

func (s *Sessions) sesAck(c *sesConn, data json.RawMessage) {
	var ack proto.Ack
	if proto.Decode(data, &ack) == nil {
		s.cfg.Home.Ack(c.home, ack)
	}
}

func (s *Sessions) sesRequest(ctx context.Context, c *sesConn, id int64, typ string, data json.RawMessage) {
	if typ == "hello" {
		s.sesHello(ctx, c, id, data)
		return
	}
	if !s.sesEnrolled(c) && !(typ == "cmd" && c.joining.pending()) {
		c.sendErr(id, "forbidden", "only hello and devlog are accepted before enrolment")
		return
	}
	if typ == "cmd" {
		s.sesCmd(ctx, c, id, data)
		return
	}
	s.sesRunRequest(ctx, c, id, typ, data)
}

func (s *Sessions) sesRunRequest(ctx context.Context, c *sesConn, id int64, typ string, data json.RawMessage) {
	if !s.sesAllowsRequest(c, typ) {
		c.sendErr(id, "forbidden", "only the owner's devices may use the host surface")
		return
	}
	h, ok := s.Requests[typ]
	if !ok {
		c.sendErr(id, "bad_request", "unknown ctl request")
		return
	}
	res, err := h.Run(ctx, c.home, c.raw, c.device, id, data)
	if !h.Async || err != nil {
		s.sesReply(c, id, h.Type, res, err)
	}
}

func (s *Sessions) sesAllowsRequest(c *sesConn, typ string) bool {
	return typ == "sync" || typ == "fetch" || typ == "watch.start" || s.cfg.Logs.IsOwner(c.device)
}

func (s *Sessions) sesSync(_ context.Context, conn *home.Conn, _ Ctl, _ string, _ int64, data json.RawMessage) (any, error) {
	var req proto.Sync
	if proto.Decode(data, &req) != nil {
		return nil, &host.Error{Code: "bad_request", Message: "invalid sync frame"}
	}
	s.cfg.Home.Sync(conn, req)
	return nil, nil
}

func (s *Sessions) sesFetch(_ context.Context, conn *home.Conn, _ Ctl, _ string, _ int64, data json.RawMessage) (any, error) {
	req, ok := decodeFetch(data)
	if !ok {
		return nil, &host.Error{Code: "bad_request", Message: "invalid fetch frame"}
	}
	s.cfg.Home.Fetch(conn, req)
	return nil, nil
}

func (s *Sessions) sesEnrolled(c *sesConn) bool {
	return s.sesWelcomed(c) && !c.joining.pending() && (s.cfg.Logs.Known(c.device) || s.cfg.Host.Watching(c.device))
}

func (s *Sessions) sesMayStay(c *sesConn) bool {
	return s.cfg.Known == nil || c.joining.pending() || s.cfg.Known(c.device)
}

func (s *Sessions) sesWelcomed(c *sesConn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return c.welcomed
}

func (s *Sessions) sesServedOtherwise(c *sesConn) bool {
	if c.joining.pending() || c.paired || s.cfg.Logs.IsOwner(c.device) {
		return true
	}
	return s.sesServedByPeer(c.device)
}

func (s *Sessions) sesServedByPeer(device string) bool {
	watching := s.cfg.Host != nil && s.cfg.Host.Watching(device)
	remembers := s.cfg.RemembersHome != nil && s.cfg.RemembersHome(device)
	return watching || remembers
}

func (s *Sessions) sesMayStayAfterGroups(c *sesConn, frame proto.Groups) bool {
	if !s.sesMayStay(c) {
		return false
	}
	return len(frame.Groups) > 0 || len(frame.Deleted) == 0 || s.sesServedOtherwise(c)
}

func (s *Sessions) sesHello(ctx context.Context, c *sesConn, id int64, data json.RawMessage) {
	h, refusal := sesDecodeHello(data)
	if refusal != nil {
		c.sendErr(id, refusal.Code, refusal.Message)
		return
	}
	sent := make(chan struct{})
	base := s.sesWelcomeBase(id, c, h.V)
	joining := c.joining.pending()
	if joining {
		base.Owner, base.Join = false, c.joining.group
	}
	s.sesBeforeWelcome(c)
	servedOtherwise := s.sesServedOtherwise(c)
	onSent := func() []proto.Devlog {
		s.mu.Lock()
		c.welcomed = true
		s.mu.Unlock()
		return s.sesWelcomeLogs(c)
	}
	var deletedOnly bool
	wrap := func(gs []proto.GroupSummary, deleted []string) any {
		w := sesFillWelcome(base, gs, deleted, joining)
		deletedOnly = len(w.Groups) == 0 && len(w.Deleted) > 0 && !servedOtherwise
		if deletedOnly {
			return sesWelcome{welcome: w, sent: sent, closeAfter: true}
		}
		return sesWelcome{welcome: w, onSent: onSent, sent: sent}
	}
	s.cfg.Home.Welcome(c.home, wrap)
	sesWaitWelcome(ctx, sent, c.home.Gone())
	if h.Kind == "host" && !joining && !deletedOnly {
		s.cfg.Home.Inbox(c.home)
	}
}

func sesFillWelcome(base proto.Welcome, gs []proto.GroupSummary, deleted []string, joining bool) proto.Welcome {
	base.Groups, base.Deleted = gs, deleted
	if joining {
		base.Groups, base.Deleted = []proto.GroupSummary{}, nil
	}
	return base
}

func (s *Sessions) sesBeforeWelcome(c *sesConn) {
	if c.paired && s.onPairHello != nil {
		s.onPairHello(c)
	}
}

func (s *Sessions) sesWelcomeBase(id int64, c *sesConn, version int) proto.Welcome {
	return proto.Welcome{
		Type: "welcome", Success: proto.Success{Re: id, OK: true}, V: version,
		Device: s.cfg.ID, Name: cmp.Or(c.label, s.cfg.Name()), Version: s.cfg.Version,
		Time: s.cfg.Now().UnixMilli(), Addrs: s.cfg.Addrs(), Owner: s.cfg.Logs.IsOwner(c.device),
	}
}

func sesWaitWelcome(ctx context.Context, sent, gone <-chan struct{}) {
	select {
	case <-sent:
		return
	case <-gone:
		return
	case <-ctx.Done():
		return
	}
}

func (s *Sessions) sesCmd(ctx context.Context, c *sesConn, id int64, data json.RawMessage) {
	var req proto.Cmd
	if proto.Decode(data, &req) != nil {
		c.sendErr(id, "bad_request", "invalid cmd frame")
		return
	}
	if req.Env.Key != c.device {
		c.sendErr(id, "forbidden", "command signer does not match connection device")
		return
	}
	if c.joining.pending() {
		s.sesJoinCmd(c, id, req.Env)
		return
	}
	if sesIsHostCmd(req.Env.Payload) {
		s.sesDispatchHostCmd(ctx, c, id, req.Env)
		return
	}
	s.sesDispatchHomeCmd(c, id, req.Env)
}

func (s *Sessions) sesJoinCmd(c *sesConn, id int64, env proto.Envelope) {
	if !s.sesWelcomed(c) || !c.joining.accepts(env.Payload) {
		c.sendErr(id, "forbidden", "a joining connection may only send join for its group after hello")
		return
	}
	s.sesDispatchHomeCmd(c, id, env)
}

func (s *Sessions) sesDispatchHomeCmd(c *sesConn, id int64, env proto.Envelope) {
	if !c.claimHome(id) {
		c.sendErr(id, "busy", "too many unanswered requests on this connection")
		return
	}
	s.cfg.Home.Cmd(c.home, id, env)
}

func (s *Sessions) sesDispatchHostCmd(ctx context.Context, c *sesConn, id int64, env proto.Envelope) {
	if !s.cfg.Logs.IsOwner(c.device) {
		c.sendErr(id, "forbidden", "only the owner's devices may use the host surface")
		return
	}
	if !c.claimPending() {
		c.sendErr(id, "busy", "too many unanswered requests on this connection")
		return
	}
	s.cfg.Spawn(func() {
		defer c.releasePending()
		s.sesHostCmd(ctx, c, id, env)
	})
}

func sesIsHostCmd(payload string) bool {
	var p struct {
		To *string `json:"to,omitempty"`
	}
	proto.Decode([]byte(payload), &p)
	return p.To != nil
}

func (s *Sessions) sesHostCmd(ctx context.Context, c *sesConn, id int64, env proto.Envelope) {
	hdr, err := identity.OpenCommand(env, s.cfg.ID, s.cfg.Logs.IsOwner, s.cfg.Now())
	if err != nil {
		c.sendErr(id, err.Error(), "the envelope of the command was refused")
		return
	}
	held, done, ok := s.sesBeginHostCmd(ctx, c, id, env.Key, string(hdr.Nonce))
	if !ok {
		return
	}
	if done == nil {
		s.sesReplayHostCmd(ctx, c, id, hdr.Type, env, held)
		return
	}
	s.sesExecHostCmd(ctx, c, id, hdr, env, done)
}

func (s *Sessions) sesBeginHostCmd(ctx context.Context, c *sesConn, id int64, signer, nonce string) (store.Outcome, chan struct{}, bool) {
	key := signer + "\x00" + nonce
	for {
		s.cmdMu.Lock()
		if wait := s.inflight[key]; wait != nil {
			s.cmdMu.Unlock()
			if !sesWaitInflight(ctx, wait) {
				return store.Outcome{}, nil, false
			}
			continue
		}
		held, done, err := s.sesClaimReceipt(key, signer, nonce)
		s.cmdMu.Unlock()
		if err != nil {
			s.cfg.Report(err)
			c.sendErr(id, "internal", "could not read command receipt")
			return store.Outcome{}, nil, false
		}
		return held, done, true
	}
}

func (s *Sessions) sesClaimReceipt(key, signer, nonce string) (store.Outcome, chan struct{}, error) {
	held, found, err := s.sesReadReceipt(signer, nonce)
	if err != nil || found {
		return held, nil, err
	}
	done := make(chan struct{})
	s.inflight[key] = done
	return store.Outcome{}, done, nil
}

func sesWaitInflight(ctx context.Context, wait <-chan struct{}) bool {
	select {
	case <-wait:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *Sessions) sesReadReceipt(signer, nonce string) (store.Outcome, bool, error) {
	var held store.Outcome
	var found bool
	read := func(tx *store.Tx) error {
		out, err := tx.Receipt(signer, nonce)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		held, found = out, true
		return nil
	}
	return held, found, s.cfg.Store.Write(read)
}

func (s *Sessions) sesReplayHostCmd(ctx context.Context, c *sesConn, id int64, typ string, env proto.Envelope, held store.Outcome) {
	if held.Code != "" {
		c.sendErr(id, held.Code, "the command was refused when it first arrived")
		return
	}
	if fn := s.Replays[typ]; fn != nil {
		res, err := fn(ctx, c.raw, env.Key, []byte(env.Payload))
		s.sesReply(c, id, "", res, err)
		return
	}
	c.send(proto.Success{Re: id, OK: true})
}

func (s *Sessions) sesExecHostCmd(ctx context.Context, c *sesConn, id int64, hdr proto.PayloadHeader, env proto.Envelope, done chan struct{}) {
	var res any
	err := error(&host.Error{Code: "bad_request", Message: "unknown host command"})
	if fn := s.sesHostCmdFn(hdr.Type); fn != nil {
		res, err = fn(ctx, c.raw, env.Key, []byte(env.Payload))
	}
	if !s.sesFinishHostCmd(c, id, hdr, env.Key, err, done) {
		return
	}
	s.sesReply(c, id, "", res, err)
}

func (s *Sessions) sesFinishHostCmd(c *sesConn, id int64, hdr proto.PayloadHeader, signer string, cmdErr error, done chan struct{}) bool {
	key := signer + "\x00" + string(hdr.Nonce)
	outcome, ok := sesOutcome(cmdErr)
	var dbErr error
	s.cmdMu.Lock()
	if ok {
		write := func(tx *store.Tx) error { return tx.PutReceipt(signer, string(hdr.Nonce), hdr.Timestamp, outcome) }
		dbErr = s.cfg.Store.Write(write)
	}
	delete(s.inflight, key)
	close(done)
	s.cmdMu.Unlock()
	if dbErr != nil {
		s.cfg.Report(dbErr)
		c.sendErr(id, "internal", "could not store command receipt")
		return false
	}
	return true
}

func sesOutcome(err error) (store.Outcome, bool) {
	if err == nil {
		return store.Outcome{OK: true}, true
	}
	var wireErr *host.Error
	if errors.As(err, &wireErr) {
		return store.Outcome{Code: wireErr.Code}, true
	}
	return store.Outcome{}, false
}

func (s *Sessions) sesReply(c *sesConn, id int64, typ string, res any, err error) {
	var wireErr *host.Error
	if errors.As(err, &wireErr) {
		c.sendErr(id, wireErr.Code, wireErr.Message)
		return
	}
	if err != nil {
		s.cfg.Report(err)
		c.sendErr(id, "internal", "request failed")
		return
	}
	frame, encErr := sesBuildAnswer(id, typ, res)
	if encErr != nil {
		s.cfg.Report(encErr)
		c.sendErr(id, "internal", "could not encode answer")
		return
	}
	c.send(frame)
}

func sesBuildAnswer(re int64, typ string, res any) (any, error) {
	if res == nil && typ == "" {
		return proto.Success{Re: re, OK: true}, nil
	}
	fields, err := sesAnswerFields(res)
	if err != nil {
		return nil, err
	}
	fields["re"], fields["ok"] = json.RawMessage(strconv.FormatInt(re, 10)), json.RawMessage("true")
	delete(fields, "t")
	if typ != "" {
		fields["t"] = dvlMustEncode(typ)
	}
	return fields, nil
}

func sesAnswerFields(res any) (map[string]json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if res == nil {
		return fields, nil
	}
	raw, err := encodeCtl(res)
	if err != nil {
		return nil, err
	}
	return fields, json.Unmarshal(raw, &fields)
}

func (s *Sessions) sesHostCmdFn(t string) CmdFunc {
	if fn := s.Commands[t]; fn != nil {
		return fn
	}
	if surf := host.Surface[t]; surf != nil {
		return func(ctx context.Context, from Ctl, by string, payload json.RawMessage) (any, error) {
			return surf(ctx, s.cfg.Host, from, by, payload)
		}
	}
	return nil
}

func (c *sesConn) Done() <-chan struct{} { return c.raw.Done() }
func (c *sesConn) Close() error          { return c.raw.Close() }
func (c *sesConn) Finish()               { c.raw.Finish() }

func (c *sesConn) send(frame any) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	return c.raw.Send(frame)
}

func (c *sesConn) sendErr(re int64, code, msg string) {
	c.send(proto.ErrorResponse{Re: re, Err: proto.WireError{Code: code, Message: msg}})
}

func (c *sesConn) claimPending() bool {
	c.pendMu.Lock()
	defer c.pendMu.Unlock()
	if c.pending >= sesMaxPending {
		return false
	}
	c.pending++
	return true
}

func (c *sesConn) homePendingID(id int64) bool {
	c.pendMu.Lock()
	_, ok := c.homePending[id]
	c.pendMu.Unlock()
	return ok
}

func (c *sesConn) claimHome(id int64) bool {
	c.pendMu.Lock()
	defer c.pendMu.Unlock()
	if c.pending >= sesMaxPending {
		return false
	}
	c.pending++
	c.homePending[id] = struct{}{}
	return true
}

func (c *sesConn) releasePending() {
	c.pendMu.Lock()
	c.pending--
	c.pendMu.Unlock()
}

func (c *sesConn) releaseHome(re int64) {
	c.pendMu.Lock()
	defer c.pendMu.Unlock()
	if _, ok := c.homePending[re]; !ok {
		return
	}
	c.pending--
	delete(c.homePending, re)
}

func sesHomeReplyID(frame any) (int64, bool) {
	switch f := frame.(type) {
	case proto.CmdResult:
		return f.Re, true
	case proto.ErrorResponse:
		return f.Re, true
	}
	return 0, false
}

func (c *sesConn) Send(frame any) error {
	if w, ok := frame.(sesWelcome); ok {
		return c.sendWelcome(w)
	}
	if groups, ok := frame.(proto.Groups); ok {
		return c.sendGroups(groups)
	}
	err := c.send(frame)
	if re, ok := sesHomeReplyID(frame); ok {
		c.releaseHome(re)
	}
	return err
}

// sendGroups pushes the groups, the last frame of a device that has no reason
// left to be connected: after a removal or deletion the home always pushes
// them. A revoked device does not need them (sesLogChanged).
func (c *sesConn) sendGroups(frame proto.Groups) error {
	if c.hub.sesMayStayAfterGroups(c, frame) {
		return c.send(frame)
	}
	c.send(frame)
	c.raw.Finish()
	return nil
}

func (c *sesConn) sendWelcome(w sesWelcome) error {
	defer close(w.sent)
	c.sendMu.Lock()
	err := c.raw.Send(w.welcome)
	if err == nil && w.onSent != nil {
		err = c.sendDevlogs(w.onSent())
	}
	c.sendMu.Unlock()
	if w.closeAfter {
		c.raw.Finish()
	}
	return err
}

func (c *sesConn) sendDevlogs(dls []proto.Devlog) error {
	for _, dl := range dls {
		if err := c.raw.Send(dl); err != nil {
			return err
		}
	}
	return nil
}

func (c *sesConn) sesRefuse(data []byte) {
	var r struct {
		ID *int64 `json:"id,omitempty"`
	}
	proto.Decode(data, &r)
	if r.ID != nil {
		c.sendErr(*r.ID, "bad_request", "the message is not a ctl frame of the contract")
	}
}
