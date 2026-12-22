package host

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

var (
	//go:embed instructions/group.md
	groupInstructions string
	//go:embed instructions/task.md
	taskInstructions string
	//go:embed instructions/secretary.md
	secretaryInstructions string
)

const (
	maxNoteBytes     = 8192
	notePageLimit    = 100
	threadPageLimit  = 100
	historyLimit     = 20
	readOwnerSetting = `SELECT coalesce((SELECT json_extract(value, '$') FROM setting WHERE key = 'owner'), '')`
)

func init() {
	Provide(&Instructions, instructionsFor)
	Provide(&Compose, composeTurn)
}

func instructionsFor(s Session) string {
	if s.Secretary {
		return secretaryInstructions
	}
	if s.Kind == TaskSession {
		return taskInstructions
	}
	return groupInstructions
}

type turnCtx struct {
	h               *Host
	s               Session
	kind            TurnKind
	owner           string
	itemTasks       map[string]proto.TaskRow
	confirmations   []proto.MsgRow
	confirmsFetched bool
	noted           map[string]boardSeen
}

type parsedItem struct {
	item proto.Item
	msg  *proto.MsgRow
}

type itemBlock struct {
	why       string
	whoPlace  string
	authority string
	callID    string
	body      string
}

type itemBuilder func(c *turnCtx, p parsedItem, first bool) (itemBlock, int, error)

var itemBuilders = map[string]itemBuilder{
	"mention":   (*turnCtx).buildMention,
	"reply":     (*turnCtx).buildReply,
	"assign":    (*turnCtx).buildAssign,
	"resume":    (*turnCtx).buildResume,
	"decided":   (*turnCtx).buildDecided,
	"confirmed": (*turnCtx).buildConfirmed,
	"notice":    (*turnCtx).buildNotice,
	"board":     (*turnCtx).buildBoard,
	"meet":      (*turnCtx).buildMeet,
}

var msgFormatters = map[string]func(proto.MsgRow) (string, error){
	"brief":    formatBriefMsg,
	"decision": formatDecisionMsg,
	"approval": formatApprovalMsg,
}

func composeTurn(h *Host, s Session, kind TurnKind, items []json.RawMessage) (string, Turn, error) {
	c, err := newTurnCtx(h, s, kind)
	if err != nil {
		return "", Turn{}, err
	}
	text, turn, err := c.compose(items)
	if err == nil {
		c.keepSeen()
	}
	return text, turn, err
}

func (c *turnCtx) compose(items []json.RawMessage) (string, Turn, error) {
	switch c.kind {
	case ContinueTurn, ResumedTurn, OnlineTurn, HandbackTurn, ReplacedTurn, TakeoverTurn:
		return c.composeNoItemsTurn(items)
	case ItemsTurn:
		return c.composeItemsTurn(items)
	default:
		return "", Turn{}, &Error{"bad_request", "unknown turn kind: " + string(c.kind)}
	}
}

func newTurnCtx(h *Host, s Session, kind TurnKind) (*turnCtx, error) {
	owner, err := loadOwner(h.Store)
	if err != nil {
		return nil, err
	}
	return &turnCtx{
		h:         h,
		s:         s,
		kind:      kind,
		owner:     owner,
		itemTasks: map[string]proto.TaskRow{},
		noted:     map[string]boardSeen{},
	}, nil
}

func loadOwner(db *store.Store) (string, error) {
	var owner string
	read := func(tx *store.Tx) error {
		return tx.QueryRow(readOwnerSetting).Scan(&owner)
	}
	err := db.Write(read)
	return owner, err
}

func (c *turnCtx) composeNoItemsTurn(items []json.RawMessage) (string, Turn, error) {
	if len(items) != 0 {
		return "", Turn{}, &Error{"bad_request", string(c.kind) + " turn takes no items"}
	}
	if c.kind == ReplacedTurn {
		return c.composeReplaced()
	}
	block := itemBlock{why: string(c.kind), authority: "instruction", body: c.ownTurnBody()}
	text := c.header(nil) + "\n" + renderBlock(1, 1, block)
	return text, Turn{Kind: c.kind, Thread: c.s.Task}, nil
}

// stoppedTurnLeads is how the turn of its own of a session begins, by what
// stopped the turn it continues (flows/agent-turn.md step 14 and section E).
var stoppedTurnLeads = map[TurnKind]string{
	ContinueTurn: "You were interrupted by a message that came first.",
	ResumedTurn:  "The group was paused while you were working and has been resumed.",
	OnlineTurn:   "You were taken offline while you were working and are back online.",
}

