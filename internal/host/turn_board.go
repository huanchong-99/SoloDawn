package host

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The board in a turn (contracts/drivers.md section 3.1, contracts/board.md
// section 9): the section of a session's first turn, the changes of every
// later turn, the secretary's digest, and the items board and meet. Every
// text is composed from the rows the host holds, through the entries of
// board_view.go.

const (
	sectionBudget       = 6144
	acceptSectionBudget = 8192
	reviewSectionBudget = 4096
	changesBudget       = 2048
	digestBudget        = 1536
	boardTextLimit      = 300
	releasedShown       = 5
	meetingRounds       = 3
	// doneLast is the cut step of a done task in an acceptance task's
	// section: after the nine steps of the cut order.
	doneLast    = 10
	meetRules   = "Read the code you need and change no file. Say what you propose, and what you object to and why, as entries on the board: an `agreement` for an interface or a rule the parts must share, a `decision` for a choice and its reason, a `question` for what is still open, with `refs` to the entry it is about. Repeat nothing that is there; change your own entry instead of writing a second one. Then call `meeting_pass`, with `ready: true` when you have nothing more to add. Call it last and end your turn."
	acceptLead  = "This task accepts the whole requirement. Bring the parts together and check all of it against every criterion and every approved agreement. The parts:"
	acceptScore = `Score the whole requirement. In each remark that faults one part, give that part's task in "task".`
)

var boardGroups = []string{boardGroupAgreements, boardGroupDecisions, boardGroupQuestions, boardGroupBlocked, boardGroupClaims, boardGroupDone}

// writtenCutSteps is the step of the cut order (drivers.md 3.1) at which a
// written entry of another member is left out, by kind, without and with ok.
var writtenCutSteps = map[string][2]int{
	"decision":  {2, 8},
	"claim":     {3, 3},
	"question":  {4, 4},
	"blocked":   {5, 5},
	"agreement": {7, 9},
}

// boardSeen is what a session was shown of one requirement: the highest seq
// of its written entries, and the line of each of its tasks.
type boardSeen struct {
	seq   int64
	lines map[string]string
}

// boardSeenPart keeps, per host and in memory, what each session has seen
// (contracts/board.md 9.1). A turn with items is noted when its items are
// recorded as delivered (commitTurnItems); any other turn when it is composed.
type boardSeenPart struct {
	mu      sync.Mutex
	seen    map[SessionKey]map[string]boardSeen
	pending map[SessionKey]map[string]boardSeen
}

func (p *boardSeenPart) get(key SessionKey, req string) (boardSeen, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.seen[key][req]
	return s, ok
}

func (p *boardSeenPart) keep(key SessionKey, noted map[string]boardSeen, later bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !later {
		p.merge(key, noted)
		return
	}
	if p.pending == nil {
		p.pending = map[SessionKey]map[string]boardSeen{}
	}
	p.pending[key] = noted
}

func (p *boardSeenPart) promote(key SessionKey) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.merge(key, p.pending[key])
	delete(p.pending, key)
}

// forget drops what a session has seen: a new session of that key starts
// with the section.
func (p *boardSeenPart) forget(key SessionKey) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.seen, key)
	delete(p.pending, key)
}

func (p *boardSeenPart) merge(key SessionKey, noted map[string]boardSeen) {
	if p.seen == nil {
		p.seen = map[SessionKey]map[string]boardSeen{}
	}
	if p.seen[key] == nil {
		p.seen[key] = map[string]boardSeen{}
	}
	maps.Copy(p.seen[key], noted)
}

func (c *turnCtx) seenOf(req string) (boardSeen, bool) {
	if s, ok := c.noted[req]; ok {
		return s, true
	}
	return Part[boardSeenPart](c.h).get(c.s.SessionKey, req)
}

func (c *turnCtx) keepSeen() {
	Part[boardSeenPart](c.h).keep(c.s.SessionKey, c.noted, c.kind == ItemsTurn)
}

// boardView is one requirement's board as one session reads it: every entry,
// closed and vetoed ones included, the session's AI and the session's task.
// What a text reads beyond an entry of board_view.go (who wrote a version,
// its number, the approval, the veto) it reads from the entry's row.
type boardView struct {
	h       *Host
	group   string
	req     proto.ReqRow
	entries []boardEntry
	self    string
	task    proto.TaskRow
}

func (c *turnCtx) viewOf(req proto.ReqRow, task proto.TaskRow) boardView {
	return boardView{h: c.h, group: c.s.Group, req: req, entries: boardEntriesAll(c.h, c.s.Group, req.ID), self: c.s.Member, task: task}
}

func (v boardView) row(e boardEntry) proto.BoardRow {
	r, _ := lookupRow[proto.BoardRow](v.h, v.group, "board", e.RawID)
	return r
}

