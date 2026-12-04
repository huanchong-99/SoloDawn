package host

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func profileMembers(rows *Rows, group string) []proto.AIMemberRow {
	var members []proto.AIMemberRow
	for _, raw := range rows.Of(group, "member") {
		var ai proto.AIMemberRow
		if proto.Decode(raw, &ai) == nil && ai.Kind == "ai" {
			members = append(members, ai)
		}
	}
	slices.SortStableFunc(members, func(a, b proto.AIMemberRow) int { return cmp.Compare(a.Name, b.Name) })
	return members
}

func (c *turnCtx) profileRoster() string {
	lines := []string{"AI members (CLI on computer · folder · tier · state · skills):"}
	for _, ai := range profileMembers(c.h.Rows, c.s.Group) {
		lines = append(lines, c.profileMemberLine(ai))
	}
	return strings.Join(lines, "\n")
}

func (c *turnCtx) profileMemberLine(ai proto.AIMemberRow) string {
	cli := ai.CLI
	if ai.Tool != "" {
		cli += " (" + ai.Tool + ")"
	}
	line := fmt.Sprintf("- %q · %s on %s · %s · %s · %s", ai.Name, cli, oneLine(ai.HostName), oneLine(ai.Workspace), profileTier(ai), oneLine(ai.State))
	if ai.Task != "" {
		line += " on " + c.taskRef(ai.Task)
	}
	line += profileUsage(ai.Usage, c.h.Now())
	if ai.Skills != "" {
		line += " · " + ai.Skills
	}
	if ai.ID == c.s.Member || len(ai.Offers) == 0 {
		return line
	}
	return line + "\n  models: " + profileOffers(ai.Offers)
}

// profileOffers is what a working AI's CLI lists, for the secretary to choose
// a task's model and effort from (contracts/step-3/profiles.md section 3).
// Each model id and effort is cut to one line so a remote host's offers cannot
// forge lines in the secretary's turn.
func profileOffers(offers []proto.ModelOffer) string {
	models := make([]string, len(offers))
	for i, o := range offers {
		models[i] = oneLine(o.Model)
		if len(o.Efforts) > 0 {
			models[i] += " (" + joinOneLine(o.Efforts) + ")"
		}
	}
	return strings.Join(models, " · ")
}

func joinOneLine(items []string) string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = oneLine(item)
	}
	return strings.Join(out, ", ")
}

func oneLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	s, _, _ = strings.Cut(s, "\r")
	return s
}

var carriedNewlines = strings.NewReplacer(
	"\r\n", "\n",
	"\r", "\n",
	"\v", "\n",
	"\f", "\n",
	"\u0085", "\n",
	"\u2028", "\n",
	"\u2029", "\n",
)

// escapeCarried prefixes any line of carried multi-line text that begins with
// ==, -- or [SoloDawn] after optional Unicode whitespace or format characters
// with "> ", so member text cannot imitate SoloDawn's own turn headers.
func escapeCarried(s string) string {
	lines := strings.Split(carriedNewlines.Replace(s), "\n")
	for i, line := range lines {
		if looksLikeHeader(line) {
			lines[i] = "> " + line
		}
	}
	return strings.Join(lines, "\n")
}

func looksLikeHeader(line string) bool {
	trimmed := strings.TrimLeftFunc(line, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r)
	})
	return strings.HasPrefix(trimmed, "==") ||
		strings.HasPrefix(trimmed, "--") ||
		strings.HasPrefix(trimmed, "[SoloDawn]")
}

func profileUsage(u proto.Usage, now time.Time) string {
	if u.WindowPct == nil || (u.WindowResets != nil && *u.WindowResets <= now.UnixMilli()) {
		return ""
	}
	text := " · window " + strconv.FormatFloat(*u.WindowPct, 'f', -1, 64) + "% used"
	if u.WindowResets != nil {
		hours := int(math.Ceil(float64(*u.WindowResets-now.UnixMilli()) / float64(time.Hour.Milliseconds())))
		text += fmt.Sprintf(", resets in %d h", hours)
	}
	return text
}

func profileTier(ai proto.AIMemberRow) string {
	return cmp.Or(ai.Tier, "standard")
}

func profileStrength(ai proto.AIMemberRow) int {
	return slices.Index([]string{"light", "standard", "strong"}, profileTier(ai))
}

func profileCandidates(rows *Rows, group, assignee string) string {
	members := profileMembers(rows, group)
	index := slices.IndexFunc(members, func(ai proto.AIMemberRow) bool { return ai.ID == assignee })
	var names []string
	strength := profileStrength(members[index])
	for _, ai := range members {
		if profileStrength(ai) > strength {
			names = append(names, fmt.Sprintf("%q (%s)", ai.Name, profileTier(ai)))
		}
	}
	return cmp.Or(strings.Join(names, ", "), "none currently listed")
}

func profileMustAsk(task proto.TaskRow) bool {
	return task.Stuck != nil && task.Stuck.Ask
}

func (c *turnCtx) appendEscalation(body string, p parsedItem) string {
	task, ok := c.lookupTask(itemThread(string(p.item.Task), p.msg))
	if !ok || !profileMustAsk(task) {
		return body
	}
	line := fmt.Sprintf("This is failure %d in a row of the same kind (%s). Before you submit again, call ask to one of: %s. Then continue with the answer.",
		task.Stuck.N, task.Stuck.Kind, profileCandidates(c.h.Rows, c.s.Group, task.Assignee))
	if body == "" {
		return line
	}
	return body + "\n" + line
}

func profileRequireAnswered(rows *Rows, group string, task proto.TaskRow) error {
	if profileMustAsk(task) {
		return &Error{Code: "conflict", Message: "Ask a stronger AI before submitting again. Candidates: " + profileCandidates(rows, group, task.Assignee) + "."}
	}
	return nil
}
