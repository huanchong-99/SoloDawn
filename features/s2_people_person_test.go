//go:build acceptance

package features

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/coder/websocket"
	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/node/nodetest"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The invitation by person in the step 2 cast (people.md 2.7 and 4.2): the real node P1 as a
// process and a real rendezvous. P invites Q by account; P1 watches the browsers the invitation
// names, tells them of it, and lets them start a joining connection without a room.

// s2Invited is what a scenario keeps of the invitations by person: the last one made, Q's
// second browser, signed in to the rendezvous as a client that reads its frames, and the
// connection Q's browser opened to P1.
type s2Invited struct {
	cmd    proto.InvitePerson
	second *s2RawRV
	conn   *peerBrowserConn
	answer json.RawMessage // to the last join that was refused
}

// s2RawRV is a device signed in to a rendezvous that keeps every frame it is sent.
type s2RawRV struct {
	key    identity.Key
	frames chan []byte
}

func dialS2RawRV(ctx context.Context, cleanup func(func()), url string, key identity.Key) (*s2RawRV, error) {
	ws, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	cleanup(func() { ws.CloseNow() })
	var challenge proto.Challenge
	if err := readS2RawRV(ctx, ws, &challenge); err != nil {
		return nil, err
	}
	auth := proto.Auth{Type: "auth", Key: key.ID(), Signature: key.SignChallenge("127.0.0.1", challenge.Nonce)}
	if err := ws.Write(ctx, websocket.MessageText, mustMarshalNoEscape(auth)); err != nil {
		return nil, err
	}
	var ready proto.RVFrame
	if err := readS2RawRV(ctx, ws, &ready); err != nil || ready.Type != "ready" {
		return nil, fmt.Errorf("the rendezvous answered %q (%v), not ready", ready.Type, err)
	}
	r := &s2RawRV{key: key, frames: make(chan []byte, 64)}
	go func() {
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			r.frames <- data
		}
	}()
	return r, nil
}

func readS2RawRV(ctx context.Context, ws *websocket.Conn, v any) error {
	_, data, err := ws.Read(ctx)
	if err != nil {
		return err
	}
	return proto.Decode(data, v)
}

// invited waits for an invited payload and checks it as a browser does: every check of
// envelope.md section 3 but check 2.
func (r *s2RawRV) invited(ctx context.Context) (proto.Invited, string, error) {
	deadline := time.After(s2ScenarioTimeout)
	for {
		select {
		case data := <-r.frames:
			var f proto.Route
			if proto.Decode(data, &f) != nil || f.Type != "from" {
				continue
			}
			var env proto.Envelope
			if err := proto.Decode(f.Env, &env); err != nil {
				return proto.Invited{}, "", err
			}
			if _, err := identity.OpenSignal(env, r.key.ID(), func(string) bool { return true }, time.Now()); err != nil {
				return proto.Invited{}, "", err
			}
			var p proto.Invited
			return p, env.Key, proto.Decode([]byte(env.Payload), &p)
		case <-deadline:
			return proto.Invited{}, "", fmt.Errorf("no invited payload within %s", s2ScenarioTimeout)
		case <-ctx.Done():
			return proto.Invited{}, "", ctx.Err()
		}
	}
}

