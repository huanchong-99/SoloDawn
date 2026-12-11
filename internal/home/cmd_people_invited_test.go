package home_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The invitation by person of people.md 2.7: the person nobody, whose
// browser is device 7, invited by the owner of grpState.
const invWeek = 7 * 24 * 3_600_000

var invAvatar = "data:image/png;base64,iVBORw0KGgo="

func invWho(s *home.State, by identity.Key) home.Who {
	who := home.Who{Device: by.ID(), User: by.ID()}
	for id, p := range s.People {
		if p.User == by.ID() {
			who.Human = id
		}
	}
	return who
}

// invRun runs invite as the loop does: by the key, with the group's open
// invitations by person.
func invRun(t *testing.T, s *home.State, by identity.Key, n byte, fields string, open []store.Invited) home.Result {
	t.Helper()
	return peopleRun(t, s, "invite", home.Command{Env: signed(by, "invite", n, fields), Disk: disk{}, Now: clock, Who: invWho(s, by), Invited: open})
}

func invPerson(user identity.Key, devs ...identity.Key) string {
	ids := make([]string, len(devs))
	for i, d := range devs {
		ids[i] = fmt.Sprintf("%q", d.ID())
	}
	return fmt.Sprintf(`,"op":"person","user":%q,"devs":[%s],"name":"Kai","acct":{"provider":"github","handle":"kai-dev","avatar":%q}`,
		user.ID(), strings.Join(ids, ","), invAvatar)
}

func invOpen(n byte, user identity.Key, devs ...identity.Key) store.Invited {
	ids := []string{}
	for _, d := range devs {
		ids = append(ids, d.ID())
	}
	return store.Invited{ID: id(n), User: user.ID(), Devs: ids, Name: "Kai", Acct: proto.MemberAcct{Provider: "github"}, By: grpAdmin, Expires: clock + invWeek}
}

// invStored applies the writes of a result to a store that holds before and
// returns the open invitations by person it then holds of the group.
func invStored(t *testing.T, res home.Result, before []store.Invited) []store.Invited {
	t.Helper()
	db, err := store.Open(":memory:")
	equal(t, err, nil)
	defer db.Close()
	var open map[string][]store.Invited
	equal(t, db.Write(func(tx *store.Tx) error {
		if err := tx.SetInvited(groupID, before, clock); err != nil {
			return err
		}
		for _, w := range res.Writes {
			if err := w.Put(tx); err != nil {
				return err
			}
		}
		open, err = tx.Invited(clock)
		return err
	}), nil)
	return open[groupID]
}

// An admin invites a person by account: the home stores the invitation for 7
// days under the command's n, ends that person's earlier one, and the receipt
// and the answer hold expires (people.md 2.7).
func TestPeopleInviteByPerson(t *testing.T) {
	s := grpState(t)
	other := invOpen(30, device(8), device(8))
	earlier := invOpen(31, nobody, device(7))
	res := invRun(t, s, browser, 40, invPerson(nobody, device(7), nobody), []store.Invited{earlier, other})
	equal(t, []any{res.Answer, res.CodeChanged, len(res.Rows), res.Invites}, []any{store.Outcome{OK: true, Expires: clock + invWeek}, true, 0, (*[]proto.PersonInvite)(nil)})
	equal(t, res.Frame(4), any(proto.CmdResult{Success: proto.Success{Re: 4, OK: true}, Expires: clock + invWeek}))
	kai := store.Invited{ID: id(40), User: nobody.ID(), Devs: []string{device(7).ID(), nobody.ID()}, Name: "Kai",
		Acct: proto.MemberAcct{Provider: "github", Handle: "kai-dev", Avatar: invAvatar}, By: grpOwnerID(groupID), Expires: clock + invWeek}
	equal(t, invStored(t, res, []store.Invited{earlier, other}), []store.Invited{other, kai})

	// An admin who is not the owner invites too; a member does not.
	res = invRun(t, s, guest, 41, invPerson(nobody, device(7)), nil)
	equal(t, []any{res.Answer.OK, invStored(t, res, nil)[0].By}, []any{true, grpAdmin})
	res = invRun(t, s, device(6), 42, invPerson(nobody, device(7)), nil)
	equal(t, []any{res.Answer, len(res.Writes), res.CodeChanged}, []any{store.Outcome{Code: "forbidden"}, 0, false})
}

