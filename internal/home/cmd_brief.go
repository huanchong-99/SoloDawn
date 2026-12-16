package home

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Briefs and their confirmation: post of kind brief, and act confirm and
// revise on it (planning/contracts/commands.md 1.3 and 1.4;
// planning/contracts/messages.md 2.1 and 3.1). Confirming a brief creates its
// tasks through row 1 of the task machine.

func init() {
	Commands.Add("post/brief", briefPost)
	Commands.Add("act/confirm", briefConfirm)
	Commands.Add("act/revise", briefRevise)
}

const (
	briefKind       = "brief"
	briefPending    = "pending"
	briefConfirmed  = "confirmed"
	briefRevised    = "revise"
	briefSuperseded = "superseded"

	// briefNoteLimit is the most bytes the text of an act may have, as a JSON
	// string with its quotes (planning/contracts/messages.md section 3).
	briefNoteLimit = 1 << 10
)

// briefPost is post of kind brief: the secretary's card in the main line,
// which waits for its requester. A brief that replaces another supersedes it.
func briefPost(s *State, c Command) (Result, *Refusal) {
	if !s.Secretary(c.Who) {
		return Result{}, &Refusal{"forbidden", "only the secretary posts a brief"}
	}
	var p proto.Post[proto.BriefBody]
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	mentions, replaced, refusal := s.briefCheck(c, &p)
	if refusal != nil {
		return Result{}, refusal
	}
	if refusal := presetBriefCheck(c.Disk, p.Body.Preset); refusal != nil {
		return Result{}, refusal
	}
	return briefCard(s, c, p, mentions, replaced)
}

func (s *State) briefCheck(c Command, p *proto.Post[proto.BriefBody]) ([]string, *proto.MsgRow, *Refusal) {
	if refusal := briefStructure(*p); refusal != nil {
		return nil, nil, refusal
	}
	mentions, refusal := s.postMentions(p.Mentions)
	if refusal != nil {
		return nil, nil, refusal
	}
	reqID, replaced, refusal := briefReqForPost(c, &p.Body)
	if refusal != nil {
		return nil, nil, refusal
	}
	if refusal := s.briefMembers(p.Body, reqID); refusal != nil {
		return nil, nil, refusal
	}
	return mentions, replaced, s.briefOffers(p.Body.Tasks)
}

// briefOffers refuses a model or an effort that the assignee of its task does
// not offer.
func (s *State) briefOffers(tasks []proto.BriefTask) *Refusal {
	for i, entry := range tasks {
		if fault := offersFault(s.AIs[entry.Assignee], entry.Model, entry.Effort); fault != "" {
			return &Refusal{"conflict", fmt.Sprintf("task %d of the brief: %s", i, fault)}
		}
	}
	return nil
}

func briefReqForPost(c Command, b *proto.BriefBody) (string, *proto.MsgRow, *Refusal) {
	replaced, refusal := briefResolveReplaces(c.Disk, b)
	if refusal != nil {
		return "", nil, refusal
	}
	if b.Req != "" {
		return b.Req, replaced, nil
	}
	if replaced != nil {
		if fault := breqNewReqFault(*b); fault != "" {
			return "", nil, &Refusal{"bad_request", fault}
		}
	}
	return reqIDForBrief(c.Nonce), replaced, nil
}

// briefStructure is the group-independent shape of a brief post: a main-line
// message whose body matches messages.md 2.1, including its one-line reason
// (checked at post only so briefs pending before reason was added still confirm).
func briefStructure(p proto.Post[proto.BriefBody]) *Refusal {
	if p.Thread != nil {
		return &Refusal{"bad_request", "a brief is a message of the main line"}
	}
	if briefReasonInvalid(p.Body.Reason) {
		return &Refusal{"bad_request", "the reason of a brief must be one line of 1 to 200 code points"}
	}
	if fault := briefShape(p.Body); fault != "" {
		return &Refusal{"bad_request", fault}
	}
	return nil
}

// briefShape returns what is wrong with the body of a brief by itself, or "":
// a criterion and a task at least, dependencies on earlier entries only, and
// what breqShape says of a requirement.
func briefShape(b proto.BriefBody) string {
	if len(b.Criteria) == 0 || len(b.Tasks) == 0 {
		return "a brief has at least one criterion and one task"
	}
	if fault := briefEntries(b.Tasks); fault != "" {
		return fault
	}
	if briefLookupInvalid(b.Lookup) {
		return "the lookup of a brief has at exactly when online is true"
	}
	return breqShape(b)
}

