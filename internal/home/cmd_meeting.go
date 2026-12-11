package home

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Design meetings on the group board: post of kind meeting, act start, skip and
// stop, req pass, the meeting finisher, and the Web Push reminder for a pending
// meeting card (planning/contracts/board.md 4.1, 4.2, 4.3, 6.1 to 6.4 and 6.6).

func init() {
	Commands.Add("post/meeting", meetPost)
	Commands.Add("act/start", meetStart)
	Commands.Add("act/skip", meetSkip)
	Commands.Add("act/stop", meetStop)
	Commands.Add("req/pass", meetPass)
	Finishers.Add("meeting", meetFinish)
	wpushExtractors[cfmMeeting] = meetReminder
}

const (
	meetStarted = "started"
	meetSkipped = "skipped"

	meetEndReady   = "ready"
	meetEndRounds  = "rounds"
	meetEndStopped = "stopped"

	meetNoticeEnded = "meeting_ended"

	meetLimited = "limited"

	meetTitleLimit   = 120
	meetMaxAttendees = 4
	meetMaxRounds    = 3
)

func meetPost(s *State, c Command) (Result, *Refusal) {
	if !s.Secretary(c.Who) {
		return Result{}, &Refusal{"forbidden", "only the secretary posts a meeting"}
	}
	var p proto.Post[proto.MeetingSigned]
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	attendees := meetIDs(p.Body.Attendees)
	if !s.meetPostShape(p, attendees) {
		return Result{}, &Refusal{"bad_request", "the meeting does not match the contract"}
	}
	mentions, refusal := s.postMentions(p.Mentions)
	if refusal != nil {
		return Result{}, refusal
	}
	if _, ok := s.People[string(p.Body.Requester)]; !ok {
		return Result{}, &Refusal{"conflict", "the requester of the meeting is no person of the group"}
	}
	return s.meetWritePost(c, p, attendees, mentions)
}

func (s *State) meetPostShape(p proto.Post[proto.MeetingSigned], attendees []string) bool {
	return p.Thread == nil && meetTitleOK(p.Body.Title) && s.meetAttendeesOK(attendees) && meetAdviceOK(p.Body)
}

// meetAdviceOK is the form of the secretary's recommendation: none, or start
// or skip with a reason of one line or none (planning/contracts/board.md 4.2).
func meetAdviceOK(b proto.MeetingSigned) bool {
	if b.Start {
		return b.Recommend == "" && b.Reason == ""
	}
	if b.Recommend == "" {
		return b.Reason == ""
	}
	return (b.Recommend == "start" || b.Recommend == "skip") && profileSkills(b.Reason)
}

func meetTitleOK(title string) bool {
	n := utf8.RuneCountInString(title)
	return n >= 1 && n <= meetTitleLimit && !strings.ContainsAny(title, "\r\n")
}

func (s *State) meetAttendeesOK(attendees []string) bool {
	return len(attendees) >= 1 && len(attendees) <= meetMaxAttendees && s.meetWorkingOnce(attendees)
}