func (c *turnCtx) ownTurnBody() string {
	if c.kind == TakeoverTurn {
		return "Your owner is about to work with you directly in the terminal."
	}
	if lead, stopped := stoppedTurnLeads[c.kind]; stopped {
		if c.s.Kind == TaskSession {
			return lead + " Continue the task."
		}
		return lead + " Continue."
	}
	const base = "Your owner worked with you directly in the terminal. Post a short account of what was asked and what was done (`post`, kind `handback`)."
	if c.s.Kind == TaskSession {
		return base + " Then continue the task: if the work is complete, submit; otherwise post what remains."
	}
	return base
}

func (c *turnCtx) composeReplaced() (string, Turn, error) {
	ctx, err := c.replacedContext()
	if err != nil {
		return "", Turn{}, err
	}
	return c.header(nil) + "\n" + ctx, Turn{Kind: ReplacedTurn, Thread: c.s.Task}, nil
}

func (c *turnCtx) composeItemsTurn(rawItems []json.RawMessage) (string, Turn, error) {
	if len(rawItems) == 0 {
		return "", Turn{}, &Error{"bad_request", "items turn requires at least one item"}
	}
	parsed, err := c.parseItems(rawItems)
	if err != nil {
		return "", Turn{}, err
	}
	return c.renderItems(parsed)
}

// renderItems builds the items before the header: the first turn of a
// session carries the board's section in its first item, and the header the
// changes since then.
func (c *turnCtx) renderItems(parsed []parsedItem) (string, Turn, error) {
	var lines []string
	turn := Turn{Kind: ItemsTurn}
	for i, p := range parsed {
		block, depth, err := c.buildItem(p, i == 0)
		if err != nil {
			return "", Turn{}, err
		}
		lines = append(lines, renderBlock(i+1, len(parsed), block))
		turn.Depth = max(turn.Depth, depth)
		turn.Jump = turn.Jump || bool(p.item.Jump)
		turn.Thread = itemThread(string(p.item.Task), p.msg)
	}
	lines = append([]string{c.header(itemReqs(parsed))}, lines...)
	return strings.Join(lines, "\n"), turn, nil
}

func (c *turnCtx) parseItems(rawItems []json.RawMessage) ([]parsedItem, error) {
	out := make([]parsedItem, 0, len(rawItems))
	for _, raw := range rawItems {
		p, task, err := parseOneItem(raw)
		if err != nil {
			return nil, err
		}
		if task != nil {
			c.itemTasks[task.ID] = *task
		}
		out = append(out, p)
	}
	return out, nil
}

func parseOneItem(raw json.RawMessage) (parsedItem, *proto.TaskRow, error) {
	var wire proto.InboxItem
	if proto.Decode(raw, &wire) != nil {
		return parsedItem{}, nil, &Error{"bad_request", "invalid inbox item"}
	}
	msg, err := decodeOptionalMsg(wire.Msg)
	if err != nil {
		return parsedItem{}, nil, err
	}
	return parsedItem{item: wire.Item, msg: msg}, wire.Task, nil
}

func decodeOptionalMsg(raw json.RawMessage) (*proto.MsgRow, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var msg proto.MsgRow
	if proto.Decode(raw, &msg) != nil {
		return nil, &Error{"bad_request", "invalid item message"}
	}
	return &msg, nil
}

func (c *turnCtx) buildItem(p parsedItem, first bool) (itemBlock, int, error) {
	build, ok := itemBuilders[p.item.Why]
	if !ok {
		return itemBlock{}, 0, &Error{"bad_request", "unsupported item why: " + p.item.Why}
	}
	return build(c, p, first)
}

func renderBlock(index, total int, b itemBlock) string {
	parts := []string{fmt.Sprintf("== %d of %d", index, total), b.why}
	if b.whoPlace != "" {
		parts = append(parts, b.whoPlace)
	}
	parts = append(parts, b.authority)
	if b.callID != "" {
		parts = append(parts, "call id "+b.callID)
	}
	head := strings.Join(parts, " · ")
	if b.body == "" {
		return head
	}
	return head + "\n" + b.body
}

func (c *turnCtx) sessionHeader() string {
	header := fmt.Sprintf("[SoloDawn] group %q · you are %q · %s", c.groupName(), c.s.Name, c.sessionLabel())
	if c.s.Secretary {
		return header + "\n" + c.profileRoster()
	}
	return header
}

func (c *turnCtx) groupName() string {
	raw, _ := c.h.Rows.Get(c.s.Group, "group", c.s.Group)
	var g proto.GroupRow
	if proto.Decode(raw, &g) == nil {
		return g.Name
	}
	return c.s.Group
}

func (c *turnCtx) sessionLabel() string {
	if c.s.Secretary {
		return "secretary session"
	}
	if c.s.Kind == TaskSession {
		return "task session " + c.taskRef(c.s.Task)
	}
	return "group session"
}

