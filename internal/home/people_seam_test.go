package home_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

type seamInviter struct {
	open   bool
	err    error
	link   home.InviteLink
	calls  int
	onCall func() error
}

func (f *seamInviter) Invite(group, by, signer, nonce string) (home.InviteLink, error) {
	f.calls++
	if f.onCall != nil {
		if err := f.onCall(); err != nil {
			return home.InviteLink{}, err
		}
	}
	if f.err != nil {
		return home.InviteLink{}, f.err
	}
	f.open = true
	f.link = home.InviteLink{Link: "https://app.example/#join=SECRET&g=" + group + "&by=" + by + "&n=" + nonce + "&k=" + signer, Expires: clock + 600_000}
	return f.link, nil
}

func (f *seamInviter) ReplayInvite(_, _ string) (home.InviteLink, bool) {
	if f.onCall != nil {
		_ = f.onCall()
	}
	if !f.open {
		return home.InviteLink{}, false
	}
	return f.link, true
}

type seamClient chan any

func (c seamClient) Send(frame any) error  { c <- frame; return nil }
func (c seamClient) Done() <-chan struct{} { return nil }

func TestApplyInviteReplayWithoutHook(t *testing.T) {
	table := home.Table{
		"invite": func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
			if !s.Admin(c.Who) {
				return home.Result{}, &home.Refusal{Code: "forbidden", Msg: "admin only"}
			}
			return home.Result{InviteBy: c.Who.Human}, nil
		},
	}

	// An accepted invite without a loop hook replays as conflict.
	s, held := group(t), receipts{}
	env := signed(browser, "invite", 1, ``)
	first := apply(t, table, s, held, env)
	equal(t, first.Answer, store.Outcome{OK: true})
	equal(t, first.InviteBy, ownerID)
	replayNoHook := apply(t, table, s, held, env)
	equal(t, replayNoHook.Answer, store.Outcome{Code: "conflict"})

	// A refused invite replays its original refusal rather than conflict.
	s.People[id(12)] = person(id(12), guest, "member")
	deniedEnv := signed(guest, "invite", 2, ``)
	denied := apply(t, table, s, held, deniedEnv)
	equal(t, denied.Answer, store.Outcome{Code: "forbidden"})
	equal(t, apply(t, table, s, held, deniedEnv).Answer, store.Outcome{Code: "forbidden"})
}