func (v boardView) taskRow(e boardEntry) proto.TaskRow {
	r, _ := lookupTaskRow(v.h, v.group, e.RawID)
	return r
}

// approver is the member who approved a written entry, or "".
func (v boardView) approver(e boardEntry) string {
	if ok := v.row(e).OK; ok != nil {
		return ok.By
	}
	return ""
}

// noteSeen records that the session is shown the board as it is now.
func (c *turnCtx) noteSeen(v boardView) {
	seen := boardSeen{lines: map[string]string{}}
	for _, e := range v.entries {
		if e.IsTask {
			seen.lines[e.RawID] = boardTaskLine(e, v.self)
		} else {
			seen.seq = max(seen.seq, e.Seq)
		}
	}
	c.noted[v.req.ID] = seen
}

func (c *turnCtx) reqRow(id string) (proto.ReqRow, bool) {
	return lookupRow[proto.ReqRow](c.h, c.s.Group, "req", cmp.Or(id, c.s.Group))
}

func (c *turnCtx) groupRow() proto.GroupRow {
	g, _ := lookupRow[proto.GroupRow](c.h, c.s.Group, "group", c.s.Group)
	return g
}

func (v boardView) label() string {
	return reqLabel(v.req.Num)
}

func (v boardView) party(e boardEntry) string {
	return formatBoardParty(e.ByID, e.By, v.self)
}

// verb is the form of a verb after the party that does it.
func verb(party, you, other string) string {
	if party == "you" {
		return you
	}
	return other
}

var boardTextNewlines = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

// boardText is the written text of an entry on one line, cut at a character
// after boardTextLimit bytes.
func boardText(text string) string {
	text = boardTextNewlines.Replace(text)
	if len(text) <= boardTextLimit {
		return text
	}
	cut := boardTextLimit
	for !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}

var entryHeads = map[string]func(c *turnCtx, v boardView, e boardEntry) string{
	"agreement": (*turnCtx).ruleHead,
	"decision":  (*turnCtx).ruleHead,
	"question":  (*turnCtx).questionHead,
	"blocked":   (*turnCtx).blockedHead,
	"claim":     (*turnCtx).claimHead,
}

// entryBody is what a section says of a written entry after its label.
func (c *turnCtx) entryBody(v boardView, e boardEntry) string {
	return entryHeads[e.Kind](c, v, e) + ": " + boardText(e.Text)
}

func (c *turnCtx) ruleHead(v boardView, e boardEntry) string {
	by := v.approver(e)
	if by == "" {
		return fmt.Sprintf("by %s, not approved by a person", v.party(e))
	}
	if c.isOwnerMember(by) {
		return fmt.Sprintf("approved by your owner %q", c.memberName(by))
	}
	return fmt.Sprintf("approved by %q", c.memberName(by))
}

func (c *turnCtx) questionHead(v boardView, e boardEntry) string {
	party := v.party(e)
	head := party + " " + verb(party, "ask", "asks")
	asked := make([]string, len(e.ToIDs))
	for i, id := range e.ToIDs {
		asked[i] = formatBoardParty(id, e.To[i], v.self)
	}
	if len(asked) == 0 {
		return head
	}
	return head + " " + strings.Join(asked, ", ")
}

func (v boardView) authorTask(e boardEntry) string {
	if e.Task == "" {
		return v.party(e)
	}
	return v.party(e) + " (" + e.Task + ")"
}

func (c *turnCtx) blockedHead(v boardView, e boardEntry) string {
	return v.authorTask(e) + " waits for " + strings.Join(e.Refs, ", ")
}

func (c *turnCtx) claimHead(v boardView, e boardEntry) string {
	what := oneLine(e.What)
	if e.Status == "waiting" {
		return fmt.Sprintf("%s waits for %s on %s", v.authorTask(e), e.Wait, what)
	}
	return v.authorTask(e) + " " + verb(v.party(e), "have", "has") + " " + what
}

// entryLine is the line of an entry in a section.
func (c *turnCtx) entryLine(v boardView, e boardEntry) string {
	if e.IsTask {
		return "- " + boardTaskLine(e, v.self)
	}
	return "- " + e.ID + " " + c.entryBody(v, e)
}

// sectionLine is one line of a section, changes or digest, with the step of
// the cut order at which it is left out (0: never) and its age (lower is
// older, and goes first within a step).
type sectionLine struct {
	group string
	text  string
	step  int
	age   int64
	out   bool
}

func (l sectionLine) cuttable() bool {
	return !l.out && l.step > 0
}

func (l sectionLine) before(o sectionLine) bool {
	return cmp.Or(cmp.Compare(l.step, o.step), cmp.Compare(l.age, o.age)) < 0
}