func (c *turnCtx) lookupTask(id string) (proto.TaskRow, bool) {
	raw, _ := c.h.Rows.Get(c.s.Group, "task", id)
	var row proto.TaskRow
	if proto.Decode(raw, &row) == nil {
		return row, true
	}
	row, ok := c.itemTasks[id]
	return row, ok
}

func (c *turnCtx) lookupMember(id string) (proto.MemberRow, bool) {
	raw, _ := c.h.Rows.Get(c.s.Group, "member", id)
	var m proto.MemberRow
	return m, proto.Decode(raw, &m) == nil
}

func (c *turnCtx) taskRef(id string) string {
	if row, ok := c.lookupTask(id); ok {
		return "T-" + strconv.Itoa(row.Num)
	}
	return id
}

func itemThread(taskID string, msg *proto.MsgRow) string {
	if taskID != "" {
		return taskID
	}
	if msg != nil && msg.Thread != nil {
		return *msg.Thread
	}
	return ""
}

func (c *turnCtx) place(thread string) string {
	if thread == "" {
		return "in main"
	}
	return "in " + c.taskRef(thread)
}

func (c *turnCtx) fromIn(memberID, thread string) string {
	return "from " + c.memberLabel(memberID) + " " + c.place(thread)
}

func (c *turnCtx) msgWho(msg *proto.MsgRow, thread string) string {
	if msg != nil {
		return c.fromIn(msg.By, thread)
	}
	return c.place(thread)
}

func (c *turnCtx) memberLabel(id string) string { return memberLabel(c.h.Rows, c.s.Group, id) }

// memberLabel names a member of the group the way turn text does.
func memberLabel(rows *Rows, group, id string) string {
	switch id {
	case "":
		return "unknown"
	case "system":
		return "the home"
	}
	raw, _ := rows.Get(group, "member", id)
	var m proto.MemberRow
	if proto.Decode(raw, &m) == nil {
		return formatSpeaker(m.Name, m.Kind == "ai")
	}
	return formatSpeaker(id, false)
}

func formatSpeaker(name string, ai bool) string {
	if ai {
		return fmt.Sprintf("%q (AI)", name)
	}
	return fmt.Sprintf("%q", name)
}

