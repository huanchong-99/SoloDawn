package home

import (
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Member status and host events: member status updates an AI member row and
// writes an optional host event as a system message; HostOfflineEvent marks a
// disconnected host's AIs offline (planning/contracts/commands.md sections 1.2
// and 1.9; planning/contracts/messages.md section 2.11;
// planning/contracts/rows.md sections 2 and 4;
// planning/contracts/task-machine.md section 5).

// HostOfflineEvent is the name in Events under which Loop marks a disconnected
// host device's AIs offline; the event value is the device id as a string.
const HostOfflineEvent = "host.offline"

const (
	hevKindSystem     = "system"
	hevOffline        = "offline"
	hevTurnInterrupt  = "turn_interrupted"
	hevRateLimited    = "rate_limited"
	hevLoginInvalid   = "login_invalid"
	hevSessionReplace = "session_replaced"
)

var hevEventReaders = map[string]func(Command, string) (hevEvent, *Refusal){
	hevTurnInterrupt:  hevReader(hevTurnInterrupted),
	hevRateLimited:    hevReader(hevRate),
	hevLoginInvalid:   hevReader(hevLogin),
	hevSessionReplace: hevReader(hevReplaced),
}

func init() {
	Commands.Add("member/status", hevStatus)
	Events.Add(HostOfflineEvent, hevHostOffline)
}

type hevEvent struct {
	code   string
	task   string
	notice bool
	body   any
}

// hevStatus updates an AI member's runtime state, task, path, usage and
// timestamps, and turns an attached host event into a system message and an
// optional secretary notice.
func hevStatus(s *State, c Command) (Result, *Refusal) {
	var p proto.MemberStatus[proto.SystemCode]
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	if !hevOffersFit(p.Offers) {
		return Result{}, &Refusal{"bad_request", "offers holds at most 24 models, each with a name of at most 100 code points and at most 8 efforts"}
	}
	ev, refusal := hevReadEvent(c, p.Event, string(p.ID))
	if refusal != nil {
		return Result{}, refusal
	}
	ai, refusal := s.hevTargetAI(c.Who, string(p.ID))
	if refusal != nil {
		return Result{}, refusal
	}
	return s.hevWriteStatus(c, ai, p, ev)
}

// hevOffersFit says whether the offers of a status, when it has them, are
// within the bounds of the member row's table (planning/contracts/rows.md
// section 2), which is all the home checks of them.
func hevOffersFit(offers *[]proto.ModelOffer) bool {
	return offers == nil || len(*offers) <= offersMost && !slices.ContainsFunc(*offers, hevOfferOver)
}

func hevOfferOver(o proto.ModelOffer) bool {
	return utf8.RuneCountInString(o.Name) > 100 || len(o.Efforts) > 8
}

func hevReadEvent(c Command, raw *proto.SystemCode, ai string) (hevEvent, *Refusal) {
	if raw == nil {
		return hevEvent{}, nil
	}
	read, ok := hevEventReaders[raw.Code]
	if !ok {
		return hevEvent{}, &Refusal{"bad_request", "unknown host event code"}
	}
	return read(c, ai)
}

func hevReader[E any](build func(E, string) hevEvent) func(Command, string) (hevEvent, *Refusal) {
	return func(c Command, ai string) (hevEvent, *Refusal) {
		var p proto.MemberStatus[E]
		if refusal := c.Decode(&p); refusal != nil {
			return hevEvent{}, refusal
		}
		return build(*p.Event, ai), nil
	}
}

func hevTurnInterrupted(ev proto.TurnInterruptedEvent, ai string) hevEvent {
	task := string(ev.Task)
	body := proto.TurnInterruptedBody{
		SystemCode: ev.SystemCode, AI: ai, Reason: ev.Reason, Task: hevPtr(task), Detail: hevPtr(ev.Detail),
	}
	return hevEvent{code: hevTurnInterrupt, task: task, body: body}
}

func hevRate(ev proto.RateLimitedEvent, ai string) hevEvent {
	body := proto.RateLimitedBody{SystemCode: ev.SystemCode, AI: ai, Resets: ev.Resets}
	return hevEvent{code: hevRateLimited, notice: true, body: body}
}

func hevLogin(ev proto.LoginInvalidEvent, ai string) hevEvent {
	body := proto.LoginInvalidBody{SystemCode: ev.SystemCode, AI: ai, Detail: hevPtr(ev.Detail)}
	return hevEvent{code: hevLoginInvalid, notice: true, body: body}
}

func hevReplaced(ev proto.SessionReplacedEvent, ai string) hevEvent {
	task := string(ev.Task)
	body := proto.SessionReplacedBody{SystemCode: ev.SystemCode, AI: ai, Task: hevPtr(task)}
	return hevEvent{code: hevSessionReplace, task: task, body: body}
}

func hevPtr(val string) *string {
	if val == "" {
		return nil
	}
	return &val
}

func (s *State) hevTargetAI(w Who, id string) (proto.AIMemberRow, *Refusal) {
	ai, ok := s.AIs[id]
	if !ok {
		return ai, &Refusal{"not_found", "the group has no such AI member"}
	}
	if !s.Hosts(w, id) {
		return ai, &Refusal{"forbidden", "only the host of the AI reports its status"}
	}
	return ai, nil
}

func (s *State) hevWriteStatus(c Command, ai proto.AIMemberRow, p proto.MemberStatus[proto.SystemCode], ev hevEvent) (Result, *Refusal) {
	ai = hevUpdatedAI(ai, p, c.Now)
	if ev.code == "" {
		return Result{Rows: []Row{RowOf(ai)}}, nil
	}
	rows, refusal := s.hevEventRows(c, ai, ev)
	if refusal != nil {
		return Result{}, refusal
	}
	var items []Item
	if ev.notice {
		items = tskItemCtx{secretary: s.Group.Secretary, noticeMsg: string(c.Nonce)}.items([]TaskItem{{Why: itemNotice, Code: ev.code}})
	}
	return Result{Rows: rows, Items: items}, nil
}

func (s *State) hevEventRows(c Command, ai proto.AIMemberRow, ev hevEvent) ([]Row, *Refusal) {
	var task proto.TaskRow
	if ev.task != "" {
		var ok bool
		if task, ok = s.Tasks[ev.task]; !ok {
			return nil, &Refusal{"not_found", "host event names no task of the group"}
		}
	}
	if refusal := tskNonceFree(c); refusal != nil {
		return nil, refusal
	}
	id := string(c.Nonce)
	if ev.task != "" {
		msg := s.tskThreadSystem(c, id, hevKindSystem, &task, []string{}, ev.body)
		return []Row{RowOf(ai), RowOf(msg), RowOf(task)}, nil
	}
	mentions := []string{}
	if ev.code == hevLoginInvalid {
		mentions = []string{s.human(ai.User)}
	}
	msg := s.tskThreadSystem(c, id, hevKindSystem, nil, mentions, ev.body)
	return []Row{RowOf(ai), RowOf(msg)}, nil
}

func hevUpdatedAI(ai proto.AIMemberRow, p proto.MemberStatus[proto.SystemCode], now int64) proto.AIMemberRow {
	if ai.State != p.State {
		ai.State, ai.Since = p.State, now
	}
	ai.Task = string(p.Task)
	ai.Path = p.Path
	ai.Usage = p.Usage
	ai.LastSeen = now
	grpSetOpt(&ai.Offers, p.Offers)
	return ai
}

// hevHostOffline marks every non-offline AI hosted on a disconnected device as
// offline and clears its active task.
func hevHostOffline(s *State, _ Disk, now int64, event any) Result {
	device, _ := event.(string)
	var rows []Row
	for _, id := range slices.Sorted(maps.Keys(s.AIs)) {
		ai := s.AIs[id]
		if ai.Host == device && ai.State != hevOffline {
			ai.State, ai.Task, ai.Since = hevOffline, "", now
			rows = append(rows, RowOf(ai))
		}
	}
	return Result{Rows: rows}
}