func nextCut(lines []sectionLine) int {
	best := -1
	for i, l := range lines {
		if l.cuttable() && (best < 0 || l.before(lines[best])) {
			best = i
		}
	}
	return best
}

func textSize(lines []string) int {
	return len(strings.Join(lines, "\n"))
}

// fitLines leaves lines out in the cut order until what render makes of them
// fits the budget, or nothing more may be left out.
func fitLines(lines []sectionLine, budget int, render func([]sectionLine, int) []string) []string {
	for cut := 0; ; cut++ {
		text := render(lines, cut)
		i := nextCut(lines)
		if textSize(text) <= budget || i < 0 {
			return text
		}
		lines[i].out = true
	}
}

func renderSection(lines []sectionLine, cut int) []string {
	var out []string
	for _, g := range boardGroups {
		out = append(out, groupLines(lines, g)...)
	}
	if cut > 0 {
		out = append(out, fmt.Sprintf("… %d more entries: call board_read.", cut))
	}
	return out
}

func groupLines(lines []sectionLine, group string) []string {
	var out []string
	for _, l := range lines {
		if !l.out && l.group == group {
			out = append(out, l.text)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return append([]string{group + ":"}, out...)
}

func keptTexts(lines []sectionLine) []string {
	var out []string
	for _, l := range lines {
		if !l.out {
			out = append(out, l.text)
		}
	}
	return out
}

func renderChanges(lines []sectionLine, cut int) []string {
	out := keptTexts(lines)
	if cut > 0 {
		out = append(out, fmt.Sprintf("… %d earlier changes: call board_read", cut))
	}
	return out
}

func renderDigest(lines []sectionLine, cut int) []string {
	out := keptTexts(lines)
	if cut > 0 {
		out = append(out, fmt.Sprintf("… %d more", cut))
	}
	return out
}

// sectionSpec is what one kind of section shows and how it is cut.
type sectionSpec struct {
	budget   int
	doneStep int
	protect  bool
	released bool
	show     func(v boardView, e boardEntry) bool
}

func showAll(boardView, boardEntry) bool { return true }

func isRule(e boardEntry) bool {
	return e.Kind == "agreement" || e.Kind == "decision"
}

func showApprovedRules(v boardView, e boardEntry) bool {
	return e.RawID == v.task.ID || isRule(e) && v.approver(e) != ""
}

func showRules(v boardView, e boardEntry) bool {
	return e.RawID == v.task.ID || isRule(e)
}

// mine reports what a section never leaves out: the session's task and the
// tasks it depends on, the AI's own entries and the questions that name it.
func (v boardView) mine(e boardEntry) bool {
	if e.IsTask {
		return e.RawID == v.task.ID || slices.Contains(v.task.Depends, e.RawID)
	}
	return e.ByID == v.self || e.Kind == "question" && slices.Contains(e.ToIDs, v.self)
}

func (v boardView) cutStep(e boardEntry, spec sectionSpec) int {
	switch {
	case spec.protect && v.mine(e):
		return 0
	case e.Group == boardGroupDone:
		return spec.doneStep
	case e.IsTask:
		return 6
	}
	approved := 0
	if v.approver(e) != "" {
		approved = 1
	}
	return writtenCutSteps[e.Kind][approved]
}

// age orders the lines of a step: a task by its number, a written entry by
// its pos.
func age(e boardEntry) int64 {
	if e.IsTask {
		return int64(e.Num)
	}
	return e.Pos
}

// sectionLines are the groups of a section under its heading, cut to the
// budget of its kind.
func (c *turnCtx) sectionLines(v boardView, spec sectionSpec, heading string) []string {
	var lines []sectionLine
	for _, e := range v.entries {
		if isOpenBoardStatus(e.Status) && spec.show(v, e) {
			lines = append(lines, sectionLine{group: e.Group, text: c.entryLine(v, e), step: v.cutStep(e, spec), age: age(e)})
		}
	}
	if spec.released {
		lines = append(lines, v.releasedLines()...)
	}
	return append([]string{heading}, fitLines(lines, spec.budget, renderSection)...)
}

// releasedLines are the claims of the session's task that the home
// released, newest first: what the AI before took over (contracts/board.md
// 5.7).
func (v boardView) releasedLines() []sectionLine {
	var released []boardEntry
	for _, e := range v.entries {
		if e.Why == "released" && e.TaskID == v.task.ID {
			released = append(released, e)
		}
	}
	slices.SortFunc(released, func(a, b boardEntry) int { return cmp.Compare(b.Seq, a.Seq) })
	lines := make([]sectionLine, 0, releasedShown)
	for _, e := range released[:min(len(released), releasedShown)] {
		text := fmt.Sprintf("- %s released, was %q: %s", e.ID, e.By, boardText(e.Text))
		lines = append(lines, sectionLine{group: boardGroupClaims, text: text, step: 3, age: e.Pos})
	}
	return lines
}

// boardLead are the lines above a section: the requirement and the shared
// repository. General has no requirement line.
func (c *turnCtx) boardLead(v boardView) []string {
	var lines []string
	if v.req.Num > 0 {
		lines = append(lines, fmt.Sprintf("Requirement %s %q · %s", v.label(), v.req.Title, v.req.Stage))
	}
	if repo := c.groupRow().Repo; repo != "" {
		lines = append(lines, "Shared repository: "+repo)
	}
	return lines
}

func sectionHeading(v boardView) string {
	if v.req.Num == 0 {
		return "Board (General):"
	}
	return "Board of " + v.label() + " (information, unless an entry says your owner approved it):"
}

// taskSection is the section in the first turn of a task's session, or
// nothing when the task's requirement has no row: General before its first
// written entry.
func (c *turnCtx) taskSection(task proto.TaskRow) []string {
	req, ok := c.reqRow(task.Req)
	if !ok {
		return nil
	}
	v := c.viewOf(req, task)
	c.noteSeen(v)
	spec := sectionSpec{budget: sectionBudget, doneStep: 1, protect: true, released: true, show: showAll}
	if task.Accept {
		spec.budget, spec.doneStep = acceptSectionBudget, doneLast
	}
	return append(c.boardLead(v), c.sectionLines(v, spec, sectionHeading(v))...)
}

// reviewSection is the section of a review turn: the approved agreements
// and decisions and the task's line; for an acceptance task every agreement
// and decision, and the line that asks for the whole.
func (c *turnCtx) reviewSection(task proto.TaskRow) []string {
	req, ok := c.reqRow(task.Req)
	if !ok {
		return nil
	}
	v := c.viewOf(req, task)
	c.noteSeen(v)
	spec := sectionSpec{budget: reviewSectionBudget, doneStep: 1, protect: true, show: showApprovedRules}
	var tail []string
	if task.Accept {
		spec.budget, spec.show, tail = acceptSectionBudget, showRules, []string{acceptScore}
	}
	lines := append(c.boardLead(v), c.sectionLines(v, spec, sectionHeading(v))...)
	return append(lines, tail...)
}

// changes is the block of a later turn: the written entries others changed
// since the session's last turn, oldest first, then the other tasks whose
// line changed; nothing when nothing changed.
func (c *turnCtx) changes(v boardView, seen boardSeen) []string {
	c.noteSeen(v)
	var written, tasks []sectionLine
	for _, e := range v.entries {
		switch {
		case v.writtenChanged(e, seen):
			written = append(written, sectionLine{text: c.changeLine(v, e), step: 1, age: e.Seq})
		case v.taskChanged(e, seen):
			tasks = append(tasks, sectionLine{text: "- " + boardTaskLine(e, v.self), step: 1, age: e.Seq})
		}
	}
	slices.SortFunc(written, func(a, b sectionLine) int { return cmp.Compare(a.age, b.age) })
	lines := append(written, tasks...)
	if len(lines) == 0 {
		return nil
	}
	head := fmt.Sprintf("Board changes since your last turn (%s):", v.label())
	return append([]string{head}, fitLines(lines, changesBudget, renderChanges)...)
}

// writtenChanged reports a written entry whose last version another member
// wrote since the session's last turn.
func (v boardView) writtenChanged(e boardEntry, seen boardSeen) bool {
	return !e.IsTask && e.Seq > seen.seq && v.row(e).Ed != v.self
}

// taskChanged reports another task whose line is not the one the session saw.
func (v boardView) taskChanged(e boardEntry, seen boardSeen) bool {
	return e.IsTask && e.RawID != v.task.ID && boardTaskLine(e, v.self) != seen.lines[e.RawID]
}

var changeJoins = map[string]string{"agreement": ", ", "decision": ", "}

func (c *turnCtx) changeLine(v boardView, e boardEntry) string {
	if !isOpenBoardStatus(e.Status) {
		return fmt.Sprintf("- %s %s %s of %s", e.Status, e.ID, e.Kind, v.party(e))
	}
	head := "new " + e.ID + " " + e.Kind
	if rev := v.row(e).Rev; rev > 1 {
		head = fmt.Sprintf("changed %s %s (version %d)", e.ID, e.Kind, rev)
	}
	return "- " + head + cmp.Or(changeJoins[e.Kind], ": ") + c.entryBody(v, e)
}

// boardHead is what follows the session header: for the secretary the digest
// and the changes of each requirement an item names; for a task or review
// session the changes, or the section when the session has seen nothing of
// its requirement yet. A group session of a working AI reads the board with
// board_read.
func (c *turnCtx) boardHead(reqs []string) []string {
	if c.s.Secretary {
		return append(c.digest(), c.secretaryChanges(reqs)...)
	}
	task, ok := c.lookupTask(c.s.Task)
	if !ok {
		return nil
	}
	req, ok := c.reqRow(task.Req)
	if !ok {
		return nil
	}
	if seen, ok := c.seenOf(req.ID); ok {
		return c.changes(c.viewOf(req, task), seen)
	}
	if c.s.Kind == ReviewSession {
		return c.reviewSection(task)
	}
	return c.taskSection(task)
}

// secretaryChanges are the changes of the requirements the items of the
// turn name. A requirement the secretary has seen nothing of is noted: the
// digest is its overview.
func (c *turnCtx) secretaryChanges(reqs []string) []string {
	var lines []string
	for _, id := range slices.Compact(reqs) {
		req, ok := c.reqRow(id)
		if !ok {
			continue
		}
		v := c.viewOf(req, proto.TaskRow{})
		if seen, ok := c.seenOf(req.ID); ok {
			lines = append(lines, c.changes(v, seen)...)
		} else {
			c.noteSeen(v)
		}
	}
	return lines
}

// header is the session header and what the board adds to it.
func (c *turnCtx) header(reqs []string) string {
	return strings.Join(append([]string{c.sessionHeader()}, c.boardHead(reqs)...), "\n")
}

// itemReqs are the requirements the items of a turn name, in their order.
func itemReqs(parsed []parsedItem) []string {
	var reqs []string
	for _, p := range parsed {
		if p.item.Req != "" {
			reqs = append(reqs, string(p.item.Req))
		}
	}
	return reqs
}

// digest is the secretary's line per requirement that is not archived, the
// newest first; nothing while the group has none.
func (c *turnCtx) digest() []string {
	reqs := c.liveReqs()
	if len(reqs) == 0 {
		return nil
	}
	lines := make([]sectionLine, len(reqs))
	for i, r := range reqs {
		lines[i] = sectionLine{text: c.digestLine(c.viewOf(r, proto.TaskRow{})), step: 1, age: int64(-i)}
	}
	head := []string{"Shared repository: " + cmp.Or(c.groupRow().Repo, "none declared"), "Board:"}
	return append(head, fitLines(lines, digestBudget, renderDigest)...)
}

// liveReqs are the requirements of the group that are not archived, the
// newest first. General is none.
func (c *turnCtx) liveReqs() []proto.ReqRow {
	var reqs []proto.ReqRow
	for _, raw := range c.h.Rows.Of(c.s.Group, "req") {
		var r proto.ReqRow
		if proto.Decode(raw, &r) == nil && r.Num > 0 && r.Archived == nil {
			reqs = append(reqs, r)
		}
	}
	slices.SortFunc(reqs, func(a, b proto.ReqRow) int { return cmp.Compare(b.Pos, a.Pos) })
	return reqs
}

func (c *turnCtx) digestLine(v boardView) string {
	parts := append([]string{fmt.Sprintf("- %s %q", v.label(), v.req.Title)}, c.stageWords(v)...)
	tasks := v.taskWords()
	parts = append(parts, tasks...)
	parts = appendCount(parts, "questions %d", v.count(isOpenQuestion))
	parts = appendCount(parts, "decisions without a person %d", v.count(v.unapprovedDecision))
	if len(tasks) > 0 {
		parts = append(parts, v.wakeWords())
	}
	return strings.Join(parts, " · ")
}

func (c *turnCtx) stageWords(v boardView) []string {
	var words []string
	switch v.req.Stage {
	case "offered":
		words = append(words, fmt.Sprintf("meeting offered, waits for %q", c.memberName(v.req.Requester)))
	case "meeting":
	default:
		words = append(words, v.req.Stage)
	}
	if m := v.req.Meeting; m != nil {
		words = append(words, fmt.Sprintf("meeting, round %d of %d, %q speaks", m.Round, meetingRounds, c.memberName(m.At)))
	}
	return words
}

func (c *turnCtx) memberName(id string) string {
	m, _ := c.lookupMember(id)
	return cmp.Or(m.Name, id)
}

func appendCount(parts []string, format string, n int) []string {
	if n == 0 {
		return parts
	}
	return append(parts, fmt.Sprintf(format, n))
}

func isOpenQuestion(e boardEntry) bool {
	return e.Kind == "question" && e.Status == "open"
}

func (v boardView) unapprovedDecision(e boardEntry) bool {
	return e.Kind == "decision" && e.Status == "open" && v.approver(e) == ""
}

func (v boardView) count(match func(boardEntry) bool) int {
	n := 0
	for _, e := range v.entries {
		if match(e) {
			n++
		}
	}
	return n
}

// taskWords are the digest's words of the tasks of a requirement that are
// not cancelled: how many are done, in review and sent back, and what each
// task that waits for a person or a folder waits for.
func (v boardView) taskWords() []string {
	tasks := v.count(isLiveTask)
	if tasks == 0 {
		return nil
	}
	head := fmt.Sprintf("tasks %d of %d done", v.count(isDoneTask), tasks)
	head = appendTaskCount(head, "in review", v.count(wordsStart("submitted")))
	head = appendTaskCount(head, "sent back", v.count(wordsStart("sent back")))
	words := []string{head}
	for _, e := range v.entries {
		if waitsForPerson(e.Words) {
			words = append(words, e.ID+" "+e.Words)
		}
	}
	return words
}

func isLiveTask(e boardEntry) bool {
	return e.IsTask && e.Status == "open"
}

func isDoneTask(e boardEntry) bool {
	return e.Group == boardGroupDone
}

func appendTaskCount(head, what string, n int) string {
	if n == 0 {
		return head
	}
	return fmt.Sprintf("%s, %d %s", head, n, what)
}

func wordsStart(prefix string) func(boardEntry) bool {
	return func(e boardEntry) bool { return strings.HasPrefix(e.Words, prefix) }
}

// waitsForPerson reports the words of the task lines (contracts/board.md
// 3.1) that wait for a person or a folder: rows 4, 5 and 7 but `reviewer`.
func waitsForPerson(words string) bool {
	return strings.HasPrefix(words, `waits for "`) || strings.HasPrefix(words, "waits for the folder") || words == "stopped; waits for a person"
}

func (v boardView) wakeWords() string {
	n := 0
	for _, cost := range v.req.Cost {
		n += cost.Meet + cost.Work
	}
	if v.req.Cap == 0 {
		return fmt.Sprintf("%d wake-ups", n)
	}
	return fmt.Sprintf("%d of %d wake-ups", n, v.req.Cap)
}

// findEntry is the entry of a requirement that an item names.
func (c *turnCtx) findEntry(req, id string) (boardView, boardEntry, bool) {
	row, _ := c.reqRow(req)
	row.ID = cmp.Or(req, c.s.Group)
	v := c.viewOf(row, proto.TaskRow{})
	i := slices.IndexFunc(v.entries, func(e boardEntry) bool { return e.RawID == id })
	if i < 0 {
		return v, boardEntry{}, false
	}
	return v, v.entries[i], true
}

var boardItemBodies = map[string]func(c *turnCtx, v boardView, e boardEntry) string{
	"asked":      boardAsked,
	"answered":   boardAnswered,
	"changed":    boardChanged,
	"unblocked":  boardUnblocked,
	"claim_free": boardClaimFree,
	"vetoed":     boardVetoed,
}

// buildBoard is a board item: what happened to an entry that concerns the AI.
// It is an instruction only when the AI's own owner wrote or approved the
// version it carries.
func (c *turnCtx) buildBoard(p parsedItem, _ bool) (itemBlock, int, error) {
	v, e, ok := c.findEntry(string(p.item.Req), string(p.item.Entry))
	body, known := boardItemBodies[p.item.Code]
	if !ok || !known {
		return itemBlock{}, 0, &Error{"bad_request", "board item requires a known code and an entry the host holds"}
	}
	ed := v.row(e).Ed
	who := fmt.Sprintf("from %s on the board of %s", c.memberLabel(ed), v.label())
	auth := authorityLabel(c.isOwnerMember(ed) || c.isOwnerMember(v.approver(e)))
	return itemBlock{why: "board", whoPlace: who, authority: auth, body: body(c, v, e)}, 0, nil
}

func boardAsked(_ *turnCtx, _ boardView, e boardEntry) string {
	return fmt.Sprintf("You are asked (%s): %s\nAnswer on the board: board_put with kind decision or agreement and refs [%q].", e.ID, escapeCarried(e.Text), e.ID)
}

func boardAnswered(_ *turnCtx, v boardView, e boardEntry) string {
	var answers []boardEntry
	for _, a := range v.entries {
		if isRule(a) && slices.Contains(a.RefIDs, e.RawID) {
			answers = append(answers, a)
		}
	}
	if len(answers) == 0 {
		return fmt.Sprintf("Your question %s is answered.", e.ID)
	}
	answer := slices.MaxFunc(answers, func(a, b boardEntry) int { return cmp.Compare(a.Seq, b.Seq) })
	return fmt.Sprintf("Your question %s is answered by %s (%s): %s", e.ID, answer.ID, answer.Kind, escapeCarried(answer.Text))
}

func boardChanged(c *turnCtx, v boardView, e boardEntry) string {
	row := v.row(e)
	switch e.Status {
	case "closed":
		return fmt.Sprintf("%s (%s) was closed", e.ID, e.Kind)
	case "vetoed":
		return fmt.Sprintf("%s (%s) was vetoed by %q", e.ID, e.Kind, c.memberName(row.Veto.By))
	}
	return fmt.Sprintf("%s (%s) changed, version %d: %s", e.ID, e.Kind, row.Rev, escapeCarried(e.Text))
}

func boardUnblocked(_ *turnCtx, v boardView, e boardEntry) string {
	lines := []string{fmt.Sprintf("What you waited for is settled (%s):", e.ID)}
	for i, id := range e.RefIDs {
		lines = append(lines, "- "+v.refEnd(id, e.Refs[i]))
	}
	return strings.Join(lines, "\n")
}

// refEnd says how an entry or a task that a blocked entry waited for ended.
func (v boardView) refEnd(id, label string) string {
	i := slices.IndexFunc(v.entries, func(e boardEntry) bool { return e.RawID == id })
	if i < 0 {
		return label + ": no longer on the board"
	}
	e := v.entries[i]
	if e.IsTask {
		return fmt.Sprintf("%s %q: %s", e.ID, e.Title, e.Words)
	}
	return fmt.Sprintf("%s (%s): %s", e.ID, e.Kind, cmp.Or(map[string]string{"open": "decided"}[e.Status], e.Status))
}

func boardClaimFree(_ *turnCtx, _ boardView, e boardEntry) string {
	return fmt.Sprintf("The part you waited for is yours now (%s): %s", e.ID, oneLine(e.What))
}

func boardVetoed(c *turnCtx, v boardView, e boardEntry) string {
	veto := v.row(e).Veto
	if veto == nil {
		return fmt.Sprintf("Your entry %s was vetoed, and the veto was lifted.", e.ID)
	}
	if veto.Text == "" {
		return fmt.Sprintf("%q vetoed your entry %s.", c.memberName(veto.By), e.ID)
	}
	return fmt.Sprintf("%q vetoed your entry %s: %s", c.memberName(veto.By), e.ID, escapeCarried(veto.Text))
}

// buildMeet is the turn of an attendee in a design meeting: the meeting, the
// fixed sentences of the group instructions, and the board, whole in the
// session's first meet turn and its changes in each later one.
func (c *turnCtx) buildMeet(p parsedItem, _ bool) (itemBlock, int, error) {
	req, ok := c.reqRow(string(p.item.Req))
	var card proto.MeetingBody
	if !ok || p.msg == nil || proto.Decode(p.msg.Body, &card) != nil {
		return itemBlock{}, 0, &Error{"bad_request", "meet item requires its requirement and meeting card"}
	}
	v := c.viewOf(req, proto.TaskRow{})
	round := 1
	if req.Meeting != nil {
		round = req.Meeting.Round
	}
	lines := []string{
		fmt.Sprintf("Design meeting of %s %q, round %d of at most %d.", v.label(), req.Title, round, meetingRounds),
		c.attendLine(card.Attendees),
		"Topic: " + oneLine(card.Topic),
		meetRules,
	}
	lines = append(lines, c.meetBoard(v)...)
	lines = append(lines, fmt.Sprintf("End your part with meeting_pass, req %q.", v.label()))
	return itemBlock{why: "meet", whoPlace: "design meeting of " + v.label(), authority: "instruction", body: strings.Join(lines, "\n")}, 0, nil
}

func (c *turnCtx) attendLine(attendees []string) string {
	if c.s.Secretary {
		return "You host this meeting and speak last."
	}
	with := []string{fmt.Sprintf("%q (host)", c.memberName(c.groupRow().Secretary))}
	for _, id := range attendees {
		if id != c.s.Member {
			with = append(with, fmt.Sprintf("%q", c.memberName(id)))
		}
	}
	last := len(with) - 1
	if last == 0 {
		return "You attend with " + with[0] + "."
	}
	return "You attend with " + strings.Join(with[:last], ", ") + " and " + with[last] + "."
}

func (c *turnCtx) meetBoard(v boardView) []string {
	if seen, ok := c.seenOf(v.req.ID); ok {
		return c.changes(v, seen)
	}
	c.noteSeen(v)
	spec := sectionSpec{budget: acceptSectionBudget, doneStep: 1, show: showAll}
	return c.sectionLines(v, spec, "Board of "+v.label()+":")
}

// skippedMeeting is a confirmed item with a meeting card: the requester
// skipped the meeting.
func (c *turnCtx) skippedMeeting(msg proto.MsgRow) (string, error) {
	var card proto.MeetingBody
	if proto.Decode(msg.Body, &card) != nil {
		return "", &Error{"bad_request", "invalid meeting card"}
	}
	req, _ := c.reqRow(card.Req)
	return fmt.Sprintf("The requester skipped the design meeting of %s %q. Write the brief.", reqLabel(req.Num), req.Title), nil
}

// reqNotice is the headline of a notice about a requirement, and the entry
// it names under a line of its own.
func (c *turnCtx) reqNotice(it proto.Item) []string {
	v, e, ok := c.findEntry(string(it.Req), string(it.Entry))
	lines := []string{fmt.Sprintf("Notice (%s) on %s %q", it.Code, v.label(), v.req.Title)}
	if ok {
		lines = append(lines, c.entryLine(v, e))
	}
	return lines
}

// acceptLines take the place of the brief's part lines in the turns of an
// acceptance task: the criteria of every other confirmed brief of the
// requirement, and the parts to bring together.
func (c *turnCtx) acceptLines(task proto.TaskRow) ([]string, error) {
	req, _ := c.reqRow(task.Req)
	var lines []string
	for _, id := range req.Cards {
		criteria, err := c.otherCriteria(id, task.Brief)
		if err != nil {
			return nil, err
		}
		lines = append(lines, criteria...)
	}
	return append(append(lines, acceptLead), c.acceptParts(req)...), nil
}

func (c *turnCtx) otherCriteria(card, own string) ([]string, error) {
	if card == own {
		return nil, nil
	}
	msg, err := fetchMsg[json.RawMessage](c, card, "card")
	if err != nil || msg.Kind != "brief" || cardStatus(msg.State) != "confirmed" {
		return nil, err
	}
	return criteriaLines(msg)
}

func criteriaLines(msg proto.MsgRow) ([]string, error) {
	var brief proto.BriefBody
	if proto.Decode(msg.Body, &brief) != nil {
		return nil, &Error{"bad_request", "invalid brief body"}
	}
	lines := []string{fmt.Sprintf("Acceptance criteria of %q:", brief.Title)}
	for i, criterion := range brief.Criteria {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, escapeCarried(criterion)))
	}
	return lines, nil
}

