package home

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// A brief in a requirement of the group board
// (planning/contracts/board.md 4.2, 6.5, 7.1 and 7.4, and section 10): what
// req, agreements, after and accept add to the checks of a brief, and what a
// confirmed brief writes for them beside its tasks. cmd_brief.go holds the
// brief itself and calls what is here.

// breqNoBrief are the stages at which a section takes no brief: before the
// meeting of a requirement has ended, once it is archived, and General,
// which is no requirement.
var breqNoBrief = []string{reqOffered, reqMeeting, reqArchived, reqOpen}

// breqShape returns what is wrong with what the body of a brief says of a
// requirement by itself, or "".
func breqShape(b proto.BriefBody) string {
	for i, entry := range b.Tasks {
		if bool(entry.Accept) && !breqLast(b, i) {
			return "accept is on the last task of a brief with req, which has neither depends nor after"
		}
	}
	return breqAgreementsShape(b)
}

// breqAgreementsShape returns what is wrong with the agreements of a brief
// by themselves, or "".
func breqAgreementsShape(b proto.BriefBody) string {
	if b.Req == "" && len(b.Agreements) > 0 {
		return "a brief without req has no agreements"
	}
	for i, a := range b.Agreements {
		if !breqFormed(a) {
			return fmt.Sprintf("agreement %d of the brief is neither an entry by itself nor a text of at most %d bytes and %d lines with at most %d members in to, each once", i, bputLongLimit, bputLineLimit, bputListLimit)
		}
	}
	return ""
}

// breqLast says whether entry i may be the acceptance task of its brief: the
// brief has a requirement, and the entry is its last and names no task to
// wait for.
func breqLast(b proto.BriefBody, i int) bool {
	return b.Req != "" && i == len(b.Tasks)-1 && len(b.Tasks[i].Depends) == 0 && len(b.Tasks[i].After) == 0
}

// breqFormed says whether an agreement of a brief has one of its two forms:
// an entry and nothing else, or a text and the list of whom it binds, both
// as board put takes them for an agreement.
func breqFormed(a proto.BriefAgreement) bool {
	if a.Entry != "" {
		return a.Text == "" && a.To == nil
	}
	return a.To != nil && bputListFits("to", *a.To) == nil && bputTextFits(proto.BoardRow{Kind: boardAgreement, Text: a.Text}) == nil
}

// breqMembers is what a brief must be in the group as it is now for its
// requirement, the first that fails: where it is posted and again where it
// is confirmed.
func (s *State) breqMembers(b proto.BriefBody) *Refusal {
	for _, check := range []func(proto.BriefBody) *Refusal{s.breqSection, s.breqAfter, s.breqAccept, s.breqAgreed, s.breqRepo} {
		if refusal := check(b); refusal != nil {
			return refusal
		}
	}
	return nil
}

// breqSection refuses a brief whose requirement the group does not have, or
// has at a stage that takes no brief.
func (s *State) breqSection(b proto.BriefBody) *Refusal {
	req, held := s.Reqs[b.Req]
	switch {
	case b.Req == "":
		return nil
	case !held:
		return &Refusal{"not_found", "the group has no such requirement"}
	case slices.Contains(breqNoBrief, req.Stage):
		return &Refusal{"conflict", "the requirement takes no brief while it is " + req.Stage}
	}
	return nil
}

// breqAfter refuses a brief with a task that comes after one it cannot wait
// for: an acceptance task, which waits for every task of its requirement
// and so for the one that would wait for it; a task the group does not have;
// a cancelled one.
func (s *State) breqAfter(b proto.BriefBody) *Refusal {
	for _, entry := range b.Tasks {
		for _, id := range entry.After {
			task, held := s.Tasks[id]
			if task.Accept {
				return &Refusal{"bad_request", "after names an acceptance task"}
			}
			if !held || task.State == taskCancelled {
				return &Refusal{"conflict", "after names a task that does not exist or is cancelled"}
			}
		}
	}
	return nil
}