func registerS2PeoplePersonSteps(sc *godog.ScenarioContext, w *s2PeopleWorld) {
	inv := &s2Invited{}
	sc.Step(`^P invites Q by account to the people group on P1$`, func() error { return w.pInvitesQ(inv, false) })
	sc.Step(`^P invites Q by account to the people group on P1, naming a second browser of Q too$`, func() error { return w.pInvitesQ(inv, true) })
	sc.Step(`^P withdraws that invitation$`, func() error { return w.pWithdraws(inv) })
	sc.Step(`^Q's browser cannot open a connection to P1$`, func() error { return w.cannotConnect(w.cast.Q.Browser) })
	sc.Step(`^a browser that no invitation names cannot open a connection to P1$`, w.strangerCannotConnect)
	sc.Step(`^Q's second browser is sent P1's signed invitation to the people group by P$`, func() error { return w.checkInvitedPayload(inv) })
	sc.Step(`^Q's browser connects to P1 and presents the log of another person that holds it$`, func() error { return w.qPresentsAnotherLog(inv) })
	sc.Step(`^P1 refuses that join with "([^"]*)"$`, func(code string) error { return checkS2Refused(inv.answer, code) })
	sc.Step(`^Q's browser connects to P1 again and joins as "([^"]*)"$`, func(name string) error { return w.qJoinsByPerson(inv, name) })
	sc.Step(`^P1 lists no open invitation by person$`, w.checkNoInvitation)
}

func (w *s2PeopleWorld) pInvitesQ(inv *s2Invited, second bool) error {
	c := w.cast
	devs := []string{c.Q.ID()}
	if second {
		key := newRandomPeerKey()
		raw, err := dialS2RawRV(c.Ctx, c.addUndo, c.RVURL, key)
		if err != nil {
			return err
		}
		inv.second, devs = raw, append(devs, key.ID())
	}
	inv.cmd = proto.InvitePerson{
		InviteCommand: proto.InviteCommand{HomeCommand: proto.HomeCommand{Type: "invite", Nonce: c.NextID(), Timestamp: time.Now().UnixMilli(), Group: w.gid}, Op: "person"},
		User:          c.Q.ID(), Devs: devs, Name: "Q", Acct: proto.MemberAcct{Provider: "github", Handle: "q-dev"},
	}
	res, err := c.SendCmd(c.P, c.P.Conns[c.P1.ID()].conn, inv.cmd)
	if err != nil {
		return err
	}
	if off := time.UnixMilli(res.Expires).Sub(time.Now().Add(7 * 24 * time.Hour)).Abs(); off > 2*time.Minute {
		return fmt.Errorf("the invitation ends at %d, %s from 7 days on", res.Expires, off)
	}
	return nil
}

func (w *s2PeopleWorld) pWithdraws(inv *s2Invited) error {
	c := w.cast
	off := proto.InviteOff{
		InviteCommand: proto.InviteCommand{HomeCommand: proto.HomeCommand{Type: "invite", Nonce: c.NextID(), Timestamp: time.Now().UnixMilli(), Group: w.gid}, Op: "off"},
		ID:            inv.cmd.Nonce,
	}
	_, err := c.SendCmd(c.P, c.P.Conns[c.P1.ID()].conn, off)
	return err
}

// cannotConnect fails when the browser gets a connection to P1 within 10 seconds: P1 drops
// the offer of a device it has no reason to listen to.
func (w *s2PeopleWorld) cannotConnect(b *peerBrowser) error {
	var saw trail
	bc, ok, err := b.tryOpenCtl(w.cast.Ctx, w.cast.addUndo, w.cast.P1.ID(), 10*time.Second, &saw)
	if ok {
		bc.conn.Close()
		return fmt.Errorf("%s got a connection to P1", b.key.ID())
	}
	return err
}

func (w *s2PeopleWorld) strangerCannotConnect() error {
	b, err := newPeerBrowser(w.cast.Ctx, w.cast.addUndo, newRandomPeerKey(), w.cast.RVURL, nil)
	if err != nil {
		return err
	}
	return w.cannotConnect(b)
}

func (w *s2PeopleWorld) checkInvitedPayload(inv *s2Invited) error {
	c := w.cast
	got, signer, err := inv.second.invited(c.Ctx)
	if err != nil {
		return err
	}
	want := proto.Invited{Type: "invited", Nonce: got.Nonce, Timestamp: got.Timestamp, Group: w.gid, To: inv.second.key.ID(),
		ID: inv.cmd.Nonce, Name: c.groups[w.gid], By: c.P.Name, Expires: got.Expires}
	if got != want || signer != c.P1.ID() || got.Expires < time.Now().Add(7*24*time.Hour-2*time.Minute).UnixMilli() {
		return fmt.Errorf("invited = %+v signed by %s, want %+v signed by P1 %s", got, signer, want, c.P1.ID())
	}
	return nil
}