func TestLoopRunsInviterOutsideStoreWriteAndAdmitsJoiningConn(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var reported []error
	inv := &seamInviter{
		// Calling db.Write inside Invite/ReplayInvite proves Store.Write is not held.
		onCall: func() error {
			return db.Write(func(tx *store.Tx) error {
				_, qErr := tx.Exec("SELECT 1")
				return qErr
			})
		},
	}
	tables := home.Tables{
		Commands: home.Table{
			"group/create": func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
				return home.Result{
					Rows: []home.Row{
						home.RowOf(proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: s.ID}, Name: "G", Home: s.Home}),
						home.RowOf(person(ownerID, browser, "owner")),
					},
					GroupsChanged: true,
				}, nil
			},
			"invite": func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
				if !s.Admin(c.Who) {
					return home.Result{}, &home.Refusal{Code: "forbidden", Msg: "admin only"}
				}
				return home.Result{InviteBy: c.Who.Human}, nil
			},
			"join": func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
				if c.Joining == nil || !c.Joining.Open || c.Who.User == "" {
					return home.Result{}, &home.Refusal{Code: "forbidden", Msg: "cannot join"}
				}
				if c.Who.Human != "" {
					return home.Result{GroupsChanged: true}, nil
				}
				return home.Result{
					Rows: []home.Row{
						home.RowOf(person(string(c.Nonce), guest, "member")),
						home.RowOf(deviceRow(guest, guest, 1, "add", guest)),
					},
					GroupsChanged: true,
					InviteUsed:    true,
				}, nil
			},
			"note": func(*home.State, home.Command) (home.Result, *home.Refusal) {
				return home.Result{}, nil
			},
		},
	}
	ownerLog := logOf(t, browser, node)
	loop, err := home.StartLoop(home.LoopConfig{
		Store: db,
		Home:  node.ID(),
		Owner: browser.ID(),
		Logs: func(u string) *identity.Log {
			if u == browser.ID() {
				return ownerLog
			}
			return nil
		},
		Tables: tables,
		Invite: inv,
		Now:    func() time.Time { return now },
		Report: func(e error) { reported = append(reported, e) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer loop.Close()

	adminOut := make(seamClient, 16)
	adminConn := loop.Attach(browser.ID(), adminOut)
	loop.Cmd(adminConn, 1, signed(browser, "group", 9, `,"op":"create"`))
	equal(t, (<-adminOut).(proto.CmdResult).OK, proto.True(true))

	// Failed Invite reports internal and writes no receipt; retry succeeds.
	inv.err = errors.New("rv down")
	invEnv := signed(browser, "invite", 2, ``)
	loop.Cmd(adminConn, 2, invEnv)
	equal(t, (<-adminOut).(proto.ErrorResponse).Err.Code, "internal")
	equal(t, len(reported), 1)

	// Receipt write error after Invite is reported as internal.
	inv.err = nil
	dupEnv := signed(browser, "invite", 3, ``)
	inv.onCall = func() error {
		return db.Write(func(tx *store.Tx) error {
			return tx.PutReceipt(browser.ID(), id(3), clock, store.Outcome{OK: true})
		})
	}
	loop.Cmd(adminConn, 3, dupEnv)
	equal(t, (<-adminOut).(proto.ErrorResponse).Err.Code, "internal")
	equal(t, len(reported), 2)

	// Clean Invite succeeds, replays while open, and answers conflict once closed.
	inv.onCall = func() error {
		return db.Write(func(*store.Tx) error { return nil })
	}
	loop.Cmd(adminConn, 4, invEnv)
	gotInvite := (<-adminOut).(proto.CmdResult)
	equal(t, gotInvite.Link, inv.link.Link)
	equal(t, gotInvite.Expires, inv.link.Expires)

	loop.Cmd(adminConn, 5, invEnv)
	equal(t, (<-adminOut).(proto.CmdResult).Link, inv.link.Link)

	inv.open = false
	loop.Cmd(adminConn, 6, invEnv)
	equal(t, (<-adminOut).(proto.ErrorResponse).Err.Code, "conflict")

	// Normal command replay on a loop with Inviter still returns its receipt.
	noteEnv := signed(browser, "note", 4, ``)
	loop.Cmd(adminConn, 7, noteEnv)
	equal(t, (<-adminOut).(proto.CmdResult).OK, proto.True(true))
	loop.Cmd(adminConn, 8, noteEnv)
	equal(t, (<-adminOut).(proto.CmdResult).OK, proto.True(true))

	// Joining connection: stray command without g gets bad_request, refused join leaves Admit uncalled,
	// accepted join calls Admit(true) before ok, and restore join calls Admit(false).
	joinOut := make(seamClient, 16)
	joinConn := loop.Attach(guest.ID(), joinOut)
	var admitted []bool
	openFlag := false
	guestLog := logOf(t, guest)
	var joinHook func() *home.Joining
	joinHook = func() *home.Joining {
		return &home.Joining{
			Group: groupID,
			By:    ownerID,
			Open:  openFlag,
			Log:   guestLog,
			Admit: func(used bool) { admitted = append(admitted, used) },
		}
	}
	joinConn.SetJoining(joinHook)

	loop.Cmd(joinConn, 10, guest.Sign(`{"t":"join","n":"`+id(5)+`","ts":1763600000000}`))
	equal(t, (<-joinOut).(proto.ErrorResponse).Err.Code, "bad_request")

	loop.Cmd(joinConn, 11, signed(guest, "join", 6, ``))
	equal(t, (<-joinOut).(proto.ErrorResponse).Err.Code, "forbidden")
	equal(t, len(admitted), 0)

	openFlag = true
	loop.Cmd(joinConn, 12, signed(guest, "join", 7, ``))
	equal(t, (<-joinOut).(proto.CmdResult).OK, proto.True(true))
	equal(t, admitted, []bool{true})

	// Existing member rejoining after restore gets Admit(false); SetJoining(nil) clears joining mode.
	loop.Cmd(joinConn, 13, signed(guest, "join", 8, ``))
	equal(t, (<-joinOut).(proto.CmdResult).OK, proto.True(true))
	equal(t, admitted, []bool{true, false})

	joinConn.SetJoining(nil)
	loop.Cmd(joinConn, 14, signed(guest, "join", 12, ``))
	equal(t, (<-joinOut).(proto.ErrorResponse).Err.Code, "forbidden")
}

type forgetClient chan any // single reader: TestLoopForgetsRemovedPersonBeforeGroups

func (c forgetClient) Done() <-chan struct{} { return nil }
func (c forgetClient) Send(frame any) error  { c <- frame; return nil }

// The node drops a removed person's log before anyone is pushed groups.
func TestLoopForgetsRemovedPersonBeforeGroups(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	client := make(forgetClient, 8)
	var loop *home.Loop
	var conn *home.Conn
	tables := home.Tables{Commands: home.Table{"group/create": func(s *home.State, _ home.Command) (home.Result, *home.Refusal) {
		return home.Result{
			Rows:   []home.Row{home.RowOf(proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: s.ID}, Name: "G", Home: s.Home})},
			Forget: "visitor", GroupsChanged: true,
		}, nil
	}}}
	loop, err = home.StartLoop(home.LoopConfig{
		Store: db, Home: node.ID(), Owner: browser.ID(), Tables: tables, Now: func() time.Time { return now },
		Logs: func(string) *identity.Log { return logOf(t, browser, node) },
		// Sent through the connection's queue, the frame stands where Forget ran.
		Forget: func(user string) {
			loop.Welcome(conn, func([]proto.GroupSummary, []string) any { return "forgot " + user })
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer loop.Close()
	conn = loop.Attach(browser.ID(), client)
	loop.Welcome(conn, func([]proto.GroupSummary, []string) any { return "welcome" })
	loop.Cmd(conn, 1, signed(browser, "group", 9, `,"op":"create"`))
	equal(t, <-client, any("welcome"))
	equal(t, <-client, any("forgot visitor"))
	equal(t, (<-client).(proto.CmdResult).OK, proto.True(true))
	equal(t, (<-client).(proto.Groups).Type, "groups")
}

// A9.47 to A9.50, home half on StartLoop: the loop reads the group's code
// in the transaction of each command, from the setting invites that the
// commands write, and tells the node after the commit whenever the code was
// made or may have ended. The code is read again after a restart, and no
// receipt and no row holds it.
func TestLoopKeepsTheCodeAndTellsTheNode(t *testing.T) {
	db := runOpen(t)
	changed := make(chan string, 16)
	tell := func(cfg *home.LoopConfig) { cfg.CodeChanged = func(g string) { changed <- g } }
	told := func(times int) {
		t.Helper()
		for range times {
			select {
			case g := <-changed:
				equal(t, g, groupID)
			case <-time.After(5 * time.Second):
				t.Fatal("the node was not told that the code changed")
			}
		}
		equal(t, len(changed), 0)
	}
	w := runStart(t, db, home.NodeTables(), tell)
	owner := w.attach(browser)
	owner.re++
	w.loop.Cmd(owner.conn, owner.re, browser.Sign(fmt.Sprintf(`{"t":"group","n":%q,"ts":%d,"g":%q,"op":"create","name":"G","member_name":"owner"}`, groupID, clock, groupID)))
	owner.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, owner.re))
	owner.next()
	code := func(p *runPeer, env proto.Envelope) proto.CmdResult {
		t.Helper()
		p.re++
		p.w.loop.Cmd(p.conn, p.re, env)
		var res proto.CmdResult
		equal(t, proto.Decode([]byte(p.next()), &res), nil)
		equal(t, res.Re, p.re)
		return res
	}
	show := func(p *runPeer) proto.CmdResult { return code(p, p.w.cmd(browser, groupID, "code", `,"op":"show"`)) }

	newCode := w.cmd(browser, groupID, "code", `,"op":"new","hours":24`)
	made := code(owner, newCode)
	secret, err := identity.ParseSecret(made.Code)
	equal(t, err, nil)
	equal(t, []any{made.Code, made.Expires}, []any{secret.String(), int64(clock + 86_400_000)})
	told(1)
	const stored = "SELECT value FROM setting WHERE key='invites'"
	entry := fmt.Sprintf(`{%q:{"code":%q,"by":%q,"expires":%d}}`, groupID, string(secret), grpOwnerID(groupID), clock+86_400_000)
	equal(t, runQuery[string](t, db, stored), entry)
	// A repeat is answered from the receipt, which holds no code: ok with no
	// field, and no second code.
	equal(t, code(owner, newCode), proto.CmdResult{Success: proto.Success{Re: owner.re, OK: true}})
	told(0)
	equal(t, runQuery[string](t, db, stored), entry)
	var hdr proto.PayloadHeader
	equal(t, proto.Decode([]byte(newCode.Payload), &hdr), nil)
	equal(t, runQuery[string](t, db, "SELECT answer FROM receipt WHERE n=?", string(hdr.Nonce)), `{"ok":true}`)
	equal(t, show(owner), proto.CmdResult{Success: proto.Success{Re: owner.re, OK: true}, Code: made.Code, Expires: made.Expires})

	// People who type the code join; member_joined names the admin who made
	// it, and the code is not used up.
	joins := func(key identity.Key, name string, open bool) {
		t.Helper()
		p, log := w.attach(key), logOf(t, key)
		var used []bool
		p.conn.SetJoining(func() *home.Joining {
			return &home.Joining{Group: groupID, Code: secret, Log: log, Admit: func(u bool) { used = append(used, u) }}
		})
		defer p.conn.SetJoining(nil)
		if !open {
			p.fails(groupID, "join", `,"name":"`+name+`"`, "forbidden")
			return
		}
		p.does(groupID, "join", `,"name":"`+name+`"`)
		equal(t, used, []bool{false})
		owner.next()
		// Entering ends the person's invitations by person: the node reads
		// them again.
		told(1)
		const joined = "SELECT data->>'$.body.by' FROM row WHERE r='msg' AND data->>'$.body.code'='member_joined' ORDER BY seq DESC LIMIT 1"
		equal(t, runQuery[string](t, db, joined), grpOwnerID(groupID))
	}
	joins(guest, "Q", true)
	told(0)

	// After a restart the code is read again from the store.
	w.loop.Close()
	nonce := w.nonce.Load()
	w = runStart(t, db, home.NodeTables(), tell)
	w.nonce.Store(nonce)
	owner = w.attach(browser)
	equal(t, show(owner), proto.CmdResult{Success: proto.Success{Re: owner.re, OK: true}, Code: made.Code, Expires: made.Expires})
	joins(device(7), "R", true)

	// At its end the code counts as none.
	w.clock.Store(made.Expires)
	equal(t, show(owner), proto.CmdResult{Success: proto.Success{Re: owner.re, OK: true}})
	joins(nobody, "S", false)

	// A person who leaves leaves the code open; a removal by another ends it.
	again := code(owner, w.cmd(browser, groupID, "code", `,"op":"new","hours":1`))
	secret, _ = identity.ParseSecret(again.Code)
	told(1)
	member := func(key identity.Key) string {
		return runQuery[string](t, db, "SELECT id FROM row WHERE r='member' AND gone=0 AND data->>'user'=?", key.ID())
	}
	q := w.attach(guest)
	q.does(groupID, "member", fmt.Sprintf(`,"op":"remove","id":%q`, member(guest)))
	owner.next()
	told(0)
	equal(t, show(owner), proto.CmdResult{Success: proto.Success{Re: owner.re, OK: true}, Code: again.Code, Expires: again.Expires})
	owner.does(groupID, "member", fmt.Sprintf(`,"op":"remove","id":%q`, member(device(7))))
	told(1)
	owner.next()
	equal(t, show(owner), proto.CmdResult{Success: proto.Success{Re: owner.re, OK: true}})
	joins(nobody, "S", false)

	// off ends it too.
	code(owner, w.cmd(browser, groupID, "code", `,"op":"new","hours":24`))
	equal(t, code(owner, w.cmd(browser, groupID, "code", `,"op":"off"`)), proto.CmdResult{Success: proto.Success{Re: owner.re, OK: true}})
	told(2)
	equal(t, runQuery[string](t, db, stored), "{}")
	for _, table := range []string{"receipt", "row"} {
		const holds = "SELECT count(*) FROM %s WHERE instr(%s, ?) OR instr(%s, ?)"
		column := map[string]string{"receipt": "answer", "row": "data"}[table]
		equal(t, runQuery[int](t, db, fmt.Sprintf(holds, table, column, column), made.Code, string(secret)), 0)
	}
}

// An answer replayed from a receipt runs nothing after the commit: a join
// sent again with its old nonce, on any joining connection, does not admit
// the connection again (people.md section 5).
func TestLoopReplayedJoinAdmitsNothing(t *testing.T) {
	db := runOpen(t)
	w := runStart(t, db, home.NodeTables())
	owner := w.attach(browser)
	owner.re++
	w.loop.Cmd(owner.conn, owner.re, browser.Sign(fmt.Sprintf(`{"t":"group","n":%q,"ts":%d,"g":%q,"op":"create","name":"G","member_name":"owner"}`, groupID, clock, groupID)))
	owner.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, owner.re))
	owner.next()
	var admitted []bool
	joining := func(key identity.Key) *runPeer {
		p := w.attach(key)
		p.conn.SetJoining(func() *home.Joining {
			return &home.Joining{Group: groupID, By: grpOwnerID(groupID), Open: true, Log: logOf(t, key),
				Admit: func(used bool) { admitted = append(admitted, used) }}
		})
		return p
	}
	join := w.cmd(guest, groupID, "join", `,"name":"Q"`)
	p := joining(guest)
	p.re++
	w.loop.Cmd(p.conn, p.re, join)
	p.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, p.re))
	equal(t, admitted, []bool{true})
	again := joining(guest)
	again.re++
	w.loop.Cmd(again.conn, again.re, join)
	again.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, again.re))
	again.quiet()
	equal(t, admitted, []bool{true})
}

