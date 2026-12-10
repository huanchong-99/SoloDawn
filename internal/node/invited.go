package node

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/peer"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The invitations by person of the groups homed here
// (planning/contracts/step-2/people.md 2.7 and section 5). The home keeps
// them in the setting invited; the node reads them with the codes, in
// CodeChanged. A device that an open one names may start a joining connection
// without a room, is kept on the watch list of each rendezvous, and is told
// of each invitation that names it every time it connects there.

// watchLimit is the most keys a watch list holds (contracts/rendezvous.md
// 2.2): a longer one closes the connection.
const watchLimit = 64

// personInvite is an open invitation by person of a group.
type personInvite struct {
	group string
	store.Invited
}

// takeInvited makes the invitations in memory the open ones. When they
// changed, it closes the joining connections of the devices that no open
// invitation names any more, sets the timer of the next end and sends the
// watch list on paths. codeMu is held.
func (p *Pairer) takeInvited(open map[string][]store.Invited, paths []*peer.Path) {
	all := invitedNewestFirst(open)
	key := invitedKey(all)
	if key == p.invitedKey {
		return
	}
	p.invitedKey = key
	for _, ctl := range p.setInvited(all) {
		ctl.Finish()
	}
	close(p.invitedEnded)
	p.invitedEnded = make(chan struct{})
	if len(all) > 0 {
		go p.watchEnd(p.invitedEnded, slices.MinFunc(all, byExpires).Expires)
	}
	p.watched = invitedWatch(all)
	for _, path := range paths {
		path.Write(context.Background(), proto.Watch{Type: "watch", Keys: p.watched})
	}
}

// invitedNewestFirst lists the open invitations of every group, the newest
// first: the one that ends last, since each ends 7 days after it was made.
func invitedNewestFirst(open map[string][]store.Invited) []personInvite {
	var all []personInvite
	for group, list := range open {
		for _, inv := range list {
			all = append(all, personInvite{group, inv})
		}
	}
	slices.SortFunc(all, func(a, b personInvite) int { return cmp.Or(byExpires(b, a), strings.Compare(a.ID, b.ID)) })
	return all
}

func byExpires(a, b personInvite) int { return cmp.Compare(a.Expires, b.Expires) }

func invitedKey(all []personInvite) string {
	ids := make([]string, len(all))
	for i, inv := range all {
		ids[i] = inv.group + "/" + inv.ID
	}
	return strings.Join(ids, " ")
}

// invitedWatch is the watch list: the devices of the open invitations, the
// newest invitation first, cut at watchLimit. A device beyond it is told
// nothing until an invitation ahead of it ends.
func invitedWatch(all []personInvite) []string {
	list := []string{}
	for _, inv := range all {
		for _, dev := range inv.Devs {
			if !slices.Contains(list, dev) {
				list = append(list, dev)
			}
		}
	}
	return list[:min(len(list), watchLimit)]
}

// setInvited keeps the open invitations by the devices they name, and
// returns the joining connections of the devices that none names any more.
func (p *Pairer) setInvited(all []personInvite) (closing []Ctl) {
	byDevice := map[string][]personInvite{}
	for _, inv := range all {
		for _, dev := range inv.Devs {
			byDevice[dev] = append(byDevice[dev], inv)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.invited = byDevice
	for device, conns := range p.invitedConns {
		if byDevice[device] == nil {
			closing = append(closing, slices.Collect(maps.Keys(*conns))...)
			delete(p.invitedConns, device)
		}
	}
	return closing
}

func (p *Pairer) isInvited(device string) bool { return len(p.invitesOf(device)) > 0 }

// invitesOf returns the open invitations that name a device, newest first.
func (p *Pairer) invitesOf(device string) []personInvite {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.invited[device])
}

// serveOther serves a connection that no room exchange and no code made. It
// is a joining connection when an open invitation by person names its device,
// the node knows the device from no log and it watches no terminal here;
// otherwise an ordinary one.
func (p *Pairer) serveOther(ctx context.Context, device string, raw Ctl) {
	if !p.servedElsewhere(device) {
		if via, ok := p.attachInvited(device, raw); ok {
			p.serveJoining(ctx, via, device, raw)
			return
		}
	}
	p.cfg.Sessions.Serve(ctx, device, false, raw)
}

func (p *Pairer) servedElsewhere(device string) bool {
	if p.cfg.Logs.IsOwner(device) || p.cfg.Sessions.cfg.Host.Watching(device) {
		return true
	}
	if h := p.cfg.Sessions.cfg.Home; h != nil {
		return h.ServesAny(device)
	}
	return p.cfg.Logs.Known(device)
}

// attachInvited notes the connection of an invited device among its joining
// connections. Its welcome names the group of the newest invitation; its
// join may name any group, and the home lets it in where an open invitation
// names the device and the person of the log it presented.
func (p *Pairer) attachInvited(device string, raw Ctl) (joinVia, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	invs := p.invited[device]
	if len(invs) == 0 {
		return joinVia{}, false
	}
	conns := p.invitedConns[device]
	if conns == nil {
		conns = &map[Ctl]bool{}
		p.invitedConns[device] = conns
	}
	(*conns)[raw] = true
	return joinVia{invs[0].group, true, conns, func(c *sesConn, log *identity.Log) *home.Joining {
		return &home.Joining{Person: true, Log: log, Admit: func(bool) {
			p.admitted(c, log, func() { delete(*conns, raw) })
		}}
	}}, true
}

// Presence takes a presence frame of a rendezvous. When a device that an open
// invitation by person names is connected there, the node sends it, on that
// path, the signed invited payload of each such invitation.
func (p *Pairer) Presence(ctx context.Context, path *peer.Path, data []byte) {
	var f proto.Presence
	if proto.Decode(data, &f) != nil || !f.On {
		return
	}
	for _, inv := range p.invitesOf(f.Key) {
		path.Route().Send(ctx, f.Key, p.invitedNotice(f.Key, inv))
	}
}

// invitedNotice is the invited payload of an invitation for a device, signed
// by this node: the group's name, and the name of the admin who made it in
// the group.
func (p *Pairer) invitedNotice(device string, inv personInvite) proto.Envelope {
	var group, admin struct {
		Name string `json:"name"`
	}
	p.cfg.Store.Write(func(tx *store.Tx) error {
		raw, _ := tx.Row(inv.group, "group", inv.group)
		proto.Decode(raw, &group)
		raw, _ = tx.Row(inv.group, "member", inv.By)
		proto.Decode(raw, &admin)
		return nil
	})
	return p.cfg.Key.Sign(string(dvlMustEncode(proto.Invited{
		Type: "invited", Nonce: proto.NewNonce(), Timestamp: p.cfg.Now().UnixMilli(), Group: proto.ID(inv.group), To: device,
		ID: proto.ID(inv.ID), Name: group.Name, By: admin.Name, Expires: inv.Expires,
	})))
}