// openInvitedCtl opens a connection of Q's browser to P1 with no room before it, and checks
// that the welcome is a joining one that names the group of the invitation.
func (w *s2PeopleWorld) openInvitedCtl(inv *s2Invited) error {
	c := w.cast
	if inv.conn != nil {
		inv.conn.conn.Close()
	}
	bc, err := openS2PeopleCtl(c.Ctx, c.addUndo, c.Q.Browser, c.P1.ID())
	if err != nil {
		return err
	}
	inv.conn = bc
	welcome, err := requestBrowserHello(c.Ctx, bc.conn)
	if err != nil || welcome.Owner || len(welcome.Groups) != 0 || welcome.Join != string(w.gid) {
		return fmt.Errorf("welcome = %+v (%v), want a joining one for %s", welcome, err, w.gid)
	}
	return nil
}

// qPresentsAnotherLog sends join on a connection of Q's browser with the log of another person,
// who added Q's browser to it: the invitation names the device, not that person.
func (w *s2PeopleWorld) qPresentsAnotherLog(inv *s2Invited) error {
	c := w.cast
	if err := w.openInvitedCtl(inv); err != nil {
		return err
	}
	other := newRandomPeerKey()
	now := time.Now().UnixMilli()
	entries := []proto.Envelope{
		nodetest.SignDeviceAdd(other, other.ID(), 1, "browser", "other", other.ID(), now),
		nodetest.SignDeviceAdd(other, other.ID(), 2, "browser", "taken", c.Q.ID(), now),
	}
	if err := inv.conn.conn.Send(proto.Devlog{Type: "devlog", User: other.ID(), Entries: entries}); err != nil {
		return err
	}
	join := proto.Join{HomeCommand: proto.HomeCommand{Type: "join", Nonce: c.NextID(), Timestamp: now, Group: w.gid}, Name: "Mallory"}
	raw, err := sendSignedCmdRaw(c.Ctx, inv.conn.conn, c.Q.Key, join)
	inv.answer = raw
	return err
}

func (w *s2PeopleWorld) qJoinsByPerson(inv *s2Invited, name string) error {
	c := w.cast
	if err := w.openInvitedCtl(inv); err != nil {
		return err
	}
	raw, err := sendJoinOn(c.Ctx, inv.conn, c.Q.Key, c.Q.Entries, s2JoinLink{Group: string(w.gid), Home: c.P1.ID()}, name, c.NextID(), time.Now())
	if err != nil {
		return err
	}
	var res proto.CmdResult
	if err := proto.Decode(raw, &res); err != nil || !bool(res.OK) {
		return fmt.Errorf("join answered %s (%v)", raw, err)
	}
	return nil
}

func (w *s2PeopleWorld) checkNoInvitation() error {
	c := w.cast
	list := proto.InviteCommand{HomeCommand: proto.HomeCommand{Type: "invite", Nonce: c.NextID(), Timestamp: time.Now().UnixMilli(), Group: w.gid}, Op: "list"}
	res, err := c.SendCmd(c.P, c.P.Conns[c.P1.ID()].conn, list)
	if err != nil || res.Invites == nil || len(*res.Invites) != 0 {
		return fmt.Errorf("invite list = %+v (%v), want none open", res.Invites, err)
	}
	return nil
}

// checkS2Refused says that a command was answered with the error code.
func checkS2Refused(answer json.RawMessage, code string) error {
	var refusal proto.ErrorResponse
	if proto.Decode(answer, &refusal) != nil || refusal.Err.Code != code {
		return fmt.Errorf("answer %s, want the error %q", answer, code)
	}
	return nil
}