func authorityLabel(instruct bool) string {
	if instruct {
		return "instruction"
	}
	return "information"
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (c *turnCtx) msgText(msg *proto.MsgRow) string {
	if msg == nil {
		return ""
	}
	return c.aboutWords(*msg) + escapeCarried(msg.Text)
}

// correctedAt returns the place in an AI's work that a person's message
// corrects (contracts/messages.md 2.12), nil for any other message.
func correctedAt(msg proto.MsgRow) *proto.TextAt {
	var body proto.TextBody
	proto.Decode(msg.Body, &body)
	return body.At
}

// aboutWords is the line before the text of a correction: the words that are
// wrong, the document they stand in, and the task they come from, which the
// session of that task is not told. It reads the same to the AI that is
// corrected and to one that reads the thread.
func (c *turnCtx) aboutWords(msg proto.MsgRow) string {
	at := correctedAt(msg)
	if at == nil {
		return ""
	}
	in, place := " in ", ""
	if at.Doc != "" {
		place = in + strconv.Quote(at.Doc)
		in = " of "
	}
	if task, ok := c.lookupTask(strVal(msg.Re)); ok && task.ID != c.s.Task {
		place += in + taskLabel(task.Num)
	}
	return fmt.Sprintf("About these words%s: %q\n", place, at.Quote)
}

func cardStatus(state *proto.CardState) string {
	if state == nil {
		return ""
	}
	return state.Status
}

func stateBy(state *proto.CardState) string {
	if state == nil {
		return ""
	}
	return strVal(state.By)
}

func (c *turnCtx) buildMention(p parsedItem, _ bool) (itemBlock, int, error) {
	callID, depth, err := parseCallInfo(p.msg)
	if err != nil {
		return itemBlock{}, 0, err
	}
	thread := itemThread(string(p.item.Task), p.msg)
	auth := authorityLabel(c.mentionInstruct(p.msg, thread))
	return itemBlock{why: "mention", whoPlace: c.msgWho(p.msg, thread), authority: auth, callID: callID, body: c.msgText(p.msg)}, depth, nil
}

func parseCallInfo(msg *proto.MsgRow) (string, int, error) {
	if msg == nil || msg.Kind != "call" {
		return "", 0, nil
	}
	var call proto.CallBody
	if proto.Decode(msg.Body, &call) != nil {
		return "", 0, &Error{"bad_request", "invalid call body"}
	}
	return msg.ID, call.Depth, nil
}

func (c *turnCtx) buildReply(p parsedItem, _ bool) (itemBlock, int, error) {
	thread := itemThread(string(p.item.Task), p.msg)
	return itemBlock{why: "reply", whoPlace: c.msgWho(p.msg, thread), authority: "information", body: c.replyBody(p.msg)}, 0, nil
}

// replyBody is the text of a reply, or what the confirm card says by which
// the callee's owner denied the call.
func (c *turnCtx) replyBody(msg *proto.MsgRow) string {
	if msg == nil || msg.Kind != "confirm" {
		return c.msgText(msg)
	}
	return fmt.Sprintf("Your call (id %s) was denied by %s.", strVal(msg.Re), c.memberLabel(stateBy(msg.State)))
}

func (c *turnCtx) buildAssign(p parsedItem, first bool) (itemBlock, int, error) {
	task, ok := c.lookupTask(string(p.item.Task))
	if !ok {
		return itemBlock{}, 0, &Error{"bad_request", "assign item requires task"}
	}
	body, err := c.assignBody(task, p.msg, first)
	if err != nil {
		return itemBlock{}, 0, err
	}
	return itemBlock{why: "assign", authority: "instruction", body: body}, 0, nil
}

func (c *turnCtx) assignBody(task proto.TaskRow, msg *proto.MsgRow, first bool) (string, error) {
	if c.isFirstTaskTurn(first) {
		return c.firstTaskBody(task, msg)
	}
	if msg != nil && msg.Kind != "task" {
		return c.formatCarriedMsg(*msg)
	}
	return fmt.Sprintf("Task T-%d %q assigned to you. Continue the task.", task.Num, task.Title), nil
}

func (c *turnCtx) isFirstTaskTurn(first bool) bool {
	return first && c.s.Kind == TaskSession && c.s.CLISession == ""
}

// firstTaskBody is the first turn of a task session, whatever item starts it,
// assign or resume (contracts/drivers.md section 3): the task's lines, the
// hand-over that gave the task to this AI after its Task and Folder lines,
// and the message the item carries.
func (c *turnCtx) firstTaskBody(task proto.TaskRow, msg *proto.MsgRow) (string, error) {
	lines, err := c.taskStartLines(task)
	if err != nil {
		return "", err
	}
	handOver, err := c.handOverLines(task.ID)
	if err != nil {
		return "", err
	}
	lines = slices.Insert(lines, 2, handOver...)
	if msg != nil && msg.Kind == "task" {
		msg = nil
	}
	return c.appendCarriedMsg(lines, msg)
}

// handOverLines word the newest hand-over in the task's thread that gave the
// task to this AI: who gave it from which AI, and that the AI works in its
// own folder only, which a brief or a thread that names the earlier AI's
// folder means. None when no person or AI handed the task to it.
func (c *turnCtx) handOverLines(task string) ([]string, error) {
	sys, err := c.latestHandOver(task)
	if err != nil || sys.Code == "" {
		return nil, err
	}
	from := c.memberLabel(sys.From)
	return []string{
		fmt.Sprintf("%s handed this task to you from %s.", c.memberLabel(sys.By), from),
		fmt.Sprintf("Work only in your own folder. What %s changed stays in its folder; where the brief or the thread names that folder, it means yours.", from),
	}, nil
}

// latestHandOver reads the task's thread from the home, newest first, page by
// page, up to the first system message reassigned whose to is this AI; its
// Code is "" when the thread holds none.
func (c *turnCtx) latestHandOver(task string) (proto.ReassignedBody, error) {
	var before int64
	for {
		page, err := c.fetchThreadPage(task, before)
		if err != nil {
			return proto.ReassignedBody{}, err
		}
		sys, last := c.handOverIn(page.Rows)
		if sys.Code != "" || !page.More || last == 0 {
			return sys, nil
		}
		before = last
	}
}

// handOverIn is the first message of rows, newest first, that hands the task
// to this AI, else nothing and the position of the last row, before which the
// next page starts.
func (c *turnCtx) handOverIn(rows []json.RawMessage) (proto.ReassignedBody, int64) {
	var last int64
	for _, raw := range rows {
		var msg proto.MsgRow
		var sys proto.ReassignedBody
		proto.Decode(raw, &msg)
		proto.Decode(msg.Body, &sys)
		if sys.Code == "reassigned" && sys.To == c.s.Member {
			return sys, 0
		}
		last = msg.Pos
	}
	return proto.ReassignedBody{}, last
}

func (c *turnCtx) fetchThreadPage(task string, before int64) (proto.Fetched, error) {
	build := func(id int64) any {
		return proto.FetchThread{FetchPage: c.fetchPage(id, before, threadPageLimit), Thread: &task}
	}
	return fetchFrom(context.Background(), c.h, c.s.Home, build)
}

func (c *turnCtx) taskStartLines(task proto.TaskRow) ([]string, error) {
	lines := []string{
		fmt.Sprintf("Task T-%d %q", task.Num, task.Title),
		fmt.Sprintf("Folder: %s (your workspace in this group)", oneLine(c.s.Folder)),
	}
	spec, preset, err := c.taskSpecLines(task)
	if err != nil {
		return nil, err
	}
	lines = append(lines, spec...)
	lines, err = c.appendTaskPreset(lines, preset)
	if err != nil {
		return nil, err
	}
	lines = append(lines, c.taskSection(task)...)
	notes, err := c.fetchNotes()
	if err != nil {
		return nil, err
	}
	return appendNotes(lines, notes), nil
}

func appendNotes(lines, notes []string) []string {
	if len(notes) == 0 {
		return lines
	}
	lines = append(lines, "Notes of this group:")
	for _, note := range notes {
		lines = append(lines, "- "+escapeCarried(note))
	}
	return lines
}

// taskSpecLines are what a task is asked to do: for a task of a brief, and
// one the secretary added to a requirement, the brief's lines; then the plan
// of a task without a brief or an added one.
func (c *turnCtx) taskSpecLines(task proto.TaskRow) ([]string, string, error) {
	var lines []string
	var preset string
	if task.Origin == "brief" || task.Origin == "added" {
		brief, err := c.briefSpecLines(task)
		if err != nil {
			return nil, "", err
		}
		lines, preset = brief.lines, brief.preset
	}
	if task.Plan != "" {
		lines = append(lines, "Plan: "+escapeCarried(task.Plan))
	}
	return lines, preset, nil
}

type briefSpec struct {
	lines  []string
	preset string
}

// briefSpecLines are the brief's lines and the part lines of one of its tasks.
func (c *turnCtx) briefSpecLines(task proto.TaskRow) (briefSpec, error) {
	brief, err := c.fetchBrief(task.Brief)
	if err != nil {
		return briefSpec{}, err
	}
	parts := briefPartLines(task, brief.Tasks)
	return briefSpec{append(briefLines(brief), parts...), brief.Preset}, nil
}

// briefPartLines tell the session of one of a brief's several tasks that the
// brief's criteria are shared among its tasks.
func briefPartLines(task proto.TaskRow, tasks []proto.BriefTask) []string {
	if len(tasks) < 2 {
		return nil
	}
	titles := make([]string, len(tasks))
	for i, t := range tasks {
		titles[i] = fmt.Sprintf("%d. %q", i+1, t.Title)
	}
	return []string{
		fmt.Sprintf("This task is one of the brief's %d tasks: %s.", len(tasks), strings.Join(titles, "; ")),
		fmt.Sprintf("The criteria above are shared among these tasks. T-%d %q is worked on for its own part only: a criterion that another of these tasks will meet is not unmet here, even if that task is not done yet.", task.Num, task.Title),
	}
}

func briefLines(brief proto.BriefBody) []string {
	lines := []string{"Goal: " + escapeCarried(brief.Goal), "Acceptance criteria:"}
	for i, criterion := range brief.Criteria {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, escapeCarried(criterion)))
	}
	lines = appendScope(lines, "In scope: ", brief.Scope.In)
	return appendScope(lines, "Out of scope: ", brief.Scope.Out)
}

