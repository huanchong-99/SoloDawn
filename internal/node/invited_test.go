package node

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/peer"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

const invitedWeek = 7 * 24 * time.Hour

// invBrowser is a browser connected to a rendezvous: it signs in and keeps
// the frames the server sends it.
type invBrowser struct {
	key    identity.Key
	ws     *websocket.Conn
	frames chan []byte
}

func invConnect(t *testing.T, url string, key identity.Key) *invBrowser {
	t.Helper()
	ws, _, err := websocket.Dial(t.Context(), url, nil)
	mustNoErr(t, err)
	t.Cleanup(func() { ws.CloseNow() })
	read := func(v any) {
		_, data, err := ws.Read(t.Context())
		mustNoErr(t, err)
		mustNoErr(t, proto.Decode(data, v))
	}
	var challenge proto.Challenge
	read(&challenge)
	mustNoErr(t, ws.Write(t.Context(), websocket.MessageText, dvlMustEncode(proto.Auth{Type: "auth", Key: key.ID(), Signature: key.SignChallenge("127.0.0.1", challenge.Nonce)})))
	var ready proto.RVFrame
	read(&ready)
	mustEqual(t, ready.Type, "ready")
	b := &invBrowser{key: key, ws: ws, frames: make(chan []byte, 64)}
	go func() {
		for {
			_, data, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			b.frames <- data
		}
	}()
	return b
}

// invited waits for the next invited payload the browser is sent, checks it
// as a browser does, all checks but check 2, and returns it with its signer.
func (b *invBrowser) invited(t *testing.T, now time.Time) (proto.Invited, string) {
	t.Helper()
	for {
		select {
		case data := <-b.frames:
			var f proto.Route
			if proto.Decode(data, &f) != nil || f.Type != "from" {
				continue
			}
			var env proto.Envelope
			mustNoErr(t, proto.Decode(f.Env, &env))
			_, err := identity.OpenSignal(env, b.key.ID(), func(string) bool { return true }, now)
			mustNoErr(t, err)
			var p proto.Invited
			mustNoErr(t, proto.Decode([]byte(env.Payload), &p))
			return p, env.Key
		case <-time.After(5 * time.Second):
			t.Fatal("no invited payload within 5 seconds")
		}
	}
}

// quiet fails when the browser is sent an invited payload within a while.
func (b *invBrowser) quiet(t *testing.T) {
	t.Helper()
	deadline := time.After(300 * time.Millisecond)
	for {
		select {
		case data := <-b.frames:
			var f proto.Route
			if proto.Decode(data, &f) == nil && f.Type == "from" {
				t.Fatalf("an uninvited device was sent %s", data)
			}
		case <-deadline:
			return
		}
	}
}

// dialWatching connects the node to a rendezvous as its runtime does, with
// presence frames passed to the Pairer.
func (r *codeRig) dialWatching(t *testing.T, url string) *peer.Path {
	t.Helper()
	path, err := peer.Dial(t.Context(), url, r.nodeKey)
	mustNoErr(t, err)
	t.Cleanup(func() { path.Close() })
	r.mu.Lock()
	r.paths = append(r.paths, path)
	r.mu.Unlock()
	r.pairer.HostCodes(path)
	go path.Serve(t.Context(), r.nodePeer, func(kind string, data []byte) error {
		if kind == "presence" {
			r.pairer.Presence(t.Context(), path, data)
		}
		return nil
	})
	return path
}

// invite has the owner invite the person user, whose browsers are devs, and
// waits for the timer of the invitations' next end.
func (r *codeRig) invite(t *testing.T, nonce string, user identity.Key, devs ...identity.Key) proto.CmdResult {
	t.Helper()
	ids := []string{}
	for _, d := range devs {
		ids = append(ids, d.ID())
	}
	n := r.timers.count()
	cmd := proto.InvitePerson{
		InviteCommand: proto.InviteCommand{HomeCommand: inviteCommand(r.pairHarness, "invite", r.group, nonce), Op: "person"},
		User:          user.ID(), Devs: ids, Name: "Kai", Acct: proto.MemberAcct{Provider: "github", Handle: "kai-dev"},
	}
	res := r.cmd(t, cmd)
	r.timers.beyond(t, n)
	return res
}

// inviteOff has the owner withdraw an invitation; when that leaves one open,
// it waits for the timer of the next end.
func (r *codeRig) inviteOff(t *testing.T, nonce string, timer bool) {
	t.Helper()
	n := r.timers.count()
	r.cmd(t, proto.InviteOff{InviteCommand: proto.InviteCommand{HomeCommand: r.command("invite"), Op: "off"}, ID: sesID(nonce)})
	if timer {
		r.timers.beyond(t, n)
	}
}