func briefReasonInvalid(r string) bool { return r == "" || !profileSkills(r) }

func briefLookupInvalid(l *proto.BriefLookup) bool {
	return l != nil && l.Online != (l.At != 0)
}

// briefEntries returns what is wrong with the entries of a brief, or "":
// dependencies on earlier entries only, and the secretary's choice within
// the bounds of planning/contracts/messages.md 2.1.
func briefEntries(tasks []proto.BriefTask) string {
	for i, entry := range tasks {
		if !briefEarlier(entry.Depends, i) {
			return fmt.Sprintf("task %d of the brief depends on an entry that is not an earlier one, or on one twice", i)
		}
		if !briefChoiceValid(proto.TaskChoice{Model: entry.Model, Effort: entry.Effort}) || !profileSkills(entry.Why) {
			return fmt.Sprintf("task %d of the brief has a model, effort or why out of bounds", i)
		}
	}
	return ""
}

func briefChoiceInvalid(ch proto.TaskChoice) bool { return !briefChoiceValid(ch) }

// briefChoiceValid says whether a model and an effort are each absent or within
// the bounds of a member's model and effort.
func briefChoiceValid(ch proto.TaskChoice) bool {
	return boundedMemberText(&ch.Model, 100) && boundedMemberText(&ch.Effort, 32)
}

// briefEarlier says whether every dependency of the entry at own is an
// earlier entry, named once.
func briefEarlier(depends []int, own int) bool {
	for j, d := range depends {
		if d < 0 || d >= own || slices.Contains(depends[:j], d) {
			return false
		}
	}
	return true
}

func reqIDForBrief(nonce proto.ID) string { return reqID(nonce) }

func briefResolveReplaces(d Disk, b *proto.BriefBody) (*proto.MsgRow, *Refusal) {
	if b.Replaces == nil {
		return nil, nil
	}
	old, refusal := briefReplaced(d, *b.Replaces)
	if refusal != nil {
		return nil, refusal
	}
	var oldBody proto.BriefBody
	json.Unmarshal(old.Body, &oldBody)
	if b.Req == "" {
		b.Req = oldBody.Req
	} else if b.Req != oldBody.Req {
		return nil, &Refusal{"conflict", "the brief replaces a brief of another requirement"}
	}
	return &old, nil
}

// briefMembers is what a brief must be in the group as it is now: its
// requester a person when opening a requirement (or a member), at least one
// working AI besides the secretary, every assignee a working AI, and what
// breqMembers says of its requirement.
func (s *State) briefMembers(b proto.BriefBody, reqID string) *Refusal {
	if !s.briefRequesterOK(b) {
		return &Refusal{"conflict", "the requester of the brief is no member of the group"}
	}
	if s.briefWorkingCount() < 1 {
		return &Refusal{"conflict", "a group needs at least 1 working AI besides the secretary; add a working AI via Add AI"}
	}
	if !s.briefTaskMembersValid(b) {
		return &Refusal{"conflict", "an assignee of the brief is no working AI of the group"}
	}
	return s.breqMembers(b, reqID)
}

func (s *State) briefRequesterOK(b proto.BriefBody) bool {
	if b.Req == "" {
		_, person := s.People[b.Requester]
		return person
	}
	return s.briefHasMember(b.Requester)
}

func (s *State) briefHasMember(id string) bool {
	_, person := s.People[id]
	_, ai := s.AIs[id]
	return person || ai
}

func (s *State) briefWorkingCount() int {
	n := 0
	for id := range s.AIs {
		if s.briefWorking(id) {
			n++
		}
	}
	return n
}

func (s *State) briefTaskMembersValid(b proto.BriefBody) bool {
	for _, entry := range b.Tasks {
		if !s.briefWorking(entry.Assignee) {
			return false
		}
	}
	return true
}

// briefWorking says whether a member is an AI of the group other than its secretary.
func (s *State) briefWorking(member string) bool {
	_, ok := s.AIs[member]
	return ok && member != s.Group.Secretary
}

