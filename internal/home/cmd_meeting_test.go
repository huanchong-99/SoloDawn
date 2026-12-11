package home_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

var (
	meetA         = id(30)
	meetB         = id(31)
	meetC         = id(32)
	meetD         = id(33)
	meetE         = id(34)
	meetGuestMem  = id(35)
	meetColleague = id(36)
)

const meetPostTS, meetActTS = clock - 400, clock - 200

func meetState(t *testing.T) *home.State {
	t.Helper()
	s := group(t)
	for _, member := range []string{meetA, meetB, meetC, meetD, meetE} {
		s.AIs[member] = ai(member, laptop)
	}
	s.People[meetGuestMem] = person(meetGuestMem, guest, "member")
	col := ai(meetColleague, laptop)
	col.User = guest.ID()
	col.Account = "personal"
	s.AIs[meetColleague] = col
	return s
}

func meetPostPayload(n byte, title, topic string, attendees []proto.ID, requester proto.ID, req proto.ID) proto.Post[proto.MeetingSigned] {
	return proto.Post[proto.MeetingSigned]{
		HomeCommand: proto.HomeCommand{Type: "post", Nonce: proto.ID(id(n)), Timestamp: meetPostTS, Group: proto.ID(groupID), As: proto.ID(aiID)},
		Kind:        "meeting",
		Mentions:    []proto.ID{requester},
		Body: proto.MeetingSigned{
			Title: title, Topic: topic, Attendees: attendees, Requester: requester, Req: req,
		},
	}
}

