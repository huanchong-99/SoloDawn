package home

import (
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestConfirmAuthorityAndParticipation(t *testing.T) {
	for _, account := range []string{"personal", "team", "api_key"} {
		ai := proto.AIMemberRow{MemberRow: proto.MemberRow{User: "owner"}, Account: account, Allow: []string{"listed"}}
		cardTestSame(t, cfmEnough("owner", ai), true)
		cardTestSame(t, cfmEnough("other", ai), false)
		cardTestSame(t, cfmEnough("listed", ai), account == "api_key")
	}
	for _, tc := range []struct {
		step, who, reviewed string
		started             int64
		want                bool
	}{
		{"work", "assignee", "", 1, true},
		{"work", "assignee", "", 0, false},
		{"work", "reviewer", "", 1, false},
		{"review", "reviewer", "", 1, true},
		{"work", "reviewer", "reviewer", 1, true},
		{"work", "reviewer", "former", 1, false},
		{"review", "other", "", 1, false},
	} {
		task := proto.TaskRow{State: "active", Step: tc.step, Assignee: "assignee", Reviewer: "reviewer"}
		if tc.started == 0 {
			task.State = "queued"
		}
		if tc.reviewed != "" {
			task.Review = &proto.Review{By: tc.reviewed}
		}
		cardTestSame(t, cfmTakesPart(task, tc.who), tc.want)
	}
	s := NewState("g", "h", "owner")
	s.AIs["ai"] = proto.AIMemberRow{MemberRow: proto.MemberRow{User: "owner"}}
	taskID := "task"
	s.Tasks[taskID] = proto.TaskRow{State: "active", Assignee: "ai"}
	for _, state := range []string{"done", "cancelled"} {
		task := proto.TaskRow{State: state, Step: "review", Assignee: "a", Reviewer: "r"}
		cardTestSame(t, cfmTakesPart(task, "a"), true)
		cardTestSame(t, cfmTakesPart(task, "r"), true)
		cardTestSame(t, cfmTakesPart(task, "former"), false)
	}
	cardTestSame(t, s.cfmAllowed(cardTestDisk{}, "other", &taskID, "ai"), true)
	cardTestSame(t, s.cfmAllowed(cardTestDisk{}, "other", nil, "ai"), false)
	wakes := map[string][]int64{"ai": {10}}
	it := Item{AI: "ai", Why: "watch"}
	cardTestSame(t, inboxWake(wakes, it, 1, 20), it)
	cardTestSame(t, wakes, map[string][]int64{"ai": {10}})
}

// The confirm cards of a design meeting and who gets a turn in it
// (planning/contracts/board.md 6.2).
func TestConfirmMeetingCardsAndTurns(t *testing.T) {
	s := NewState("g", "h", "u-alex")
	s.Group = proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: "g"}, Secretary: "sec"}
	s.People["alex"] = proto.HumanMemberRow{MemberRow: proto.MemberRow{User: "u-alex"}}
	s.People["bob"] = proto.HumanMemberRow{MemberRow: proto.MemberRow{User: "u-bob"}}
	member := func(id, user, account string, allow ...string) {
		s.AIs[id] = proto.AIMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id}, User: user}, Account: account, Allow: allow}
	}
	member("sec", "u-alex", "personal")
	member("mine", "u-alex", "personal")
	member("bobs", "u-bob", "personal", "u-alex")
	member("teamListed", "u-bob", "team", "u-alex")
	member("listed", "u-bob", "api_key", "u-alex")
	member("closed", "u-bob", "api_key")
	meeting := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "meet-1"}, Group: "g", Main: true, By: "sec", Kind: "meeting",
		State: &proto.CardState{Status: cardStatusPending}}
	c := Command{Who: Who{User: "u-alex", Human: "alex"}, Now: 99}

	// One direct card for each attendee whose owner's word the starter does not have, in their order.
	cards := s.cfmMeetCards(c, meeting, []string{"mine", "closed", "listed", "bobs", "teamListed"})
	re := "meet-1"
	card := func(ai string) proto.MsgRow {
		return proto.MsgRow{
			RowHeader: proto.RowHeader{Type: "msg", ID: cfmCardID("meet-1", ai)}, Group: "g", Main: true, By: "system", Kind: "confirm",
			Timestamp: 99, Mentions: []string{}, Re: &re, Body: briefJSON(proto.ConfirmBody{What: "direct", AI: ai, To: []string{"u-bob"}}),
			State: &proto.CardState{Status: cardStatusPending},
		}
	}
	cardTestSame(t, len(cards), 3)
	cardTestSame(t, []any{cards[0].Value(), cards[1].Value(), cards[2].Value()}, []any{card("closed"), card("bobs"), card("teamListed")})
	cardTestSame(t, s.cfmMeetCards(c, meeting, []string{"mine", "listed"}), []Row(nil))
	cardTestSame(t, s.cfmMeetCards(c, meeting, nil), []Row(nil))

	// A turn: the secretary always; a working AI with the starter's word, or with its card confirmed.
	by := "alex"
	meeting.State = &proto.CardState{Status: "started", By: &by}
	with := func(status string) cardTestDisk {
		held := card("bobs")
		held.State = &proto.CardState{Status: status}
		return cardTestDisk{held}
	}
	for _, tc := range []struct {
		name string
		d    Disk
		ai   string
		want bool
	}{
		{"the secretary", cardTestDisk{}, "sec", true},
		{"the starter's own AI", cardTestDisk{}, "mine", true},
		{"an AI that lists the starter", cardTestDisk{}, "listed", true},
		{"a colleague's AI whose card is not written yet", cardTestDisk{}, "bobs", false},
		{"a colleague's AI whose card is pending", with(cardStatusPending), "bobs", false},
		{"a colleague's AI whose card is confirmed", with(briefConfirmed), "bobs", true},
		{"a colleague's AI whose card is denied", with(cardStatusDenied), "bobs", false},
		{"a colleague's AI whose card expired", with("expired"), "bobs", false},
		{"another AI than the one whose card is confirmed", with(briefConfirmed), "closed", false},
	} {
		if got := s.cfmMeetAllowed(tc.d, meeting, tc.ai); got != tc.want {
			t.Errorf("%s: allowed = %t", tc.name, got)
		}
	}
	// Started by Bob: his AIs have his word, the secretary hosts, and Alex's AI needs a card.
	by = "bob"
	cardTestSame(t, []bool{s.cfmMeetAllowed(cardTestDisk{}, meeting, "sec"), s.cfmMeetAllowed(cardTestDisk{}, meeting, "bobs"),
		s.cfmMeetAllowed(cardTestDisk{}, meeting, "mine")}, []bool{true, true, false})

	// Only the card of a meeting that has ended is over.
	for _, tc := range []struct {
		kind, status string
		want         bool
	}{{"meeting", "ended", true}, {"meeting", "started", false}, {"meeting", "pending", false}, {"decision", "ended", false}, {"text", "", false}} {
		req := proto.MsgRow{Kind: tc.kind}
		if tc.status != "" {
			req.State = &proto.CardState{Status: tc.status}
		}
		cardTestSame(t, cfmMeetOver(req), tc.want)
	}
}

func TestConfirmMeetAllowedNilState(t *testing.T) {
	s := NewState("g", "h", "u-alex")
	s.Group = proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: "g"}, Secretary: "sec"}
	s.AIs["work"] = proto.AIMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: "work"}, User: "u-bob"}}

	nilState := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "meet-nil"}, Kind: "meeting"}
	nilBy := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "meet-noby"}, Kind: "meeting", State: &proto.CardState{Status: "started"}}
	cardTestSame(t, s.cfmMeetAllowed(cardTestDisk{}, nilState, "work"), false)
	cardTestSame(t, s.cfmMeetAllowed(cardTestDisk{}, nilBy, "work"), false)
	cardTestSame(t, s.cfmMeetAllowed(cardTestDisk{}, nilState, "sec"), true)
	cardTestSame(t, s.cfmMeetAllowed(cardTestDisk{}, nilBy, "sec"), true)
}