// The loop reads the group's invitations by person for invite and join, in
// their transaction (people.md 2.7).
func TestLoopReadsTheInvitationsByPerson(t *testing.T) {
	db := runOpen(t)
	var seen [][]store.Invited
	keep := func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
		seen = append(seen, c.Invited)
		return home.Result{}, nil
	}
	tables := home.Tables{Commands: home.Table{"invite": keep, "join": keep, "note": keep, "group/create": func(s *home.State, c home.Command) (home.Result, *home.Refusal) {
		return home.Result{Rows: []home.Row{
			home.RowOf(proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: s.ID}, Name: "G", Home: s.Home}),
			home.RowOf(person(ownerID, browser, "owner")),
		}}, nil
	}}}
	w := runStart(t, db, tables)
	inv := store.Invited{ID: id(30), User: nobody.ID(), Devs: []string{nobody.ID()}, Expires: clock + 1}
	equal(t, db.Write(func(tx *store.Tx) error { return tx.SetInvited(groupID, []store.Invited{inv}, clock) }), nil)
	owner := w.attach(browser)
	owner.does(groupID, "group", `,"op":"create","name":"G","member_name":"owner"`)
	owner.does(groupID, "invite", `,"op":"list"`)
	owner.does(groupID, "note", `,"text":"x"`)
	visitor := w.attach(nobody)
	visitor.conn.SetJoining(func() *home.Joining { return &home.Joining{Person: true, Log: logOf(t, nobody)} })
	visitor.does(groupID, "join", `,"name":"Kai"`)
	equal(t, seen, [][]store.Invited{{inv}, nil, {inv}})
}