// 12 open invitations by person in a group: a 13th is refused, a new one of a
// person among them replaces theirs (people.md 2.7).
func TestPeopleInviteByPersonLimit(t *testing.T) {
	s := grpState(t)
	open := []store.Invited{}
	for i := range 12 {
		open = append(open, invOpen(byte(100+i), device(byte(100+i)), device(byte(100+i))))
	}
	res := invRun(t, s, browser, 40, invPerson(nobody, device(7)), open)
	equal(t, []any{res.Answer, len(res.Writes)}, []any{store.Outcome{Code: "conflict"}, 0})
	res = invRun(t, s, browser, 40, invPerson(nobody, device(7)), open[:11])
	equal(t, len(invStored(t, res, open[:11])), 12)
	res = invRun(t, s, browser, 40, invPerson(device(100), device(7)), open)
	stored := invStored(t, res, open)
	equal(t, []any{len(stored), stored[11].ID, stored[0].ID}, []any{12, id(40), id(101)})

	// A member of the group is not invited.
	res = invRun(t, s, browser, 40, invPerson(guest, guest), nil)
	equal(t, []any{res.Answer, len(res.Writes)}, []any{store.Outcome{Code: "conflict"}, 0})
}

func TestPeopleInviteByPersonShape(t *testing.T) {
	devs := func(n int) string {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = fmt.Sprintf("%q", device(byte(100+i)).ID())
		}
		return "[" + strings.Join(ids, ",") + "]"
	}
	person := func(user, devs, name, acct string) string {
		return fmt.Sprintf(`,"op":"person","user":%s,"devs":%s,"name":%s,"acct":%s`, user, devs, name, acct)
	}
	user := fmt.Sprintf("%q", nobody.ID())
	acct := func(provider, handle, avatar string) string {
		return fmt.Sprintf(`{"provider":%q,"handle":%q,"avatar":%q}`, provider, handle, avatar)
	}
	gh := acct("github", "kai", "")
	for name, tc := range map[string]struct {
		fields string
		ok     bool
	}{
		"one device":                    {person(user, devs(1), `"K"`, gh), true},
		"16 devices":                    {person(user, devs(16), `"K"`, gh), true},
		"a name of 64 characters":       {person(user, devs(1), `"`+strings.Repeat("名", 64)+`"`, gh), true},
		"a Google account, no handle":   {person(user, devs(1), `"K"`, `{"provider":"google"}`), true},
		"a handle of 64 characters":     {person(user, devs(1), `"K"`, acct("github", strings.Repeat("k", 64), "")), true},
		"a JPEG of 4096 characters":     {person(user, devs(1), `"K"`, acct("github", "", "data:image/jpeg;base64,"+strings.Repeat("A", 4096-23))), true},
		"a PNG":                         {person(user, devs(1), `"K"`, acct("github", "", invAvatar)), true},
		"a user that is no device":      {person(`"kai"`, devs(1), `"K"`, gh), false},
		"no devices":                    {person(user, devs(0), `"K"`, gh), false},
		"17 devices":                    {person(user, devs(17), `"K"`, gh), false},
		"a device id that is none":      {person(user, `["`+nobody.ID()+`","x"]`, `"K"`, gh), false},
		"an empty name":                 {person(user, devs(1), `""`, gh), false},
		"a name of 65 characters":       {person(user, devs(1), `"`+strings.Repeat("名", 65)+`"`, gh), false},
		"another provider":              {person(user, devs(1), `"K"`, acct("gitlab", "kai", "")), false},
		"a handle of 65 characters":     {person(user, devs(1), `"K"`, acct("github", strings.Repeat("k", 65), "")), false},
		"an image of another type":      {person(user, devs(1), `"K"`, acct("github", "", "data:image/gif;base64,R0lG")), false},
		"an image at an address":        {person(user, devs(1), `"K"`, acct("github", "", "https://example.com/a.png")), false},
		"a PNG of 4097 characters":      {person(user, devs(1), `"K"`, acct("github", "", "data:image/png;base64,"+strings.Repeat("A", 4097-22))), false},
		"no account":                    {fmt.Sprintf(`,"op":"person","user":%s,"devs":%s,"name":"K"`, user, devs(1)), false},
		"another op":                    {`,"op":"code"`, false},
		"an op that is no text":         {`,"op":4`, false},
		"an empty op":                   {`,"op":""`, false},
		"off of an id that is not one":  {`,"op":"off","id":"x"`, false},
		"off without an id":             {`,"op":"off"`, false},
		"person without a field at all": {`,"op":"person"`, false},
	} {
		t.Run(name, func(t *testing.T) {
			res := invRun(t, grpState(t), browser, 40, tc.fields, nil)
			if tc.ok {
				equal(t, []any{res.Answer.OK, len(invStored(t, res, nil))}, []any{true, 1})
				return
			}
			equal(t, []any{res.Answer, len(res.Writes)}, []any{store.Outcome{Code: "bad_request"}, 0})
		})
	}
}

