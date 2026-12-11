package home

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// People in a group: invite, join, code, member add_person, and member set
// and remove on a person's row (planning/contracts/step-2/people.md section 2).

func init() {
	Commands.Add(keyInvite, peopleInvite)
	Commands.Add(keyJoin, peopleJoin)
	Commands.Add("member/add_person", peopleAdd)
	for _, op := range []string{"new", "off", "show"} {
		Commands.Add("code/"+op, peopleCode)
	}
}

// The limits of an invitation by person (people.md 2.7 and 7.9): open 7
// days, 12 open ones in a group, 16 devices each.
const (
	peopleInvitedLife  = 7 * 24 * 3_600_000
	peopleInvitedOpen  = 12
	peopleInvitedDevs  = 16
	peopleTextMax      = 64
	peopleAvatarMax    = 4_096
	peopleAvatarPNG    = "data:image/png;base64,"
	peopleAvatarJPEG   = "data:image/jpeg;base64,"
	peopleInvitedShape = "an invitation by person names a device id as user, 1 to 16 device ids as devs, a name of 1 to 64 characters and an account"
)

var peopleProviders = []string{"google", "github"}

// peopleInviteOps holds invite with an op: an invitation by person, its end
// and the list of the open ones (people.md 2.7).
var peopleInviteOps = map[string]Func{"person": peopleInvitePerson, "off": peopleInviteOff, "list": peopleInviteList}

// peopleInvite is invite, by an admin: without op an invitation link
// (people.md 2.1), with op one of peopleInviteOps.
func peopleInvite(s *State, c Command) (Result, *Refusal) {
	if !s.Admin(c.Who) {
		return Result{}, &Refusal{"forbidden", "only an admin can invite"}
	}
	op, ok := c.field("op")
	if op == "" && ok {
		return Result{InviteBy: c.Who.Human}, nil
	}
	f := peopleInviteOps[op]
	if f == nil {
		return Result{}, &Refusal{"bad_request", "op is person, off or list"}
	}
	return f(s, c)
}

// peopleInvitePerson stores an invitation of a person who is not a member,
// whose id is the command's n and which ends 7 days from now. It ends the
// open invitation of the same person; the receipt holds expires.
func peopleInvitePerson(s *State, c Command) (Result, *Refusal) {
	var p proto.InvitePerson
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if !peopleInviteFits(p) {
		return Result{}, &Refusal{"bad_request", peopleInvitedShape}
	}
	if s.human(p.User) != "" {
		return Result{}, &Refusal{"conflict", "the person is a member of the group already"}
	}
	if c.Disk.OtherMember(p.User) {
		return Result{}, &Refusal{"conflict", "the person is in another group on this computer; add them with member add_person"}
	}
	others := peopleInvitedOthers(c.Invited, p.User)
	if len(others) >= peopleInvitedOpen {
		return Result{}, &Refusal{"conflict", "the group has 12 open invitations by person"}
	}
	inv := store.Invited{ID: string(c.Nonce), User: p.User, Devs: p.Devs, Name: p.Name, Acct: p.Acct, By: c.Who.Human, Expires: c.Now + peopleInvitedLife}
	return Result{Answer: store.Outcome{Expires: inv.Expires}, Writes: []Write{peopleInvitedWrite{s.ID, append(others, inv), c.Now}}, CodeChanged: true}, nil
}

func peopleInviteFits(p proto.InvitePerson) bool {
	return identity.IsDevice(p.User) && peopleDevsFit(p.Devs) && peopleNameFits(p.Name) && peopleAcctFits(p.Acct)
}

func peopleDevsFit(devs []string) bool {
	return len(devs) >= 1 && len(devs) <= peopleInvitedDevs && !slices.ContainsFunc(devs, peopleNoDevice)
}

func peopleNoDevice(id string) bool { return !identity.IsDevice(id) }

func peopleNameFits(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= peopleTextMax
}

// peopleAcctFits checks the form of what a person shows of their account
// (rows.md section 2) and nothing more: an empty handle or avatar is one
// that is not there.
func peopleAcctFits(a proto.MemberAcct) bool {
	return slices.Contains(peopleProviders, a.Provider) && utf8.RuneCountInString(a.Handle) <= peopleTextMax && peopleAvatarFits(a.Avatar)
}

func peopleAvatarFits(avatar string) bool {
	image := strings.HasPrefix(avatar, peopleAvatarPNG) || strings.HasPrefix(avatar, peopleAvatarJPEG)
	return avatar == "" || image && len(avatar) <= peopleAvatarMax
}

// peopleInvitedOthers returns the open invitations of everyone but user.
func peopleInvitedOthers(open []store.Invited, user string) []store.Invited {
	return slices.DeleteFunc(slices.Clone(open), func(i store.Invited) bool { return i.User == user })
}

