package home

import (
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The task machine: planning/contracts/task-machine.md as one pure function.
// Step reads a task row and an event and returns the row as the event leaves
// it, with what the home must do beside writing it. It reads no clock, no
// store and no other row: what a row of the table needs from outside the task
// (the group's limits, the pending cards, whether a dependency is done and
// whether the folder is busy) the caller puts into the event.
//
// What stays with the caller: who the sender is (Sender), the checks a table
// row makes on a card or on the group, the fields a command only copies into
// the row (thread.count, thread.last), the bodies of the messages, and the
// fan-out over other tasks: OnReleased for each queued task when a row may
// have freed a dependency or a folder, OnOrphaned for each that depends on a
// cancelled one, OnGroupResume for every task.

// EventKind names the row of the table an event asks for.
type EventKind string

const (
	OnConfirm     EventKind = "confirm"      // row 1: one entry of a confirmed brief; the row is new
	OnStart       EventKind = "start"        // row 2: task start; the row is new
	OnAdd         EventKind = "add"          // row 2b: task add; the row is new
	OnReport      EventKind = "report"       // row 5: post of kind report
	OnReleased    EventKind = "released"     // section 2, "Starting a queued task": a queued task looked at
	OnFail        EventKind = "fail"         // row 10
	OnAssign      EventKind = "assign"       // row 11
	OnPause       EventKind = "pause"        // row 12
	OnResume      EventKind = "resume"       // rows 13 and 13b
	OnCancel      EventKind = "cancel"       // row 15, for the cancelled task
	OnOrphaned    EventKind = "orphaned"     // row 15, for a queued task that depends on the cancelled one
	OnPreempted   EventKind = "preempted"    // row 16
	OnApproval    EventKind = "approval"     // row 17: post of kind approval
	OnApprove     EventKind = "approve"      // row 18: act approve or deny
	OnDecision    EventKind = "decision"     // row 19: post of kind decision naming the task
	OnSettle      EventKind = "settle"       // row 19a: act settle
	OnRefer       EventKind = "refer"        // row 19b: act refer
	OnHandOn      EventKind = "hand_on"      // row 19c, and row 24 for each card it hands on: the timer of asked cards
	OnChoose      EventKind = "choose"       // row 20: act choose
	OnMention     EventKind = "mention"      // row 21: a post by an AI in the thread that mentions an AI, or its board command that wakes an AI for the task
	OnText        EventKind = "text"         // row 22: a post of kind text by a person in the thread, or a person's board command in the task's requirement
	OnQuiet       EventKind = "quiet"        // row 23: the timer found no activity for limits.idle_notice_minutes
	OnGroupResume EventKind = "group_resume" // row 24, for each task of the group
)

// Sender is who sent an event, as the caller has established it.
type Sender uint8

const (
	ByHost      Sender = 1 << iota // the node of the task's assignee, speaking for itself
	BySecretary                    // the group's secretary
	ByAdmin                        // a person with role owner or admin
	ByPerson                       // any other person
	ByAI                           // a working AI of the group; never the secretary, which is BySecretary and nothing else
	ByHome                         // the home itself: a timer, or what follows from another row
	byAssignee                     // Event.Member is the task's assignee
)

// Event is one command or fact, with what its row needs from outside the task.
type Event struct {
	Kind   EventKind
	By     Sender
	Member string // the member the command is by: the AI it is signed for (`as`), else the person
	Now    int64  // the home's clock, in milliseconds

	Limits proto.Limits // the group's limits

	Report   string // row 5: the report message
	Branch   string // row 5: the branch of the report's body, or ""
	Commit   string // row 5: the commit of the report's body, or ""
	Reason   string // row 10: crash or timeout
	Assignee string // row 11: the assignee to set
	Model    string // row 11: the task's model when that assignee offers it, or ""
	Effort   string // row 11: the same of the task's effort
	Blocked  bool   // rows 1, 2b and OnReleased: a dependency of the task is not done
	Busy     bool   // rows 1, 2, 2b and OnReleased: another started task has the folder of the assignee; row 11: of the assignee to set

	Card    PendingCard   // rows 17 and 19: the card posted; rows 18, 19a and 20: the card decided; rows 19b and 19c: the card as it becomes pending
	Asker   string        // rows 18, 19a and 20: the AI that posted the card
	Pending []PendingCard // the task's open cards, oldest first; the card of rows 17 to 20 may be among them
}

// PendingCard is an approval or decision card of the task that nobody has
// decided: one of a person, or a decision card the secretary has first.
type PendingCard struct {
	Kind  string   // approval, decision, or secretary for a decision card that is asked
	Msg   string   // the card's message id
	Who   []string // the people asked: body.approvers, or body.to; none for secretary
	Since int64    // the card's ts
}

// Effects is what the home does beside writing the row: first Retire, then the rest.
type Effects struct {
	Retire []ItemFilter // queued inbox items of the task to delete
	Items  []TaskItem   // inbox items to queue, in this order
	Cards  string       // "expired": every pending card of the task expires; "reassigned": its pending approval cards do
	System string       // the code of the system message to write, or ""
	Main   bool         // the system message goes in the main line (row 21); otherwise in the task's thread
	Reason string       // with System task_failed: failures
}

// TaskItem is an inbox item about the task (planning/contracts/datachannel.md section 6).
// The caller adds the message its row names.
type TaskItem struct {
	Why  string
	AI   string // the member it is for; a notice has none, it is the secretary's
	Code string // why notice: the case (task-machine.md section 5)
}

// ItemFilter selects queued inbox items of the task. An empty field selects every value.
type ItemFilter struct {
	AI  string
	Why string
}

// TaskRefusal is the error of a refused event; its text is the error code of
// the answer (planning/contracts/datachannel.md section 9).
type TaskRefusal string

func (r TaskRefusal) Error() string { return string(r) }

const (
	RefusedConflict  TaskRefusal = "conflict"  // the task is not in a state that allows this
	RefusedPaused    TaskRefusal = "paused"    // an active task would allow it, and this one is paused
	RefusedForbidden TaskRefusal = "forbidden" // this sender may not do this, or not while the task is as it is
)

const (
	taskQueued    = "queued"
	taskActive    = "active"
	taskPaused    = "paused"
	taskFailed    = "failed"
	taskDone      = "done"
	taskCancelled = "cancelled"

	waitDepends   = "depends"
	waitBusy      = "busy"
	waitApproval  = "approval"
	waitDecision  = "decision"
	waitSecretary = "secretary"
	waitManual    = "manual"
	waitRounds    = "rounds"
	waitPreempted = "preempted"

	itemAssign  = "assign"
	itemResume  = "resume"
	itemDecided = "decided"
	itemNotice  = "notice"
)

var (
	statesNew     = []string{""} // the row has no state yet
	statesRunning = []string{taskActive, taskPaused}
	statesStarted = []string{taskActive, taskPaused, taskFailed}             // the task has its folder
	statesOpen    = []string{taskQueued, taskActive, taskPaused, taskFailed} // not final
	statesActive  = []string{taskActive}

	waitsOfCards = []string{"", waitConfirm, waitApproval, waitDecision, waitSecretary} // no wait, or a card wait
	workItems    = []string{itemAssign, itemResume}
)

// taskRule is one line of the table: who may send the event, when, and what it does.
type taskRule struct {
	by       Sender
	states   []string             // the states that allow it; none means any
	also     func(*taskMove) bool // what else must hold
	do       func(*taskMove)
	orPaused bool // answered paused, not conflict, when only the pause stands in its way (section 2)
}

// An event with several lines takes the first whose sender and condition hold.
var taskRules = map[EventKind][]taskRule{
	OnConfirm:  {{by: ByAdmin | ByPerson, states: statesNew, do: (*taskMove).create}},
	OnStart:    {{by: ByAI, states: statesNew, do: (*taskMove).start}},
	OnAdd:      {{by: BySecretary, states: statesNew, do: (*taskMove).create}},
	OnReport:   {{by: byAssignee, states: statesRunning, do: (*taskMove).submitted}},
	OnReleased: {{by: ByHome, states: []string{taskQueued}, do: (*taskMove).judge}},
	OnFail:     {{by: ByHost, states: statesActive, do: (*taskMove).crashed, orPaused: true}},
	OnAssign: {
		{by: BySecretary, states: []string{taskQueued, taskActive, taskPaused}, also: (*taskMove).folderFree, do: (*taskMove).assign},
		{by: ByAdmin, states: statesOpen, also: (*taskMove).folderFree, do: (*taskMove).assign},
	},
	OnPause: {{by: BySecretary | ByAdmin, states: statesActive, do: (*taskMove).pauseByHand, orPaused: true}},
	OnResume: {
		{by: BySecretary, states: []string{taskPaused}, also: (*taskMove).notByRounds, do: (*taskMove).resume},
		{by: ByAdmin, states: []string{taskPaused, taskFailed}, do: (*taskMove).resume},
		{by: ByHost, states: []string{taskPaused}, also: (*taskMove).preempted, do: (*taskMove).activate},
	},
	OnCancel:      {{by: BySecretary | ByAdmin, states: statesOpen, do: (*taskMove).cancel}},
	OnOrphaned:    {{by: ByHome, states: []string{taskQueued}, do: (*taskMove).orphaned}},
	OnPreempted:   {{by: ByHost, states: statesActive, do: (*taskMove).preempt, orPaused: true}},
	OnApproval:    {{by: byAssignee, states: statesActive, do: (*taskMove).approval, orPaused: true}},
	OnApprove:     {{by: ByAdmin | ByPerson, do: (*taskMove).decided}},
	OnDecision:    {{by: BySecretary | ByAI, states: statesOpen, do: (*taskMove).decision}},
	OnSettle:      {{by: BySecretary, do: (*taskMove).chosen}},
	OnRefer:       {{by: BySecretary, do: (*taskMove).handed}},
	OnHandOn:      {{by: ByHome, do: (*taskMove).handed}},
	OnChoose:      {{by: ByAdmin | ByPerson, do: (*taskMove).chosen}},
	OnMention:     {{by: BySecretary | ByAI, do: (*taskMove).mention}},
	OnText:        {{by: ByAdmin | ByPerson, do: (*taskMove).text}},
	OnQuiet:       {{by: ByHome, states: statesActive, also: (*taskMove).idle, do: (*taskMove).quiet}},
	OnGroupResume: {{by: ByHome, do: (*taskMove).groupResume}},
}

// taskMove is one step in the making: the row, changed in place, and its effects.
type taskMove struct {
	t       proto.TaskRow
	e       Event
	x       Effects
	by      Sender        // e.By, with the roles e.Member holds in the task
	pending []PendingCard // the cards still pending once this event is applied
}

// Step applies an event to a task row. A refused event changes nothing and
// returns a TaskRefusal.
func Step(t proto.TaskRow, e Event) (proto.TaskRow, Effects, error) {
	m := taskMove{t: t, e: e, by: taskSender(t, e), pending: e.Pending}
	rule, err := m.rule()
	if err != nil {
		return t, Effects{}, err
	}
	rule.do(&m)
	return m.t, m.x, nil
}

// taskSender is who sent the event, with the role its member holds in the task.
func taskSender(t proto.TaskRow, e Event) Sender {
	by := e.By
	if e.Member != "" && e.Member == t.Assignee {
		by |= byAssignee
	}
	return by
}

// rule finds the line that allows the event, or how the event is refused.
// The sender comes first: an event no line gives to this sender is forbidden,
// and so is one the task allows from another sender only.
func (m *taskMove) rule() (taskRule, error) {
	rules := taskRules[m.e.Kind]
	if i := slices.IndexFunc(rules, m.allows); i >= 0 {
		return rules[i], nil
	}
	if !slices.ContainsFunc(rules, m.named) || slices.ContainsFunc(rules, m.holds) {
		return taskRule{}, RefusedForbidden
	}
	return taskRule{}, m.refusal(rules)
}

// refusal is paused when a line marked for it would allow the event without
// the pause, else conflict.
func (m *taskMove) refusal(rules []taskRule) TaskRefusal {
	active := *m
	active.t.State, active.t.Wait = taskActive, m.cardWait()
	if m.t.State == taskPaused && slices.ContainsFunc(rules, active.pausedOnly) {
		return RefusedPaused
	}
	return RefusedConflict
}

func (m *taskMove) pausedOnly(r taskRule) bool { return r.orPaused && m.allows(r) }

func (m *taskMove) allows(r taskRule) bool { return m.named(r) && m.holds(r) }

// named says whether the line gives the event to this sender.
func (m *taskMove) named(r taskRule) bool { return r.by&m.by != 0 }

// holds says whether the task is as the line asks.
func (m *taskMove) holds(r taskRule) bool {
	return taskIn(r.states, m.t.State) && (r.also == nil || r.also(m))
}

func taskIn(set []string, v string) bool { return len(set) == 0 || slices.Contains(set, v) }

// The conditions beside state.

func (m *taskMove) notByRounds() bool { return m.waitKind() != waitRounds }

func (m *taskMove) preempted() bool { return m.waitKind() == waitPreempted }

func (m *taskMove) idle() bool { return m.t.Wait == nil }

// folderFree is the refusal of row 11: a started task is never given to an
// assignee whose folder is busy with another task.
func (m *taskMove) folderFree() bool { return !m.e.Busy || m.t.State == taskQueued }

// cardsDecide says whether a card may set or clear the wait (section 2).
func (m *taskMove) cardsDecide() bool {
	return m.t.State == taskActive && slices.Contains(waitsOfCards, m.waitKind())
}

func (m *taskMove) waitKind() string {
	if m.t.Wait == nil {
		return ""
	}
	return m.t.Wait.Kind
}

// The building blocks.

func (m *taskMove) waitFor(kind string) *proto.TaskWait {
	return &proto.TaskWait{Kind: kind, Since: m.e.Now}
}

// cardWait is the wait of a task that waits for nothing else: its oldest
// pending approval card, else its oldest pending decision card, else its
// oldest asked one, else none.
func (m *taskMove) cardWait() *proto.TaskWait {
	for _, kind := range []string{waitApproval, waitDecision, waitSecretary} {
		for _, c := range m.pending {
			if c.Kind == kind {
				return taskCardWait(c)
			}
		}
	}
	return nil
}

func taskCardWait(c PendingCard) *proto.TaskWait {
	return &proto.TaskWait{Kind: c.Kind, Msg: c.Msg, Who: c.Who, Since: c.Since}
}

// posted is the card the event posts.
func (m *taskMove) posted(kind string) PendingCard {
	c := m.e.Card
	c.Kind = kind
	return c
}

// forget drops cards that stop being pending in this step.
func (m *taskMove) forget(gone func(PendingCard) bool) {
	m.pending = slices.DeleteFunc(slices.Clone(m.pending), gone)
}

// settle ends a wait of one of these kinds by recomputing an active task's wait.
func (m *taskMove) settle(kinds ...string) {
	if slices.Contains(kinds, m.waitKind()) {
		m.t.Wait = m.cardWait()
	}
}

// queue adds an inbox item. A work item goes to an active task only; the
// task gets it when it becomes active.
func (m *taskMove) queue(it TaskItem) {
	if m.t.State != taskActive && slices.Contains(workItems, it.Why) {
		return
	}
	m.x.Items = append(m.x.Items, it)
}

func (m *taskMove) notice(code string) { m.queue(TaskItem{Why: itemNotice, Code: code}) }

// told is the notice of a person's change to the task (section 5): the
// secretary takes what a person decided and does not undo it.
func (m *taskMove) told(code string) {
	if m.by&ByAdmin != 0 {
		m.notice(code)
	}
}

func (m *taskMove) retire(f ItemFilter) { m.x.Retire = append(m.x.Retire, f) }

// activate makes the task active with the wait it has then.
func (m *taskMove) activate() {
	m.t.State, m.t.Wait = taskActive, m.cardWait()
}

// pause is the pause of rows 12, 16 and 21.
func (m *taskMove) pause(kind string) {
	m.t.State, m.t.Wait = taskPaused, m.waitFor(kind)
}

// strike counts a failure. At the limit the task stops (row 14) and the item is not sent.
func (m *taskMove) strike(it TaskItem) {
	m.t.Failures++
	if m.t.Failures >= m.e.Limits.Failures {
		m.stop("failures")
		return
	}
	m.queue(it)
}

// stop is row 14.
func (m *taskMove) stop(reason string) {
	m.t.State, m.t.Wait = taskFailed, nil
	m.x.System, m.x.Reason = "task_failed", reason
	m.notice("task_failed")
}

// forgive starts the failure counter of R-63 again (rows 11 and 13, from failed).
func (m *taskMove) forgive() {
	m.t.Failures = 0
}

// end makes the task final (rows 5 and 15).
func (m *taskMove) end(state string) {
	now := m.e.Now
	m.t.State, m.t.Wait, m.t.Stats.Ended = state, nil, &now
	m.x.Cards = "expired"
}

// The rows.

// create is row 1, and row 2b: the caller made the row of the task.
func (m *taskMove) create() {
	m.t.State = taskQueued
	m.judge()
}

// start is row 2.
func (m *taskMove) start() {
	m.t.State, m.t.Assignee = taskQueued, m.e.Member
	m.judge()
	m.notice("task_started")
}

// judge is "Starting a queued task" (section 2): the task starts unless a
// dependency is not done or its folder is busy, which its wait then says.
func (m *taskMove) judge() {
	switch {
	case m.e.Blocked:
		m.hold(waitDepends)
	case m.e.Busy:
		m.hold(waitBusy)
	default:
		m.t.Stats.Started = m.e.Now
		m.activate()
		m.queue(TaskItem{Why: itemAssign, AI: m.t.Assignee})
	}
}

// hold keeps a queued task waiting. A wait that says the same already stays
// as it is, with its since.
func (m *taskMove) hold(kind string) {
	if m.waitKind() != kind {
		m.t.Wait = m.waitFor(kind)
	}
}

// submitted is row 5: the report finishes the task directly.
func (m *taskMove) submitted() {
	m.t.Report, m.t.Branch, m.t.Commit, m.t.Failures = m.e.Report, m.e.Branch, m.e.Commit, 0
	m.end(taskDone)
	m.x.System = "task_done"
	m.notice("task_done")
}

// crashed is row 10.
func (m *taskMove) crashed() { m.strike(TaskItem{Why: itemNotice, Code: m.e.Reason}) }

// assign is row 11.
func (m *taskMove) assign() {
	was := *m
	m.setAssignee()
	if was.t.State == taskFailed {
		m.forgive()
		m.activate()
	}
	if m.t.Assignee != was.t.Assignee || was.t.State == taskFailed {
		m.queue(TaskItem{Why: itemAssign, AI: m.t.Assignee})
	}
}

// setAssignee gives the task to another AI, with what it offers of the task's
// model and effort: the thread records it, the cards the old one asked with
// are reassigned, so an approval wait ends, and its queued items are retired.
func (m *taskMove) setAssignee() {
	old := m.t.Assignee
	if m.e.Assignee == "" || m.e.Assignee == old {
		return
	}
	m.t.Assignee, m.t.Model, m.t.Effort = m.e.Assignee, m.e.Model, m.e.Effort
	m.x.Cards, m.x.System = "reassigned", "reassigned"
	m.told("reassigned")
	m.retire(ItemFilter{AI: old})
	m.forget(func(c PendingCard) bool { return c.Kind == waitApproval })
	m.settle(waitApproval)
}

// pauseByHand is row 12: the wait says who paused.
func (m *taskMove) pauseByHand() {
	m.pause(waitManual)
	m.t.Wait.By = m.e.Member
	m.told("paused")
}

// resume is row 13; row 13b is activate alone.
func (m *taskMove) resume() {
	if m.t.State == taskFailed {
		m.forgive()
	}
	if m.waitKind() == waitRounds {
		m.t.Thread.Rounds = 0
	}
	m.activate()
	m.queue(TaskItem{Why: itemResume, AI: m.t.Assignee})
	m.told("resumed")
}

// cancel is row 15 for the cancelled task.
func (m *taskMove) cancel() {
	m.end(taskCancelled)
	m.retire(ItemFilter{})
	m.told("cancelled")
}

// orphaned is row 15 for a queued task that depends on the cancelled one.
func (m *taskMove) orphaned() { m.notice("dependency_cancelled") }

// preempt is row 16.
func (m *taskMove) preempt() {
	m.pause(waitPreempted)
	m.x.System = "preempted"
}

// approval is row 17: the card is the newest pending one, and the wait is
// recomputed, so an older pending approval keeps it.
func (m *taskMove) approval() {
	if m.cardsDecide() {
		m.pending = append(slices.Clone(m.pending), m.posted(waitApproval))
		m.t.Wait = m.cardWait()
	}
}

// decided is row 18, and the part of row 20 that is the same.
func (m *taskMove) decided() {
	m.forget(func(c PendingCard) bool { return c.Msg == m.e.Card.Msg })
	if m.cardsDecide() {
		m.t.Wait = m.cardWait()
	}
	m.queue(TaskItem{Why: itemDecided, AI: m.e.Asker})
}

// decision is row 19: the card's kind is secretary when it is asked.
func (m *taskMove) decision() {
	if m.t.State == taskActive && m.t.Wait == nil {
		m.t.Wait = taskCardWait(m.e.Card)
	}
}

// handed is rows 19b and 19c: the asked card is pending in its place among
// the open cards, and the wait is recomputed.
func (m *taskMove) handed() {
	m.pending = taskSwapCard(m.pending, m.e.Card)
	if m.cardsDecide() {
		m.t.Wait = m.cardWait()
	}
}

// taskSwapCard puts card in the place of the open card with its id.
func taskSwapCard(pending []PendingCard, card PendingCard) []PendingCard {
	out := slices.Clone(pending)
	for i, c := range out {
		if c.Msg == card.Msg {
			out[i] = card
		}
	}
	return out
}

// chosen is rows 19a and 20.
func (m *taskMove) chosen() {
	m.decided()
	if m.t.Assignee != m.e.Asker {
		m.queue(TaskItem{Why: itemDecided, AI: m.t.Assignee})
	}
}

// mention is row 21.
func (m *taskMove) mention() {
	m.t.Thread.Rounds++
	if m.t.Thread.Rounds < m.e.Limits.Rounds || m.t.State != taskActive {
		return
	}
	m.pause(waitRounds)
	m.x.System, m.x.Main = "rounds_limit", true
	m.notice("rounds_limit")
}

// text is row 22.
func (m *taskMove) text() {
	m.t.Thread.Rounds = 0
	if m.waitKind() == waitRounds {
		m.activate()
	}
}

// quiet is row 23.
func (m *taskMove) quiet() { m.notice("quiet") }

// groupResume is row 24. The row does not change.
func (m *taskMove) groupResume() {
	if m.t.Wait == nil {
		m.queue(TaskItem{Why: itemResume, AI: m.t.Assignee})
	}
}