func (r *codeRig) watched() []string {
	r.pairer.codeMu.Lock()
	defer r.pairer.codeMu.Unlock()
	return slices.Clone(r.pairer.watched)
}

// joinAs presents the log of person, whose devices are devs, on a joining
// connection of device and sends join.
func (r *codeRig) joinAs(ctl *fakeCtl, device, person identity.Key, devs []identity.Key, group proto.ID, name string) {
	entries := []proto.Envelope{sesAddEntry(person, person.ID(), 1, person.ID(), "browser", "first")}
	for i, d := range devs {
		entries = append(entries, sesAddEntry(person, person.ID(), i+2, d.ID(), "browser", "more"))
	}
	ctl.push(proto.Devlog{Type: "devlog", User: person.ID(), Entries: entries})
	sendInviteCmd(ctl, device, 2, proto.Join{HomeCommand: inviteCommand(r.pairHarness, "join", group, "join-"+name+string(group)), Name: name})
}

// An admin invites a person by account: the home watches the person's browser
// and sends it the signed invited payload when it is connected, again at each
// connection, and lets it start a joining connection that carries hello,
// devlog and join alone. The join lets the person in and uses the invitation
// up (people.md 2.7, 4.2 and section 5).
func TestInvitedPersonJoins(t *testing.T) {
	r := newCodeRig(t)
	r.dialWatching(t, r.rvURL)
	kai := sesKey("invited-kai")
	browser := invConnect(t, r.rvURL, kai)
	res := r.invite(t, "kai", kai, kai)
	expires := r.clock.Now().Add(invitedWeek).UnixMilli()
	mustEqual(t, res, proto.CmdResult{Success: proto.Success{Re: r.re, OK: true}, Expires: expires})
	mustEqual(t, r.timers.lengths(t, 1), []time.Duration{invitedWeek})
	mustEqual(t, r.watched(), []string{kai.ID()})

	want := proto.Invited{Type: "invited", Group: r.group, To: kai.ID(), ID: sesID("kai"), Name: "Group", By: "Admin", Expires: expires}
	got, signer := browser.invited(t, r.clock.Now())
	want.Nonce, want.Timestamp = got.Nonce, r.clock.Now().UnixMilli()
	mustEqual(t, []any{got, signer}, []any{want, r.nodeKey.ID()})
	// At every later connection of the browser, again.
	browser.ws.CloseNow()
	browser = invConnect(t, r.rvURL, kai)
	again, _ := browser.invited(t, r.clock.Now())
	mustEqual(t, []any{again.ID, again.Nonce != got.Nonce}, []any{want.ID, true})

	// The joining connection carries hello, devlog and join, and nothing else.
	mustEqual(t, r.pairer.Known(kai.ID()), true)
	ctl := r.serve(t, kai)
	mustEqual(t, codeHello(t, ctl), r.welcome(1, string(r.group)))
	ctl.push(proto.Sync{Request: proto.Request{Type: "sync", ID: 5}, Group: string(r.group)})
	expectErr(t, ctl.next(t), 5, "forbidden")
	ctl.pushRaw(`{"t":"host.info","id":6}`)
	expectErr(t, ctl.next(t), 6, "forbidden")
	note := proto.HomeCommand{Type: "note", Group: r.group, Nonce: sesID("kai-note"), Timestamp: r.clock.Now().UnixMilli()}
	sendInviteCmd(ctl, kai, 7, note)
	expectErr(t, ctl.next(t), 7, "forbidden")

	r.joinAs(ctl, kai, kai, nil, r.group, "Kai")
	mustEqual(t, inviteJoinResult(t, ctl), proto.CmdResult{Success: proto.Success{Re: 2, OK: true}})
	waitGroups(t, ctl, 1)
	r.letIn(t, kai)
	poll(t, 5*time.Second, "the invitation to be used up", func() string {
		if w := r.watched(); len(w) != 0 {
			return fmt.Sprint(w)
		}
		return ""
	})
	list := r.cmd(t, proto.InviteCommand{HomeCommand: r.command("invite"), Op: "list"})
	mustEqual(t, []any{*list.Invites, r.pairer.Known(kai.ID()), r.logs.Known(kai.ID()), isOpen(ctl)}, []any{[]proto.PersonInvite{}, false, true, true})
}