func meetApply(t *testing.T, s *home.State, d home.Disk, env proto.Envelope) home.Result {
	t.Helper()
	res, err := home.Commands.Apply(s, d, receipts{}, env, now)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func meetRefused(t *testing.T, s *home.State, d home.Disk, env proto.Envelope, code string) {
	t.Helper()
	res := meetApply(t, s, d, env)
	equal(t, res.Answer.OK, false)
	equal(t, res.Answer.Code, code)
}

func meetPassCmd(by identity.Key, member string, n byte, reqID string, ready bool) proto.Envelope {
	return by.Sign(string(meetJSON(proto.ReqPass{
		ReqCommand: proto.ReqCommand{
			HomeCommand: proto.HomeCommand{Type: "req", Nonce: proto.ID(id(n)), Timestamp: meetActTS, Group: proto.ID(groupID), As: proto.ID(member)},
			Op:          "pass", ID: proto.ID(reqID),
		},
		Ready: ready,
	})))
}

func meetJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func meetCommit(t *testing.T, s *home.State, d disk, res home.Result) {
	t.Helper()
	if !res.Answer.OK {
		t.Fatalf("unexpected refusal: %+v %s", res.Answer, res.Msg)
	}
	sealed := s.Seal(res)
	for _, r := range sealed.Rows {
		if msg, ok := r.Value().(proto.MsgRow); ok {
			d[msg.ID] = msg
		}
	}
	s.Commit(sealed)
}

func meetFirstReq(res home.Result) proto.ReqRow {
	for _, r := range res.Rows {
		if req, ok := r.Value().(proto.ReqRow); ok {
			return req
		}
	}
	panic("no ReqRow in result")
}

func meetFirstCard(res home.Result) proto.MsgRow {
	for _, r := range res.Rows {
		if msg, ok := r.Value().(proto.MsgRow); ok && msg.Kind == "meeting" {
			return msg
		}
	}
	panic("no meeting MsgRow in result")
}

func TestMeetPostNewAndFollowUp(t *testing.T) {
	s, d := meetState(t), disk{}

	// Boundaries: 1 rune title and 1 attendee; 120 rune title and 4 attendees.
	res := meetApply(t, s, d, briefSign(laptop, meetPostPayload(40, "X", "Single char", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")))
	meetCommit(t, s, d, res)
	card1, req1 := meetFirstCard(res), meetFirstReq(res)
	equal(t, card1.Kind, "meeting")
	equal(t, card1.State.Status, "pending")
	equal(t, req1.Num, 1)
	equal(t, req1.Stage, "offered")
	equal(t, req1.Cap, 200)
	equal(t, req1.Cards, []string{card1.ID})
	equal(t, s.Group.Reqs, 1)

	title120 := strings.Repeat("a", 120)
	res2 := meetApply(t, s, d, briefSign(laptop, meetPostPayload(41, title120, "Max runes & attendees", []proto.ID{proto.ID(meetA), proto.ID(meetB), proto.ID(meetC), proto.ID(meetD)}, proto.ID(meetGuestMem), "")))
	meetCommit(t, s, d, res2)
	req2 := meetFirstReq(res2)
	equal(t, req2.Num, 2)
	equal(t, req2.Requester, meetGuestMem)

	// Refusals on post/meeting: human and non-secretary AI are forbidden.
	byHuman := meetPostPayload(42, "By person", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")
	byHuman.As = ""
	meetRefused(t, s, d, briefSign(browser, byHuman), "forbidden")
	byWorker := meetPostPayload(42, "By worker", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")
	byWorker.As = proto.ID(meetA)
	meetRefused(t, s, d, briefSign(laptop, byWorker), "forbidden")
	meetRefused(t, s, d, laptop.Sign(`{"t":"post","n":"`+id(43)+`","ts":`+`1763600000000,"g":"`+groupID+`","as":"`+aiID+`","kind":"meeting","body":"bad"}`), "bad_request")
	badThread := meetPostPayload(44, "Thread", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")
	tid := proto.ID(id(99))
	badThread.Thread = &tid
	meetRefused(t, s, d, briefSign(laptop, badThread), "bad_request")
	for _, badTitle := range []string{"", strings.Repeat("a", 121), "line1\nline2", "line1\rline2"} {
		meetRefused(t, s, d, briefSign(laptop, meetPostPayload(45, badTitle, "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")), "bad_request")
	}
	for _, badAtt := range [][]proto.ID{
		{},
		{proto.ID(meetA), proto.ID(meetB), proto.ID(meetC), proto.ID(meetD), proto.ID(meetE)},
		{proto.ID(meetA), proto.ID(meetA)},
		{proto.ID(aiID)},
		{proto.ID(id(98))},
		{proto.ID(ownerID)},
	} {
		meetRefused(t, s, d, briefSign(laptop, meetPostPayload(46, "Bad attendees", "t", badAtt, proto.ID(ownerID), "")), "bad_request")
	}
	dupMention := meetPostPayload(47, "Dup mention", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")
	dupMention.Mentions = []proto.ID{proto.ID(ownerID), proto.ID(ownerID)}
	meetRefused(t, s, d, briefSign(laptop, dupMention), "bad_request")
	badMention := meetPostPayload(48, "Bad mention", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")
	badMention.Mentions = []proto.ID{proto.ID(id(97))}
	meetRefused(t, s, d, briefSign(laptop, badMention), "conflict")

	badReqMember := meetPostPayload(49, "AI requester", "t", []proto.ID{proto.ID(meetA)}, proto.ID(meetB), "")
	badReqMember.Mentions = []proto.ID{}
	meetRefused(t, s, d, briefSign(laptop, badReqMember), "conflict")
	meetRefused(t, s, d, briefSign(laptop, meetPostPayload(50, "Missing req", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), proto.ID(id(96)))), "not_found")

	// Existing req with pending card conflicts; non-pending or brief or missing card IDs allow a new meeting.
	meetRefused(t, s, d, briefSign(laptop, meetPostPayload(51, "Second pending", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), proto.ID(req1.ID))), "conflict")

	s.Reqs[s.ID] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: s.ID}, Stage: "open"}
	meetRefused(t, s, d, briefSign(laptop, meetPostPayload(52, "General", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), proto.ID(s.ID))), "conflict")

	// Mark req1 working with old ended card + brief card + unstored card id, then post follow-up meeting.
	r1 := s.Reqs[req1.ID]
	r1.Stage = "working"
	r1.Cards = []string{id(95), "brief-on-disk", card1.ID}
	ended := "ended"
	d[card1.ID] = proto.MsgRow{RowHeader: card1.RowHeader, Kind: "meeting", State: &proto.CardState{Status: ended}}
	d["brief-on-disk"] = proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "brief-on-disk"}, Kind: "brief", State: &proto.CardState{Status: "pending"}}
	s.Reqs[req1.ID] = r1
	resFollow := meetApply(t, s, d, briefSign(laptop, meetPostPayload(53, "Blocker", "Discuss blocker", []proto.ID{proto.ID(meetB)}, proto.ID(ownerID), proto.ID(req1.ID))))
	meetCommit(t, s, d, resFollow)
	equal(t, s.Reqs[req1.ID].Stage, "working")
	equal(t, len(s.Reqs[req1.ID].Cards), 4)

	// Archived and already-running requirement conflict checks.
	archivedAt := int64(clock)
	s.Reqs[req2.ID] = proto.ReqRow{RowHeader: req2.RowHeader, Stage: "archived", Archived: &archivedAt}
	meetRefused(t, s, d, briefSign(laptop, meetPostPayload(54, "Archived", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), proto.ID(req2.ID))), "conflict")

	r1 = s.Reqs[req1.ID]
	r1.Meeting = &proto.ReqMeeting{Card: id(53)}
	s.Reqs[req1.ID] = r1
	meetRefused(t, s, d, briefSign(laptop, meetPostPayload(55, "Running", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), proto.ID(req1.ID))), "conflict")
}

