package home

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The commands of the written entries of the group board
// (planning/contracts/board.md 4.1 and 5.1 to 5.3): board put, which creates
// an entry or writes a new version of it, and board ok and board veto, the
// word of a person on one. Each writes the entry as it stands and that
// version by itself. What follows from a write (who is woken, who gets a
// part that became free, the rounds of a task) is the finisher board, in
// board_wake.go.

func init() {
	Commands.Add("board/put", bputPut)
	Commands.Add("board/ok", bputOK)
	Commands.Add("board/veto", bputVeto)
}

// The limits of an entry and of a section (planning/contracts/board.md
// section 13).
const (
	bputTextLimit = 600  // bytes of a text
	bputLongLimit = 1200 // bytes of the text of an agreement or a decision
	bputLineLimit = 6    // lines of a text
	bputListLimit = 8    // members of refs, and of to
	bputWhatLimit = 200  // bytes of what a claim claims
	bputVetoLimit = 300  // bytes of the reason of a veto
	bputOpenLimit = 200  // entries of a requirement that are not closed
	bputFullLimit = 1000 // entries of a requirement in all
)

var bputKinds = []string{boardClaim, boardAgreement, boardBlocked, boardQuestion, boardDecision}

// bputApproved reports whether a kind is one a person approves: an
// agreement or a decision.
func bputApproved(kind string) bool { return kind == boardAgreement || kind == boardDecision }

// bputPart is what a claim claims as claims are compared: as written, after
// trimming.
func bputPart(e proto.BoardRow) string { return strings.TrimSpace(e.What) }

// bputFirst is the first refusal of a list of checks, which are made in the
// order of the contract.
func bputFirst(refusals ...*Refusal) *Refusal {
	for _, refusal := range refusals {
		if refusal != nil {
			return refusal
		}
	}
	return nil
}

// bputOver refuses a size above its limit, and names both.
func bputOver(what string, size, limit int) *Refusal {
	if size <= limit {
		return nil
	}
	return &Refusal{"bad_request", fmt.Sprintf("%s: %d, above the limit of %d", what, size, limit)}
}

// bputWritten is the result of a command that writes one version of an entry.
func bputWritten(entry proto.BoardRow, version proto.RevRow) Result {
	return Result{Rows: []Row{RowOf(entry), RowOf(version)}}
}

// bputPut is board put: a new entry under an id that no entry has, else a
// new version of the entry with that id.
func bputPut(s *State, c Command) (Result, *Refusal) {
	var p proto.BoardPut
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	sent := proto.BoardRow{
		RowHeader: proto.RowHeader{ID: string(p.ID)}, Group: s.ID, Req: string(p.Req), Kind: p.Kind, Status: p.Status,
		Text: p.Text, Refs: bputIDs(p.Refs), To: bputIDs(p.To), Task: string(p.Task), What: p.What,
	}
	if held, exists := s.Board[sent.ID]; exists {
		return s.bputChange(c, held, sent, string(p.Card))
	}
	return s.bputCreate(c, sent, string(p.Card))
}