func appendScope(lines []string, label string, scope []string) []string {
	if len(scope) == 0 {
		return lines
	}
	return append(lines, label+escapeCarried(strings.Join(scope, "; ")))
}

func formatBriefMsg(msg proto.MsgRow) (string, error) {
	var brief proto.BriefBody
	if proto.Decode(msg.Body, &brief) != nil {
		return "", &Error{"bad_request", "invalid brief body"}
	}
	lines := []string{fmt.Sprintf("Brief %q (id %s): %s", brief.Title, msg.ID, cardStatus(msg.State))}
	lines = append(append(lines, briefLines(brief)...), "Tasks:")
	for i, task := range brief.Tasks {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, oneLine(task.Title)))
	}
	return strings.Join(lines, "\n"), nil
}

func (c *turnCtx) buildResume(p parsedItem, first bool) (itemBlock, int, error) {
	body, err := c.resumeBody(p, first)
	return itemBlock{why: "resume", authority: "instruction", body: body}, 0, err
}

// resumeBody is the first turn of a task session that a resume opens, as an
// assign opens one: a task handed to this AI while it was paused; else the
// resume of the session's own work.
func (c *turnCtx) resumeBody(p parsedItem, first bool) (string, error) {
	task, ok := c.lookupTask(string(p.item.Task))
	if ok && c.isFirstTaskTurn(first) {
		return c.firstTaskBody(task, p.msg)
	}
	return fmt.Sprintf("Task %s resumed. Continue the task.", c.taskRef(string(p.item.Task))), nil
}

