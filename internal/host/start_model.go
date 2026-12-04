package host

import (
	"cmp"
	"encoding/json"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// memberLaunch is the model and effort a session's CLI starts with for a
// turn: the member row's; in a task session the task row's, a model of its own
// taking the CLI's default effort (contracts/step-3/profiles.md section 9);
// and for the secretary's coordination turn the group's secretary_effort
// (section 10).
func memberLaunch(h *Host, s Session, launch Launch, turn Turn) Launch {
	member, _ := lookupRow[proto.AIMemberRow](h, s.Group, "member", s.Member)
	launch.Model, launch.Effort = member.Model, member.Effort
	switch {
	case s.Kind == TaskSession:
		task, _ := lookupTaskRow(h, s.Group, s.Task)
		if task.Model != "" {
			launch.Model, launch.Effort = task.Model, ""
		}
		launch.Effort = cmp.Or(task.Effort, launch.Effort)
	case s.Kind == GroupSession && s.Secretary && turn.Coordinate:
		group, _ := lookupRow[proto.GroupRow](h, s.Group, "group", s.Group)
		launch.Effort = cmp.Or(group.SecretaryEffort, launch.Effort)
	}
	return launch
}

// coordinationTurn reports whether a turn's items are anything but mentions
// in the main line (contracts/step-3/profiles.md section 10).
func coordinationTurn(items []json.RawMessage) bool {
	for _, raw := range items {
		var item proto.InboxItem
		var msg proto.MsgRow
		proto.Decode(raw, &item)
		proto.Decode(item.Msg, &msg)
		if item.Item.Why != "mention" || msg.Thread != nil {
			return true
		}
	}
	return false
}

func claudeModelFlags(l Launch) []string {
	var flags []string
	if l.Model != "" {
		flags = append(flags, "--model", l.Model)
	}
	if l.Effort != "" {
		flags = append(flags, "--effort", l.Effort)
	}
	return flags
}

func codexModelFlags(l Launch) []string {
	var flags []string
	if l.Model != "" {
		flags = append(flags, "-m", l.Model)
	}
	if l.Effort != "" {
		flags = append(flags, "-c", "model_reasoning_effort="+marshalWire(l.Effort))
	}
	return flags
}

func codexSessionMissing(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "no rollout found for thread id") || strings.Contains(lower, "thread not found")
}
