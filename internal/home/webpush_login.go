package home

import (
	"maps"
	"slices"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// RemindLogin sends one login reminder to each offline subscribed browser of
// the node's owner P, at most once per login request id while the request can
// be open (planning/contracts/commands.md section 1.7; account.md section 6).
func (l *Loop) RemindLogin(id, user string) {
	owner := l.cfg.OwnerFn()
	if owner == "" || user != owner {
		return
	}
	for _, gid := range l.wpushGroupIDs() {
		if l.wpushLoginInGroup(gid, id, user) {
			return
		}
	}
}

func (l *Loop) wpushGroupIDs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Sorted(maps.Keys(l.views))
}

func (l *Loop) wpushLoginInGroup(gid, id, user string) bool {
	found := false
	l.ask(gid, func(g *runGroup) {
		if g.state.human(user) == "" {
			return
		}
		found = true
		wpushSendLogin(g.state, id, user, l.cfg.Now())
	})
	return found
}

func wpushSendLogin(s *State, id, user string, now time.Time) {
	wpushMu.Lock()
	h := wpushFor(s.Home)
	if !wpushClaimLogin(h, id, now) {
		wpushMu.Unlock()
		return
	}
	loop, targets := h.loop, wpushLoginTargets(s, h.subs, user)
	loop.wg.Add(len(targets))
	wpushMu.Unlock()
	payload := slices.Clip([]byte(briefJSON(proto.Reminder{
		Group: proto.ID(s.ID), GroupName: s.Group.Name, Kind: "login",
	})))
	for _, sub := range targets {
		go wpushDeliver(h, loop, sub, payload, s.ID)
	}
}

func wpushClaimLogin(h *wpushHome, id string, now time.Time) bool {
	for k, exp := range h.seen {
		if !now.Before(exp) {
			delete(h.seen, k)
		}
	}
	if _, dup := h.seen[id]; dup {
		return false
	}
	h.seen[id] = now.Add(10 * time.Minute)
	return true
}

func wpushLoginTargets(s *State, subs map[string]wpushSub, user string) []wpushSub {
	var out []wpushSub
	for _, dev := range slices.Sorted(maps.Keys(subs)) {
		if sub := subs[dev]; wpushLoginEligible(s, sub, user) {
			out = append(out, sub)
		}
	}
	return out
}

func wpushLoginEligible(s *State, sub wpushSub, user string) bool {
	return !s.Online[sub.device] && sub.user == user && s.user(sub.device) == user
}
