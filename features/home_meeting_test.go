//go:build acceptance

package features

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["home_meeting"] = func(sc *godog.ScenarioContext, _ fixtures) {
		homeMeetSteps(sc, &homeMeetWorld{b: homeBoard(sc)})
	}
}

type homeMeetWorld struct {
	b           *homeBoardWorld
	card        string
	req         string
	confirmCard string
	beforeReady []string
	entrySeq    int
}

func homeMeetSteps(sc *godog.ScenarioContext, w *homeMeetWorld) {
	sc.Step(`^the secretary posts a meeting card "([^"]*)" with topic "([^"]*)" and attendees "([^"]*)"$`, w.homeMeetPost)
	sc.Step(`^the secretary posts a direct-start meeting card "([^"]*)" with topic "([^"]*)" and attendees "([^"]*)"$`, w.homeMeetPostDirect)
	sc.Step(`^the board home holds requirement (REQ-\d+) "([^"]*)" at stage "([^"]*)" with requester (\w+), cap (\d+) and the card in its cards$`, w.homeMeetCheckReq)
	sc.Step(`^the meeting card is "([^"]*)" in the main line and mentions (\w+)$`, w.homeMeetCheckCard)
	sc.Step(`^a meeting card posted by "([^"]*)" is refused with "([^"]*)"$`, w.homeMeetPostByRefused)
	sc.Step(`^a meeting card with no attendee is refused with "([^"]*)"$`, w.homeMeetPostEmptyAtt)
	sc.Step(`^a meeting card with 5 attendees is refused with "([^"]*)"$`, w.homeMeetPostFiveAtt)
	sc.Step(`^a meeting card that names the secretary as an attendee is refused with "([^"]*)"$`, w.homeMeetPostSecAtt)
	sc.Step(`^a meeting card that names "([^"]*)" twice is refused with "([^"]*)"$`, w.homeMeetPostDupAtt)
	sc.Step(`^a second meeting card for (REQ-\d+) is refused with "([^"]*)"$`, w.homeMeetPostSecond)
	sc.Step(`^a meeting card for a requirement that does not exist is refused with "([^"]*)"$`, w.homeMeetPostMissingReq)

	sc.Step(`^(a board home with )?a pending meeting card for (REQ-\d+) that proposes "([^"]*)"$`, w.homeMeetSeedPending)
	sc.Step(`^(\w+) starts the meeting(?: with "([^"]*)")?$`, w.homeMeetStart)
	sc.Step(`^the card is "([^"]*)" by (\w+) with attendees "([^"]*)"$`, w.homeMeetCheckStartedCard)
	sc.Step(`^(REQ-\d+) is at stage "([^"]*)", round (\d+), and it is the turn of (the secretary|"[^"]*")$`, w.homeMeetCheckReqTurn)
	sc.Step(`^(the secretary|"[^"]*") passes with ready (true|false)$`, w.homeMeetPass)
	sc.Step(`^it is the turn of (the secretary|"[^"]*")$`, func(who string) error { return w.homeMeetCheckTurnOnly(who, "") })
	sc.Step(`^it is the turn of (the secretary|"[^"]*") in (REQ-\d+)$`, w.homeMeetCheckTurnOnly)
	sc.Step(`^it is the turn of (the secretary|"[^"]*") and the board home has queued "([^"]*)"$`, w.homeMeetCheckTurnQueued)
	sc.Step(`^it is the turn of (the secretary|"[^"]*")(?: in (REQ-\d+))?, "([^"]*)" is not ready, and the board home has queued "([^"]*)"$`, w.homeMeetCheckTurnNotReadyQueued)
	sc.Step(`^it is the turn of (the secretary|"[^"]*") and "([^"]*)" is not ready$`, w.homeMeetCheckTurnNotReady)
	sc.Step(`^(REQ-\d+) is in round (\d+), it is the turn of "([^"]*)" and nobody is ready$`, w.homeMeetCheckRoundTurnNoReady)

	sc.Step(`^a meeting of (REQ-\d+) in round (\d+) with attendees "([^"]*)"(?: in which "([^"]*)" (is offline|is limited|has passed ready))?$`, w.homeMeetSeedRunning)
	sc.Step(`^the card is "([^"]*)" with end "([^"]*)" and rounds (\d+)$`, func(status, end string, rounds int) error {
		return w.homeMeetCheckEnded("", status, end, rounds)
	})
	sc.Step(`^the card is "([^"]*)" with end "([^"]*)" and rounds (\d+) without an act$`, w.homeMeetCheckEndedNoAct)
	sc.Step(`^the card of (REQ-\d+) is "([^"]*)" with end "([^"]*)" and rounds (\d+)$`, w.homeMeetCheckEnded)
	sc.Step(`^(REQ-\d+) has no meeting and is at stage "([^"]*)"$`, w.homeMeetCheckNoMeetingStage)

	sc.Step(`^a start by (Bob|"[^"]*") is refused with "([^"]*)"$`, w.homeMeetStartByRefused)
	sc.Step(`^a start with "([^"]*)" is refused with "([^"]*)"$`, w.homeMeetStartArgRefused)
	sc.Step(`^a stop is refused with "([^"]*)"$`, func(code string) error { return w.homeMeetActRefused("Alex", "stop", "", code) })
	sc.Step(`^a start is refused with "([^"]*)"$`, func(code string) error { return w.homeMeetActRefused("Alex", "start", "", code) })
	sc.Step(`^Alex skips the meeting$`, w.homeMeetSkip)
	sc.Step(`^the card is "([^"]*)" by (\w+), (REQ-\d+) is at stage "([^"]*)" and the board home has queued "([^"]*)"$`, w.homeMeetCheckSkipped)
	sc.Step(`^Alex stops the meeting$`, w.homeMeetStop)

	sc.Step(`^Alex starts nothing and the timers run$`, func() error { return w.b.tick() })
	sc.Step(`^with the group paused (\d+) more minutes change nothing$`, w.homeMeetPausedNoChange)

	sc.Step(`^a pass by (Alex|"[^"]*") is refused with "([^"]*)"$`, w.homeMeetPassRefused)
	sc.Step(`^a pass for a requirement without a meeting is refused with "([^"]*)"$`, w.homeMeetPassNoMeeting)

	sc.Step(`^a result holds a board entry of (REQ-\d+) whose version (Alex|"[^"]*") wrote$`, w.homeMeetBoardWrite)
	sc.Step(`^nobody is ready in the meeting of (REQ-\d+)$`, w.homeMeetCheckNobodyReady)
	sc.Step(`^nobody was removed from ready by it$`, w.homeMeetCheckNobodyRemoved)

	sc.Step(`^a board home in which "([^"]*)" belongs to (\w+) on a personal account$`, w.homeMeetColleagueHome)
	sc.Step(`^the board home holds a pending confirm card "([^"]*)" for "([^"]*)" to (\w+) whose request is the meeting card$`, w.homeMeetCheckConfirmCard)
	sc.Step(`^(\w+) confirms the card$`, w.homeMeetConfirmCard)
	sc.Step(`^the meeting ends and the timers run$`, w.homeMeetEndAndTick)
	sc.Step(`^no confirm card of that meeting is pending$`, w.homeMeetNoPendingConfirm)
}

