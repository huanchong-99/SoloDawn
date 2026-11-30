package home

import (
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestMeetEndNilState(t *testing.T) {
	s := NewState("g", "h", "u-alex")
	s.Group = proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: "g"}, Secretary: "sec"}
	card := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "meet-1"}, Kind: "meeting"}
	req := proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: "req-1"},
		Stage:     reqMeeting,
		Meeting:   &proto.ReqMeeting{Card: "meet-1", Round: 2},
	}
	items := s.meetEnd(&card, &req, meetEndStopped)
	if card.State == nil || card.State.Status != cfmMeetEnded {
		t.Fatalf("card.State = %+v; want status %q", card.State, cfmMeetEnded)
	}
	if card.State.End == nil || *card.State.End != meetEndStopped {
		t.Fatalf("card.State.End = %v; want %q", card.State.End, meetEndStopped)
	}
	if card.State.Rounds == nil || *card.State.Rounds != 2 {
		t.Fatalf("card.State.Rounds = %v; want 2", card.State.Rounds)
	}
	if req.Meeting != nil || req.Stage != reqPlanning {
		t.Fatalf("req after meetEnd: meeting=%v stage=%q", req.Meeting, req.Stage)
	}
	if len(items) != 1 || items[0].Code != meetNoticeEnded {
		t.Fatalf("items = %+v; want meeting_ended notice", items)
	}
}
