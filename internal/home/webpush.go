package home

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Web Push subscriptions and encrypted short reminders for browsers that are
// offline when an event concerns their person (planning/contracts/commands.md
// section 1.7; planning/contracts/storage.md section 1, push_sub).
//
// Concurrency and lock order: wpushMu is a leaf lock protecting wpushHomes and
// each wpushHome.subs and wpushHome.loop. Nothing held under wpushMu calls
// Loop, Store, Disk or HTTP, so it never closes a cycle with Loop.mu or the
// store writer.

func init() {
	Commands.Add("push", wpushCmd)
	After.Add("push", wpushAfter)
}

const (
	wpushTitleLimit = 80
	wpushTTL        = 86400
	wpushWindow     = 5 * time.Second
	wpushSubscriber = "https://github.com/huanchong-99/SoloDawn"
)

var (
	wpushExtractors = map[string]func(*State, proto.MsgRow) wpushEvent{
		"approval": wpushApproval, "decision": wpushDecision, "brief": wpushBrief, "summary": wpushSummary,
		"system": wpushSystem,
	}
	wpushMu    sync.Mutex
	wpushHomes = map[string]*wpushHome{}

	wpushDeniedPrefixes = wpushParsePrefixes(
		"100.64.0.0/10", "0.0.0.0/8", "192.0.0.0/24", "198.18.0.0/15",
		"240.0.0.0/4", "192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24",
		"64:ff9b::/96", "64:ff9b:1::/48", "::/96", "::ffff:0:0:0/96",
		"2002::/16", "2001::/32", "fec0::/10", "2001:db8::/32",
	)

	wpushDefaultClient = &http.Client{
		CheckRedirect: wpushNoRedirect,
		Transport: &http.Transport{
			DialContext:     (&net.Dialer{Control: wpushControl}).DialContext,
			IdleConnTimeout: 90 * time.Second,
		},
	}
)

func wpushParsePrefixes(texts ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(texts))
	for _, text := range texts {
		out = append(out, netip.MustParsePrefix(text))
	}
	return out
}

func wpushPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	return !slices.ContainsFunc(wpushDeniedPrefixes, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func wpushValidEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !wpushURLShape(u) {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if wpushLocalHost(host) {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return wpushPublicIP(ip)
	}
	return true
}

func wpushURLShape(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && u.Host != "" && !strings.Contains(u.Host, "%")
}

func wpushLocalHost(host string) bool {
	return host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost")
}

func wpushNoRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func wpushControl(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !wpushPublicIP(ap.Addr()) {
		return errors.New("push endpoint resolved to a non-public address")
	}
	return nil
}

type wpushHome struct {
	subs map[string]wpushSub
	seen map[string]time.Time
	loop *Loop
}

type wpushSub struct {
	device, user string
	sub          proto.PushSubscription
	vapid        proto.VAPIDKeys
	events       []string
}

type wpushEvent struct {
	kind, who, title, code string
	users                  []string
}

type wpushPut struct{ sub wpushSub }

func (w wpushPut) Put(tx *store.Tx) error {
	_, err := tx.Exec(
		"INSERT OR REPLACE INTO push_sub(device, user, sub, vapid, events) VALUES(?, ?, ?, ?, ?)",
		w.sub.device, w.sub.user, string(briefJSON(w.sub.sub)), string(briefJSON(w.sub.vapid)), string(briefJSON(w.sub.events)),
	)
	return err
}

type wpushDrop struct{ device string }

func (w wpushDrop) Put(tx *store.Tx) error {
	_, err := tx.Exec("DELETE FROM push_sub WHERE device = ?", w.device)
	return err
}

func wpushFor(home string) *wpushHome {
	h := wpushHomes[home]
	if h == nil {
		h = &wpushHome{subs: map[string]wpushSub{}, seen: map[string]time.Time{}}
		wpushHomes[home] = h
	}
	return h
}

func (l *Loop) wpushLoad() error {
	loaded := map[string]wpushSub{}
	read := func(tx *store.Tx) error { return wpushReadSubs(tx, loaded) }
	if err := l.cfg.Store.Write(read); err != nil {
		return err
	}
	wpushMu.Lock()
	h := wpushFor(l.cfg.Home)
	h.subs, h.seen, h.loop = loaded, map[string]time.Time{}, l
	wpushMu.Unlock()
	return nil
}

func (l *Loop) wpushReloadSubs() {
	loaded := map[string]wpushSub{}
	read := func(tx *store.Tx) error { return wpushReadSubs(tx, loaded) }
	if err := l.cfg.Store.Write(read); err != nil {
		l.cfg.Report(err)
		return
	}
	wpushMu.Lock()
	wpushFor(l.cfg.Home).subs = loaded
	wpushMu.Unlock()
}

func (l *Loop) wpushClose() {
	wpushMu.Lock()
	if h := wpushFor(l.cfg.Home); h.loop == l {
		h.loop = nil
	}
	wpushMu.Unlock()
}

func wpushReadSubs(tx *store.Tx, dst map[string]wpushSub) error {
	rows, err := tx.Query("SELECT device, user, sub, vapid, events FROM push_sub")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sub wpushSub
		var rawSub, rawVAPID, rawEvents string
		rows.Scan(&sub.device, &sub.user, &rawSub, &rawVAPID, &rawEvents)
		json.Unmarshal([]byte(rawSub), &sub.sub)
		json.Unmarshal([]byte(rawVAPID), &sub.vapid)
		json.Unmarshal([]byte(rawEvents), &sub.events)
		dst[sub.device] = sub
	}
	return rows.Err()
}