// briefCard writes the brief, pending, opens or updates its requirement, and
// supersedes any pending or sent-back brief of that requirement.
func briefCard(s *State, c Command, p proto.Post[proto.BriefBody], mentions []string, replaced *proto.MsgRow) (Result, *Refusal) {
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	if p.Body.Req == "" {
		req, grp := reqNew(s, c, p.Body.Title, p.Body.Requester, string(c.Nonce))
		req.Stage = reqPlanning
		p.Body.Req = req.ID
		rows := []Row{RowOf(briefNewMsg(s, c, p, mentions)), RowOf(req), RowOf(grp)}
		if replaced != nil {
			rows = append(rows, RowOf(*replaced))
		}
		return Result{Rows: rows}, nil
	}
	req := s.Reqs[p.Body.Req]
	extra := briefSupersedePending(c.Disk, req.Cards, replaced)
	req.Cards = append(slices.Clone(req.Cards), string(c.Nonce))
	return Result{Rows: append([]Row{RowOf(briefNewMsg(s, c, p, mentions)), RowOf(req)}, extra...)}, nil
}

func briefNewMsg(s *State, c Command, p proto.Post[proto.BriefBody], mentions []string) proto.MsgRow {
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: string(c.Nonce)}, Group: s.ID, By: c.Who.Member(), Kind: briefKind,
		Timestamp: c.Timestamp, Text: p.Text, Mentions: mentions, Re: (*string)(p.Re), Body: briefJSON(p.Body),
		State: &proto.CardState{Status: briefPending}, Env: &c.Env,
	}
}

func briefSupersedePending(d Disk, cards []string, replaced *proto.MsgRow) []Row {
	var extra []Row
	if replaced != nil {
		extra = append(extra, RowOf(*replaced))
	}
	for _, id := range cards {
		if replaced != nil && id == replaced.ID {
			continue
		}
		if m, ok := briefSupersededRow(d, id); ok {
			extra = append(extra, RowOf(m))
		}
	}
	return extra
}

func briefSupersededRow(d Disk, id string) (proto.MsgRow, bool) {
	m, ok := d.Msg(id)
	st := briefStatus(m)
	if !ok || m.Kind != briefKind || (st != briefPending && st != briefRevised) {
		return proto.MsgRow{}, false
	}
	state := *m.State
	state.Status = briefSuperseded
	m.State = &state
	return m, true
}

// briefReplaced is the brief that a new one replaces, superseded: it keeps
// what its state held. Only a brief that is pending or sent back is replaced.
func briefReplaced(d Disk, id string) (proto.MsgRow, *Refusal) {
	old, ok := d.Msg(id)
	status := briefStatus(old)
	if !ok || old.Kind != briefKind || (status != briefPending && status != briefRevised) {
		return old, &Refusal{"conflict", "the brief replaces no brief that is pending or sent back"}
	}
	state := *old.State
	state.Status = briefSuperseded
	old.State = &state
	return old, nil
}

// briefStatus is the status of a card, or "" for a message that is no card.
func briefStatus(m proto.MsgRow) string {
	if m.State == nil {
		return ""
	}
	return m.State.Status
}

// briefDecision is an act on a brief that passed the checks both actions make.
type briefDecision struct {
	act     proto.Act
	card    proto.MsgRow
	body    proto.BriefBody
	choices []proto.TaskChoice // what each task row gets, by entry
}

// briefOpen reads an act on a brief: its payload, whose arg and text args
// judges, the pending brief it names, and whether the signer may decide it.
func briefOpen(s *State, c Command, args func(Command) bool) (briefDecision, *Refusal) {
	var d briefDecision
	if refusal := c.Decode(&d.act); refusal != nil {
		return d, refusal
	}
	if !args(c) {
		return d, &Refusal{"bad_request", "this action on a brief has no arg, and its text is none or a short one"}
	}
	return briefFind(s, c, d)
}

// briefFind finds the brief of an act, and checks the signer and the status.
func briefFind(s *State, c Command, d briefDecision) (briefDecision, *Refusal) {
	card, ok := c.Disk.Msg(string(d.act.Msg))
	if !ok {
		return d, &Refusal{"not_found", "the act names no message"}
	}
	if card.Kind != briefKind {
		return d, &Refusal{"bad_request", "confirm and revise are actions on a brief"}
	}
	d.card = card
	json.Unmarshal(card.Body, &d.body) // the body was checked when the brief was posted, and never changes
	if !s.briefMay(c.Who, d.body.Requester) {
		return d, &Refusal{"forbidden", "only the requester of the brief, or an admin, decides it"}
	}
	if briefStatus(card) != briefPending {
		return d, &Refusal{"conflict", "the brief is no longer pending"}
	}
	return d, nil
}

