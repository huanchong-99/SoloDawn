package home

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// A decision goes through the secretary first (planning/contracts/
// messages.md 3.3; planning/contracts/task-machine.md rows 19 to 20 and 24):
// a card is created asked when the secretary may settle it, the secretary
// settles or refers it, and a timer hands it on to the people after 5
// minutes by the home's clock.

func init() {
	Commands.Add("act/settle", cardSettle)
	Commands.Add("act/refer", cardRefer)
	Timers.Add("asked", cardAskedTimer)
	Finishers.Add("asked", cardAskedFinish)
}

const (
	cardAskedCode = "decision_asked"
	cardAskedMS   = 300_000 // 5 minutes
	// cardOpinionLimit is the most bytes of the text of a settle or refer,
	// as JSON text in its payload.
	cardOpinionLimit = 512
)

// cardStatusOf is the status a decision card of w for the people in to is
// created with: asked when the four conditions of rule 1 hold.
func (s *State) cardStatusOf(w Who, to []string) string {
	sec, ok := s.AIs[s.Group.Secretary]
	if ok && w.AI != s.Group.Secretary && sec.State != hevOffline && sec.State != btimerLimitedState && s.cardOwnerMay(to) {
		return cardStatusAsked
	}
	return cardStatusPending
}

// cardOwnerMay reports whether the secretary's owner could choose a card for
// the people in to.
func (s *State) cardOwnerMay(to []string) bool {
	owner := s.AIs[s.Group.Secretary].User
	return s.cardMayChoose(Who{User: owner, Human: s.human(owner)}, to)
}

// cardAskedItems is the notice of a card created asked, for the secretary.
func (s *State) cardAskedItems(spec cardPostSpec, card proto.MsgRow) []Item {
	if spec.status != cardStatusAsked {
		return nil
	}
	return []Item{{AI: s.Group.Secretary, Why: itemNotice, Code: cardAskedCode, Task: spec.taskID, Msg: card.ID}}
}

// cardSettle is row 19a: the secretary decides the card within its owner's
// authority, judged again now.
func cardSettle(s *State, c Command) (Result, *Refusal) {
	act, card, refusal := cardOpenAct(c, cardKindDecision, cardOpinion)
	if refusal != nil {
		return Result{}, refusal
	}
	var body proto.DecisionBody
	json.Unmarshal(card.Body, &body)
	if !cardHasOption(body.Options, act.Arg) {
		return Result{}, &Refusal{"bad_request", "settle must name an option of the decision card"}
	}
	if !s.Secretary(c.Who) || !s.cardOwnerMay(body.To) {
		return Result{}, &Refusal{"forbidden", "only the secretary settles a card, and only one its owner could choose"}
	}
	if refusal := cardAsked(card); refusal != nil {
		return Result{}, refusal
	}
	body.Opinion, body.Settled = act.Text, true
	card.Body = briefJSON(body)
	decided := cardActed(card, c, cardStatusDecided, cardOpt(act.Arg), nil)
	return s.cardFinishAct(c, decided, cardTaskStr(body.Task), OnSettle, BySecretary, body.To, card.By), nil
}

// cardRefer is row 19b: the secretary leaves the card to the people with
// its opinion, and they are reminded now.
func cardRefer(s *State, c Command) (Result, *Refusal) {
	act, card, refusal := cardOpenAct(c, cardKindDecision, cardReferFields)
	if refusal != nil {
		return Result{}, refusal
	}
	if !s.Secretary(c.Who) {
		return Result{}, &Refusal{"forbidden", "only the secretary refers a card"}
	}
	if refusal := cardAsked(card); refusal != nil {
		return Result{}, refusal
	}
	row, open := cardPendingRow(card, act.Text)
	rows := []Row{RowOf(row)}
	if task := tskReadCard(card).Task; task != "" {
		rows = append(rows, s.cardHandTask(c.Disk, task, []PendingCard{open}, BySecretary, OnRefer, c.Now)...)
	}
	return Result{Rows: rows}, nil
}

// cardOpinion says whether an act carries the secretary's opinion: a text
// of 1 to cardOpinionLimit bytes as JSON text.
func cardOpinion(c Command) bool {
	text, ok := c.field("text")
	return ok && text != "" && len(briefJSON(text)) <= cardOpinionLimit
}

func cardReferFields(c Command) bool {
	return briefAbsent(c, "arg") && cardOpinion(c)
}

func cardAsked(card proto.MsgRow) *Refusal {
	if briefStatus(card) != cardStatusAsked {
		return &Refusal{"conflict", "the decision card is not asked"}
	}
	return nil
}

// cardPendingRow is an asked card as it becomes pending, with the opinion
// of a refer, and the open card the task machine then reads.
func cardPendingRow(card proto.MsgRow, opinion string) (proto.MsgRow, PendingCard) {
	var body proto.DecisionBody
	json.Unmarshal(card.Body, &body)
	body.Opinion = opinion
	card.Body = briefJSON(body)
	card.State = &proto.CardState{Status: cardStatusPending}
	return card, PendingCard{Kind: cardKindDecision, Msg: card.ID, Who: body.To, Since: card.Timestamp}
}

// cardHandTask steps a task through the cards of it that become pending, in
// their order, and returns its row when that changed.
func (s *State) cardHandTask(d Disk, taskID string, opened []PendingCard, by Sender, on EventKind, now int64) []Row {
	task := s.Tasks[taskID]
	moved, pending := task, tskPending(d, taskID)
	for _, open := range opened {
		moved, _, _ = Step(moved, Event{Kind: on, By: by, Now: now, Card: open, Pending: pending})
		pending = taskSwapCard(pending, open)
	}
	if reflect.DeepEqual(moved, task) {
		return nil
	}
	return []Row{RowOf(moved)}
}

// cardAskedTimer is row 19c. It is silent while the group is paused.
func cardAskedTimer(s *State, d Disk, now int64) Result {
	if s.Group.Paused != nil {
		return Result{}
	}
	return s.cardHandOn(d, now)
}

// cardHandOn makes every card that has been asked for 5 minutes by the
// home's clock pending: rows 19c and 24.
func (s *State) cardHandOn(d Disk, now int64) Result {
	var res Result
	byTask := map[string][]PendingCard{}
	for _, card := range d.Asked(now - cardAskedMS) {
		row, open := cardPendingRow(card, "")
		res.Rows = append(res.Rows, RowOf(row))
		if task := tskReadCard(card).Task; task != "" {
			byTask[task] = append(byTask[task], open)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(byTask)) {
		res.Rows = append(res.Rows, s.cardHandTask(d, id, byTask[id], ByHome, OnHandOn, now)...)
	}
	return res
}

// cardAskedFinish retires the queued decision_asked notice of a card that
// leaves asked in the result: handed on, decided, or expired.
func cardAskedFinish(_ *State, _ *Command, d Disk, _ int64, res Result) Result {
	left := cardLeftAsked(res.Rows)
	if len(left) == 0 {
		return res
	}
	for _, it := range d.Queued() {
		if it.Why == itemNotice && it.Msg != nil && slices.Contains(left, *it.Msg) {
			res.Retire = append(res.Retire, it.ID)
		}
	}
	return res
}

// cardLeftAsked are the decision cards of rows that are not asked.
func cardLeftAsked(rows []Row) []string {
	var left []string
	for _, r := range rows {
		if msg, ok := r.Value().(proto.MsgRow); ok && msg.Kind == cardKindDecision && briefStatus(msg) != cardStatusAsked {
			left = append(left, msg.ID)
		}
	}
	return left
}