func (c *turnCtx) buildDecided(p parsedItem, _ bool) (itemBlock, int, error) {
	thread := itemThread(string(p.item.Task), p.msg)
	auth := authorityLabel(c.decidedInstruct(thread, p.msg))
	if p.msg == nil {
		return itemBlock{why: "decided", authority: auth}, 0, nil
	}
	content, err := c.formatMsgContent(*p.msg)
	if err != nil {
		return itemBlock{}, 0, err
	}
	return itemBlock{why: "decided", authority: auth, body: c.formatCarriedDecision(*p.msg, content)}, 0, nil
}

// decidedInstruct is true for a task's workflow decision, and for a main-line
// card the caller raised itself when a person decided it; a card settled by
// the secretary in main is information (contracts/step-3/profiles.md section 3).
func (c *turnCtx) decidedInstruct(thread string, msg *proto.MsgRow) bool {
	if c.takesPart(thread) {
		return true
	}
	return msg != nil && msg.By == c.s.Member && c.humanUser(stateBy(msg.State)) != ""
}

func formatApprovalMsg(msg proto.MsgRow) (string, error) {
	switch cardStatus(msg.State) {
	case "approved":
		return "Approved. Run exactly the same request again.", nil
	case "denied":
		return "Denied.", nil
	default:
		return "(approval)", nil
	}
}

func formatDecisionMsg(msg proto.MsgRow) (string, error) {
	var body proto.DecisionBody
	if proto.Decode(msg.Body, &body) != nil {
		return "", &Error{"bad_request", "invalid decision card"}
	}
	lines := []string{fmt.Sprintf("Decision (id %s): %s", msg.ID, oneLine(body.Question))}
	if cardStatus(msg.State) != "decided" {
		return strings.Join(appendOptions(lines, body.Options), "\n"), nil
	}
	if choice := strVal(msg.State.Choice); choice != "" {
		lines = append(lines, "Choice: "+decisionOptionLabel(body.Options, choice))
	}
	if text := strVal(msg.State.Text); text != "" {
		lines = append(lines, escapeCarried(text))
	}
	if body.Opinion != "" {
		lines = append(lines, "Opinion: "+escapeCarried(body.Opinion))
	}
	return strings.Join(lines, "\n"), nil
}

func appendOptions(lines []string, options []proto.DecisionOption) []string {
	for _, opt := range options {
		lines = append(lines, fmt.Sprintf("- %s (%s): %s", oneLine(opt.ID), oneLine(opt.Label), oneLine(opt.Effect)))
	}
	return lines
}

func decisionOptionLabel(options []proto.DecisionOption, id string) string {
	for _, opt := range options {
		if opt.ID == id {
			return fmt.Sprintf("%s (%s)", oneLine(id), oneLine(opt.Label))
		}
	}
	return oneLine(id)
}

func (c *turnCtx) buildConfirmed(p parsedItem, _ bool) (itemBlock, int, error) {
	if p.msg == nil {
		return itemBlock{why: "confirmed", authority: "information"}, 0, nil
	}
	content, err := c.confirmedContent(*p.msg)
	if err != nil {
		return itemBlock{}, 0, err
	}
	auth := authorityLabel(p.msg.By == c.s.Member)
	return itemBlock{why: "confirmed", authority: auth, body: c.formatCarriedDecision(*p.msg, content)}, 0, nil
}

func (c *turnCtx) confirmedContent(msg proto.MsgRow) (string, error) {
	if msg.Kind == "meeting" {
		return c.skippedMeeting(msg)
	}
	return formatConfirmedBrief(msg)
}

func formatConfirmedBrief(msg proto.MsgRow) (string, error) {
	var brief proto.BriefBody
	if proto.Decode(msg.Body, &brief) != nil {
		return "", &Error{"bad_request", "invalid brief body"}
	}
	if cardStatus(msg.State) == "revise" {
		body := fmt.Sprintf("Brief %q (id %s) sent back for revision.", brief.Title, msg.ID)
		if note := strVal(msg.State.Note); note != "" {
			body += "\n" + escapeCarried(note)
		}
		return body, nil
	}
	return fmt.Sprintf("Brief %q (id %s) confirmed.", brief.Title, msg.ID), nil
}

func (c *turnCtx) buildNotice(p parsedItem, _ bool) (itemBlock, int, error) {
	thread := itemThread(string(p.item.Task), p.msg)
	body, err := c.noticeBody(p.item, thread, p.msg)
	if err != nil {
		return itemBlock{}, 0, err
	}
	return itemBlock{why: "notice", authority: "information", body: body}, 0, nil
}