func TestMeetStart(t *testing.T) {
	s, d := meetState(t), disk{}
	resPost := meetApply(t, s, d, briefSign(laptop, meetPostPayload(60, "Req 1", "Topic", []proto.ID{proto.ID(meetA), proto.ID(meetColleague)}, proto.ID(meetGuestMem), "")))
	meetCommit(t, s, d, resPost)
	card1, req1 := meetFirstCard(resPost), meetFirstReq(resPost)

	// Refusals before starting card1.
	meetRefused(t, s, d, browser.Sign(`{"t":"act","n":"`+id(61)+`","ts":1763600000000,"g":"`+groupID+`","msg":123}`), "bad_request")
	meetRefused(t, s, d, briefAct(browser, 62, "start", card1.ID, `,"text":"nope"`), "bad_request")
	meetRefused(t, s, d, briefAct(browser, 63, "start", card1.ID, `,"arg":""`), "bad_request")
	meetRefused(t, s, d, briefAct(browser, 64, "start", card1.ID, `,"arg":123`), "bad_request")
	meetRefused(t, s, d, briefAct(browser, 65, "start", id(99), ""), "not_found")
	d["brief1"] = proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "brief1"}, Kind: "brief", State: &proto.CardState{Status: "pending"}}
	meetRefused(t, s, d, briefAct(browser, 66, "start", "brief1", ""), "bad_request")
	for _, badArg := range []string{meetA + ",", meetA + "," + meetA, aiID, meetA + "," + meetB + "," + meetC + "," + meetD + "," + meetE} {
		meetRefused(t, s, d, briefAct(browser, 67, "start", card1.ID, `,"arg":`+string(meetJSON(badArg))), "bad_request")
	}
	meetRefused(t, s, d, laptop.Sign(`{"t":"act","n":"`+id(68)+`","ts":1763600000000,"g":"`+groupID+`","as":"`+meetA+`","msg":"`+card1.ID+`","action":"start"}`), "forbidden")

	// Start by admin (owner) when requester is guest; creates confirm card for meetColleague (guest's personal AI).
	resStart := meetApply(t, s, d, briefAct(browser, 69, "start", card1.ID, ""))
	meetCommit(t, s, d, resStart)
	equal(t, s.Reqs[req1.ID].Stage, "meeting")
	equal(t, s.Reqs[req1.ID].Meeting.At, meetA)
	equal(t, resStart.Items, []home.Item{{AI: meetA, Why: "meet", Msg: card1.ID, Req: req1.ID}})

	var confirmID string
	for _, r := range resStart.Rows {
		if msg, ok := r.Value().(proto.MsgRow); ok && msg.Kind == "confirm" {
			confirmID = msg.ID
		}
	}
	if confirmID == "" {
		t.Fatal("expected colleague AI confirm card")
	}

	// Non-pending card start refuses with conflict.
	meetRefused(t, s, d, briefAct(browser, 70, "start", card1.ID, ""), "conflict")

	// Pass from meetA skips unconfirmed meetColleague and moves to secretary.
	resPass1 := meetApply(t, s, d, meetPassCmd(laptop, meetA, 71, req1.ID, false))
	meetCommit(t, s, d, resPass1)
	equal(t, s.Reqs[req1.ID].Meeting.At, aiID)

	// Confirm by guest queues nothing (attendee joins next round).
	resCfm := meetApply(t, s, d, briefAct(guest, 72, "confirm", confirmID, ""))
	meetCommit(t, s, d, resCfm)
	equal(t, len(resCfm.Items), 0)

	// The secretary's pass starts round 2 at meetA; meetColleague, now confirmed, comes next
	resPass2 := meetApply(t, s, d, meetPassCmd(laptop, aiID, 73, req1.ID, true))
	meetCommit(t, s, d, resPass2)
	equal(t, s.Reqs[req1.ID].Meeting.Round, 2)
	equal(t, s.Reqs[req1.ID].Meeting.At, meetA)
	resPass3 := meetApply(t, s, d, meetPassCmd(laptop, meetA, 74, req1.ID, true))
	meetCommit(t, s, d, resPass3)
	equal(t, s.Reqs[req1.ID].Meeting.At, meetColleague)

	// Start with explicit arg overrides body attendees and preserves non-offered stage, plus all-away launch ends immediately.
	resPost2 := meetApply(t, s, d, briefSign(laptop, meetPostPayload(75, "Follow-up", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")))
	meetCommit(t, s, d, resPost2)
	card2, req2 := meetFirstCard(resPost2), meetFirstReq(resPost2)

	// Non-admin non-requester forbidden.
	meetRefused(t, s, d, briefAct(guest, 76, "start", card2.ID, ""), "forbidden")

	savedReq := s.Reqs[req2.ID]

	// Valid working req keeps working stage; all speakers offline ends at launch with 3 rounds.
	workingReq := savedReq
	workingReq.Stage = "working"
	s.Reqs[req2.ID] = workingReq
	for _, away := range []string{meetB, aiID} {
		m := s.AIs[away]
		m.State = "offline"
		s.AIs[away] = m
	}
	resAllAway := meetApply(t, s, d, briefAct(browser, 81, "start", card2.ID, `,"arg":"`+meetB+`"`))
	meetCommit(t, s, d, resAllAway)
	equal(t, *meetFirstCard(resAllAway).State.End, "rounds")
	equal(t, *meetFirstCard(resAllAway).State.Rounds, 3)
	equal(t, s.Reqs[req2.ID].Stage, "working")
	equal(t, resAllAway.Items, []home.Item{{AI: aiID, Why: "notice", Code: "meeting_ended", Req: req2.ID, Msg: card2.ID}})
}

func TestMeetSkipAndStop(t *testing.T) {
	s, d := meetState(t), disk{}
	res1 := meetApply(t, s, d, briefSign(laptop, meetPostPayload(90, "Skip me", "t", []proto.ID{proto.ID(meetA)}, proto.ID(meetGuestMem), "")))
	meetCommit(t, s, d, res1)
	card1, req1 := meetFirstCard(res1), meetFirstReq(res1)

	// Skip refusals: bad args, missing msg, wrong kind, forbidden, missing/archived req, wrong status.
	meetRefused(t, s, d, briefAct(guest, 91, "skip", card1.ID, `,"arg":"x"`), "bad_request")
	meetRefused(t, s, d, briefAct(guest, 92, "skip", id(99), ""), "not_found")
	d["brief2"] = proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "brief2"}, Kind: "brief", State: &proto.CardState{Status: "pending"}}
	meetRefused(t, s, d, briefAct(guest, 93, "skip", "brief2", ""), "bad_request")
	meetRefused(t, s, d, laptop.Sign(`{"t":"act","n":"`+id(94)+`","ts":1763600000000,"g":"`+groupID+`","as":"`+meetA+`","msg":"`+card1.ID+`","action":"skip"}`), "forbidden")

	resSkip := meetApply(t, s, d, briefAct(guest, 97, "skip", card1.ID, ""))
	meetCommit(t, s, d, resSkip)
	equal(t, s.Reqs[req1.ID].Stage, "planning")
	equal(t, meetFirstCard(resSkip).State.Status, "skipped")
	equal(t, resSkip.Items, []home.Item{{AI: aiID, Why: "confirmed", Msg: card1.ID}})
	meetRefused(t, s, d, briefAct(guest, 98, "skip", card1.ID, ""), "conflict")

	// Skip on working req leaves req unchanged (and no secretary yields nil items).
	s.Group.Secretary = ""
	res2 := meetApply(t, s, d, briefSign(laptop, meetPostPayload(99, "Working skip", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")))
	equal(t, res2.Answer.Code, "forbidden") // a group without a secretary refuses the post
	s.Group.Secretary = aiID
	res2 = meetApply(t, s, d, briefSign(laptop, meetPostPayload(100, "Working skip", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")))
	meetCommit(t, s, d, res2)
	card2, req2 := meetFirstCard(res2), meetFirstReq(res2)
	r2 := s.Reqs[req2.ID]
	r2.Stage = "working"
	s.Reqs[req2.ID] = r2
	s.Group.Secretary = ""
	resSkip2 := meetApply(t, s, d, briefAct(browser, 101, "skip", card2.ID, ""))
	meetCommit(t, s, d, resSkip2)
	equal(t, len(resSkip2.Rows), 1)
	equal(t, len(resSkip2.Items), 0)
	s.Group.Secretary = aiID

	// Stop refusals and success.
	res3 := meetApply(t, s, d, briefSign(laptop, meetPostPayload(102, "Stop me", "t", []proto.ID{proto.ID(meetA), proto.ID(meetB)}, proto.ID(ownerID), "")))
	meetCommit(t, s, d, res3)
	card3, req3 := meetFirstCard(res3), meetFirstReq(res3)
	meetRefused(t, s, d, briefAct(browser, 103, "stop", card3.ID, ""), "conflict") // pending, not started
	meetCommit(t, s, d, meetApply(t, s, d, briefAct(browser, 104, "start", card3.ID, "")))
	meetRefused(t, s, d, briefAct(browser, 105, "stop", card3.ID, `,"arg":"bad"`), "bad_request")
	meetRefused(t, s, d, briefAct(guest, 106, "stop", card3.ID, ""), "forbidden")

	resStop := meetApply(t, s, d, briefAct(browser, 110, "stop", card3.ID, ""))
	meetCommit(t, s, d, resStop)
	endedCard := meetFirstCard(resStop)
	equal(t, endedCard.State.Status, "ended")
	equal(t, *endedCard.State.By, ownerID)
	equal(t, *endedCard.State.End, "stopped")
	equal(t, *endedCard.State.Rounds, 1)
	equal(t, s.Reqs[req3.ID].Stage, "planning")
	equal(t, s.Reqs[req3.ID].Meeting, (*proto.ReqMeeting)(nil))
	equal(t, resStop.Items, []home.Item{{AI: aiID, Why: "notice", Code: "meeting_ended", Req: req3.ID, Msg: card3.ID}})
}

func TestMeetPassAndRounds(t *testing.T) {
	s, d := meetState(t), disk{}
	resPost := meetApply(t, s, d, briefSign(laptop, meetPostPayload(120, "Rounds", "t", []proto.ID{proto.ID(meetA), proto.ID(meetB)}, proto.ID(ownerID), "")))
	meetCommit(t, s, d, resPost)
	card1, req1 := meetFirstCard(resPost), meetFirstReq(resPost)
	meetCommit(t, s, d, meetApply(t, s, d, briefAct(browser, 121, "start", card1.ID, "")))

	// Refusals: human forbidden, bad json bad_request, missing req not_found, wrong AI / stopped req conflict.
	meetRefused(t, s, d, meetPassCmd(browser, "", 122, req1.ID, true), "forbidden")
	meetRefused(t, s, d, laptop.Sign(`{"t":"req","n":"`+id(123)+`","ts":1763600000000,"g":"`+groupID+`","as":"`+meetA+`","op":"pass","id":"`+req1.ID+`","ready":"yes"}`), "bad_request")
	meetRefused(t, s, d, meetPassCmd(laptop, meetA, 124, id(99), true), "not_found")
	meetRefused(t, s, d, meetPassCmd(laptop, meetB, 125, req1.ID, true), "conflict")

	// Round 1: meetA ready=false, meetB ready=true, secretary ready=true -> wraps to Round 2.
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetA, 126, req1.ID, false)))
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetB, 127, req1.ID, true)))
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, aiID, 128, req1.ID, true)))
	equal(t, s.Reqs[req1.ID].Meeting.Round, 2)
	equal(t, s.Reqs[req1.ID].Meeting.Ready, []string{})
	equal(t, s.Reqs[req1.ID].Meeting.At, meetA)

	// Round 2: all pass ready=false -> wraps to Round 3.
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetA, 129, req1.ID, false)))
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetB, 130, req1.ID, false)))
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, aiID, 131, req1.ID, false)))
	equal(t, s.Reqs[req1.ID].Meeting.Round, 3)

	r := s.Reqs[req1.ID]
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetA, 132, req1.ID, true)))
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetB, 133, req1.ID, true)))
	resEnd := meetApply(t, s, d, meetPassCmd(laptop, aiID, 134, req1.ID, true))
	meetCommit(t, s, d, resEnd)
	equal(t, *meetFirstCard(resEnd).State.End, "ready")
	equal(t, *meetFirstCard(resEnd).State.Rounds, 3)

	// Passing after meeting ended -> conflict.
	meetRefused(t, s, d, meetPassCmd(laptop, meetA, 135, req1.ID, true), "conflict")

	// Group with no secretary completes without trailing secretary turn.
	s.Group.Secretary = ""
	d[card1.ID] = proto.MsgRow{RowHeader: card1.RowHeader, Kind: "meeting", State: &proto.CardState{Status: "started"}}
	r.Stage = "meeting"
	r.Meeting = &proto.ReqMeeting{Card: card1.ID, Attendees: []string{meetA}, Round: 1, At: meetA, Ready: []string{}, Since: clock}
	s.Reqs[req1.ID] = r
	resNoSec := meetApply(t, s, d, meetPassCmd(laptop, meetA, 137, req1.ID, true))
	equal(t, *meetFirstCard(resNoSec).State.End, "ready")
	equal(t, len(resNoSec.Items), 0)
}