// off ends one invitation by its id, and list answers the open ones oldest
// first; neither writes a row (people.md 2.7).
func TestPeopleInviteOffAndList(t *testing.T) {
	s := grpState(t)
	first, second := invOpen(30, nobody, device(7)), invOpen(31, device(8), device(8))
	res := invRun(t, s, browser, 40, fmt.Sprintf(`,"op":"off","id":%q`, id(30)), []store.Invited{first, second})
	equal(t, []any{res.Answer, res.CodeChanged, len(res.Rows)}, []any{store.Outcome{OK: true}, true, 0})
	equal(t, invStored(t, res, []store.Invited{first, second}), []store.Invited{second})
	res = invRun(t, s, browser, 40, fmt.Sprintf(`,"op":"off","id":%q`, id(32)), []store.Invited{first, second})
	equal(t, res, home.Result{Answer: store.Outcome{OK: true}})
	res = invRun(t, s, device(6), 40, fmt.Sprintf(`,"op":"off","id":%q`, id(30)), []store.Invited{first})
	equal(t, []any{res.Answer, len(res.Writes)}, []any{store.Outcome{Code: "forbidden"}, 0})

	res = invRun(t, s, browser, 40, `,"op":"list"`, []store.Invited{first, second})
	want := []proto.PersonInvite{
		{ID: proto.ID(id(30)), User: nobody.ID(), Name: "Kai", Acct: proto.MemberAcct{Provider: "github"}, By: grpAdmin, Expires: clock + invWeek},
		{ID: proto.ID(id(31)), User: device(8).ID(), Name: "Kai", Acct: proto.MemberAcct{Provider: "github"}, By: grpAdmin, Expires: clock + invWeek},
	}
	equal(t, res, home.Result{Answer: store.Outcome{OK: true}, Invites: &want})
	equal(t, res.Frame(5), any(proto.CmdResult{Success: proto.Success{Re: 5, OK: true}, Invites: &want}))
	none := invRun(t, s, browser, 40, `,"op":"list"`, nil)
	equal(t, *none.Invites, []proto.PersonInvite{})
	equal(t, invRun(t, s, device(6), 40, `,"op":"list"`, nil).Answer, store.Outcome{Code: "forbidden"})
}

// A repeated invite with an op is answered from its receipt as any command:
// person with its expires, list with no invites (people.md 2.7).
func TestPeopleInviteByPersonRepeated(t *testing.T) {
	s, held := grpState(t), receipts{}
	for _, tc := range []struct {
		fields string
		want   store.Outcome
	}{
		{invPerson(nobody, device(7)), store.Outcome{OK: true, Expires: clock + invWeek}},
		{`,"op":"list"`, store.Outcome{OK: true}},
		{`,"op":"off","id":"` + id(30) + `"`, store.Outcome{OK: true}},
	} {
		env := signed(browser, "invite", 50, tc.fields)
		held = receipts{}
		first, err := home.Commands.Apply(s, disk{}, held, env, now)
		equal(t, []any{err, first.Answer}, []any{nil, tc.want})
		again, err := home.Commands.Apply(s, disk{}, held, env, now)
		equal(t, []any{err, again}, []any{nil, home.Result{Answer: tc.want}})
	}
}