// noticeGuides end the headline of a notice whose case needs a word on what
// the secretary does, or must not do (contracts/task-machine.md section 5).
var noticeGuides = map[string]string{
	"dependency_cancelled": "A task it depended on was cancelled, so it will stay queued and never start. set_task cannot clear its dependency or start it: cancel it with set_task, and if the work is still needed, replace it with add_task or a new brief.",
	"reassigned":           "A person gave this task to another AI. That is their decision: the new assignee is confirmed, also where a brief named another AI, and its work counts against the brief. Do not give the task back or have its work done again.",
	"paused":               "A person paused this task. That is their decision: do not resume it yourself.",
	"resumed":              "A person resumed this task. That is their decision: do not pause it again yourself.",
	"cancelled":            "A person cancelled this task. That is their decision: do not add its work again unless a person asks for it.",
}

func (c *turnCtx) noticeBody(it proto.Item, thread string, msg *proto.MsgRow) (string, error) {
	lines := c.noticeHeadline(it, thread)
	if it.Detail != "" {
		lines = append(lines, oneLine(it.Detail))
	}
	if guide, ok := noticeGuides[it.Code]; ok {
		lines = append(lines, guide)
	}
	body, err := c.appendCarriedMsg(lines, msg)
	if err != nil || msg == nil || it.Code != "decision_asked" {
		return body, err
	}
	return body + "\n" + askedLines(*msg), nil
}

// askedLines end the decision_asked notice: what the asking AI recommends,
// and how the secretary answers (contracts/step-3/profiles.md section 3).
func askedLines(msg proto.MsgRow) string {
	var card proto.DecisionBody
	proto.Decode(msg.Body, &card)
	var lines []string
	if card.Recommended != nil {
		lines = append(lines, fmt.Sprintf("Its author recommends %s.", oneLine(*card.Recommended)))
	}
	return strings.Join(append(lines, fmt.Sprintf("You have this question first: no person is asked yet. Answer with answer_decision, decision %q: with choice to settle it yourself, without choice to hand it to the people with your opinion, which then says the option you would take. After 5 minutes it goes to them as it is.", msg.ID)), "\n")
}

// noticeHeadline is the headline of a notice: about a requirement, with the
// entry it names; about a task; or about the group.
func (c *turnCtx) noticeHeadline(it proto.Item, thread string) []string {
	if it.Req != "" {
		return c.reqNotice(it)
	}
	return []string{c.taskNoticeHeadline(it.Code, thread)}
}

func (c *turnCtx) taskNoticeHeadline(code, thread string) string {
	if thread == "" {
		return fmt.Sprintf("Notice (%s)", code)
	}
	if task, ok := c.lookupTask(thread); ok {
		return fmt.Sprintf("Notice (%s) on task T-%d %q", code, task.Num, task.Title)
	}
	return fmt.Sprintf("Notice (%s) on task %s", code, thread)
}

// formatMsgContent is the content of a message in turn text.
func (c *turnCtx) formatMsgContent(msg proto.MsgRow) (string, error) {
	if msg.Kind == "system" {
		return formatSystemMsg(msg, c.memberLabel)
	}
	if fn, ok := msgFormatters[msg.Kind]; ok {
		return fn(msg)
	}
	if text := c.msgText(&msg); text != "" {
		return text, nil
	}
	return "(" + msg.Kind + ")", nil
}

// formatSystemMsg is a system message's code; a hand-over says who gave the
// task from which AI to which (contracts/messages.md 2.11), as label names them.
func formatSystemMsg(msg proto.MsgRow, label func(string) string) (string, error) {
	var sys proto.ReassignedBody
	if proto.Decode(msg.Body, &sys.SystemCode) != nil {
		return "", &Error{"bad_request", "invalid system body"}
	}
	if sys.Code != "reassigned" {
		return "System: " + sys.Code, nil
	}
	proto.Decode(msg.Body, &sys)
	return fmt.Sprintf("System: %s handed this task from %s to %s.", label(sys.By), label(sys.From), label(sys.To)), nil
}

func (c *turnCtx) replacedContext() (string, error) {
	lines, err := c.replacedSessionLines()
	if err != nil {
		return "", err
	}
	history, err := c.fetchHistory()
	if err != nil {
		return "", err
	}
	historyLines, err := c.formatHistory(history)
	if err != nil {
		return "", err
	}
	lines = append(lines, historyLines...)
	if len(lines) == 0 {
		return "== context · instruction", nil
	}
	return "== context · instruction\n" + strings.Join(lines, "\n"), nil
}

func (c *turnCtx) replacedSessionLines() ([]string, error) {
	if c.s.Kind != TaskSession {
		return nil, nil
	}
	task, ok := c.lookupTask(c.s.Task)
	if !ok {
		return nil, &Error{"bad_request", "replaced task session requires task row"}
	}
	return c.taskStartLines(task)
}

func (c *turnCtx) formatHistory(msgs []proto.MsgRow) ([]string, error) {
	if len(msgs) == 0 {
		return nil, nil
	}
	lines := []string{"Recent messages:"}
	c.confirmations = append(c.confirmations, msgs...)
	for _, m := range msgs {
		entry, err := c.formatHistoryEntry(m)
		if err != nil {
			return nil, err
		}
		lines = append(lines, entry)
	}
	return lines, nil
}