// peopleInviteOff ends the open invitation by person whose id is id; with
// none of that id nothing changes.
func peopleInviteOff(s *State, c Command) (Result, *Refusal) {
	var p proto.InviteOff
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	left := slices.DeleteFunc(slices.Clone(c.Invited), func(i store.Invited) bool { return i.ID == string(p.ID) })
	if len(left) == len(c.Invited) {
		return Result{}, nil
	}
	return Result{Writes: []Write{peopleInvitedWrite{s.ID, left, c.Now}}, CodeChanged: true}, nil
}

// peopleInviteList answers the open invitations by person, oldest first.
func peopleInviteList(_ *State, c Command) (Result, *Refusal) {
	list := []proto.PersonInvite{}
	for _, i := range c.Invited {
		list = append(list, proto.PersonInvite{ID: proto.ID(i.ID), User: i.User, Name: i.Name, Acct: i.Acct, By: i.By, Expires: i.Expires})
	}
	return Result{Invites: &list}, nil
}

// peopleInvitedWrite stores the open invitations by person of a group
// (storage.md section 2, invited).
type peopleInvitedWrite struct {
	group string
	list  []store.Invited
	now   int64
}

func (w peopleInvitedWrite) Put(tx *store.Tx) error { return tx.SetInvited(w.group, w.list, w.now) }

// peopleInvitedEnd ends the open invitations by person of a person to a
// group, who entered it or was removed from it.
type peopleInvitedEnd struct {
	group, user string
	now         int64
}

func (w peopleInvitedEnd) Put(tx *store.Tx) error { return tx.EndInvited(w.group, w.user, w.now) }

func peopleJoin(s *State, c Command) (Result, *Refusal) {
	by, open := peopleInvitation(c)
	if !open || c.Who.User == "" {
		return Result{}, &Refusal{"forbidden", "join requires an open invitation or code and a device log"}
	}
	var p proto.Join
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if c.Who.Human != "" {
		return Result{GroupsChanged: true}, nil
	}
	return peopleNewJoin(s, c, p.Name, by)
}

// peopleInvitation returns the admin of a joining connection's invitation or
// code and whether it is open: a code is open while it is the group's open
// code, whose admin made it (people.md 2.2, point 1, and section 6). A
// connection that an invitation by person admitted needs an open one of the
// group that names its device and the person of the log it presented: being
// one of its devs is not enough (people.md 2.2, point 2).
func peopleInvitation(c Command) (by string, open bool) {
	switch {
	case c.Joining == nil:
		return "", false
	case c.Joining.Person:
		i := slices.IndexFunc(c.Invited, func(i store.Invited) bool { return i.User == c.Who.User && slices.Contains(i.Devs, c.Who.Device) })
		return peopleInvitedBy(c.Invited, i), i >= 0
	case c.Joining.Code == "":
		return c.Joining.By, c.Joining.Open
	}
	return c.Code.By, string(c.Joining.Code) == c.Code.Secret
}

func peopleInvitedBy(open []store.Invited, i int) string {
	if i < 0 {
		return ""
	}
	return open[i].By
}

// peopleNewJoin lets the person of a joining connection in, uses an
// invitation up and stores the log they presented.
func peopleNewJoin(s *State, c Command, name, by string) (Result, *Refusal) {
	log := c.Joining.Log.Entries
	res, refusal := peopleEnter(s, c, c.Who.User, name, by, log)
	if refusal != nil {
		return Result{}, refusal
	}
	res.InviteUsed = c.Joining.Code == ""
	for _, env := range log {
		res.Writes = append(res.Writes, peopleLog{peopleDevice(env)})
	}
	return res, nil
}

// peopleAdd is member add_person (people.md section 2.5): an admin adds,
// without an invitation, a person whose device log this node holds, which it
// does while they are a member of another group homed on it. The groups push
// that follows tells their connected devices.
func peopleAdd(s *State, c Command) (Result, *Refusal) {
	if !s.Admin(c.Who) {
		return Result{}, &Refusal{"forbidden", "only an admin adds a person"}
	}
	var p proto.MemberAddPerson
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if s.human(p.User) != "" {
		return Result{}, &Refusal{"conflict", "the person is a member of the group already"}
	}
	log := c.Disk.DeviceLog(p.User)
	if !c.Disk.OtherMember(p.User) || len(log) == 0 {
		return Result{}, &Refusal{"not_found", "this home knows no such person; invite them by a code or a link"}
	}
	return peopleEnter(s, c, p.User, p.Name, c.Who.Human, log)
}

