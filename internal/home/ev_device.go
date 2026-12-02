package home

import (
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Device-log entries accepted by the node become device rows in every group of
// that person (planning/contracts/envelope.md section 4;
// planning/contracts/rows.md section 2).

func init() { Events.Add("device", devEvent) }

func devEvent(s *State, _ Disk, _ int64, event any) Result {
	rows, ok := event.([]proto.DeviceRow)
	if !ok || len(rows) == 0 {
		return Result{}
	}
	user := rows[0].User
	if user != s.Owner && s.human(user) == "" {
		return Result{}
	}
	return devRows(s, rows, user)
}

func devRows(s *State, rows []proto.DeviceRow, user string) Result {
	log := devLogClone(s, user)
	held := len(log.Entries)
	var res Result
	for _, r := range rows {
		if devAccept(s, log, held, r) {
			res.GroupsChanged = res.GroupsChanged || devAccessChanged(s, r)
			res.Rows = append(res.Rows, RowOf(r))
		}
	}
	return res
}

func devLogClone(s *State, user string) *identity.Log {
	var entries []proto.Envelope
	if held := s.Logs[user]; held != nil {
		entries = held.Entries
	}
	log, _ := identity.Replay(user, entries)
	return log
}

func devAccept(s *State, log *identity.Log, held int, r proto.DeviceRow) bool {
	if r.Version <= held || (r.Op == "add" && s.deviceTaken(r.User, r.Device)) {
		return false
	}
	added, err := log.Apply(r.Env)
	return err == nil && added
}

func devAccessChanged(s *State, r proto.DeviceRow) bool {
	return s.Online[r.Device] && (r.Op == "add") != s.Serves(r.Device)
}

// devOwner is the owner's whole log as device rows.
func devOwner(s *State) (rows []Row) {
	for _, env := range s.Logs[s.Owner].Entries {
		rows = append(rows, RowOf(peopleDevice(env)))
	}
	return rows
}
