package home

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Group creation, settings, and deletion: group create, group set, and group
// delete (planning/contracts/commands.md section 1.1; planning/contracts/rows.md
// sections 1 and 2). group pause and resume live in cmd_pause.go. The group
// row's reqs, the last requirement number given out, is written by reqNew
// and kept by group set.

func init() {
	Commands.Add("group/create", grpCreate)
	Commands.Add("group/set", grpSet)
	Commands.Add("group/delete", grpDelete)
}

const (
	grpPass           = 90
	grpPassFoundation = 70
)

var grpLimits = proto.Limits{
	Rounds: 10, WakesPerHour: 20, TurnMinutes: 60, Failures: 3, ReviewRounds: 5,
	AskDepth: 4, AskWaitS: 45, ApprovalWaitS: 600, IdleNoticeMinutes: 30,
}

// grpCreate makes this node the home of a new group whose id is both g and n,
// writes the group row and the owner's member and device rows, and asks for a
// groups push to connected peers. People and AIs are added by later commands.
func grpCreate(s *State, c Command) (Result, *Refusal) {
	if !s.grpMayCreate(c.Who) {
		return Result{}, &Refusal{"forbidden", "only a device of this node's owner creates a group"}
	}
	var p proto.GroupCreate
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if refusal := grpCreateValid(p); refusal != nil {
		return Result{}, refusal
	}
	if s.Group.ID != "" {
		return Result{}, &Refusal{"conflict", "the group already exists"}
	}
	return grpFounded(s, c, p), nil
}

func (s *State) grpMayCreate(w Who) bool {
	return w.AI == "" && w.User == s.Owner
}

func grpCreateValid(p proto.GroupCreate) *Refusal {
	if p.Group != p.Nonce {
		return &Refusal{"bad_request", "group create names a group other than its nonce"}
	}
	if p.Name == "" || p.MemberName == "" {
		return &Refusal{"bad_request", "group create requires name and member_name"}
	}
	return nil
}

func grpFounded(s *State, c Command, p proto.GroupCreate) Result {
	group := proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: s.ID}, Name: p.Name, Home: s.Home,
		Pass: grpPass, PassFoundation: grpPassFoundation, Limits: grpLimits, Created: c.Now,
	}
	owner := proto.HumanMemberRow{
		MemberRow: proto.MemberRow{
			RowHeader: proto.RowHeader{Type: "member", ID: grpOwnerID(c.Nonce)},
			Group:     s.ID, Kind: "human", User: c.Who.User, Name: p.MemberName, LastSeen: c.Now,
		},
		Role: "owner", Online: true,
	}
	return Result{Rows: append([]Row{RowOf(group), RowOf(owner)}, devOwner(s)...), GroupsChanged: true}
}

// grpOwnerID derives the owner's member id from the nonce of group create, so
// the function stays pure and nobody knows the id before the command arrives.
func grpOwnerID(nonce proto.ID) string {
	h := sha256.Sum256([]byte("SoloDawn group owner " + string(nonce)))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

// grpSet updates the settings of a group. Naming a secretary clears any
// previous secretary's member flag and refuses an AI with an unfinished task.
// repo says where the group's shared repository is, and "" that it has none
// (planning/contracts/board.md section 10).
func grpSet(s *State, c Command) (Result, *Refusal) {
	if !s.Admin(c.Who) {
		return Result{}, &Refusal{"forbidden", "only an admin changes the group"}
	}
	var p proto.GroupSet
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if refusal := grpSetValid(p); refusal != nil {
		return Result{}, refusal
	}
	return s.grpApplySet(p)
}

func grpSetValid(p proto.GroupSet) *Refusal {
	present := [7]bool{p.Name != nil, p.Pass != nil, p.PassFoundation != nil, p.Limits != nil, p.Secretary != "", p.Repo != nil, p.SecretaryEffort != nil}
	if present == [7]bool{} {
		return &Refusal{"bad_request", "group set carries no field to change"}
	}
	if fault := grpSetFault(p); fault != "" {
		return &Refusal{"bad_request", fault}
	}
	return nil
}

// grpSetFault returns what is wrong with a field of a group set, or "".
func grpSetFault(p proto.GroupSet) string {
	switch {
	case p.Name != nil && *p.Name == "":
		return "group name must not be empty"
	case p.Repo != nil && !grpRepoFits(*p.Repo):
		return "repo must be one line of at most 300 characters"
	case !boundedMemberText(p.SecretaryEffort, 32):
		return "secretary_effort allows up to 32 code points without control characters"
	}
	return ""
}

func grpRepoFits(repo string) bool {
	return utf8.RuneCountInString(repo) <= 300 && !strings.ContainsAny(repo, "\r\n")
}

func (s *State) grpApplySet(p proto.GroupSet) (Result, *Refusal) {
	group := grpUpdated(s.Group, p)
	var extra []Row
	if p.Secretary != "" {
		var refusal *Refusal
		extra, refusal = s.grpSecretary(string(p.Secretary))
		if refusal != nil {
			return Result{}, refusal
		}
		group.Secretary = string(p.Secretary)
	}
	rows := append([]Row{RowOf(group)}, extra...)
	return Result{Rows: rows, GroupsChanged: group.Name != s.Group.Name}, nil
}

func grpUpdated(group proto.GroupRow, p proto.GroupSet) proto.GroupRow {
	grpSetOpt(&group.Name, p.Name)
	grpSetOpt(&group.Pass, p.Pass)
	grpSetOpt(&group.PassFoundation, p.PassFoundation)
	grpSetOpt(&group.Limits, p.Limits)
	grpSetOpt(&group.Repo, p.Repo)
	grpSetOpt(&group.SecretaryEffort, p.SecretaryEffort)
	return group
}

func grpSetOpt[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

func (s *State) grpSecretary(id string) ([]Row, *Refusal) {
	next, ok := s.AIs[id]
	if !ok || s.memBusy(id) {
		return nil, &Refusal{"conflict", "secretary must name an AI member with no unfinished task"}
	}
	rows := s.memDemote(id)
	if !next.Secretary {
		next.Secretary = true
		rows = append(rows, RowOf(next))
	}
	return rows, nil
}

// grpDelete permanently removes a group and all its data on this home,
// recording every human member's user id under setting 'deleted'
// (planning/contracts/commands.md section 1.1).
func grpDelete(s *State, c Command) (Result, *Refusal) {
	if c.Who.AI != "" || s.People[c.Who.Human].Role != "owner" {
		return Result{}, &Refusal{"forbidden", "only the group's owner deletes the group"}
	}
	people := make([]string, 0, len(s.People))
	for _, member := range s.People {
		people = append(people, member.User)
	}
	slices.Sort(people)
	people = slices.Compact(people)
	return Result{
		Writes:        []Write{grpDeleteWrite{group: s.ID, owner: s.Owner, people: people}},
		DeletedPeople: people,
		CodeChanged:   true,
		GroupsChanged: true,
	}, nil
}

type grpDeleteWrite struct {
	group, owner string
	people       []string
}

func (w grpDeleteWrite) Put(tx *store.Tx) error {
	return tx.DeleteGroup(w.group, w.owner, w.people)
}