// bputIDs is a list of ids as a row holds it, never nil.
func bputIDs(ids []proto.ID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

// bputCreate writes a new entry, after the eight checks of 5.1 in their
// order. General gets its row with the first entry written into it. A claim
// on a part that another member holds waits behind that claim.
func (s *State) bputCreate(c Command, e proto.BoardRow, card string) (Result, *Refusal) {
	writer := c.Who.Member()
	ok, refused := s.bputApproval(c, e, card)
	if refusal := bputFirst(
		bputForm(e, boardOpen), s.bputSection(e.Req), bputByKind(e), s.bputNamed(e.Refs, e.To),
		s.bputOfTask(e.Task, writer), s.bputTakePart(c.Disk, e.Req, e.To), s.bputRoom(e.Req), refused,
	); refusal != nil {
		return Result{}, refusal
	}
	e.OK = ok
	var res Result
	if _, written := s.Reqs[e.Req]; !written {
		res.Rows = append(res.Rows, RowOf(reqGeneral(s, c.Now)))
	}
	entry, version := boardNew(s.bwakePlaced(e, writer), writer, c.Now)
	res.Rows = append(res.Rows, RowOf(entry), RowOf(version))
	return res, nil
}

// bputChange writes a new version of an entry, after the six checks of a
// change in their order. A put that closes leaves the entry closed; any
// other leaves its status as it is.
func (s *State) bputChange(c Command, held, sent proto.BoardRow, card string) (Result, *Refusal) {
	next := held
	next.Text, next.Refs, next.To = sent.Text, sent.Refs, sent.To
	if sent.Status == boardClosed {
		next.Status, next.Wait, next.Veto = boardClosed, "", nil
	}
	ok, refused := s.bputApproval(c, held, card)
	refs, to := bputAdded(sent.Refs, held.Refs), bputAdded(sent.To, held.To)
	if refusal := bputFirst(
		bputNotClosed(held), s.bputMay(c.Who, held, sent), bputSame(held, sent), bputNeedsCard(c.Who, held, card), refused,
		bputDiffers(held, next), bputForm(sent, boardOpen, boardClosed), bputByKind(sent), s.bputNamed(refs, to),
		s.bputTakePart(c.Disk, held.Req, to),
	); refusal != nil {
		return Result{}, refusal
	}
	next.OK = ok
	return bputWritten(boardNext(next, c.Who.Member(), c.Now)), nil
}

// bputAdded lists the members of sent that had does not hold.
func bputAdded(sent, had []string) []string {
	var added []string
	for _, member := range sent {
		if !slices.Contains(had, member) {
			added = append(added, member)
		}
	}
	return added
}

// bputForm is check 1: the kind, the status a put may have, the text, and
// the two lists.
func bputForm(e proto.BoardRow, statuses ...string) *Refusal {
	if !slices.Contains(bputKinds, e.Kind) {
		return &Refusal{"bad_request", "the kind of an entry is claim, agreement, blocked, question or decision"}
	}
	if !slices.Contains(statuses, e.Status) {
		return &Refusal{"bad_request", "the status of this put is " + strings.Join(statuses, " or ")}
	}
	return bputFirst(bputTextFits(e), bputListFits("refs", e.Refs), bputListFits("to", e.To))
}

func bputTextFits(e proto.BoardRow) *Refusal {
	if e.Text == "" {
		return &Refusal{"bad_request", "an entry has a text"}
	}
	limit := bputTextLimit
	if bputApproved(e.Kind) {
		limit = bputLongLimit
	}
	return bputFirst(bputOver("the bytes of the text", len(e.Text), limit),
		bputOver("the lines of the text", strings.Count(e.Text, "\n")+1, bputLineLimit))
}

func bputListFits(name string, list []string) *Refusal {
	if len(slices.Compact(slices.Sorted(slices.Values(list)))) != len(list) {
		return &Refusal{"bad_request", name + " names a member twice"}
	}
	return bputOver("the members of "+name, len(list), bputListLimit)
}

// bputSection is check 2: the section is General, or a requirement that is
// not archived.
func (s *State) bputSection(req string) *Refusal {
	held, ok := s.Reqs[req]
	switch {
	case req == s.ID:
		return nil
	case !ok:
		return &Refusal{"not_found", "the group has no such requirement"}
	case held.Stage == reqArchived:
		return &Refusal{"conflict", "the requirement is archived"}
	}
	return nil
}

// bputByKind is check 3: what each kind needs and what only some have.
func bputByKind(e proto.BoardRow) *Refusal {
	switch {
	case e.Kind == boardBlocked && len(e.Refs) == 0:
		return &Refusal{"bad_request", "a blocked entry names in refs what it waits for"}
	case len(e.To) > 0 && !bputNames(e.Kind):
		return &Refusal{"bad_request", "only a question, an agreement or a decision has to"}
	case (e.Kind == boardClaim) != (e.What != ""):
		return &Refusal{"bad_request", "a claim, and no other entry, says in what what it claims"}
	}
	return bputWhatFits(e.What)
}

// bputNames reports whether a kind names AIs in to.
func bputNames(kind string) bool { return kind == boardQuestion || bputApproved(kind) }

func bputWhatFits(what string) *Refusal {
	if strings.Contains(what, "\n") {
		return &Refusal{"bad_request", "what a claim claims is one line"}
	}
	return bputOver("the bytes of what", len(what), bputWhatLimit)
}

// bputNamed is check 4: refs names entries the home holds and tasks of the
// group, and to names AI members.
func (s *State) bputNamed(refs, to []string) *Refusal {
	for _, ref := range refs {
		_, entry := s.Board[ref]
		if _, task := s.Tasks[ref]; !entry && !task {
			return &Refusal{"not_found", "refs names neither an entry of the board nor a task of the group"}
		}
	}
	for _, ai := range to {
		if _, member := s.AIs[ai]; !member {
			return &Refusal{"not_found", "to names no AI of the group"}
		}
	}
	return nil
}

// bputOfTask is check 5: the task of an entry is one that its writer works
// on or reviews.
func (s *State) bputOfTask(task, writer string) *Refusal {
	if task != "" && !cftNames(s.Tasks[task], writer) {
		return &Refusal{"conflict", "task names no task that the writer is the assignee or the reviewer of"}
	}
	return nil
}

// bputTakePart is check 6: an entry names only AIs that take part in its
// requirement.
func (s *State) bputTakePart(d Disk, req string, to []string) *Refusal {
	for _, ai := range to {
		if !s.takesPart(d, req, ai) {
			return &Refusal{"conflict", "to names an AI that takes no part in the requirement: use ask to reach it"}
		}
	}
	return nil
}

// bputRoom is check 7: the section has room for one more entry.
func (s *State) bputRoom(req string) *Refusal {
	open, all := 0, 0
	for _, e := range s.Board {
		if e.Req != req {
			continue
		}
		all++
		if e.Status != boardClosed {
			open++
		}
	}
	if open >= bputOpenLimit || all >= bputFullLimit {
		return &Refusal{"limit", fmt.Sprintf("the requirement holds %d entries, %d of them not closed: at most %d and %d", all, open, bputFullLimit, bputOpenLimit)}
	}
	return nil
}

// bputApproval is the ok that a put leaves on an entry (5.3), and check 8.
// With a card it is the person who decided that card. Without one, a person
// approves the agreement or the decision they write, and no other put
// approves: an AI changes an approved entry with a card only.
func (s *State) bputApproval(c Command, e proto.BoardRow, card string) (*proto.BoardApproval, *Refusal) {
	switch {
	case card != "":
		return bputCard(c, e, card)
	case c.Who.AI == "" && bputApproved(e.Kind):
		return &proto.BoardApproval{By: c.Who.Human, At: c.Now}, nil
	}
	return nil, nil
}

// bputCard reads the card of a put: a decision card that a person decided,
// sent by an AI on an agreement or a decision.
func bputCard(c Command, e proto.BoardRow, id string) (*proto.BoardApproval, *Refusal) {
	card, _ := c.Disk.Msg(id)
	if c.Who.AI == "" || !bputApproved(e.Kind) || card.Kind != cardKindDecision || briefStatus(card) != cardStatusDecided || bputSettled(card) {
		return nil, &Refusal{"conflict", "card names no decision card that a person decided, for an agreement or a decision of an AI"}
	}
	return &proto.BoardApproval{By: *card.State.By, At: *card.State.At, Card: id}, nil
}

// bputSettled reports whether the secretary settled a decision card, so its
// state.by is an AI rather than a person (planning/contracts/board.md 5.1).
func bputSettled(card proto.MsgRow) bool {
	var body proto.DecisionBody
	json.Unmarshal(card.Body, &body)
	return bool(body.Settled)
}

// bputNotClosed is check 1 of a change, and of an ok and a veto.
func bputNotClosed(e proto.BoardRow) *Refusal {
	if e.Status == boardClosed {
		return &Refusal{"conflict", "the entry is closed"}
	}
	return nil
}

// bputMay is check 2 of a change, the table of 5.2: the author of an
// entry, the owner of the AI that wrote it and an admin change and close it;
// the secretary closes it and changes nothing else.
func (s *State) bputMay(w Who, held, sent proto.BoardRow) *Refusal {
	if w.Member() == held.By || s.bputOwns(w, held.By) || s.Admin(w) || s.bputTidies(w, held, sent) {
		return nil
	}
	return &Refusal{"forbidden", "an entry is changed by its author, by the owner of the AI that wrote it or by an admin"}
}

// bputOwns reports whether a command is by the person whose AI wrote an
// entry.
func (s *State) bputOwns(w Who, author string) bool {
	return w.AI == "" && s.AIs[author].User == w.User
}

// bputTidies reports whether a put is the secretary's that only closes.
func (s *State) bputTidies(w Who, held, sent proto.BoardRow) bool {
	return s.Secretary(w) && sent.Status == boardClosed && bputWords(held, sent)
}

// bputWords reports whether two versions say the same: text, refs and to.
func bputWords(a, b proto.BoardRow) bool {
	return a.Text == b.Text && slices.Equal(a.Refs, b.Refs) && slices.Equal(a.To, b.To)
}

// bputSame is check 3 of a change: what never changes is sent as it is.
func bputSame(held, sent proto.BoardRow) *Refusal {
	if sent.Kind != held.Kind || sent.Req != held.Req || sent.Task != held.Task || sent.What != held.What {
		return &Refusal{"bad_request", "kind, req, task and what of an entry do not change"}
	}
	return nil
}

// bputNeedsCard is check 4 of a change: what a person approved, an AI
// changes only with a card.
func bputNeedsCard(w Who, held proto.BoardRow, card string) *Refusal {
	if w.AI != "" && held.OK != nil && card == "" {
		return &Refusal{"forbidden", "a person approved this entry: bring the change to a person with request_decision"}
	}
	return nil
}

// bputDiffers is check 5 of a change.
func bputDiffers(held, next proto.BoardRow) *Refusal {
	if next.Status == held.Status && bputWords(held, next) {
		return &Refusal{"conflict", "the put changes nothing"}
	}
	return nil
}

// bputActed returns the entry that an ok or a veto names: one that is not
// closed, named by a person.
func (s *State) bputActed(c Command, id proto.ID) (proto.BoardRow, *Refusal) {
	e, held := s.Board[string(id)]
	switch {
	case c.Who.AI != "":
		return e, &Refusal{"forbidden", "only a person approves or vetoes an entry"}
	case !held:
		return e, &Refusal{"not_found", "the board has no such entry"}
	}
	return e, bputNotClosed(e)
}

// bputOK is board ok (4.1): a person approves an agreement or a decision,
// and who vetoed an entry, or an admin, lifts that veto.
func bputOK(s *State, c Command) (Result, *Refusal) {
	var p proto.BoardCommand
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	e, refusal := s.bputActed(c, p.ID)
	lifts := s.bputLifts(c.Who, e)
	if refusal = bputFirst(refusal, bputOKs(e, lifts)); refusal != nil {
		return Result{}, refusal
	}
	if bputApproved(e.Kind) {
		e.OK = &proto.BoardApproval{By: c.Who.Human, At: c.Now}
	}
	if lifts {
		e.Status, e.Veto = boardOpen, nil
		e = s.bwakePlaced(e, e.By)
	}
	return bputWritten(boardNext(e, c.Who.Human, c.Now)), nil
}

// bputLifts reports whether an ok lifts the veto of an entry: it is by who
// gave the veto, or by an admin.
func (s *State) bputLifts(w Who, e proto.BoardRow) bool {
	return e.Veto != nil && (e.Veto.By == w.Human || s.Admin(w))
}

// bputOKs refuses an ok that would do nothing: on an entry of a kind that
// is not approved, it only lifts a veto.
func bputOKs(e proto.BoardRow, lifts bool) *Refusal {
	switch {
	case bputApproved(e.Kind) || lifts:
		return nil
	case e.Status == boardVetoed:
		return &Refusal{"forbidden", "a veto is lifted by who gave it or by an admin"}
	}
	return &Refusal{"conflict", "the entry has nothing to approve and no veto to lift"}
}

// bputVeto is board veto (4.1): a person vetoes an entry that is neither
// closed nor vetoed.
func bputVeto(s *State, c Command) (Result, *Refusal) {
	var p proto.BoardVeto
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	e, refusal := s.bputActed(c, p.ID)
	if refusal = bputFirst(bputOver("the bytes of the reason", len(p.Text), bputVetoLimit), refusal); refusal != nil {
		return Result{}, refusal
	}
	if e.Status == boardVetoed {
		return Result{}, &Refusal{"conflict", "the entry is vetoed already"}
	}
	e.Status, e.Wait = boardVetoed, ""
	e.Veto = &proto.BoardVetoInfo{By: c.Who.Human, At: c.Now, Text: p.Text}
	return bputWritten(boardNext(e, c.Who.Human, c.Now)), nil
}