func TestMeetFinisher(t *testing.T) {
	fin := home.Finishers["meeting"]
	s := meetState(t)
	s.Reqs["r1"] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: "r1"},
		Meeting:   &proto.ReqMeeting{Card: "c1", Attendees: []string{meetA}, Round: 1, At: meetA, Ready: []string{meetA}},
	}
	s.Reqs["r2"] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: "r2"},
		Meeting:   &proto.ReqMeeting{Card: "c2", Attendees: []string{meetB}, Round: 1, At: meetB, Ready: []string{meetB}},
	}
	s.Reqs["r3"] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: "r3"},
		Meeting:   &proto.ReqMeeting{Card: "c3", Attendees: []string{meetC}, Round: 1, At: meetC, Ready: []string{}},
	}
	s.Reqs["r4"] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: "r4"}}

	// Non-board or AI/system board writes do not clear ready.
	msgOnly := home.Result{Rows: []home.Row{home.RowOf(proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "m1"}})}}
	equal(t, len(fin(s, nil, disk{}, clock, msgOnly).Rows), 1)
	aiWrite := home.Result{Rows: []home.Row{
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b1"}, Req: "r1", Ed: meetA}),
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b2"}, Req: "r1", Ed: "system"}),
	}}
	equal(t, len(fin(s, nil, disk{}, clock, aiWrite).Rows), 2)

	// Human writes clear r1 (updating existing ReqRow in res) and r2, leave empty r3/non-meeting r4/missing r9 untouched.
	mixed := home.Result{Rows: []home.Row{
		home.RowOf(s.Reqs["r1"]),
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b1"}, Req: "r2", Ed: ownerID}),
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b2"}, Req: "r1", Ed: meetGuestMem}),
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b3"}, Req: "r1", Ed: ownerID}),
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b4"}, Req: "r3", Ed: ownerID}),
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b5"}, Req: "r4", Ed: ownerID}),
		home.RowOf(proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: "b6"}, Req: "r9", Ed: ownerID}),
	}}
	out := fin(s, nil, disk{}, clock, mixed)
	equal(t, len(out.Rows), 8) // 7 original + appended r2 (r1 updated in place)
	gotReady := map[string][]string{}
	for _, r := range out.Rows {
		if req, ok := r.Value().(proto.ReqRow); ok && req.Meeting != nil {
			gotReady[req.ID] = req.Meeting.Ready
		}
	}
	equal(t, gotReady, map[string][]string{"r1": {}, "r2": {}})
}

