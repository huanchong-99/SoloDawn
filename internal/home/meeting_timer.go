package home

import (
	"maps"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The meeting timer passes over the speaker at meeting.at when its member row
// is offline or limited, or 15 minutes have passed since its turn began,
// without adding it to ready. Silent while the group is paused
// (planning/contracts/board.md 6.3).

func init() {
	Timers.Add("meeting", meetTimer)
}

const meetTurnTimeout int64 = 15 * 60_000

func meetTimer(s *State, d Disk, now int64) Result {
	if s.Group.Paused != nil {
		return Result{}
	}
	var res Result
	for _, id := range slices.Sorted(maps.Keys(s.Reqs)) {
		if req := s.Reqs[id]; s.meetShouldPassOver(req, now) {
			step := s.meetNextTurn(d, now, req)
			res.Rows = append(res.Rows, step.Rows...)
			res.Items = append(res.Items, step.Items...)
		}
	}
	return res
}

func (s *State) meetShouldPassOver(req proto.ReqRow, now int64) bool {
	m := req.Meeting
	if m == nil {
		return false
	}
	return s.meetAway(m.At) || now-m.Since >= meetTurnTimeout
}