// breqAccept refuses a brief with an acceptance task for a requirement that
// has one that is not final.
func (s *State) breqAccept(b proto.BriefBody) *Refusal {
	if !b.Tasks[len(b.Tasks)-1].Accept {
		return nil
	}
	for _, task := range s.Tasks {
		if bool(task.Accept) && task.Req == b.Req && !cftFinal(task.State) {
			return &Refusal{"conflict", "the requirement has an acceptance task that is not final"}
		}
	}
	return nil
}

// breqAgreed refuses a brief with an agreement that names no entry it can
// approve, or that binds a member who is no AI.
func (s *State) breqAgreed(b proto.BriefBody) *Refusal {
	for _, a := range b.Agreements {
		if a.Entry != "" && !s.breqStands(b.Req, a.Entry) {
			return &Refusal{"conflict", "an agreement of the brief names no open agreement or decision of its requirement"}
		}
		if a.Entry == "" && !s.breqAIs(*a.To) {
			return &Refusal{"conflict", "an agreement of the brief binds a member that is no AI of the group"}
		}
	}
	return nil
}

// breqStands says whether an entry is an open agreement or decision of that
// requirement.
func (s *State) breqStands(req, id string) bool {
	entry := s.Board[id]
	return entry.Req == req && entry.Status == boardOpen && (entry.Kind == boardAgreement || entry.Kind == boardDecision)
}

// breqAIs says whether every one of those members is an AI of the group.
func (s *State) breqAIs(members []string) bool {
	return !slices.ContainsFunc(members, func(id string) bool {
		_, ai := s.AIs[id]
		return !ai
	})
}

// breqRepo is the check of the shared repository for the tasks a brief adds
// to its requirement.
func (s *State) breqRepo(b proto.BriefBody) *Refusal {
	var ais []string
	for _, entry := range b.Tasks {
		ais = append(ais, entry.Assignee, entry.Reviewer)
	}
	return s.repoOK(s.Tasks, b.Req, ais...)
}

// breqRows are the rows that a confirmed brief writes for its requirement
// beside its tasks, none for a brief without one: each agreement as an
// entry with its version, and the requirement with the brief as the newest
// of its cards.
func (s *State) breqRows(c Command, d briefDecision) []Row {
	if d.body.Req == "" {
		return nil
	}
	var rows []Row
	ok := &proto.BoardApproval{By: c.Who.Human, At: c.Now}
	for i, a := range d.body.Agreements {
		entry, version := s.breqEntry(c, d, i, a, ok)
		rows = append(rows, RowOf(entry), RowOf(version))
	}
	req := s.Reqs[d.body.Req]
	req.Cards = append(slices.Clone(req.Cards), d.card.ID)
	return append(rows, RowOf(req))
}

// breqEntry is the entry that agreement i of a confirmed brief leaves, and
// its version. An entry that the agreement names is approved as it stands,
// in the name of who confirmed. A text becomes a new agreement that the
// author of the brief wrote and who confirmed approved.
func (s *State) breqEntry(c Command, d briefDecision, i int, a proto.BriefAgreement, ok *proto.BoardApproval) (proto.BoardRow, proto.RevRow) {
	if a.Entry != "" {
		entry := s.Board[a.Entry]
		entry.OK = ok
		return boardNext(entry, c.Who.Human, c.Now)
	}
	return boardNew(proto.BoardRow{
		RowHeader: proto.RowHeader{ID: breqEntryID(c.Nonce, i)}, Group: s.ID, Req: d.body.Req, Kind: boardAgreement,
		Status: boardOpen, Text: a.Text, Refs: []string{}, To: *a.To, OK: ok,
	}, d.card.By, c.Now)
}

// breqEntryID is a random id, the first 16 bytes of a SHA-256: the id of
// the entry of agreement i of a brief follows from the nonce of the act that
// confirms it, as the ids of its tasks do.
func breqEntryID(act proto.ID, agreement int) string {
	h := sha256.Sum256(fmt.Appendf(nil, "SoloDawn brief agreement %s %d", act, agreement))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}