// The invitation names the person, not only a device: a named device that
// presents the log of another person is refused, and with the invited
// person's log it joins. A device that no invitation names starts no joining
// connection, and the home sends it nothing (people.md 2.2, point 2).
func TestInvitedDeviceUnderAnotherPerson(t *testing.T) {
	r := newCodeRig(t)
	r.dialWatching(t, r.rvURL)
	kai, phone := sesKey("invited-kai"), sesKey("invited-phone")
	r.invite(t, "kai", kai, phone)

	ctl := r.serve(t, phone)
	mustEqual(t, codeHello(t, ctl), r.welcome(1, string(r.group)))
	r.joinAs(ctl, phone, phone, nil, r.group, "Mallory")
	expectErr(t, ctl.next(t), 2, "forbidden")
	mustEqual(t, r.count(t, "member"), 1)
	// Another group's join is the home's to refuse, too.
	other := r.serve(t, phone)
	codeHello(t, other)
	r.joinAs(other, phone, kai, []identity.Key{phone}, sesID("another group"), "Kai")
	expectErr(t, other.next(t), 2, "not_found")

	again := r.serve(t, phone)
	codeHello(t, again)
	r.joinAs(again, phone, kai, []identity.Key{phone}, r.group, "Kai")
	mustEqual(t, inviteJoinResult(t, again), proto.CmdResult{Success: proto.Success{Re: 2, OK: true}})
	r.letIn(t, kai)
	waitClosed(t, ctl, "the other joining connection of the invited device")

	outsider := sesKey("invited-outsider")
	browser := invConnect(t, r.rvURL, outsider)
	mustEqual(t, r.pairer.Known(outsider.ID()), false)
	plain := r.serve(t, outsider)
	mustEqual(t, codeHello(t, plain).Join, "")
	r.joinAs(plain, outsider, outsider, nil, r.group, "Outsider")
	expectErr(t, plain.next(t), 2, "forbidden")
	browser.quiet(t)
}

// An invitation ends at off, at a new one for the same person, and when the
// home's clock reaches its end: the joining connections of the devices no
// open invitation names are closed, and the watch list follows
// (people.md 2.7).
func TestInvitedEnds(t *testing.T) {
	r := newCodeRig(t)
	r.dialWatching(t, r.rvURL)
	kai, mina := sesKey("invited-kai"), sesKey("invited-mina")
	r.invite(t, "kai", kai, kai)
	r.clock.Set(r.clock.Now().Add(time.Minute))
	r.invite(t, "mina", mina, mina)
	mustEqual(t, r.watched(), []string{mina.ID(), kai.ID()})
	kaiConn, minaConn := r.serve(t, kai), r.serve(t, mina)
	codeHello(t, kaiConn)
	codeHello(t, minaConn)

	// A new invitation of the same person replaces theirs; the device is still
	// named, and its connection stays.
	r.clock.Set(r.clock.Now().Add(time.Minute))
	r.invite(t, "kai again", kai, kai)
	mustEqual(t, []any{r.watched(), isOpen(kaiConn)}, []any{[]string{kai.ID(), mina.ID()}, true})
	r.inviteOff(t, "kai", false)
	mustEqual(t, []any{r.watched(), isOpen(kaiConn)}, []any{[]string{kai.ID(), mina.ID()}, true})
	r.inviteOff(t, "kai again", true)
	waitClosed(t, kaiConn, "the joining connection of a withdrawn invitation")
	mustEqual(t, []any{r.watched(), r.pairer.Known(kai.ID()), isOpen(minaConn)}, []any{[]string{mina.ID()}, false, true})
	fresh := r.serve(t, kai)
	mustEqual(t, codeHello(t, fresh).Join, "")

	// The clock reaches the end of Mina's: the timer set at the last change
	// reads the invitations again.
	n := r.timers.count()
	r.clock.Set(r.clock.Now().Add(invitedWeek))
	r.timers.runOut(n - 1)
	waitClosed(t, minaConn, "the joining connection of an invitation that ran out")
	mustEqual(t, []any{r.watched(), r.pairer.Known(mina.ID())}, []any{[]string{}, false})
}