// A device that an open invitation by person names joins as that person: the
// invitation is used up, and the device under another person, or a device it
// does not name, is refused (people.md 2.2, point 2).
func TestPeopleJoinByPerson(t *testing.T) {
	log := logOf(t, nobody, device(7))
	other := invOpen(31, device(8), device(8))
	open := []store.Invited{invOpen(30, nobody, device(7)), other}
	byPerson := &home.Joining{Person: true, Log: log}
	join := func(s *home.State, by identity.Key, j *home.Joining, open []store.Invited) home.Result {
		return peopleRun(t, s, "join", home.Command{Env: signed(by, "join", 181, `,"name":"Kai"`), Disk: disk{}, Joining: j, Invited: open, Now: clock, Who: peopleJoiner(s, by, j)})
	}
	s := grpState(t)
	res := join(s, device(7), byPerson, open)
	equal(t, []any{res.Answer, res.InviteUsed, res.GroupsChanged, res.CodeChanged, len(res.Rows), len(res.Writes)}, []any{store.Outcome{OK: true}, true, true, true, 4, 3})
	equal(t, string(res.Rows[3].Value().(proto.MsgRow).Body), fmt.Sprintf(`{"code":"member_joined","member":%q,"by":%q}`, id(181), grpAdmin))
	equal(t, invStored(t, res, open), []store.Invited{other})
	s.Commit(res)
	equal(t, join(s, device(7), byPerson, open), home.Result{Answer: store.Outcome{OK: true}, GroupsChanged: true})

	for name, tc := range map[string]struct {
		by   identity.Key
		join *home.Joining
		open []store.Invited
	}{
		"the device under another person":       {device(7), &home.Joining{Person: true, Log: logOf(t, device(7))}, open},
		"a device the invitation does not name": {device(9), &home.Joining{Person: true, Log: logOf(t, nobody, device(9))}, open},
		"an invitation that ended":              {device(7), byPerson, []store.Invited{other}},
		"no log":                                {device(7), &home.Joining{Person: true}, open},
		"whatever Open and By hold":             {device(7), &home.Joining{Person: true, Open: true, By: grpAdmin, Log: log}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			res := join(grpState(t), tc.by, tc.join, tc.open)
			equal(t, []any{res.Answer, len(res.Rows), len(res.Writes), res.CodeChanged}, []any{store.Outcome{Code: "forbidden"}, 0, 0, false})
		})
	}
}

// Only the person of a row sets the account it shows, and the home checks its
// form alone (people.md 2.8).
func TestPeopleSetAcct(t *testing.T) {
	set := func(by identity.Key, target, fields string) home.Result {
		return peopleApply(t, grpState(t), disk{}, by, nil, "member", fmt.Sprintf(`,"op":"set","id":%q`, target)+fields)
	}
	acct := `,"acct":{"provider":"github","handle":"kai-dev","avatar":"` + invAvatar + `"}`
	res := set(guest, grpAdmin, acct)
	equal(t, res.Answer, store.Outcome{OK: true})
	row := grpState(t).People[grpAdmin]
	row.Seq, row.Acct = 11, &proto.MemberAcct{Provider: "github", Handle: "kai-dev", Avatar: invAvatar}
	equal(t, []any{len(res.Rows), res.Rows[0].Value()}, []any{1, any(row)})
	google := set(device(6), grpMember, `,"acct":{"provider":"google"}`)
	equal(t, google.Rows[0].Value().(proto.HumanMemberRow).Acct, &proto.MemberAcct{Provider: "google"})

	for name, tc := range map[string]struct {
		by             identity.Key
		target, fields string
		code           string
	}{
		"by the owner":             {browser, grpAdmin, acct, "forbidden"},
		"by another member":        {device(6), grpAdmin, acct, "forbidden"},
		"by the person's AI":       {guest, grpAdmin, acct + `,"as":"` + aiID + `"`, "forbidden"},
		"with role":                {guest, grpAdmin, acct + `,"role":"member"`, "bad_request"},
		"another provider":         {guest, grpAdmin, `,"acct":{"provider":"x"}`, "bad_request"},
		"an image at an address":   {guest, grpAdmin, `,"acct":{"provider":"github","avatar":"https://example.com/a.png"}`, "bad_request"},
		"a handle that is no text": {guest, grpAdmin, `,"acct":{"provider":"github","handle":4}`, "bad_request"},
	} {
		t.Run(name, func(t *testing.T) {
			res := set(tc.by, tc.target, tc.fields)
			equal(t, []any{res.Answer, len(res.Rows)}, []any{store.Outcome{Code: tc.code}, 0})
		})
	}
	// The owner's AI, on the owner's laptop, does not set the owner's row; the
	// owner's browser does.
	equal(t, set(laptop, grpOwnerID(groupID), `,"as":"`+aiID+`"`+acct).Answer, store.Outcome{Code: "forbidden"})
	equal(t, set(browser, grpOwnerID(groupID), acct).Answer, store.Outcome{OK: true})
}