// peopleEnter writes what an accepted join writes: the member row of that
// person, whose id is the n of the command, one device row per entry of their
// log, and member_joined in the main line by the admin who invited or added
// them. It ends the person's open invitations by person to the group,
// whatever way they came in (people.md 2.7).
func peopleEnter(s *State, c Command, user, name, by string, log []proto.Envelope) (Result, *Refusal) {
	if name == "" {
		return Result{}, &Refusal{"bad_request", "a person comes into a group under a name"}
	}
	if s.memExists(string(c.Nonce)) || s.memNameTaken(name, "") {
		return Result{}, &Refusal{"conflict", "the member id or name is already taken"}
	}
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	devices, refusal := peopleLogRows(s, user, log)
	if refusal != nil {
		return Result{}, refusal
	}
	person := proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: string(c.Nonce)},
			Group: s.ID, Kind: "human", User: user, Name: name, LastSeen: c.Now},
		Role: "member", Online: true,
	}
	body := proto.MemberJoinedBody{SystemCode: proto.SystemCode{Code: "member_joined"}, Member: person.ID, By: by}
	rows := append([]Row{RowOf(person)}, devices...)
	return Result{Rows: append(rows, peopleMessage(s, c, body)), GroupsChanged: true, CodeChanged: true,
		Writes: []Write{peopleInvitedEnd{s.ID, user, c.Now}}}, nil
}

func peopleLogRows(s *State, user string, log []proto.Envelope) ([]Row, *Refusal) {
	rows := make([]Row, 0, len(log))
	for _, env := range log {
		row := peopleDevice(env)
		if row.Op == "add" && s.deviceTaken(user, row.Device) {
			return nil, &Refusal{"conflict", "a device in the log belongs to another person"}
		}
		rows = append(rows, RowOf(row))
	}
	return rows, nil
}

func peopleDevice(env proto.Envelope) proto.DeviceRow {
	var change proto.DeviceChange
	proto.Decode([]byte(env.Payload), &change)
	return proto.DeviceRow{RowHeader: proto.RowHeader{Type: "device", ID: fmt.Sprintf("%s:%d", change.User, change.Version)}, DeviceChange: change, Env: env}
}

func peopleMessage(s *State, c Command, body any) Row {
	return RowOf(proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: string(c.Nonce)},
		Group: s.ID, Main: true, By: "system", Kind: "system", Timestamp: c.Now,
		Mentions: []string{}, Body: briefJSON(body)})
}

type peopleLog struct{ row proto.DeviceRow }

func (w peopleLog) Put(tx *store.Tx) error {
	_, err := tx.Exec("INSERT OR IGNORE INTO device_log(user, ver, env) VALUES(?, ?, ?)", w.row.User, w.row.Version, string(briefJSON(w.row.Env)))
	return err
}

// peopleSetHuman is member set on a person's row, which reads role (people.md
// 2.3) or acct (2.8) and nothing else.
func peopleSetHuman(s *State, c Command, person proto.HumanMemberRow) (Result, *Refusal) {
	var p struct {
		proto.MemberCommand
		Role *string           `json:"role,omitempty"`
		Acct *proto.MemberAcct `json:"acct,omitempty"`
	}
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if p.Acct == nil {
		return peopleSet(s, c, person, proto.MemberSet{Role: p.Role})
	}
	if p.Role != nil {
		return Result{}, &Refusal{"bad_request", "a set on a person's row carries role or acct, not both"}
	}
	return peopleSetAcct(c, person, *p.Acct)
}

// peopleSetAcct replaces what a person shows of their account on their own
// row. Only that person sets it, and the home checks its form alone.
func peopleSetAcct(c Command, person proto.HumanMemberRow, acct proto.MemberAcct) (Result, *Refusal) {
	if c.Who.AI != "" || c.Who.User != person.User {
		return Result{}, &Refusal{"forbidden", "only the person sets the account their own row shows"}
	}
	if !peopleAcctFits(acct) {
		return Result{}, &Refusal{"bad_request", "acct has provider google or github, a handle of at most 64 characters and a PNG or JPEG data URI of at most 4096 characters"}
	}
	person.Acct = &acct
	return Result{Rows: []Row{RowOf(person)}}, nil
}

func peopleSet(s *State, c Command, person proto.HumanMemberRow, p proto.MemberSet) (Result, *Refusal) {
	if c.Who.AI != "" || c.Who.User != s.Owner || person.Role == "owner" {
		return Result{}, &Refusal{"forbidden", "only the owner changes another person's role"}
	}
	if p.Role == nil || !slices.Contains([]string{"admin", "member"}, *p.Role) {
		return Result{}, &Refusal{"bad_request", "role must be admin or member"}
	}
	person.Role = *p.Role
	return Result{Rows: []Row{RowOf(person)}}, nil
}

func peopleRemove(s *State, c Command, person proto.HumanMemberRow) (Result, *Refusal) {
	if !peopleMayRemove(s, c.Who, person) {
		return Result{}, &Refusal{"forbidden", "the person's role forbids this removal"}
	}
	for _, ai := range s.AIs {
		if ai.User == person.User && s.memBusy(ai.ID) {
			return Result{}, &Refusal{"conflict", "the person has an AI with an unfinished task"}
		}
	}
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	return peopleRemoved(s, c, person), nil
}