func homeMeetList(csv string) []string {
	if strings.TrimSpace(csv) == "" {
		return []string{}
	}
	parts := strings.Split(csv, ",")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

func homeMeetUnquote(s string) string {
	if s == "the secretary" {
		return "secretary"
	}
	return strings.Trim(s, `"`)
}

func (w *homeMeetWorld) homeMeetIDs(names []string) []proto.ID {
	out := make([]proto.ID, len(names))
	for i, name := range names {
		out[i] = proto.ID(w.b.id(name))
	}
	return out
}

func (w *homeMeetWorld) homeMeetPostAs(by, title, topic string, attendees []proto.ID, reqID string, start bool) error {
	h := w.b.header("post", by)
	w.card = string(h.Nonce)
	body := proto.MeetingSigned{
		Title: title, Topic: topic, Attendees: attendees, Requester: proto.ID(w.b.id("Alex")), Req: proto.ID(reqID), Start: proto.True(start),
	}
	return w.b.send(by, proto.Post[proto.MeetingSigned]{
		HomeCommand: h, Kind: "meeting", Mentions: []proto.ID{proto.ID(w.b.id("Alex"))}, Body: body,
	})
}

func (w *homeMeetWorld) homeMeetPost(title, topic, attendees string) error {
	return w.homeMeetPostWithStart(title, topic, attendees, false)
}

func (w *homeMeetWorld) homeMeetPostDirect(title, topic, attendees string) error {
	return w.homeMeetPostWithStart(title, topic, attendees, true)
}

func (w *homeMeetWorld) homeMeetPostWithStart(title, topic, attendees string, start bool) error {
	if err := w.homeMeetPostAs("secretary", title, topic, w.homeMeetIDs(homeMeetList(attendees)), "", start); err != nil {
		return err
	}
	if err := w.b.answered(""); err != nil {
		return err
	}
	card, err := w.b.msg(w.card)
	if err != nil {
		return err
	}
	var body proto.MeetingBody
	if err := json.Unmarshal(card.Body, &body); err != nil {
		return err
	}
	var req proto.ReqRow
	if err := w.b.row("req", body.Req, &req); err != nil {
		return err
	}
	label := fmt.Sprintf("REQ-%d", req.Num)
	w.req = req.ID
	w.b.ids[label] = req.ID
	w.b.ids["meeting "+label] = w.card
	return nil
}

func (w *homeMeetWorld) homeMeetCheckReq(label, title, stage, requester string, cap int) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Title != title || req.Stage != stage || req.Requester != w.b.id(requester) || req.Cap != cap {
		return fmt.Errorf("%s = %+v; want title=%q stage=%q requester=%s cap=%d", label, req, title, stage, requester, cap)
	}
	if !slices.Contains(req.Cards, w.card) {
		return fmt.Errorf("%s cards %v lack card %s", label, req.Cards, w.card)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckCard(status, mention string) error {
	card, err := w.b.msg(w.card)
	if err != nil {
		return err
	}
	if card.Thread != nil {
		return fmt.Errorf("meeting card has thread %v; want main line", *card.Thread)
	}
	if card.State == nil || card.State.Status != status {
		return fmt.Errorf("meeting card state = %+v; want status %q", card.State, status)
	}
	if !slices.Contains(card.Mentions, w.b.id(mention)) {
		return fmt.Errorf("meeting card mentions %v; want %s", card.Mentions, mention)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetPostByRefused(who, code string) error {
	if err := w.homeMeetPostAs(who, "Topic", "t", w.homeMeetIDs([]string{"ai-one"}), "", false); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetPostEmptyAtt(code string) error {
	if err := w.homeMeetPostAs("secretary", "Topic", "t", []proto.ID{}, "", false); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetPostFiveAtt(code string) error {
	var ai proto.AIMemberRow
	if err := w.b.row("member", w.b.id("ai-three"), &ai); err != nil {
		return err
	}
	var extras []home.Row
	for _, extra := range []string{"ai-four", "ai-five"} {
		ai.ID, ai.Name, ai.Workspace = w.b.id(extra), extra, "/work/"+extra
		extras = append(extras, home.RowOf(ai))
	}
	if err := w.b.seed(extras...); err != nil {
		return err
	}
	if err := w.homeMeetPostAs("secretary", "Topic", "t", w.homeMeetIDs([]string{"ai-one", "ai-two", "ai-three", "ai-four", "ai-five"}), "", false); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetPostSecAtt(code string) error {
	if err := w.homeMeetPostAs("secretary", "Topic", "t", w.homeMeetIDs([]string{"secretary"}), "", false); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetPostDupAtt(who, code string) error {
	if err := w.homeMeetPostAs("secretary", "Topic", "t", w.homeMeetIDs([]string{who, who}), "", false); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetPostSecond(label, code string) error {
	if err := w.homeMeetPostAs("secretary", "Second", "t", w.homeMeetIDs([]string{"ai-one"}), w.b.id(label), false); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetPostMissingReq(code string) error {
	if err := w.homeMeetPostAs("secretary", "Missing", "t", w.homeMeetIDs([]string{"ai-one"}), string(exampleID("missing req")), false); err != nil {
		return err
	}
	return w.b.answered(code)
}

func homeMeetNum(label string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(label, "REQ-"))
	return n
}

func (w *homeMeetWorld) homeMeetSeedCard(label string, stage, status string, attNames []string, by *string, round int, atName string, readyNames []string) error {
	ms := w.b.clock.Load()
	reqID, cardID := w.b.id(label), w.b.id("meeting "+label)
	att := make([]string, len(attNames))
	for i, a := range attNames {
		att[i] = w.b.id(a)
	}
	body, err := marshalNoEscape(proto.MeetingBody{
		Req: reqID, Title: "Show the connection path", Topic: "Topic", Attendees: att, Requester: w.b.id("Alex"),
	})
	if err != nil {
		return err
	}
	state := &proto.CardState{Status: status}
	if status == "started" {
		b := w.b.id(*by)
		attCopy := slices.Clone(att)
		state = &proto.CardState{Status: "started", By: &b, At: &ms, Attendees: &attCopy}
	}
	card := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: cardID}, Group: w.b.group, By: w.b.id("secretary"), Kind: "meeting",
		Timestamp: ms, Mentions: []string{w.b.id("Alex")}, Body: body, State: state,
	}
	var meeting *proto.ReqMeeting
	if status == "started" {
		ready := make([]string, len(readyNames))
		for i, r := range readyNames {
			ready[i] = w.b.id(r)
		}
		meeting = &proto.ReqMeeting{Card: cardID, Attendees: att, Round: round, At: w.b.id(atName), Ready: ready, Since: ms}
	}
	w.req, w.card = reqID, cardID
	err = w.b.putReq(homeMeetNum(label), "Show the connection path", stage, func(r *proto.ReqRow) { r.Cards, r.Meeting = []string{cardID}, meeting })
	if err != nil {
		return err
	}
	return w.b.seed(home.RowOf(card))
}

func (w *homeMeetWorld) homeMeetSeedPending(fresh, label, proposes string) error {
	if fresh != "" || w.b.db == nil {
		if err := w.b.open(); err != nil {
			return err
		}
	}
	return w.homeMeetSeedCard(label, "offered", "pending", homeMeetList(proposes), nil, 0, "", nil)
}

func (w *homeMeetWorld) homeMeetSendAct(who, action, arg, msgID string) error {
	h := w.b.header("act", who)
	return w.b.send(who, proto.Act{HomeCommand: h, Msg: proto.ID(msgID), Action: action, Arg: arg})
}

func (w *homeMeetWorld) homeMeetStart(who, argCSV string) error {
	if _, err := w.b.items(); err != nil {
		return err
	}
	arg := ""
	if argCSV != "" {
		names := homeMeetList(argCSV)
		ids := make([]string, len(names))
		for i, n := range names {
			ids[i] = w.b.id(n)
		}
		arg = strings.Join(ids, ",")
	}
	if err := w.homeMeetSendAct(who, "start", arg, w.card); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeMeetWorld) homeMeetCheckStartedCard(status, by, attCSV string) error {
	card, err := w.b.msg(w.card)
	if err != nil {
		return err
	}
	var got []string
	if card.State.Attendees != nil {
		for _, id := range *card.State.Attendees {
			got = append(got, w.b.name(id))
		}
	}
	want := homeMeetList(attCSV)
	if card.State.Status != status || card.State.By == nil || *card.State.By != w.b.id(by) || !slices.Equal(got, want) {
		return fmt.Errorf("card state = %+v (attendees %v); want status=%q by=%s attendees=%v", card.State, got, status, by, want)
	}
	if by == "secretary" {
		var body proto.MeetingBody
		if err := json.Unmarshal(card.Body, &body); err != nil {
			return err
		}
		if card.State.Act != nil || !body.Start {
			return fmt.Errorf("direct-start meeting card has act=%v start=%v; want act=nil start=true", card.State.Act, body.Start)
		}
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckReqTurn(label, stage string, round int, who string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	name := homeMeetUnquote(who)
	if req.Stage != stage || req.Meeting == nil || req.Meeting.Round != round || req.Meeting.At != w.b.id(name) {
		return fmt.Errorf("%s = %+v (meeting %+v); want stage=%q round=%d at=%s", label, req, req.Meeting, stage, round, name)
	}
	return nil
}

// homeMeetSendPass signs with the key of the AI's host: the colleague's AI runs on Bob's host.
func (w *homeMeetWorld) homeMeetSendPass(who, reqID string, ready bool) error {
	h := w.b.header("req", who)
	p := proto.ReqPass{
		ReqCommand: proto.ReqCommand{HomeCommand: h, Op: "pass", ID: proto.ID(reqID)},
		Ready:      ready,
	}
	if who != "Alex" && who != "Bob" {
		var mem proto.AIMemberRow
		if err := w.b.row("member", w.b.id(who), &mem); err == nil && mem.Host == w.b.keys["Bob"].ID() {
			raw, err := marshalNoEscape(p)
			if err != nil {
				return err
			}
			return w.b.sendSigned("Bob", w.b.keys["Bob"].Sign(string(raw)))
		}
	}
	return w.b.send(who, p)
}

func (w *homeMeetWorld) homeMeetPass(who, readyStr string) error {
	if _, err := w.b.items(); err != nil {
		return err
	}
	name := homeMeetUnquote(who)
	if err := w.homeMeetSendPass(name, w.req, readyStr == "true"); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeMeetWorld) homeMeetCheckTurnOnly(who, label string) error {
	if label == "" {
		req, err := w.homeMeetCurrentReq()
		if err != nil {
			return err
		}
		label = fmt.Sprintf("REQ-%d", req.Num)
	}
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	name := homeMeetUnquote(who)
	if req.Meeting == nil || req.Meeting.At != w.b.id(name) {
		return fmt.Errorf("%s meeting = %+v; want at=%s", label, req.Meeting, name)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCurrentReq() (proto.ReqRow, error) {
	var r proto.ReqRow
	return r, w.b.row("req", w.req, &r)
}

func (w *homeMeetWorld) homeMeetCheckTurnQueued(who, queued string) error {
	if err := w.homeMeetCheckTurnOnly(who, ""); err != nil {
		return err
	}
	return w.b.queued(queued)
}

func (w *homeMeetWorld) homeMeetCheckTurnNotReadyQueued(who, label, notReady, queued string) error {
	if label == "" {
		r, err := w.homeMeetCurrentReq()
		if err != nil {
			return err
		}
		label = fmt.Sprintf("REQ-%d", r.Num)
	}
	if err := w.homeMeetCheckTurnOnly(who, label); err != nil {
		return err
	}
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if slices.Contains(req.Meeting.Ready, w.b.id(notReady)) {
		return fmt.Errorf("%s ready = %v; want %s not ready", label, req.Meeting.Ready, notReady)
	}
	return w.homeMeetQueuedForReq(req.ID, queued)
}

func (w *homeMeetWorld) homeMeetQueuedForReq(reqID, want string) error {
	items, err := w.b.items()
	if err != nil {
		return err
	}
	var got []string
	for _, it := range items {
		if string(it.Req) == reqID {
			got = append(got, strings.TrimSpace(it.Why+" "+w.b.name(string(it.AI))+" "+it.Code))
		}
	}
	if strings.Join(got, ", ") != want {
		return fmt.Errorf("queued for req = %q; want %q", strings.Join(got, ", "), want)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckTurnNotReady(who, notReady string) error {
	if err := w.homeMeetCheckTurnOnly(who, ""); err != nil {
		return err
	}
	req, err := w.homeMeetCurrentReq()
	if err != nil {
		return err
	}
	if slices.Contains(req.Meeting.Ready, w.b.id(notReady)) {
		return fmt.Errorf("ready = %v; want %s not ready", req.Meeting.Ready, notReady)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckRoundTurnNoReady(label string, round int, who string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Meeting == nil || req.Meeting.Round != round || req.Meeting.At != w.b.id(who) || len(req.Meeting.Ready) != 0 {
		return fmt.Errorf("%s meeting = %+v; want round=%d at=%s ready=[]", label, req.Meeting, round, who)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetSeedRunning(label string, round int, attCSV, who, cond string) error {
	if w.b.db == nil {
		if err := w.b.open(); err != nil {
			return err
		}
	}
	att := homeMeetList(attCSV)
	if err := w.homeMeetAllWaiting(att); err != nil {
		return err
	}
	ready, at := homeMeetRunningTurn(att, who, cond)
	by := "Alex"
	if err := w.homeMeetSeedCard(label, "meeting", "started", att, &by, round, at, ready); err != nil {
		return err
	}
	return w.homeMeetAway(who, cond)
}

func (w *homeMeetWorld) homeMeetAllWaiting(att []string) error {
	for _, a := range append(slices.Clone(att), "secretary") {
		if err := w.b.setMember(a, "waiting", 0); err != nil {
			return err
		}
	}
	return nil
}

// homeMeetRunningTurn gives who is ready and whose turn it is: the first
// attendee, or the second when the first has passed ready.
func homeMeetRunningTurn(att []string, who, cond string) (ready []string, at string) {
	if cond != "has passed ready" {
		return nil, att[0]
	}
	if len(att) > 1 && att[0] == who {
		return []string{who}, att[1]
	}
	return []string{who}, att[0]
}

func (w *homeMeetWorld) homeMeetAway(who, cond string) error {
	if cond == "is offline" || cond == "is limited" {
		return w.b.setMember(who, strings.TrimPrefix(cond, "is "), 0)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckEnded(label, status, end string, rounds int) error {
	cardID := w.card
	if label != "" {
		cardID = w.b.id("meeting " + label)
	}
	card, err := w.b.msg(cardID)
	if err != nil {
		return err
	}
	if card.State == nil || card.State.Status != status || card.State.End == nil || *card.State.End != end || card.State.Rounds == nil || *card.State.Rounds != rounds {
		return fmt.Errorf("card state = %+v; want status=%q end=%q rounds=%d", card.State, status, end, rounds)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckEndedNoAct(status, end string, rounds int) error {
	if err := w.homeMeetCheckEnded("", status, end, rounds); err != nil {
		return err
	}
	var ended proto.MessageRow[proto.MeetingBody, proto.MeetingEndedState]
	if err := w.b.row("msg", w.card, &ended); err != nil {
		return err
	}
	if ended.State.Act != nil {
		return fmt.Errorf("ended meeting state has act = %+v; want nil", ended.State.Act)
	}
	var raw struct {
		State map[string]any `json:"state"`
	}
	if err := w.b.row("msg", w.card, &raw); err != nil {
		return err
	}
	if _, has := raw.State["act"]; has {
		return fmt.Errorf("ended meeting wire JSON contains act: %v", raw.State)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckNoMeetingStage(label, stage string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Meeting != nil || req.Stage != stage {
		return fmt.Errorf("%s = %+v; want meeting=nil stage=%q", label, req, stage)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetActRefused(who, action, arg, code string) error {
	if err := w.homeMeetSendAct(who, action, arg, w.card); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetStartByRefused(who, code string) error {
	return w.homeMeetActRefused(homeMeetUnquote(who), "start", "", code)
}

func (w *homeMeetWorld) homeMeetStartArgRefused(argCSV, code string) error {
	names := homeMeetList(argCSV)
	ids := make([]string, len(names))
	for i, n := range names {
		ids[i] = w.b.id(n)
	}
	return w.homeMeetActRefused("Alex", "start", strings.Join(ids, ","), code)
}

func (w *homeMeetWorld) homeMeetSkip() error {
	if _, err := w.b.items(); err != nil {
		return err
	}
	if err := w.homeMeetSendAct("Alex", "skip", "", w.card); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeMeetWorld) homeMeetCheckSkipped(status, by, label, stage, queued string) error {
	card, err := w.b.msg(w.card)
	if err != nil {
		return err
	}
	if card.State == nil || card.State.Status != status || card.State.By == nil || *card.State.By != w.b.id(by) {
		return fmt.Errorf("card state = %+v; want status=%q by=%s", card.State, status, by)
	}
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Stage != stage {
		return fmt.Errorf("%s stage = %q; want %q", label, req.Stage, stage)
	}
	return w.b.queued(queued)
}

func (w *homeMeetWorld) homeMeetStop() error {
	if _, err := w.b.items(); err != nil {
		return err
	}
	if err := w.homeMeetSendAct("Alex", "stop", "", w.card); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeMeetWorld) homeMeetPausedNoChange(mins int) error {
	var grp proto.GroupRow
	if err := w.b.row("group", w.b.group, &grp); err != nil {
		return err
	}
	grp.Paused = &proto.GroupPause{By: w.b.id("Alex"), At: w.b.clock.Load()}
	if err := w.b.seed(home.RowOf(grp)); err != nil {
		return err
	}
	r3Before, err := w.b.req("REQ-3")
	if err != nil {
		return err
	}
	if _, err := w.b.items(); err != nil {
		return err
	}
	w.b.pass(time.Duration(mins) * time.Minute)
	if err := w.b.tick(); err != nil {
		return err
	}
	r3After, err := w.b.req("REQ-3")
	if err != nil {
		return err
	}
	if r3After.Meeting == nil || r3After.Meeting.At != r3Before.Meeting.At {
		return fmt.Errorf("paused tick changed meeting: before=%+v after=%+v", r3Before.Meeting, r3After.Meeting)
	}
	return w.b.queued("")
}

func (w *homeMeetWorld) homeMeetPassRefused(who, code string) error {
	if err := w.homeMeetSendPass(homeMeetUnquote(who), w.req, true); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetPassNoMeeting(code string) error {
	if err := w.b.putReq(9, "Other", "planning", nil); err != nil {
		return err
	}
	if err := w.homeMeetSendPass("ai-one", w.b.id("REQ-9"), true); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeMeetWorld) homeMeetBoardWrite(label, writer string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Meeting != nil {
		w.beforeReady = slices.Clone(req.Meeting.Ready)
	}
	w.entrySeq++
	ms := w.b.clock.Load()
	by := w.b.id(homeMeetUnquote(writer))
	entry := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: w.b.id(fmt.Sprintf("meet-entry-%d", w.entrySeq))},
		Group:     w.b.group, Req: req.ID, Kind: "agreement", Status: "open", Rev: 1,
		Text: "Agreement", By: by, Timestamp: ms, Ed: by, At: ms, Refs: []string{}, To: []string{},
	}
	return w.b.result(home.Result{Rows: []home.Row{home.RowOf(entry)}})
}

func (w *homeMeetWorld) homeMeetCheckNobodyReady(label string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Meeting == nil || len(req.Meeting.Ready) != 0 {
		return fmt.Errorf("%s ready = %+v; want empty", label, req.Meeting)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetCheckNobodyRemoved() error {
	req, err := w.homeMeetCurrentReq()
	if err != nil {
		return err
	}
	if req.Meeting == nil || !slices.Equal(req.Meeting.Ready, w.beforeReady) {
		return fmt.Errorf("ready = %v; want unchanged %v", req.Meeting.Ready, w.beforeReady)
	}
	return nil
}

func (w *homeMeetWorld) homeMeetColleagueHome(aiName, ownerName string) error {
	if err := w.b.open(); err != nil {
		return err
	}
	var ai proto.AIMemberRow
	if err := w.b.row("member", w.b.id(aiName), &ai); err != nil {
		return err
	}
	ownerKey := w.b.keys[ownerName]
	ai.User = ownerKey.ID()
	ai.Host = ownerKey.ID()
	ai.HostName = ownerName
	ai.Account = "personal"
	ai.Allow = []string{}
	ai.Approvers = []string{ownerKey.ID()}
	return w.b.seed(home.RowOf(ai))
}

func (w *homeMeetWorld) homeMeetConfirmRows() ([]proto.MsgRow, error) {
	if err := w.b.settle(); err != nil {
		return nil, err
	}
	var out []proto.MsgRow
	err := w.b.db.Write(func(tx *store.Tx) error {
		rows, err := tx.Query("SELECT data FROM row WHERE g = ? AND r = 'msg'", w.b.group)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var m proto.MsgRow
			if err := json.Unmarshal([]byte(raw), &m); err != nil {
				return err
			}
			if m.Kind == "confirm" && m.Re != nil && *m.Re == w.card {
				out = append(out, m)
			}
		}
		return rows.Err()
	})
	return out, err
}

func (w *homeMeetWorld) homeMeetCheckConfirmCard(what, aiName, ownerName string) error {
	cards, err := w.homeMeetConfirmRows()
	if err != nil {
		return err
	}
	for _, m := range cards {
		var b proto.ConfirmBody
		if err := json.Unmarshal(m.Body, &b); err != nil {
			return err
		}
		if b.What == what && b.AI == w.b.id(aiName) && slices.Equal(b.To, []string{w.b.keys[ownerName].ID()}) && m.State != nil && m.State.Status == "pending" {
			w.confirmCard = m.ID
			return nil
		}
	}
	return fmt.Errorf("no pending confirm card (%s for %s to %s) found among %d", what, aiName, ownerName, len(cards))
}

func (w *homeMeetWorld) homeMeetConfirmCard(who string) error {
	if _, err := w.b.items(); err != nil {
		return err
	}
	if err := w.homeMeetSendAct(who, "confirm", "", w.confirmCard); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeMeetWorld) homeMeetEndAndTick() error {
	if err := w.homeMeetPass(`"ai-two"`, "true"); err != nil {
		return err
	}
	if err := w.homeMeetPass("the secretary", "true"); err != nil {
		return err
	}
	return w.b.tick()
}

func (w *homeMeetWorld) homeMeetNoPendingConfirm() error {
	cards, err := w.homeMeetConfirmRows()
	if err != nil {
		return err
	}
	for _, m := range cards {
		if m.State == nil || m.State.Status == "pending" {
			return fmt.Errorf("confirm card %s still pending: %+v", m.ID, m.State)
		}
	}
	return nil
}
