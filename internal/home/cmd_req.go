package home

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Requirement commands: req set changes a requirement's title or wake-up cap,
// and req archive moves a finished requirement to stage archived while copying
// kept board entries into context notes (planning/contracts/board.md sections
// 2.2, 4.1, 7.6 and 12).

func init() {
	Commands.Add("req/set", rcmdSet)
	Commands.Add("req/archive", rcmdArchive)
}

const rcmdTitleLimit = 120

// rcmdSet updates a requirement's title, wake-up reminder cap, or both,
// clearing over when the cap is set to 0 or strictly above wake-ups spent.
func rcmdSet(s *State, c Command) (Result, *Refusal) {
	var p proto.ReqSet
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if refusal := rcmdSetValid(p); refusal != nil {
		return Result{}, refusal
	}
	req, refusal := s.rcmdLookup(string(p.ID))
	if refusal != nil {
		return Result{}, refusal
	}
	if !s.rcmdMaySet(c.Who, req.Requester) {
		return Result{}, &Refusal{"forbidden", "only the requester or an admin changes a requirement"}
	}
	if refusal := s.rcmdEditable(req); refusal != nil {
		return Result{}, refusal
	}
	return Result{Rows: []Row{RowOf(rcmdApplySet(req, p))}}, nil
}

func rcmdSetValid(p proto.ReqSet) *Refusal {
	if p.Title == nil && p.Cap == nil {
		return &Refusal{"bad_request", "req set requires title or cap"}
	}
	if !rcmdTitleOK(p.Title) {
		return &Refusal{"bad_request", "requirement title must be one line of 1 to 120 characters"}
	}
	if !rcmdCapOK(p.Cap) {
		return &Refusal{"bad_request", "requirement cap must not be negative"}
	}
	return nil
}

func rcmdTitleOK(title *string) bool {
	if title == nil {
		return true
	}
	n := utf8.RuneCountInString(*title)
	return 1 <= n && n <= rcmdTitleLimit && !strings.ContainsAny(*title, "\r\n")
}

func rcmdCapOK(cap *int) bool {
	return cap == nil || *cap >= 0
}

func (s *State) rcmdLookup(id string) (proto.ReqRow, *Refusal) {
	req, ok := s.Reqs[id]
	if !ok {
		return proto.ReqRow{}, &Refusal{"not_found", "the group has no such requirement"}
	}
	return req, nil
}

func (s *State) rcmdMaySet(w Who, requester string) bool {
	return w.AI == "" && (w.Human == requester || s.Admin(w))
}

func (s *State) rcmdEditable(req proto.ReqRow) *Refusal {
	if req.Stage == reqArchived || req.ID == s.ID {
		return &Refusal{"conflict", "an archived or standing requirement cannot be changed"}
	}
	return nil
}

func rcmdApplySet(req proto.ReqRow, p proto.ReqSet) proto.ReqRow {
	grpSetOpt(&req.Title, p.Title)
	if p.Cap != nil {
		req.Cap = *p.Cap
		if *p.Cap == 0 || *p.Cap > rcostSpent(req) {
			req.Over = false
		}
	}
	return req
}

// rcmdArchive sets a requirement's stage to archived and writes each kept
// entry as a context note prefixed by the requirement label.
func rcmdArchive(s *State, c Command) (Result, *Refusal) {
	var p proto.ReqArchive
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	req, refusal := s.rcmdLookup(string(p.ID))
	if refusal != nil {
		return Result{}, refusal
	}
	if !s.rcmdMayArchive(c.Who, req.Requester) {
		return Result{}, &Refusal{"forbidden", "only the secretary, the requester or an admin archives a requirement"}
	}
	if refusal := s.rcmdArchiveReady(c, req); refusal != nil {
		return Result{}, refusal
	}
	notes, refusal := s.rcmdKeepNotes(c, req, p.Keep)
	if refusal != nil {
		return Result{}, refusal
	}
	at := c.Now
	req.Stage, req.Archived = reqArchived, &at
	return Result{Rows: append([]Row{RowOf(req)}, notes...)}, nil
}

func (s *State) rcmdMayArchive(w Who, requester string) bool {
	return s.Secretary(w) || s.rcmdMaySet(w, requester)
}

func (s *State) rcmdArchiveReady(c Command, req proto.ReqRow) *Refusal {
	if refusal := s.rcmdEditable(req); refusal != nil {
		return refusal
	}
	if rcmdPendingMeeting(c.Disk, req.Cards) {
		return &Refusal{"conflict", "the requirement has a pending meeting card"}
	}
	return s.rcmdArchiveTasksOK(c.Who, req.ID)
}

func rcmdPendingMeeting(d Disk, cards []string) bool {
	for _, id := range cards {
		if m, _ := d.Msg(id); m.Kind == cfmMeeting && briefStatus(m) == cardStatusPending {
			return true
		}
	}
	return false
}

func (s *State) rcmdArchiveTasksOK(w Who, reqID string) *Refusal {
	doneParts, accepted := 0, false
	for _, task := range s.Tasks {
		if task.Req != reqID {
			continue
		}
		if !cftFinal(task.State) {
			return &Refusal{"conflict", "the requirement has an unfinished task"}
		}
		doneParts, accepted = rcmdCountDone(task, doneParts, accepted)
	}
	if rcmdNeedsAccept(s.Secretary(w), doneParts, accepted) {
		return &Refusal{"conflict", "a requirement with two or more done tasks needs whole acceptance before the secretary archives it"}
	}
	return nil
}

func rcmdCountDone(task proto.TaskRow, parts int, accepted bool) (int, bool) {
	if task.State != taskDone {
		return parts, accepted
	}
	if task.Accept {
		return parts, true
	}
	return parts + 1, accepted
}

func rcmdNeedsAccept(secretary bool, doneParts int, accepted bool) bool {
	return secretary && doneParts >= 2 && !accepted
}

func (s *State) rcmdKeepNotes(c Command, req proto.ReqRow, keep []proto.ID) ([]Row, *Refusal) {
	seen := rcmdNoteTexts(c.Disk)
	var notes []Row
	prefix := reqLabel(req) + ": "
	for i, raw := range keep {
		entry, ok := s.Board[string(raw)]
		if !ok || entry.Req != req.ID {
			return nil, &Refusal{"not_found", "keep names no entry of the requirement"}
		}
		if text := prefix + entry.Text; !seen[text] {
			seen[text] = true
			notes = append(notes, RowOf(rcmdNote(s, c, i, text)))
		}
	}
	return notes, nil
}

func rcmdNoteTexts(d Disk) map[string]bool {
	seen := map[string]bool{}
	for _, n := range d.TypedNotes("") {
		seen[n.Text] = true
	}
	return seen
}

func rcmdNote(s *State, c Command, i int, text string) proto.NoteRow {
	return proto.NoteRow{
		RowHeader: proto.RowHeader{Type: noteRowType, ID: rcmdNoteID(c.Nonce, i)},
		Group:     s.ID,
		Text:      text,
		By:        c.Who.Member(),
		Timestamp: c.Timestamp,
	}
}

func rcmdNoteID(nonce proto.ID, i int) string {
	return revDerivedID("SoloDawn req note "+strconv.Itoa(i)+" ", nonce)
}