// briefMay says whether a principal may decide a brief: a person who is its
// requester or an admin, and never an AI.
func (s *State) briefMay(w Who, requester string) bool {
	return w.AI == "" && (w.Human == requester || s.Admin(w))
}

// briefBare says whether an act has neither arg nor text, as approve has.
func briefBare(c Command) bool { return briefAbsent(c, "arg") && briefAbsent(c, "text") }

// briefChosen says whether an act has no text, as the confirm of a brief
// has, and an arg or none.
func briefChosen(c Command) bool {
	_, ok := c.field("arg")
	return ok && briefAbsent(c, "text")
}

// briefNoted says whether an act has no arg and at most a short text, as revise has.
func briefNoted(c Command) bool {
	text, ok := c.field("text")
	return briefAbsent(c, "arg") && ok && len(briefJSON(text)) <= briefNoteLimit
}

// briefAbsent says whether a payload leaves a field out.
func briefAbsent(c Command, name string) bool {
	v, ok := c.field(name)
	return ok && v == ""
}

// briefConfirm is act confirm: the checks of the post are made again, the
// brief becomes confirmed, and each entry becomes a task by row 1 of the task
// machine, with a task message and the choice of the person or of the
// secretary.
func briefConfirm(s *State, c Command) (Result, *Refusal) {
	d, refusal := briefOpen(s, c, briefChosen)
	if refusal != nil {
		return Result{}, refusal
	}
	if d.choices, refusal = briefChoices(d); refusal != nil {
		return Result{}, refusal
	}
	if refusal := s.briefStill(d.body); refusal != nil {
		return Result{}, refusal
	}
	return s.briefTasks(c, d)
}

// briefChoices is what the task rows get: the arg of the confirm whole, one
// object per entry, or without it the entries of the brief
// (planning/contracts/commands.md 1.4).
func briefChoices(d briefDecision) ([]proto.TaskChoice, *Refusal) {
	if d.act.Arg == "" {
		choices := make([]proto.TaskChoice, len(d.body.Tasks))
		for i, entry := range d.body.Tasks {
			choices[i] = proto.TaskChoice{Model: entry.Model, Effort: entry.Effort}
		}
		return choices, nil
	}
	var choices []proto.TaskChoice
	if proto.Decode([]byte(d.act.Arg), &choices) != nil || len(choices) != len(d.body.Tasks) || slices.ContainsFunc(choices, briefChoiceInvalid) {
		return nil, &Refusal{"bad_request", "the arg of a confirm is a list of one model and effort per task of the brief"}
	}
	return choices, nil
}

// briefStill makes the checks of the post again (except reason, which is
// checked at post only), answering conflict if one fails. The brief that it
// replaces is already superseded since its post.
func (s *State) briefStill(b proto.BriefBody) *Refusal {
	if fault := briefShape(b); fault != "" {
		return &Refusal{"conflict", fault}
	}
	return s.briefMembers(b, b.Req)
}

// briefTasks writes the confirmed brief, its tasks and what breqRows adds
// for its requirement, and queues the items of the tasks.
func (s *State) briefTasks(c Command, d briefDecision) (Result, *Refusal) {
	ids, refusal := briefTaskIDs(s, c, len(d.body.Tasks))
	if refusal != nil {
		return Result{}, refusal
	}
	res := Result{Rows: []Row{RowOf(briefDecided(d.card, c, briefConfirmed, nil))}}
	tasks := maps.Clone(s.Tasks)
	for i := range d.body.Tasks {
		task, items := s.briefCreate(c, d, ids, i, tasks)
		tasks[task.ID] = task
		res.Rows, res.Items = append(res.Rows, RowOf(task), RowOf(briefTaskMsg(s, c, task.ID))), append(res.Items, items...)
	}
	res.Rows, res.Items = append(res.Rows, s.breqRows(c, d)...), append(res.Items, s.briefTold(d.card.ID)...)
	return res, nil
}