func wpushCmd(_ *State, c Command) (Result, *Refusal) {
	var off proto.PushOff
	if c.Decode(&off) == nil {
		return Result{Writes: []Write{wpushDrop{device: c.Who.Device}}}, nil
	}
	var on proto.PushOn
	if refusal := c.Decode(&on); refusal != nil {
		return Result{}, refusal
	}
	if !wpushValidEndpoint(on.Sub.Endpoint) {
		return Result{}, &Refusal{"bad_request", "push subscription endpoint must be a public https URL"}
	}
	sub := wpushSub{device: c.Who.Device, user: c.Who.User, sub: on.Sub, vapid: on.VAPID, events: slices.Clone(on.On)}
	return Result{Writes: []Write{wpushPut{sub: sub}}}, nil
}

func wpushAfter(s *State, res Result) {
	for _, w := range res.Writes {
		wpushApplyWrite(s.Home, w)
	}
	for _, r := range res.Rows {
		if msg, ok := r.Value().(proto.MsgRow); ok {
			wpushNotify(s, msg)
		}
	}
}

func wpushApplyWrite(home string, w Write) {
	wpushMu.Lock()
	defer wpushMu.Unlock()
	h := wpushFor(home)
	switch w := w.(type) {
	case wpushPut:
		h.subs[w.sub.device] = w.sub
	case wpushDrop:
		delete(h.subs, w.device)
	case peopleForget:
		for device, sub := range h.subs {
			if sub.user == w.user {
				delete(h.subs, device)
			}
		}
	}
}

func wpushNotify(s *State, msg proto.MsgRow) {
	if !wpushReminds(msg) {
		return
	}
	ev := wpushExtract(s, msg)
	// slices.Clip sets cap == len so webpush-go allocates its own buffer
	// instead of writing the padding delimiter into shared spare capacity.
	payload := slices.Clip([]byte(briefJSON(proto.Reminder{
		Group: proto.ID(s.ID), Msg: wpushTarget(msg), GroupName: s.Group.Name,
		Kind: ev.kind, Who: ev.who, Title: ev.title, Code: ev.code,
	})))
	wpushSend(s, ev, payload)
}

// wpushReminds says whether a row sends its reminder: a message row when it
// is created, but a decision card when it is pending, which it is when
// created or handed on from asked, and never the report of an added task
// (planning/contracts/commands.md 1.7).
func wpushReminds(msg proto.MsgRow) bool {
	if msg.Kind == cardKindDecision || msg.Kind == cfmMeeting {
		return briefStatus(msg) == cardStatusPending
	}
	var added proto.AddedSummaryBody
	json.Unmarshal(msg.Body, &added)
	return msg.Pos == msg.Seq && (msg.Kind != sumKindSummary || added.Added == "")
}

// wpushTarget is what a click opens: the message, or the task, whose card
// opens its thread, when the message is in that thread alone.
func wpushTarget(msg proto.MsgRow) string {
	if msg.Thread != nil && !msg.Main {
		return *msg.Thread
	}
	return msg.ID
}

func wpushExtract(s *State, msg proto.MsgRow) wpushEvent {
	if extract, ok := wpushExtractors[msg.Kind]; ok {
		return extract(s, msg)
	}
	return wpushMention(s, msg)
}

func wpushApproval(s *State, msg proto.MsgRow) wpushEvent {
	var b proto.ApprovalBody
	json.Unmarshal(msg.Body, &b)
	title := ""
	if b.Why != nil {
		title = wpushTitle(*b.Why)
	}
	return wpushEvent{kind: "approval", who: wpushWho(s, msg.By), title: title, users: b.Approvers}
}

func wpushDecision(s *State, msg proto.MsgRow) wpushEvent {
	var b proto.DecisionBody
	json.Unmarshal(msg.Body, &b)
	return wpushEvent{kind: "decision", who: wpushWho(s, msg.By), title: wpushTitle(b.Question), users: b.To}
}

