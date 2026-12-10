package node

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func TestSessionGroupDeleteClosesFormerMemberAndWelcomesWithoutDevlog(t *testing.T) {
	db := sesOpenStore(t)
	nodeKey, ownerKey, guestKey := sesKey("del-node"), sesKey("del-owner"), sesKey("del-guest")
	logs := seedOwnedLogs(t, db, nodeKey, ownerKey)
	guestEntry := sesAddEntry(guestKey, guestKey.ID(), 1, guestKey.ID(), "browser", "guest-browser")
	guestLog, err := identity.Replay(guestKey.ID(), []proto.Envelope{guestEntry})
	mustNoErr(t, err)
	mustNoErr(t, logs.dvlKeep(guestLog, nil))

	now := time.UnixMilli(1763600000000)
	var pairer *Pairer
	loop, err := home.StartLoop(home.LoopConfig{
		Store: db, Home: nodeKey.ID(), Owner: logs.Owner(),
		Logs: logs.Log, Tables: home.NodeTables(), Now: func() time.Time { return now },
		GroupDeleted: func(g string) {
			if pairer != nil {
				pairer.EndGroupInvites(g)
			}
		},
	})
	mustNoErr(t, err)
	t.Cleanup(loop.Close)
	h, _, err := newTestHostOnly(db, nodeKey, now)
	mustNoErr(t, err)
	s := NewSessions(SessionConfig{
		ID: nodeKey.ID(), Store: db, Logs: logs, Home: loop, Host: h,
		Now: func() time.Time { return now }, Known: logs.Known,
	})
	pairer = newPairer(PairConfig{Key: nodeKey, Store: db, Logs: logs, Sessions: s, Now: func() time.Time { return now }})

	ownerCtl := serveConn(t, s, ownerKey.ID(), false)
	ownerCtl.push(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "browser", Name: "owner", Addrs: []string{}})
	ownerCtl.next(t) // welcome
	ownerCtl.next(t) // devlog

	g1 := string(sesID("del-g1"))
	g2 := string(sesID("del-g2"))
	createGroup := func(id int64, g string) {
		payload := fmt.Sprintf(`{"t":"group","op":"create","n":%q,"ts":%d,"g":%q,"name":"G","member_name":"owner"}`, g, now.UnixMilli(), g)
		ownerCtl.push(proto.Cmd{Request: proto.Request{Type: "cmd", ID: id}, Env: ownerKey.Sign(payload)})
		var ok proto.Success
		mustNoErr(t, proto.Decode(ownerCtl.next(t), &ok))
		ownerCtl.next(t) // groups push
	}
	createGroup(2, g1)

	// Guest joins g1 via a joining connection.
	guestJoin := newFakeCtl()
	doneJoin := make(chan struct{})
	go func() {
		defer close(doneJoin)
		c := &sesConn{device: guestKey.ID(), raw: guestJoin, joining: &joinConn{group: g1}}
		s.serve(t.Context(), c, func() *home.Joining {
			return &home.Joining{Group: g1, By: sesOwnerMember(t, db, g1), Open: true, Log: guestLog, Admit: func(bool) {
				c.home.SetJoining(nil)
				c.joining.mu.Lock()
				c.joining.admitted = true
				c.joining.mu.Unlock()
			}}
		})
	}()
	guestJoin.push(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "browser", Name: "guest", Addrs: []string{}})
	guestJoin.next(t) // welcome (joining)
	joinPayload := fmt.Sprintf(`{"t":"join","n":%q,"ts":%d,"g":%q,"name":"guest"}`, sesID("join-g1"), now.UnixMilli(), g1)
	guestJoin.push(proto.Cmd{Request: proto.Request{Type: "cmd", ID: 2}, Env: guestKey.Sign(joinPayload)})
	var joinOK proto.Success
	mustNoErr(t, proto.Decode(guestJoin.next(t), &joinOK))
	guestJoin.next(t) // groups push
	ownerCtl.next(t)  // groups push

	// Register a pending single-use invitation attempt for g1 to verify EndGroupInvites closes it.
	pendingInvCtl := newFakeCtl()
	_, cancelAttempt := context.WithCancel(t.Context())
	attempt := &pairAttempt{
		invitation: invitation{group: g1, key: "inv-g1"},
		joining:    map[Ctl]bool{pendingInvCtl: true},
		cancel:     cancelAttempt,
		outcome:    make(chan error, 1),
	}
	pairer.mu.Lock()
	pairer.attempts[attempt] = true
	pairer.links[attempt.invitation.key] = attempt
	pairer.mu.Unlock()

	// Owner deletes g1: owner stays connected, guest receives groups{groups:[], deleted:[g1]} and is closed, pending invite is closed.
	delPayload := fmt.Sprintf(`{"t":"group","op":"delete","n":%q,"ts":%d,"g":%q}`, sesID("del-cmd"), now.UnixMilli(), g1)
	ownerCtl.push(proto.Cmd{Request: proto.Request{Type: "cmd", ID: 3}, Env: ownerKey.Sign(delPayload)})
	var delOK proto.Success
	mustNoErr(t, proto.Decode(ownerCtl.next(t), &delOK))

	var ownerPush, guestPush proto.Groups
	mustNoErr(t, proto.Decode(ownerCtl.next(t), &ownerPush))
	mustEqual(t, ownerPush.Deleted, []string{g1})
	mustNoErr(t, proto.Decode(guestJoin.next(t), &guestPush))
	mustEqual(t, len(guestPush.Groups), 0)
	mustEqual(t, guestPush.Deleted, []string{g1})
	<-doneJoin
	mustEqual(t, guestJoin.finished.Load(), true)
	mustEqual(t, pendingInvCtl.finished.Load(), true)

	// Guest reconnects later (no live groups left): receives welcome{groups:[], deleted:[g1]}, NO devlog, and connection closes.
	guestLater := serveConn(t, s, guestKey.ID(), false)
	guestLater.push(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "host", Name: "guest-host", Addrs: []string{}})
	var wLater proto.Welcome
	mustNoErr(t, proto.Decode(guestLater.next(t), &wLater))
	mustEqual(t, len(wLater.Groups), 0)
	mustEqual(t, wLater.Deleted, []string{g1})
	select {
	case <-guestLater.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("expected deleted-only connection to close after welcome")
	}
	mustEqual(t, guestLater.finished.Load(), true)
	guestLater.expectNone(t)

	// Because guest is no longer in any live group, servedElsewhere is false so they can be invited by person to g2.
	mustEqual(t, pairer.servedElsewhere(guestKey.ID()), false)
	mustEqual(t, pairer.servedElsewhere(ownerKey.ID()), true)

	// Create g2 and have guest join g2: now guest stays connected and sees groups:[g2] + deleted:[g1] + devlog.
	createGroup(4, g2)
	guestJoin2 := newFakeCtl()
	doneJoin2 := make(chan struct{})
	go func() {
		defer close(doneJoin2)
		c := &sesConn{device: guestKey.ID(), raw: guestJoin2, joining: &joinConn{group: g2}}
		s.serve(t.Context(), c, func() *home.Joining {
			return &home.Joining{Group: g2, By: sesOwnerMember(t, db, g2), Open: true, Log: guestLog, Admit: func(bool) {
				c.home.SetJoining(nil)
				c.joining.mu.Lock()
				c.joining.admitted = true
				c.joining.mu.Unlock()
			}}
		})
	}()
	guestJoin2.push(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "browser", Name: "guest", Addrs: []string{}})
	var wJoining proto.Welcome
	mustNoErr(t, proto.Decode(guestJoin2.next(t), &wJoining))
	mustEqual(t, wJoining.Deleted, ([]string)(nil))
	joinPayload2 := fmt.Sprintf(`{"t":"join","n":%q,"ts":%d,"g":%q,"name":"guest"}`, sesID("join-g2"), now.UnixMilli(), g2)
	guestJoin2.push(proto.Cmd{Request: proto.Request{Type: "cmd", ID: 2}, Env: guestKey.Sign(joinPayload2)})
	mustNoErr(t, proto.Decode(guestJoin2.next(t), &joinOK))
	guestJoin2.next(t) // groups push
	ownerCtl.next(t)   // groups push
	guestJoin2.Close()
	<-doneJoin2

	mustEqual(t, pairer.servedElsewhere(guestKey.ID()), true)
	guestLive := serveConn(t, s, guestKey.ID(), false)
	guestLive.push(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "browser", Name: "guest", Addrs: []string{}})
	var wLive proto.Welcome
	mustNoErr(t, proto.Decode(guestLive.next(t), &wLive))
	mustEqual(t, len(wLive.Groups), 1)
	mustEqual(t, wLive.Groups[0].Group, g2)
	mustEqual(t, wLive.Deleted, []string{g1})
	var dl proto.Devlog
	mustNoErr(t, proto.Decode(guestLive.next(t), &dl))
	select {
	case <-guestLive.Done():
		t.Fatal("member of another live group should stay connected")
	default:
	}
}