// briefTaskIDs gives the tasks of a confirmed brief their ids, which are also
// the ids of their task messages. An id follows from the nonce of the act
// and the entry, so that a function without randomness makes it, and nobody
// knows it before the act arrives.
func briefTaskIDs(s *State, c Command, n int) ([]string, *Refusal) {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = briefTaskID(c.Nonce, i)
		_, task := s.Tasks[ids[i]]
		_, msg := c.Disk.Msg(ids[i])
		if task || msg {
			return nil, &Refusal{"conflict", "the id of a task of the brief is taken"}
		}
	}
	return ids, nil
}

// briefTaskID is a random id, the first 16 bytes of a SHA-256.
func briefTaskID(act proto.ID, entry int) string {
	h := sha256.Sum256(fmt.Appendf(nil, "SoloDawn brief task %s %d", act, entry))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

// briefCreate makes the task of entry i through row 1 of the task machine,
// judged against tasks: the group's, with the entries before it. It depends
// on the entries the brief names, each created now and so not done, and on
// the tasks of after. A task with a dependency that is not done is queued,
// and so is one whose folder is busy. Row 1 takes every new task, so it
// refuses none.
func (s *State) briefCreate(c Command, d briefDecision, ids []string, i int, tasks map[string]proto.TaskRow) (proto.TaskRow, []Item) {
	entry := d.body.Tasks[i]
	depends := make([]string, len(entry.Depends))
	for j, k := range entry.Depends {
		depends[j] = ids[k]
	}
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: ids[i]}, Group: s.ID, Num: s.Num + i + 1, Title: entry.Title,
		Origin: briefKind, Brief: d.card.ID, Assignee: entry.Assignee,
		Depends: append(depends, entry.After...), Created: c.Now,
		Stats: proto.TaskStats{Started: c.Now}, Req: d.body.Req,
		Model: d.choices[i].Model, Effort: d.choices[i].Effort,
	}
	// Row 1 takes a person and an admin alike; briefMay let only a person confirm.
	ev := Event{Kind: OnConfirm, By: ByPerson, Now: c.Now, Blocked: tskBlocked(tasks, task.Depends), Busy: s.tskBusy(tasks, ids[i], entry.Assignee)}
	task, fx, _ := Step(task, ev)
	return task, briefItems(fx.Items, task.ID)
}

// briefItems completes the items of row 1: each is about the task and names its
// task message.
func briefItems(items []TaskItem, task string) []Item {
	out := make([]Item, len(items))
	for i, it := range items {
		out[i] = Item{AI: it.AI, Why: it.Why, Task: task, Msg: task}
	}
	return out
}

// briefTaskMsg is the task message of a task the home created, in the main line.
func briefTaskMsg(s *State, c Command, task string) proto.MsgRow {
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: task}, Group: s.ID, By: "system", Kind: "task",
		Timestamp: c.Now, Mentions: []string{}, Body: briefJSON(proto.TaskBody{Task: task}),
	}
}

// briefRevise is act revise: the brief goes back to the secretary, with the
// person's note when they wrote one.
func briefRevise(s *State, c Command) (Result, *Refusal) {
	d, refusal := briefOpen(s, c, briefNoted)
	if refusal != nil {
		return Result{}, refusal
	}
	var note *string
	if d.act.Text != "" {
		note = &d.act.Text
	}
	return Result{Rows: []Row{RowOf(briefDecided(d.card, c, briefRevised, note))}, Items: s.briefTold(d.card.ID)}, nil
}

// briefDecided is the brief as an act left it: who decided it, when, and the
// signed act.
func briefDecided(card proto.MsgRow, c Command, status string, note *string) proto.MsgRow {
	by, at, act := c.Who.Human, c.Now, c.Env
	card.State = &proto.CardState{Status: status, By: &by, At: &at, Note: note, Act: &act}
	return card
}

// briefTold is the confirmed item that tells the secretary what became of
// its brief. A group without a secretary has nobody to tell.
func (s *State) briefTold(brief string) []Item {
	if s.Group.Secretary == "" {
		return nil
	}
	return []Item{{AI: s.Group.Secretary, Why: "confirmed", Msg: brief}}
}

// briefJSON encodes a value as a row holds it: without HTML escaping, as a
// browser writes it.
func briefJSON(v any) json.RawMessage {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v) // a type of internal/proto and a text encode
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