func wpushBrief(s *State, msg proto.MsgRow) wpushEvent {
	var b proto.BriefBody
	json.Unmarshal(msg.Body, &b)
	var users []string
	if p, ok := s.People[b.Requester]; ok {
		users = []string{p.User}
	}
	return wpushEvent{kind: "brief", who: wpushWho(s, msg.By), title: wpushTitle(b.Title), users: users}
}

func wpushSummary(s *State, msg proto.MsgRow) wpushEvent {
	var b proto.SummaryBody
	json.Unmarshal(msg.Body, &b)
	users := make([]string, 0, len(s.People))
	for _, p := range s.People {
		users = append(users, p.User)
	}
	return wpushEvent{kind: "done", who: wpushWho(s, msg.By), title: wpushTitle(s.Tasks[b.Task].Title), users: users}
}

// wpushSystem is a mention by a row of the home: about the AI its body names,
// or the assignee of the task its body names.
func wpushSystem(s *State, msg proto.MsgRow) wpushEvent {
	var b struct{ AI, Task, Code string }
	json.Unmarshal(msg.Body, &b)
	task := s.Tasks[b.Task]
	ev := wpushMention(s, msg)
	ev.who, ev.title = wpushWho(s, cmp.Or(b.AI, task.Assignee)), wpushTitle(task.Title)
	ev.code = b.Code
	return ev
}

func wpushMention(s *State, msg proto.MsgRow) wpushEvent {
	var users []string
	for _, id := range msg.Mentions {
		if p, ok := s.People[id]; ok {
			users = append(users, p.User)
		}
	}
	return wpushEvent{kind: "mention", who: wpushWho(s, msg.By), users: users}
}

func wpushWho(s *State, member string) string {
	if ai, ok := s.AIs[member]; ok {
		return ai.Name
	}
	return s.People[member].Name
}

func wpushTitle(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	line, _, _ = strings.Cut(line, "\r")
	runes := []rune(line)
	return string(runes[:min(len(runes), wpushTitleLimit)])
}

func wpushTargets(s *State, subs map[string]wpushSub, ev wpushEvent) []wpushSub {
	var out []wpushSub
	for _, dev := range slices.Sorted(maps.Keys(subs)) {
		if sub := subs[dev]; wpushEligible(s, sub, ev) {
			out = append(out, sub)
		}
	}
	return out
}

func wpushEligible(s *State, sub wpushSub, ev wpushEvent) bool {
	return !s.Online[sub.device] &&
		slices.Contains(sub.events, ev.kind) &&
		slices.Contains(ev.users, sub.user) &&
		s.user(sub.device) == sub.user
}

func wpushSend(s *State, ev wpushEvent, payload []byte) {
	wpushMu.Lock()
	h := wpushFor(s.Home)
	loop, targets := h.loop, wpushTargets(s, h.subs, ev)
	loop.wg.Add(len(targets))
	wpushMu.Unlock()
	for _, sub := range targets {
		go wpushDeliver(h, loop, sub, payload, s.ID)
	}
}

func wpushDeliver(h *wpushHome, loop *Loop, sub wpushSub, payload []byte, group string) {
	defer loop.wg.Done()
	defer loop.diagBG("webpush", "g", group)()
	if !wpushValidEndpoint(sub.sub.Endpoint) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), wpushWindow)
	defer cancel()
	dst := &webpush.Subscription{Endpoint: sub.sub.Endpoint, Keys: webpush.Keys{P256dh: sub.sub.P256DH, Auth: sub.sub.Auth}}
	opts := &webpush.Options{
		HTTPClient:      cmp.Or(loop.cfg.PushClient, wpushDefaultClient),
		Subscriber:      wpushSubscriber,
		TTL:             wpushTTL,
		VAPIDPublicKey:  sub.vapid.Public,
		VAPIDPrivateKey: sub.vapid.Private,
	}
	resp, err := webpush.SendNotificationWithContext(ctx, payload, dst, opts)
	if err != nil {
		return
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		wpushEvict(h, loop, sub)
	}
}

func wpushEvict(h *wpushHome, loop *Loop, stale wpushSub) {
	wpushMu.Lock()
	if h.subs[stale.device].sub == stale.sub {
		delete(h.subs, stale.device)
	}
	wpushMu.Unlock()
	drop := func(tx *store.Tx) error {
		_, err := tx.Exec("DELETE FROM push_sub WHERE device = ? AND sub = ?", stale.device, string(briefJSON(stale.sub)))
		return err
	}
	if err := loop.cfg.Store.Write(drop); err != nil {
		loop.cfg.Report(err)
	}
}