func peopleMayRemove(s *State, w Who, person proto.HumanMemberRow) bool {
	if w.AI != "" || person.Role == "owner" {
		return false
	}
	if w.User == person.User || w.User == s.Owner {
		return true
	}
	return person.Role == "member" && s.Admin(w)
}

func peopleRemoved(s *State, c Command, person proto.HumanMemberRow) Result {
	res := peopleRemovedAIs(s, c, person.User)
	res.GroupsChanged = true
	res.Rows = append(res.Rows, RowOf(proto.GoneRow{RowHeader: proto.RowHeader{Type: "member", ID: person.ID}, Gone: true}))
	res.Rows = append(res.Rows, peopleGoneDevices(s, person.User)...)
	if !c.Disk.OtherMember(person.User) {
		res.Writes, res.Forget = append(res.Writes, peopleForget{person.User}), person.User
	}
	res.Writes = append(res.Writes, peopleInvitedEnd{s.ID, person.User, c.Now})
	body := proto.MemberRemovedBody{SystemCode: proto.SystemCode{Code: "member_removed"}, User: person.User, Name: person.Name}
	if c.Who.User != person.User {
		body.By = &c.Who.Human
		res.Writes, res.CodeChanged = append(res.Writes, peopleCodeEnd(s, c)), true
	}
	res.Rows = append(res.Rows, peopleMessage(s, c, body))
	return res
}

func peopleRemovedAIs(s *State, c Command, user string) (res Result) {
	hash := sha256.Sum256([]byte("SoloDawn people secretary " + c.Nonce))
	c.Nonce = proto.ID(base64.RawURLEncoding.EncodeToString(hash[:16]))
	for _, id := range slices.Sorted(maps.Keys(s.AIs)) {
		if s.AIs[id].User != user {
			continue
		}
		removed := s.memRemoved(c, id)
		res.Rows = append(res.Rows, removed.Rows...)
		res.Retire = append(res.Retire, removed.Retire...)
	}
	return res
}

func peopleGoneDevices(s *State, user string) (rows []Row) {
	for _, env := range s.Logs[user].Entries {
		row := peopleDevice(env)
		rows = append(rows, RowOf(proto.GoneRow{RowHeader: row.RowHeader, Gone: true}))
	}
	return rows
}

type peopleForget struct{ user string }

func (w peopleForget) Put(tx *store.Tx) error {
	return runSteps(
		func() error { _, err := tx.Exec("DELETE FROM device_log WHERE user=?", w.user); return err },
		func() error { _, err := tx.Exec("DELETE FROM push_sub WHERE user=?", w.user); return err },
	)
}

// peopleCode is code new, off and show (people.md 2.6), by an admin. The
// code lives in the setting invites; the result carries it beside the
// receipt, which records only that the command succeeded.
func peopleCode(s *State, c Command) (Result, *Refusal) {
	if !s.Admin(c.Who) {
		return Result{}, &Refusal{"forbidden", "only an admin handles the invitation code"}
	}
	var p proto.Code
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	switch p.Op {
	case "new":
		return peopleCodeNew(s, c, p.Hours)
	case "off":
		return Result{Writes: []Write{peopleCodeEnd(s, c)}, CodeChanged: true}, nil
	}
	return peopleCodeShown(c.Code), nil
}

// peopleCodeNew replaces the group's code with a new secret that ends hours
// from now.
func peopleCodeNew(s *State, c Command, hours *int) (Result, *Refusal) {
	if hours == nil || *hours < 1 || *hours > 168 {
		return Result{}, &Refusal{"bad_request", "hours is an integer from 1 to 168"}
	}
	code := store.Invite{Secret: string(identity.NewSecret()), By: c.Who.Human, Expires: c.Now + int64(*hours)*3_600_000}
	res := peopleCodeShown(code)
	res.Writes, res.CodeChanged = []Write{peopleCodeWrite{s.ID, code, c.Now}}, true
	return res, nil
}

func peopleCodeShown(code store.Invite) Result {
	if code.Secret == "" {
		return Result{}
	}
	return Result{Code: identity.Secret(code.Secret).String(), Expires: code.Expires}
}

// peopleCodeEnd ends the group's code, if one is open.
func peopleCodeEnd(s *State, c Command) Write { return peopleCodeWrite{s.ID, store.Invite{}, c.Now} }

// peopleCodeWrite stores the code of a group, or ends it with the zero
// Invite (storage.md section 2, invites).
type peopleCodeWrite struct {
	group string
	code  store.Invite
	now   int64
}

func (w peopleCodeWrite) Put(tx *store.Tx) error { return tx.SetInvite(w.group, w.code, w.now) }