// A person's invitations by person end when they enter the group, by any
// path, and when they are removed: a removed person does not come back on an
// invitation they never used (people.md 2.4 and 2.7).
func TestPeopleEnteringOrLeavingEndsInvitations(t *testing.T) {
	log := logOf(t, nobody, device(7))
	other := invOpen(31, device(8), device(8))
	open := []store.Invited{invOpen(30, nobody, device(7)), other}
	s := grpState(t)
	code := store.Invite{Secret: "7K2M9QXD4F8TWB3N", By: grpAdmin, Expires: clock + 86_400_000}
	byCode := &home.Joining{Group: groupID, Code: "7K2M9QXD4F8TWB3N", Log: log}
	res := peopleRun(t, s, "join", home.Command{Env: signed(device(7), "join", 181, `,"name":"Kai"`), Disk: disk{}, Joining: byCode, Code: code, Now: clock, Who: peopleJoiner(s, device(7), byCode)})
	equal(t, []any{res.Answer, res.CodeChanged, invStored(t, res, open)}, []any{store.Outcome{OK: true}, true, []store.Invited{other}})

	d := peopleDisk{other: true, logs: map[string][]proto.Envelope{nobody.ID(): log.Entries}}
	res = peopleApply(t, grpState(t), d, browser, nil, "member", fmt.Sprintf(`,"op":"add_person","user":%q,"name":"Kai"`, nobody.ID()))
	equal(t, []any{res.Answer, res.CodeChanged, invStored(t, res, open)}, []any{store.Outcome{OK: true}, true, []store.Invited{other}})

	for _, by := range []identity.Key{browser, device(6)} {
		res = peopleApply(t, grpState(t), disk{}, by, nil, "member", fmt.Sprintf(`,"op":"remove","id":%q`, grpMember))
		stale := invOpen(32, device(6), device(6))
		equal(t, []any{res.Answer, invStored(t, res, []store.Invited{stale, other})}, []any{store.Outcome{OK: true}, []store.Invited{other}})
	}

	// After the removal the device is named by no open invitation, and its
	// join is refused.
	byPerson := &home.Joining{Person: true, Log: log}
	again := peopleRun(t, grpState(t), "join", home.Command{Env: signed(device(7), "join", 182, `,"name":"Kai"`), Disk: disk{}, Joining: byPerson, Invited: []store.Invited{other}, Now: clock, Who: peopleJoiner(s, device(7), byPerson)})
	equal(t, again.Answer, store.Outcome{Code: "forbidden"})
}

// A person who is a member of another group homed here is added with member
// add_person, not invited by account (people.md 2.7); one whose device log was
// kept only because their group was deleted can still be invited.
func TestPeopleInviteByPersonOfAnotherGroup(t *testing.T) {
	d := peopleDisk{other: true, logs: map[string][]proto.Envelope{nobody.ID(): logOf(t, nobody).Entries}}
	s := grpState(t)
	res := peopleRun(t, s, "invite", home.Command{Env: signed(browser, "invite", 40, invPerson(nobody, nobody)), Disk: d, Now: clock, Who: invWho(s, browser)})
	equal(t, []any{res.Answer, len(res.Writes)}, []any{store.Outcome{Code: "conflict"}, 0})

	deletedOnly := peopleDisk{other: false, logs: map[string][]proto.Envelope{nobody.ID(): logOf(t, nobody).Entries}}
	okRes := peopleRun(t, s, "invite", home.Command{Env: signed(browser, "invite", 41, invPerson(nobody, nobody)), Disk: deletedOnly, Now: clock, Who: invWho(s, browser)})
	equal(t, []any{okRes.Answer.OK, len(okRes.Writes)}, []any{true, 1})
}
