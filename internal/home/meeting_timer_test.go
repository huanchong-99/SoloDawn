package home_test

import (
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func meetTimerCard(id, status string) proto.MsgRow {
	by, at := ownerID, int64(clock-1000)
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: id},
		Kind:      "meeting",
		State:     &proto.CardState{Status: status, By: &by, At: &at},
	}
}

func meetTimerReq(id, cardID, at string, round int, since int64, attendees ...string) proto.ReqRow {
	return proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: id},
		Stage:     "meeting",
		Meeting: &proto.ReqMeeting{
			Card: cardID, Attendees: attendees, Round: round, At: at, Ready: []string{aiID}, Since: since,
		},
	}
}

func TestMeetTimerTimeoutAndStatus(t *testing.T) {
	timer := home.Timers["meeting"]
	const timeout int64 = 15 * 60_000

	s := meetState(t)
	d := disk{
		"c1": meetTimerCard("c1", "started"),
		"c2": meetTimerCard("c2", "started"),
		"c3": meetTimerCard("c3", "started"),
	}
	s.Reqs["r0"] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: "r0"}, Stage: "planning"}
	// Exact boundary: 15m - 1ms stays; 15m passes over.
	s.Reqs["r1"] = meetTimerReq("r1", "c1", meetA, 1, clock-(timeout-1), meetA, meetB)
	// Limited/missing/offline speakers are passed over immediately; secretary timeout in round 3 ends the meeting.
	lim := s.AIs[meetB]
	lim.State = "limited"
	s.AIs[meetB] = lim
	s.Reqs["r2"] = meetTimerReq("r2", "c2", meetB, 1, clock, meetB, id(99), meetC)
	// Offline speaker is passed over immediately.
	off := s.AIs[meetC]
	off.State = "offline"
	s.AIs[meetC] = off
	// Secretary timeout in round 3 ends the meeting when passed over.
	s.Reqs["r3"] = meetTimerReq("r3", "c3", aiID, 3, clock-timeout, meetC)

	// Run at clock: r1 is untouched; r2 passes over meetB (limited) and meetC (offline) to the secretary; r3 ends after round 3.
	res1 := timer(s, d, clock)
	equal(t, len(res1.Rows), 3) // r2, c3 (ended), r3 (ended)
	equal(t, len(res1.Items), 2)
	equal(t, res1.Items[0], home.Item{AI: aiID, Why: "meet", Msg: "c2", Req: "r2"})
	equal(t, res1.Items[1], home.Item{AI: aiID, Why: "notice", Code: "meeting_ended", Req: "r3", Msg: "c3"})

	var gotR3 proto.ReqRow
	var gotC3 proto.MsgRow
	for _, r := range res1.Rows {
		switch v := r.Value().(type) {
		case proto.ReqRow:
			if v.ID == "r2" {
				equal(t, v.Meeting.At, aiID)
				equal(t, v.Meeting.Ready, []string{aiID}) // not added, existing preserved until round ends
			}
			if v.ID == "r3" {
				gotR3 = v
			}
		case proto.MsgRow:
			gotC3 = v
		}
	}
	equal(t, gotR3.Stage, "planning")
	equal(t, gotR3.Meeting, (*proto.ReqMeeting)(nil))
	equal(t, *gotC3.State.End, "rounds")

	// Advance 1ms to hit exact 15m timeout on r1 -> passes over meetA without marking ready; meetB is limited so reaches aiID.
	s.Commit(s.Seal(res1))
	res2 := timer(s, d, clock+1)
	equal(t, res2.Items, []home.Item{{AI: aiID, Why: "meet", Msg: "c1", Req: "r1"}})

	// Paused group produces nothing even past timeout.
	s.Group.Paused = &proto.GroupPause{By: ownerID, At: clock}
	resPaused := timer(s, d, clock+timeout+1)
	equal(t, len(resPaused.Rows), 0)
	equal(t, len(resPaused.Items), 0)
}