func TestMeetReminderPush(t *testing.T) {
	srv, got := wpushServer(t, nil)
	db := runOpen(t)
	w := wpushStartWorld(t, db, device(190), nil)
	wpushFoundGroup(t, w, wpushGroupTwo, "Board", 10)

	// Owner's browser subscribed to meeting receives reminder; second browser subscribed only to mention does not.
	kOwner := wpushMakeKeys(152, wpushTestURL(srv.URL, "/owner"))
	kMention := wpushMakeKeys(153, wpushTestURL(srv.URL, "/mention"))
	wpushCmdOK(t, w, wpushBrowserOne, wpushSignOn(wpushBrowserOne, 154, wpushGroupTwo, kOwner, []string{"meeting"}))
	wpushCmdOK(t, w, wpushBrowserTwo, wpushSignOn(wpushBrowserTwo, 155, wpushGroupTwo, kMention, []string{"mention"}))

	ownerMem := wpushOwnerMemberOf(wpushGroupTwo)
	post := proto.Post[proto.MeetingSigned]{
		HomeCommand: proto.HomeCommand{Type: "post", Nonce: proto.ID(id(156)), Timestamp: clock, Group: proto.ID(wpushGroupTwo), As: proto.ID(wpushSecMem)},
		Kind:        "meeting",
		Text:        "Private chat text",
		Mentions:    []proto.ID{ownerMem},
		Body: proto.MeetingSigned{
			Title: "CSV Export Meeting", Topic: "Sensitive Topic", Attendees: []proto.ID{proto.ID(wpushAIMem)}, Requester: ownerMem,
		},
	}
	wpushCmdOK(t, w, wpushHostNode, briefSign(wpushHostNode, post))

	calls := wpushRecv(t, got, 1)
	equal(t, calls[0].path, "/owner")
	plain := wpushDecrypt(t, kOwner, calls[0].wire)
	if strings.Contains(string(plain), "Sensitive Topic") || strings.Contains(string(plain), "Private chat text") {
		t.Fatalf("push leaked topic or text: %s", plain)
	}
	var rem proto.Reminder
	if err := proto.Decode(plain, &rem); err != nil {
		t.Fatal(err)
	}
	equal(t, rem, proto.Reminder{
		Group: proto.ID(wpushGroupTwo), Msg: id(156), GroupName: "Board", Kind: "meeting", Who: "Dawn", Title: "CSV Export Meeting",
	})
	w.loop.Close()
	equal(t, len(got), 0)
}