func (s *State) meetWorkingOnce(ids []string) bool {
	for i, id := range ids {
		if !s.briefWorking(id) || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

func meetIDs(ids []proto.ID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

func (s *State) meetWritePost(c Command, p proto.Post[proto.MeetingSigned], attendees, mentions []string) (Result, *Refusal) {
	if p.Body.Req == "" {
		return s.meetWriteNew(c, p, attendees, mentions)
	}
	req, ok := s.Reqs[string(p.Body.Req)]
	if !ok {
		return Result{}, &Refusal{"not_found", "the meeting names no requirement"}
	}
	if s.meetReqBusy(c.Disk, req) {
		return Result{}, &Refusal{"conflict", "the requirement cannot take a meeting now"}
	}
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	req.Cards = append(slices.Clone(req.Cards), string(c.Nonce))
	card := meetCardRow(s, c, p, req.ID, attendees, mentions)
	if p.Body.Start {
		return s.meetLaunch(c, card, req, attendees, true), nil
	}
	return Result{Rows: []Row{RowOf(card), RowOf(req)}}, nil
}

func (s *State) meetWriteNew(c Command, p proto.Post[proto.MeetingSigned], attendees, mentions []string) (Result, *Refusal) {
	if refusal := tskNonceFree(c); refusal != nil {
		return Result{}, refusal
	}
	req, grp := reqNew(s, c, p.Body.Title, string(p.Body.Requester), string(c.Nonce))
	card := meetCardRow(s, c, p, req.ID, attendees, mentions)
	if p.Body.Start {
		res := s.meetLaunch(c, card, req, attendees, true)
		res.Rows = append(res.Rows, RowOf(grp))
		return res, nil
	}
	return Result{Rows: []Row{RowOf(card), RowOf(req), RowOf(grp)}}, nil
}

func (s *State) meetReqBusy(d Disk, req proto.ReqRow) bool {
	return req.ID == s.ID || req.Stage == reqArchived || req.Meeting != nil || meetHasPending(d, req)
}

func meetHasPending(d Disk, req proto.ReqRow) bool {
	for _, id := range req.Cards {
		if card, ok := d.Msg(id); ok && card.Kind == cfmMeeting && briefStatus(card) == cardStatusPending {
			return true
		}
	}
	return false
}

func meetCardRow(s *State, c Command, p proto.Post[proto.MeetingSigned], reqID string, attendees, mentions []string) proto.MsgRow {
	body := proto.MeetingBody{
		Req: reqID, Title: p.Body.Title, Topic: p.Body.Topic,
		Attendees: attendees, Requester: string(p.Body.Requester), Recommend: p.Body.Recommend, Reason: p.Body.Reason, Start: p.Body.Start,
	}
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: string(c.Nonce)}, Group: s.ID, By: c.Who.Member(), Kind: cfmMeeting,
		Timestamp: c.Timestamp, Text: p.Text, Mentions: mentions, Re: (*string)(p.Re), Body: briefJSON(body),
		State: &proto.CardState{Status: cardStatusPending}, Env: &c.Env,
	}
}

func meetStart(s *State, c Command) (Result, *Refusal) {
	act, card, refusal := cardOpenAct(c, cfmMeeting, meetStartArgs)
	if refusal != nil {
		return Result{}, refusal
	}
	attendees, refusal := s.meetStartList(act.Arg)
	if refusal != nil {
		return Result{}, refusal
	}
	return s.meetBegin(c, card, attendees)
}

func meetStartArgs(c Command) bool {
	_, argOK := c.field("arg")
	return argOK && briefAbsent(c, "text")
}

func (s *State) meetStartList(arg string) ([]string, *Refusal) {
	if arg == "" {
		return nil, nil
	}
	attendees := strings.Split(arg, ",")
	if !s.meetAttendeesOK(attendees) {
		return nil, &Refusal{"bad_request", "attendees must name 1 to 4 working AIs of the group, each once"}
	}
	return attendees, nil
}

func (s *State) meetBegin(c Command, card proto.MsgRow, attendees []string) (Result, *Refusal) {
	var body proto.MeetingBody
	json.Unmarshal(card.Body, &body)
	if !s.briefMay(c.Who, body.Requester) {
		return Result{}, &Refusal{"forbidden", "only the requester of the meeting, or an admin, decides it"}
	}
	if briefStatus(card) != cardStatusPending {
		return Result{}, &Refusal{"conflict", "the meeting card is no longer pending"}
	}
	if attendees == nil {
		attendees = body.Attendees
	}
	return s.meetLaunch(c, card, s.Reqs[body.Req], attendees, false), nil
}

func (s *State) meetLaunch(c Command, card proto.MsgRow, req proto.ReqRow, attendees []string, self bool) Result {
	by, at := c.Who.Human, c.Now
	var act *proto.Envelope
	if self {
		by = c.Who.Member()
	} else {
		env := c.Env
		act = &env
	}
	att := slices.Clone(attendees)
	card.State = &proto.CardState{Status: meetStarted, By: &by, At: &at, Act: act, Attendees: &att}
	rows := s.cfmMeetCards(c, card, attendees)
	if req.Stage == reqOffered {
		req.Stage = reqMeeting
	}
	req.Meeting = &proto.ReqMeeting{Card: card.ID, Attendees: attendees, Round: 1, Ready: []string{}, Since: c.Now}
	items := s.meetAdvance(c.Disk, c.Now, &card, &req, 0)
	return Result{Rows: append([]Row{RowOf(card), RowOf(req)}, rows...), Items: items}
}

func (s *State) meetOpen(c Command, status string) (proto.MsgRow, proto.MeetingBody, *Refusal) {
	_, card, refusal := cardOpenAct(c, cfmMeeting, briefBare)
	if refusal != nil {
		return card, proto.MeetingBody{}, refusal
	}
	var body proto.MeetingBody
	json.Unmarshal(card.Body, &body)
	if !s.briefMay(c.Who, body.Requester) {
		return card, body, &Refusal{"forbidden", "only the requester of the meeting, or an admin, decides it"}
	}
	if briefStatus(card) != status {
		return card, body, &Refusal{"conflict", "the meeting card is not in that state"}
	}
	return card, body, nil
}

func meetSkip(s *State, c Command) (Result, *Refusal) {
	card, body, refusal := s.meetOpen(c, cardStatusPending)
	if refusal != nil {
		return Result{}, refusal
	}
	req := s.Reqs[body.Req]
	card = briefDecided(card, c, meetSkipped, nil)
	rows := []Row{RowOf(card)}
	if req.Stage == reqOffered {
		req.Stage = reqPlanning
		rows = append(rows, RowOf(req))
	}
	return Result{Rows: rows, Items: s.briefTold(card.ID)}, nil
}

func meetStop(s *State, c Command) (Result, *Refusal) {
	card, body, refusal := s.meetOpen(c, meetStarted)
	if refusal != nil {
		return Result{}, refusal
	}
	req := s.Reqs[body.Req]
	items := s.meetEnd(&card, &req, meetEndStopped)
	return Result{Rows: []Row{RowOf(card), RowOf(req)}, Items: items}, nil
}

func meetPass(s *State, c Command) (Result, *Refusal) {
	if c.Who.AI == "" {
		return Result{}, &Refusal{"forbidden", "only an AI passes a meeting turn"}
	}
	var p proto.ReqPass
	if refusal := c.Decode(&p); refusal != nil {
		return Result{}, refusal
	}
	req, ok := s.Reqs[string(p.ID)]
	if !ok {
		return Result{}, &Refusal{"not_found", "the pass names no requirement"}
	}
	return s.meetPassTurn(c, req, p.Ready)
}

func (s *State) meetPassTurn(c Command, req proto.ReqRow, ready bool) (Result, *Refusal) {
	if req.Meeting == nil || req.Meeting.At != c.Who.AI {
		return Result{}, &Refusal{"conflict", "it is not this AI's turn in a running meeting"}
	}
	m := *req.Meeting
	if ready {
		m.Ready = append(slices.Clone(m.Ready), c.Who.AI)
	}
	req.Meeting = &m
	return s.meetNextTurn(c.Disk, c.Now, req), nil
}

func (s *State) meetNextTurn(d Disk, now int64, req proto.ReqRow) Result {
	card, _ := d.Msg(req.Meeting.Card)
	idx := slices.Index(s.meetOrder(req.Meeting.Attendees), req.Meeting.At)
	items := s.meetAdvance(d, now, &card, &req, idx+1)
	if req.Meeting == nil {
		return Result{Rows: []Row{RowOf(card), RowOf(req)}, Items: items}
	}
	return Result{Rows: []Row{RowOf(req)}, Items: items}
}

// meetAdvance picks the next eligible speaker from index start in the round,
// wrapping into the next round or ending the meeting when every attendee is
// ready or round 3 finishes.
func (s *State) meetAdvance(d Disk, now int64, card *proto.MsgRow, req *proto.ReqRow, start int) []Item {
	m := *req.Meeting
	order := s.meetOrder(m.Attendees)
	for i := start; ; {
		if i < len(order) {
			if sp := order[i]; s.meetEligible(d, *card, sp) {
				m.At, m.Since = sp, now
				req.Meeting = &m
				return []Item{{AI: sp, Why: boardMeetWhy, Msg: card.ID, Req: req.ID}}
			}
			i++
			continue
		}
		if reason := meetRoundEnd(order, m); reason != "" {
			req.Meeting = &m
			return s.meetEnd(card, req, reason)
		}
		m.Round, m.Ready, i = m.Round+1, []string{}, 0
	}
}

func (s *State) meetOrder(attendees []string) []string {
	if s.Group.Secretary == "" {
		return attendees
	}
	return append(slices.Clone(attendees), s.Group.Secretary)
}

func (s *State) meetEligible(d Disk, card proto.MsgRow, ai string) bool {
	return !s.meetAway(ai) && s.cfmMeetAllowed(d, card, ai)
}

func (s *State) meetAway(ai string) bool {
	m, ok := s.AIs[ai]
	return !ok || m.State == hevOffline || m.State == meetLimited
}

func meetRoundEnd(order []string, m proto.ReqMeeting) string {
	if meetAllReady(order, m.Ready) {
		return meetEndReady
	}
	if m.Round >= meetMaxRounds {
		return meetEndRounds
	}
	return ""
}

func meetAllReady(order, ready []string) bool {
	for _, ai := range order {
		if !slices.Contains(ready, ai) {
			return false
		}
	}
	return true
}

func (s *State) meetEnd(card *proto.MsgRow, req *proto.ReqRow, reason string) []Item {
	rounds := req.Meeting.Round
	var st proto.CardState
	if card.State != nil {
		st = *card.State
	}
	st.Status, st.End, st.Rounds = cfmMeetEnded, &reason, &rounds
	card.State = &st
	req.Meeting = nil
	if req.Stage == reqMeeting {
		req.Stage = reqPlanning
	}
	return s.reqNotice(Item{Code: meetNoticeEnded, Req: req.ID, Msg: card.ID})
}

// meetFinish clears meeting.ready on any requirement whose running meeting saw a
// person write or update a board entry in the result.
func meetFinish(s *State, _ *Command, _ Disk, _ int64, res Result) Result {
	touched := s.meetTouchedReqs(res.Rows)
	if len(touched) == 0 {
		return res
	}
	reqs := reqsAfter(s, res.Rows)
	for _, id := range touched {
		res = meetClearReady(reqs, id, res)
	}
	return res
}

func (s *State) meetTouchedReqs(rows []Row) []string {
	var ids []string
	for _, row := range rows {
		if reqID, ok := s.meetHumanWrote(row); ok {
			ids = append(ids, reqID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (s *State) meetHumanWrote(row Row) (string, bool) {
	entry, ok := row.Value().(proto.BoardRow)
	if !ok {
		return "", false
	}
	_, human := s.People[entry.Ed]
	return entry.Req, human
}

func meetClearReady(reqs map[string]proto.ReqRow, reqID string, res Result) Result {
	req := reqs[reqID]
	if req.Meeting == nil || len(req.Meeting.Ready) == 0 {
		return res
	}
	m := *req.Meeting
	m.Ready = []string{}
	req.Meeting = &m
	reqPut(&res, req)
	return res
}

func meetReminder(s *State, msg proto.MsgRow) wpushEvent {
	var b proto.MeetingBody
	json.Unmarshal(msg.Body, &b)
	return wpushEvent{kind: cfmMeeting, who: wpushWho(s, msg.By), title: wpushTitle(b.Title), users: []string{s.People[b.Requester].User}}
}