// The watch list holds the devices of the newest invitations, 64 at most; a
// rendezvous that connects later is sent it, and tells the home of the
// invited browsers connected there (people.md 2.7, point 2).
func TestInvitedWatchList(t *testing.T) {
	r := newCodeRig(t)
	r.dialWatching(t, r.rvURL)
	var newest []string
	for i := range 12 {
		person := sesKey(fmt.Sprint("invited-person-", i))
		devs := []identity.Key{}
		for j := range 16 {
			devs = append(devs, sesKey(fmt.Sprint("invited-device-", i, "-", j)))
		}
		r.clock.Set(r.clock.Now().Add(time.Minute))
		r.invite(t, fmt.Sprint("person-", i), person, devs...)
		var ids []string
		for _, d := range devs {
			ids = append(ids, d.ID())
		}
		newest = append(ids, newest...)
	}
	mustEqual(t, r.watched(), newest[:64])
	r.clock.Set(r.clock.Now().Add(time.Minute))
	thirteenth := proto.InvitePerson{
		InviteCommand: proto.InviteCommand{HomeCommand: r.command("invite"), Op: "person"},
		User:          sesKey("invited-13").ID(), Devs: []string{sesKey("invited-13").ID()}, Name: "Kai", Acct: proto.MemberAcct{Provider: "google"},
	}
	r.re++
	sendInviteCmd(r.owner, r.admin, r.re, thirteenth)
	expectErr(t, r.owner.next(t), r.re, "conflict")

	other := startRV(t)
	newestDevice := sesKey("invited-device-11-0")
	browser := invConnect(t, other, newestDevice)
	r.dialWatching(t, other)
	got, _ := browser.invited(t, r.clock.Now())
	mustEqual(t, got.ID, sesID("person-11"))
}