func TestMeetDuplicateMsgIDRefused(t *testing.T) {
	s := meetState(t)
	taken := id(157)
	reqID := id(158)
	s.Reqs[reqID] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: reqID}, Stage: "planning"}
	d := disk{taken: proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: taken}, Kind: "text"}}

	meetRefused(t, s, d, briefSign(laptop, meetPostPayload(157, "New req dup", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")), "conflict")
	meetRefused(t, s, d, briefSign(laptop, meetPostPayload(157, "Existing req dup", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), proto.ID(reqID))), "conflict")
}

// board.md 4.2: the card keeps the secretary's recommendation and its
// reason, and has none when the secretary gave none.
func TestMeetPostKeepsTheRecommendation(t *testing.T) {
	post := func(n byte, recommend, reason string) proto.Post[proto.MeetingSigned] {
		p := meetPostPayload(n, "Path events", "Their fields.", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")
		p.Body.Recommend, p.Body.Reason = recommend, reason
		return p
	}
	body := func(t *testing.T, recommend, reason string) proto.MeetingBody {
		t.Helper()
		var b proto.MeetingBody
		card := meetFirstCard(meetApply(t, meetState(t), disk{}, briefSign(laptop, post(40, recommend, reason))))
		equal(t, json.Unmarshal(card.Body, &b), nil)
		return b
	}
	reason := strings.Repeat("é", 200)
	equal(t, []string{body(t, "start", reason).Recommend, body(t, "start", reason).Reason}, []string{"start", reason})
	equal(t, []string{body(t, "skip", "").Recommend, body(t, "skip", "").Reason}, []string{"skip", ""})
	equal(t, []string{body(t, "", "").Recommend, body(t, "", "").Reason}, []string{"", ""})
	for _, c := range [][2]string{{"hold", "Why."}, {"start", strings.Repeat("é", 201)}, {"skip", "One.\nTwo."}, {"", "Why."}} {
		meetRefused(t, meetState(t), disk{}, briefSign(laptop, post(41, c[0], c[1])), "bad_request")
	}
}

func TestMeetPostDirectStart(t *testing.T) {
	s, d := meetState(t), disk{}

	// start: true refuses recommend or reason.
	for _, c := range [][2]string{{"start", ""}, {"", "Because."}} {
		p := meetPostPayload(160, "Bad direct", "t", []proto.ID{proto.ID(meetA)}, proto.ID(ownerID), "")
		p.Body.Start = true
		p.Body.Recommend, p.Body.Reason = c[0], c[1]
		meetRefused(t, s, d, briefSign(laptop, p), "bad_request")
	}

	// start: true on a new requirement with a colleague AI starts immediately, creates confirm card, and skips unconfirmed colleague on round 1.
	p1 := meetPostPayload(161, "Direct new req", "Design API", []proto.ID{proto.ID(meetA), proto.ID(meetColleague)}, proto.ID(meetGuestMem), "")
	p1.Body.Start = true
	res1 := meetApply(t, s, d, briefSign(laptop, p1))
	meetCommit(t, s, d, res1)
	card1, req1 := meetFirstCard(res1), meetFirstReq(res1)
	equal(t, card1.State.Status, "started")
	equal(t, *card1.State.By, aiID)
	equal(t, card1.State.Act, (*proto.Envelope)(nil))
	var b1 proto.MeetingBody
	equal(t, json.Unmarshal(card1.Body, &b1), nil)
	if !b1.Start {
		t.Fatal("expected b1.Start to be true")
	}
	equal(t, req1.Stage, "meeting")
	equal(t, res1.Items, []home.Item{{AI: meetA, Why: "meet", Msg: card1.ID, Req: req1.ID}})

	var confirmID string
	var hasGrp bool
	for _, r := range res1.Rows {
		if msg, ok := r.Value().(proto.MsgRow); ok && msg.Kind == "confirm" {
			confirmID = msg.ID
		}
		if _, ok := r.Value().(proto.GroupRow); ok {
			hasGrp = true
		}
	}
	equal(t, hasGrp, true)
	if confirmID == "" {
		t.Fatal("expected colleague AI confirm card")
	}

	// Pass from meetA skips unconfirmed meetColleague (cfmStarterUser resolves s.AIs[aiID].User == owner, != guest).
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetA, 162, req1.ID, false)))
	equal(t, s.Reqs[req1.ID].Meeting.At, aiID)
	// Confirm colleague AI and advance to round 2 -> meetColleague speaks.
	meetCommit(t, s, d, meetApply(t, s, d, briefAct(guest, 163, "confirm", confirmID, "")))
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, aiID, 164, req1.ID, false)))
	meetCommit(t, s, d, meetApply(t, s, d, meetPassCmd(laptop, meetA, 165, req1.ID, false)))
	equal(t, s.Reqs[req1.ID].Meeting.At, meetColleague)

	// start: true on an existing planning requirement emits no GroupRow and starts immediately.
	reqID := id(170)
	s.Reqs[reqID] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: reqID}, Group: groupID, Num: 2, Title: "Existing", Stage: "planning", Requester: ownerID, Cards: []string{}}
	p2 := meetPostPayload(171, "Direct existing req", "Clarify", []proto.ID{proto.ID(meetB)}, proto.ID(ownerID), proto.ID(reqID))
	p2.Body.Start = true
	res2 := meetApply(t, s, d, briefSign(laptop, p2))
	meetCommit(t, s, d, res2)
	equal(t, meetFirstCard(res2).State.Status, "started")
	for _, r := range res2.Rows {
		if _, ok := r.Value().(proto.GroupRow); ok {
			t.Fatal("unexpected GroupRow on existing req")
		}
	}
}