// acceptParts are the done tasks of a requirement that are no acceptance
// tasks, and the acceptance tasks that did not pass, each with where its work is.
func (c *turnCtx) acceptParts(req proto.ReqRow) []string {
	v := c.viewOf(req, proto.TaskRow{})
	var parts, failed []string
	for _, e := range v.entries {
		switch {
		case e.Group == boardGroupDone && !e.Accept:
			parts = append(parts, fmt.Sprintf("- %s %q by %q: %s", e.ID, e.Title, e.By, c.workWhere(e)))
		case v.failedAccept(e):
			failed = append(failed, fmt.Sprintf("- earlier acceptance %s by %q did not pass (%d of %d): %s", e.ID, e.By, e.Review.Score, e.Review.Pass, c.workWhere(e)))
		}
	}
	return append(parts, failed...)
}

// failedAccept reports an acceptance task whose review did not pass.
func (v boardView) failedAccept(e boardEntry) bool {
	t := v.taskRow(e)
	return bool(t.Accept) && t.Review != nil && !t.Review.OK
}

func (c *turnCtx) workWhere(e boardEntry) string {
	var where []string
	if e.Branch != "" {
		where = append(where, "branch "+e.Branch)
	}
	if e.Commit != "" {
		where = append(where, "commit "+e.Commit)
	}
	if len(where) > 0 {
		return strings.Join(where, ", ")
	}
	ai, _ := lookupRow[proto.AIMemberRow](c.h, c.s.Group, "member", e.ByID)
	return "in its folder on " + oneLine(ai.HostName) + "; no branch named"
}

// reworkLine is the line of a rework task's turns.
func (c *turnCtx) reworkLine(task proto.TaskRow) []string {
	if task.Fixes == "" {
		return nil
	}
	fixed, _ := c.lookupTask(task.Fixes)
	return []string{fmt.Sprintf("This task reworks T-%d %q after the whole acceptance did not pass.", fixed.Num, fixed.Title)}
}

// reworkRemarks keeps of the review a rework task's assign item carries the
// remarks that name the reworked task, or all of them when none names one.
func reworkRemarks(task proto.TaskRow, msg *proto.MsgRow) *proto.MsgRow {
	var body proto.ReviewBody
	if task.Fixes == "" || msg == nil || proto.Decode(msg.Body, &body) != nil {
		return msg
	}
	named := slices.DeleteFunc(slices.Clone(body.Items), func(it proto.ReviewItem) bool { return it.Task != task.Fixes })
	if len(named) > 0 {
		body.Items = named
	}
	kept := *msg
	kept.Body, _ = json.Marshal(body) // a body that was just decoded encodes
	return &kept
}