// The runtime passes the presence frames of a rendezvous to the Pairer: a
// device that goes offline, or that no invitation names, is sent nothing, and
// an invited one that connects is sent its invitation, on that path.
func TestNodePassesPresenceToTheInvitations(t *testing.T) {
	a := newAcctNode(t)
	srv, url := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600}`)
	now := time.UnixMilli(1763600000000)
	a.n.pairer = newPairer(PairConfig{Key: a.nodeKey, Store: a.n.db, Logs: a.logs, Now: func() time.Time { return now }})
	kai := sesKey("invited-kai")
	a.n.pairer.invited[kai.ID()] = []personInvite{{group: string(sesID("group")), Invited: store.Invited{ID: string(sesID("kai")), Devs: []string{kai.ID()}, Expires: 9}}}
	path := a.dial(t, url)
	// A path that connects is sent the watch list only when there is one.
	a.n.pairer.HostCodes(path)
	mustNoErr(t, path.Write(t.Context(), proto.RVFrame{Type: "quota"}))
	mustEqual(t, srv.next(t), `{"t":"quota"}`)
	a.n.pairer.watched = []string{kai.ID()}
	a.n.pairer.HostCodes(path)
	mustEqual(t, srv.next(t), `{"t":"watch","k":["`+kai.ID()+`"]}`)
	a.serve(t, path)
	srv.send <- `{"t":"presence","k":"` + kai.ID() + `","on":false}`
	srv.send <- `{"t":"presence","k":"` + sesKey("stranger").ID() + `","on":true}`
	srv.send <- `{"t":"presence","k":"` + kai.ID() + `","on":true}`
	var to proto.Route
	mustNoErr(t, proto.Decode([]byte(srv.next(t)), &to))
	var env proto.Envelope
	mustNoErr(t, proto.Decode(to.Env, &env))
	var got proto.Invited
	mustNoErr(t, proto.Decode([]byte(env.Payload), &got))
	want := proto.Invited{Type: "invited", Nonce: got.Nonce, Timestamp: now.UnixMilli(), Group: sesID("group"), To: kai.ID(), ID: sesID("kai"), Expires: 9}
	mustEqual(t, []any{to.Type, to.Key, env.Key, got}, []any{"to", kai.ID(), a.nodeKey.ID(), want})
}

// A join sent again with its old nonce is answered from the receipt and
// admits nothing, whatever joining connection carries it: a device that once
// joined and was removed, and has a new way in by a link, a code or an
// invitation by person, stays a joining peer, with or without a log, and the
// node does not fail (people.md section 5).
func TestInvitedReplayedJoinAdmitsNothing(t *testing.T) {
	for _, kind := range []string{"link", "code", "person"} {
		for _, withLog := range []bool{false, true} {
			t.Run(fmt.Sprint(kind, " log ", withLog), func(t *testing.T) { replayJoin(t, kind, withLog) })
		}
	}
}

func replayJoin(t *testing.T, kind string, withLog bool) {
	r := newCodeRig(t)
	rv := r.dialWatching(t, r.rvURL)
	dev := sesKey("replay-device")
	genesis := proto.Devlog{Type: "devlog", User: dev.ID(), Entries: []proto.Envelope{sesAddEntry(dev, dev.ID(), 1, dev.ID(), "browser", "first")}}
	secret, _ := r.newCode(t, 24)
	r.pairs(t, rv, dev, secret)
	ctl := r.serve(t, dev)
	codeHello(t, ctl)
	ctl.push(genesis)
	join := dev.Sign(string(dvlMustEncode(proto.Join{HomeCommand: inviteCommand(r.pairHarness, "join", r.group, "replayed"), Name: "Dev"})))
	ctl.push(proto.Cmd{Request: proto.Request{Type: "cmd", ID: 2}, Env: join})
	mustEqual(t, inviteJoinResult(t, ctl), proto.CmdResult{Success: proto.Success{Re: 2, OK: true}})
	member, _, _ := r.member(t, dev)
	r.cmd(t, proto.MemberCommand{HomeCommand: r.command("member"), Op: "remove", ID: proto.ID(member)})
	mustEqual(t, r.logs.Known(dev.ID()), false)

	var again *fakeCtl
	switch kind {
	case "link":
		a := checkInviteLink(t, r.pairHarness, r.group, r.cmd(t, r.command("invite")))
		again = startJoiningCtl(t, r.pairHarness, a, dev)
	case "code":
		next, _ := r.newCode(t, 24)
		r.pairs(t, rv, dev, next)
		again = r.serve(t, dev)
		codeHello(t, again)
	default:
		r.invite(t, "replay", dev, dev)
		again = r.serve(t, dev)
		codeHello(t, again)
	}
	if withLog {
		again.push(genesis)
	}
	again.push(proto.Cmd{Request: proto.Request{Type: "cmd", ID: 7}, Env: join})
	mustEqual(t, inviteJoinResult(t, again), proto.CmdResult{Success: proto.Success{Re: 7, OK: true}})
	again.push(proto.Sync{Request: proto.Request{Type: "sync", ID: 8}, Group: string(r.group)})
	expectErr(t, again.next(t), 8, "forbidden")
	var people int
	mustNoErr(t, r.db.Write(func(tx *store.Tx) error {
		return tx.QueryRow("SELECT count(*) FROM row WHERE g=? AND r='member' AND gone=0 AND data->>'$.kind'='human'", string(r.group)).Scan(&people)
	}))
	mustEqual(t, []any{r.logs.Known(dev.ID()), people}, []any{false, 1})
}

// A person invited by account who comes in by a code instead uses the
// invitation up; once removed, the device is let in nowhere by it
// (people.md 2.4 and 2.7).
func TestInvitedEndsWhenThePersonEntersAnotherWay(t *testing.T) {
	r := newCodeRig(t)
	rv := r.dialWatching(t, r.rvURL)
	kai := sesKey("invited-kai")
	r.invite(t, "kai", kai, kai)
	secret, _ := r.newCode(t, 24)
	r.pairs(t, rv, kai, secret)
	r.joins(t, kai, "Kai")
	poll(t, 5*time.Second, "the invitation to end", func() string {
		if w := r.watched(); len(w) != 0 {
			return fmt.Sprint(w)
		}
		return ""
	})
	member, _, _ := r.member(t, kai)
	r.cmd(t, proto.MemberCommand{HomeCommand: r.command("member"), Op: "remove", ID: proto.ID(member)})
	mustEqual(t, r.pairer.Known(kai.ID()), false)
	back := r.serve(t, kai)
	mustEqual(t, codeHello(t, back).Join, "")
	r.joinAs(back, kai, kai, nil, r.group, "Kai again")
	expectErr(t, back.next(t), 2, "forbidden")
}

// A device that watches a terminal here is not made a joining peer by an
// invitation by person that names it: its connection stays the one that
// carries watch.start (people.md 2.7).
func TestInvitedWatcherStaysAWatcher(t *testing.T) {
	r := newCodeRig(t)
	watcher := sesKey("invited-watcher")
	seedWatchGrant(t, r.sessions.cfg.Host, string(sesID("watched-group")), string(sesID("watched-ai")), watcher.ID(), watcher.ID(), 1)
	r.invite(t, "watcher", watcher, watcher)
	mustEqual(t, r.pairer.Known(watcher.ID()), true)
	ctl := r.serve(t, watcher)
	mustEqual(t, codeHello(t, ctl).Join, "")
}