func (c *turnCtx) formatHistoryEntry(m proto.MsgRow) (string, error) {
	content, err := c.historyContent(m)
	if err != nil {
		return "", err
	}
	if resolvedOutcome(m) {
		return "-- " + m.Kind + " · " + strings.TrimPrefix(c.formatCarriedDecision(m, content), "-- "), nil
	}
	instruct, err := c.msgInstruct(m)
	return fmt.Sprintf("-- %s · %s · %s\n%s", m.Kind, c.fromIn(m.By, strVal(m.Thread)), authorityLabel(instruct), content), err
}

func (c *turnCtx) historyContent(m proto.MsgRow) (string, error) {
	if m.Kind == "brief" && resolvedOutcome(m) {
		return formatConfirmedBrief(m)
	}
	return c.formatMsgContent(m)
}

func resolvedOutcome(m proto.MsgRow) bool {
	return slices.Contains([]string{"approved", "denied", "decided", "confirmed", "revise"}, cardStatus(m.State))
}

func (c *turnCtx) fetchPage(id, before int64, limit int) proto.FetchPage {
	return proto.FetchPage{Request: proto.Request{Type: "fetch", ID: id}, Group: c.s.Group, Before: before, Limit: limit}
}

func fetchFrom(ctx context.Context, h *Host, device string, build func(id int64) any) (proto.Fetched, error) {
	home, ok := h.Home(device)
	if !ok {
		return proto.Fetched{}, errHomeUnreachable
	}
	raw, err := home.Request(ctx, build)
	if err != nil {
		return proto.Fetched{}, errHomeUnreachable
	}
	var refused proto.ErrorResponse
	if proto.Decode(raw, &refused) == nil {
		return proto.Fetched{}, &Error{refused.Err.Code, refused.Err.Message}
	}
	var fetched proto.Fetched
	if proto.Decode(raw, &fetched) != nil {
		return proto.Fetched{}, &Error{"bad_request", "invalid fetch response"}
	}
	return fetched, nil
}

// fetchMsg fetches one message of the group by its id; what names its kind
// in an error.
func fetchMsg[B any](c *turnCtx, id, what string) (msg proto.MessageRow[B, *proto.CardState], err error) {
	build := func(n int64) any {
		return proto.FetchRow{FetchPage: c.fetchPage(n, 0, 1), Row: "msg", RowID: id}
	}
	fetched, err := fetchFrom(context.Background(), c.h, c.s.Home, build)
	if err != nil {
		return msg, err
	}
	if len(fetched.Rows) == 0 {
		return msg, &Error{"not_found", what + " not found"}
	}
	if proto.Decode(fetched.Rows[0], &msg) != nil {
		return msg, &Error{"bad_request", "invalid " + what + " row"}
	}
	return msg, nil
}

func (c *turnCtx) fetchBrief(briefID string) (proto.BriefBody, error) {
	msg, err := fetchMsg[proto.BriefBody](c, briefID, "brief")
	return msg.Body, err
}

func (c *turnCtx) fetchNotes() ([]string, error) {
	build := func(id int64) any {
		return proto.FetchKind{FetchPage: c.fetchPage(id, 0, notePageLimit), Kind: "note"}
	}
	fetched, err := fetchFrom(context.Background(), c.h, c.s.Home, build)
	if err != nil {
		return nil, err
	}
	return decodeNotes(fetched.Rows)
}

func decodeNotes(rawRows []json.RawMessage) ([]string, error) {
	var notes []string
	used := 0
	for _, raw := range rawRows {
		var n proto.NoteRow
		if proto.Decode(raw, &n) != nil {
			return nil, &Error{"bad_request", "invalid note row"}
		}
		if used+len(n.Text) > maxNoteBytes {
			break
		}
		used += len(n.Text)
		notes = append(notes, n.Text)
	}
	return notes, nil
}

func (c *turnCtx) fetchHistory() ([]proto.MsgRow, error) {
	var thread *string
	if c.s.Task != "" {
		task := c.s.Task
		thread = &task
	}
	build := func(id int64) any {
		return proto.FetchThread{FetchPage: c.fetchPage(id, 0, historyLimit), Thread: thread}
	}
	fetched, err := fetchFrom(context.Background(), c.h, c.s.Home, build)
	if err != nil {
		return nil, err
	}
	msgs := make([]proto.MsgRow, len(fetched.Rows))
	for i, raw := range fetched.Rows {
		if proto.Decode(raw, &msgs[i]) != nil {
			return nil, &Error{"bad_request", "invalid history message"}
		}
	}
	slices.Reverse(msgs)
	return msgs, nil
}
