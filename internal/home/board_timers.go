package home

import (
	"maps"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Board timers: claims releases claims whose task finished, whose author left
// the task's roles or stopped moving, and board_stale patrols open blocked
// entries and questions for the secretary (planning/contracts/board.md 5.7).

func init() {
	Timers.Add("claims", btimerClaims)
	Timers.Add("board_stale", btimerStale)
	After.Add("board_stale", btimerRememberStale)
}

const (
	btimerReleasedCode = "claim_released"
	btimerStaleCode    = "board_stale"
	btimerLimitedState = "limited"
	btimerWaitMS       = int64(30) * rndMinuteMS
)

// btimerClaims closes open or waiting claims with a task when their task or
// owner no longer holds them, notifying the secretary except when the task is
// final or the author left its roles.
func btimerClaims(s *State, _ Disk, now int64) Result {
	if s.Group.Paused != nil {
		return Result{}
	}
	var res Result
	for _, id := range slices.Sorted(maps.Keys(s.Board)) {
		s.btimerClaim(&res, s.Board[id], now)
	}
	return res
}

func (s *State) btimerClaim(res *Result, entry proto.BoardRow, now int64) {
	if !btimerOpenClaim(entry) {
		return
	}
	release, notice := s.btimerShouldRelease(entry, now)
	if !release {
		return
	}
	closed, rev := boardClose(entry, boardReleased, now)
	res.Rows = append(res.Rows, RowOf(closed), RowOf(rev))
	if notice {
		res.Items = append(res.Items, s.reqNotice(Item{Code: btimerReleasedCode, Req: entry.Req, Entry: entry.ID, Task: entry.Task})...)
	}
}

func btimerOpenClaim(entry proto.BoardRow) bool {
	return entry.Kind == boardClaim && entry.Task != "" && (entry.Status == boardOpen || entry.Status == boardWaiting)
}

func (s *State) btimerShouldRelease(entry proto.BoardRow, now int64) (release, notice bool) {
	task := s.Tasks[entry.Task]
	if btimerTaskGone(task, entry.By) {
		return true, false
	}
	if s.btimerMemberAway(entry.By, now) || btimerTaskStopped(task, now) || s.btimerTaskQuiet(task, now) {
		return true, true
	}
	return false, false
}

func btimerTaskGone(task proto.TaskRow, author string) bool {
	return cftFinal(task.State) || (author != task.Assignee && author != task.Reviewer)
}

func (s *State) btimerMemberAway(member string, now int64) bool {
	ai := s.AIs[member]
	return (ai.State == hevOffline || ai.State == btimerLimitedState) && now-ai.Since >= btimerWaitMS
}

func btimerTaskStopped(task proto.TaskRow, now int64) bool {
	if task.State == taskFailed {
		return true
	}
	return task.State == taskPaused && now-task.Wait.Since >= btimerWaitMS
}

func (s *State) btimerTaskQuiet(task proto.TaskRow, now int64) bool {
	if task.State != taskActive || task.Wait != nil || s.Group.Limits.IdleNoticeMinutes <= 0 {
		return false
	}
	return now-s.activity(task) >= 2*int64(s.Group.Limits.IdleNoticeMinutes)*rndMinuteMS
}

// btimerStale notifies the secretary once per version when an open blocked
// entry or question has had no change for 30 minutes.
func btimerStale(s *State, _ Disk, now int64) Result {
	if s.Group.Paused != nil {
		return Result{}
	}
	var items []Item
	for _, id := range slices.Sorted(maps.Keys(s.Board)) {
		entry := s.Board[id]
		if s.btimerIsStale(entry, now) {
			items = append(items, s.reqNotice(Item{Code: btimerStaleCode, Req: entry.Req, Entry: entry.ID, Task: entry.Task})...)
		}
	}
	return Result{Items: items}
}

func (s *State) btimerIsStale(entry proto.BoardRow, now int64) bool {
	if entry.Status != boardOpen || (entry.Kind != boardBlocked && entry.Kind != boardQuestion) {
		return false
	}
	return s.stale[entry.ID] != entry.Rev && now-entry.At >= btimerWaitMS
}

// btimerRememberStale records, once a board_stale notice commits, the version
// of its entry that was reported.
func btimerRememberStale(s *State, res Result) {
	for _, it := range res.Items {
		if it.Why == itemNotice && it.Code == btimerStaleCode {
			s.stale[it.Entry] = s.Board[it.Entry].Rev
		}
	}
}