func sesOwnerMember(t *testing.T, db interface {
	Write(func(*store.Tx) error) error
}, group string) string {
	t.Helper()
	var id string
	mustNoErr(t, db.Write(func(tx *store.Tx) error {
		return tx.QueryRow("SELECT id FROM row WHERE g=? AND r='member' AND data->>'role'='owner'", group).Scan(&id)
	}))
	return id
}

func newTestHostOnly(db *store.Store, nodeKey identity.Key, now time.Time) (*host.Host, []host.Session, error) {
	return host.New(db, nodeKey, func() time.Time { return now })
}

type fakeDeletedWelcomeCtl struct {
	*fakeCtl
	welcome json.RawMessage
}

func (f *fakeDeletedWelcomeCtl) Request(_ context.Context, _ func(int64) any) (json.RawMessage, error) {
	return f.welcome, nil
}

func TestSessionClientWelcomeDeletedLeavesGroup(t *testing.T) {
	db := sesOpenStore(t)
	nodeKey, ownerKey, remoteHome := sesKey("cli-del-node"), sesKey("cli-del-owner"), sesKey("cli-del-home")
	logs := seedOwnedLogs(t, db, nodeKey, ownerKey)
	now := time.UnixMilli(1763600000000)
	loop, err := home.StartLoop(home.LoopConfig{
		Store: db, Home: nodeKey.ID(), Owner: logs.Owner(),
		Logs: logs.Log, Tables: home.NodeTables(), Now: func() time.Time { return now },
	})
	mustNoErr(t, err)
	t.Cleanup(loop.Close)
	h, _, err := newTestHostOnly(db, nodeKey, now)
	mustNoErr(t, err)
	t.Cleanup(h.Settle)
	s := NewSessions(SessionConfig{
		ID: nodeKey.ID(), Store: db, Logs: logs, Home: loop, Host: h,
		Now: func() time.Time { return now }, Known: logs.Known,
	})

	g1 := string(sesID("cli-del-g1"))
	ai1 := string(sesID("cli-del-ai1"))
	mustNoErr(t, h.Sessions.Create(host.Session{
		SessionKey: host.SessionKey{Group: g1, Member: ai1},
		Kind:       host.GroupSession, Folder: t.TempDir(), Agent: "claude", Home: remoteHome.ID(), Name: "Claude",
	}))
	mustNoErr(t, h.RecordHome(proto.Home{Group: proto.ID(g1), Home: remoteHome.ID(), Name: "G1"}, nil))

	rawWelcome := dvlMustEncode(proto.Welcome{
		Type: "welcome", Success: proto.Success{Re: 1, OK: true}, V: wireVersion,
		Device: remoteHome.ID(), Time: now.UnixMilli(), Addrs: []string{},
		Groups: []proto.GroupSummary{}, Deleted: []string{g1},
	})
	ctl := &fakeDeletedWelcomeCtl{fakeCtl: newFakeCtl(), welcome: rawWelcome}
	c := &sesConn{device: remoteHome.ID(), raw: ctl}
	mustEqual(t, s.cliHandshake(t.Context(), c, ctl), true)
	mustEqual(t, len(h.Sessions.All()), 0)
}
