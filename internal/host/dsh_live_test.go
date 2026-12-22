package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// playDSH gives a driver the lines of DSH and returns its events other than
// Active. A line {"path":…,"text":…} is a file of the folder as it is from then
// on, without text when it is gone.
func playDSH(t *testing.T, folder string, lines ...string) []Event {
	t.Helper()
	p := &dshProcess{launch: Launch{Folder: folder}, events: make(chan Event, 256), tools: map[string]dshTool{}}
	for _, line := range lines {
		var file struct {
			Path string
			Text *string
		}
		var frame dshRPCFrame
		codexNoErr(t, json.Unmarshal([]byte(line), &file))
		codexNoErr(t, json.Unmarshal([]byte(line), &frame))
		switch path := filepath.Join(folder, file.Path); {
		case file.Text != nil:
			codexNoErr(t, os.WriteFile(path, []byte(*file.Text), 0o600))
		case file.Path != "":
			os.Remove(path)
		default:
			p.promptID = 1
			p.handle(frame, []byte(line))
		}
	}
	close(p.events)
	var got []Event
	for e := range p.events {
		if e != (Event{Kind: Active}) {
			got = append(got, e)
		}
	}
	return got
}

// The capture is two turns of DSH 0.3.0-rc.4, shortened: every kind of tool,
// a refused edit, and a command that was running when the turn was cancelled.
func TestDSHReportsTheWordsAndActionsOfACapture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "dsh-work.json"))
	codexNoErr(t, err)
	var steps []struct{ Msg json.RawMessage }
	codexNoErr(t, json.Unmarshal(raw, &steps))
	var lines []string
	for _, step := range steps {
		lines = append(lines, string(step.Msg))
	}
	folder := t.TempDir()
	file := func(name string) string { return filepath.Join(folder, name) }
	const (
		rules   = "# Rules\n\nWater comes first.\n\nKeep the paths dry.\n"
		cleared = "# Rules\n\nWater comes first.\n\nKeep the paths dry and clear.\n"
		clean   = "# Rules\n\nClean water comes first.\n\nKeep the paths dry and clear.\n"
		oldList = "# Old list\n\n- one\n- two\n- three\n- four\n- five\n- six\n- seven\n- eight\n"
	)
	codexEqual(t, eventLines(playDSH(t, folder, lines...)), eventLines([]Event{
		{Kind: Said, Words: "I will read rain.txt next."},
		{Kind: Did, Action: &Action{Act: "read", Path: file("rain.txt"), OK: true}},
		{Kind: Said, Words: "I will search this folder’s files for “river” next."},
		{Kind: Did, Action: &Action{Act: "search", Name: "river", OK: true}},
		{Kind: Said, Words: "I will create rules.md with the requested text next."},
		{Kind: Did, Action: &Action{Act: "edit", Path: file("rules.md"), OK: true, Diff: "+# Rules\n+\n+Water comes first.\n+\n+Keep the paths dry.\n"}},
		{Kind: Said, Words: "I will update the sentence in rules.md next."},
		{Kind: Did, Action: &Action{Act: "edit", Path: file("rules.md"), OK: true, Before: rules,
			Diff: "@@ -2,4 +2,4 @@\n \n Water comes first.\n \n-Keep the paths dry.\n+Keep the paths dry and clear.\n"}},
		{Kind: Said, Words: "I will overwrite list.md with its heading and items, omitting “- two” and appending “- nine” next."},
		{Kind: Did, Action: &Action{Act: "edit", Path: file("list.md"), OK: true, Before: oldList,
			Diff: "@@ -1,10 +1,5 @@\n-# Old list\n+# List\n \n - one\n-- two\n - three\n-- four\n-- five\n-- six\n-- seven\n-- eight\n+- nine\n"}},
		{Kind: Said, Words: "I will patch rules.md and add notes.txt in one apply_patch call next."},
		{Kind: Did, Action: &Action{Act: "edit", Path: file("rules.md"), OK: true, Before: cleared,
			Diff: "@@ -1,5 +1,5 @@\n # Rules\n \n-Water comes first.\n+Clean water comes first.\n \n Keep the paths dry and clear.\n"}},
		{Kind: Did, Action: &Action{Act: "edit", Path: file("notes.txt"), OK: true, Diff: "+Done by the river.\n"}},
		{Kind: Said, Words: "I will count the lines in rules.md and list.md next."},
		{Kind: Did, Action: &Action{Act: "run", Name: "wc -l rules.md list.md", OK: true, Out: "       5 rules.md\n       5 list.md\n      10 total\n"}},
		{Kind: Said, Words: "I will check for missing.txt with ls next."},
		{Kind: Did, Action: &Action{Act: "run", Name: "ls missing.txt", Out: "[stderr]\nls: missing.txt: No such file or directory\n[exit code: 1]"}},
		{Kind: Said, Words: "I read rain.txt and found “river” on line 2. I created rules.md, updated its text, overwrote list.md without “- two” and with “- nine” appended, and added notes.txt with a single apply_patch call.\n\n" +
			"The command `wc -l rules.md list.md` reported 5 lines for rules.md, 5 for list.md, and 10 total. The command `ls missing.txt` reported “No such file or directory” with exit code 1.\n\n" +
			"- rules.md updated\n\n- list.md updated\n\n- notes.txt created\n\n```text\nrules.md: 5 lines\n\nlist.md: 5 lines\n```"},
		{Kind: TurnEnded, Status: "completed"},
		{Kind: Did, Action: &Action{Act: "edit", Path: file("rules.md"), OK: true, Before: clean,
			Diff: "@@ -1,4 +1,4 @@\n-# Rules\n+# House rules\n \n Clean water comes first.\n \n"}},
		{Kind: Did, Action: &Action{Act: "edit", Path: file("rules.md")}},
		{Kind: Said, Words: "I wait now while the command runs."},
		{Kind: Did, Action: &Action{Act: "run", Name: "echo started; sleep 40; echo ended", Out: "Error: tool call aborted"}},
		{Kind: TurnEnded, Status: "interrupted"},
	}))
}

// dshCall is the line that names a call of a tool.
func dshCall(tool string, input any) string {
	return dshUpdateLine(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "c1", "title": tool, "rawInput": input})
}

// dshResult is the line with its result.
func dshResult(status, text string) string {
	return dshUpdateLine(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "c1", "status": status,
		"content": []any{map[string]any{"type": "content", "content": map[string]string{"type": "text", "text": text}}}})
}

func dshUpdateLine(update map[string]any) string {
	return marshalWire(map[string]any{"method": "session/update", "params": map[string]any{"update": update}})
}

func dshFile(name, text string) string {
	return marshalWire(map[string]string{"path": name, "text": text})
}

func TestDSHActions(t *testing.T) {
	folder := t.TempDir()
	file := func(name string) string { return filepath.Join(folder, name) }
	for _, tc := range []struct {
		tool   string
		input  any
		status string
		text   string
		want   Action
	}{
		{"read", map[string]any{"file_path": file("a.md"), "limit": 5}, "completed", "text", Action{Act: "read", Path: file("a.md"), OK: true}},
		{"read_image", map[string]any{"file_path": "a.png"}, "failed", "Error: no such file", Action{Act: "read", Path: file("a.png")}},
		{"pwsh", map[string]any{"command": "Get-Date"}, "completed", "Friday", Action{Act: "run", Name: "Get-Date", OK: true, Out: "Friday"}},
		{"bash", map[string]any{"command": "sleep 9"}, "completed", "a\n[killed by signal: SIGKILL]", Action{Act: "run", Name: "sleep 9", Out: "a\n[killed by signal: SIGKILL]"}},
		{"bash", map[string]any{"command": "cat log"}, "completed", "a\n[exit code: 1]\nb", Action{Act: "run", Name: "cat log", OK: true, Out: "a\n[exit code: 1]\nb"}},
		{"glob", map[string]any{"pattern": "*.md"}, "completed", "a.md", Action{Act: "search", Name: "*.md", OK: true}},
		{"web_search", map[string]any{"queries": []string{"rain", "snow"}}, "completed", "x", Action{Act: "search", Name: "rain, snow", OK: true}},
		{"mcp__other__find", "no object", "completed", "x", Action{Act: "other", Name: "mcp__other__find", OK: true}},
	} {
		// A result seen twice is one action.
		result := dshResult(tc.status, tc.text)
		codexEqual(t, eventLines(playDSH(t, folder, dshCall(tc.tool, tc.input), result, result)), eventLines([]Event{{Kind: Did, Action: &tc.want}}))
	}
}

// Neither a call of the node's own tools, nor a thought, nor a call without a
// result is a step of the AI.
func TestDSHLinesThatAreNoStep(t *testing.T) {
	got := playDSH(t, t.TempDir(), dshCall("mcp__solodawn__post", map[string]any{}), dshResult("completed", "ok"),
		dshUpdateLine(map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]string{"type": "text", "text": "a thought"}}),
		dshCall("bash", map[string]any{"command": "ls"}), `{"id":1,"result":{"stopReason":"end_turn"}}`, dshResult("completed", "late"))
	codexEqual(t, eventLines(got), eventLines([]Event{{Kind: TurnEnded, Status: "completed"}}))
}

// A patch names its files in its own lines; the one that DSH did not reach
// before it stopped is an edit that did not work.
func TestDSHPatch(t *testing.T) {
	folder := t.TempDir()
	path := func(name string) string { return filepath.Join(folder, name) }
	patch := "*** Begin Patch\n*** Update File: old.md\n*** Move to: new.md\n@@\n-a\n+b\n*** Delete File: gone.md\n*** Update File: kept.md\n@@\n-x\n+y\n*** End Patch"
	got := playDSH(t, folder, dshFile("old.md", "a\n"), dshFile("gone.md", "g\n"), dshFile("kept.md", "k\n"),
		dshCall("apply_patch", map[string]any{"input": patch}),
		`{"path":"old.md"}`, dshFile("new.md", "b\n"), `{"path":"gone.md"}`,
		dshResult("completed", "Patch stopped after 2 of 3 operations."))
	codexEqual(t, eventLines(got), eventLines([]Event{
		{Kind: Did, Action: &Action{Act: "edit", Path: path("old.md"), OK: true, Before: "a\n", Diff: "-a\n"}},
		{Kind: Did, Action: &Action{Act: "edit", Path: path("new.md"), OK: true, Diff: "+b\n"}},
		{Kind: Did, Action: &Action{Act: "edit", Path: path("gone.md"), OK: true, Before: "g\n", Diff: "-g\n"}},
		{Kind: Did, Action: &Action{Act: "edit", Path: path("kept.md")}},
	}))
}

// A file that had its new text already when the call was named is told without
// a change, not with a wrong one.
func TestDSHEditReadTooLate(t *testing.T) {
	folder := t.TempDir()
	got := playDSH(t, folder, dshFile("a.md", "b\n"), dshCall("write", map[string]any{"file_path": "a.md", "content": "b\n"}), dshResult("completed", "ok"))
	codexEqual(t, eventLines(got), eventLines([]Event{{Kind: Did, Action: &Action{Act: "edit", Path: filepath.Join(folder, "a.md"), OK: true}}}))
}

func TestTextDiff(t *testing.T) {
	numbers := func(n int) string { return strings.Repeat("1\n", n) }
	for _, tc := range []struct{ name, before, after, want string }{
		{"no change", "a\n", "a\n", ""},
		{"nothing at all", "", "", ""},
		{"a new file", "", "a\nb", "+a\n+b"},
		{"an emptied file", "a\nb\n", "", "-a\n-b\n"},
		{"near changes are one hunk", "a\n1\n2\n3\n4\n5\n6\nb\n", "A\n1\n2\n3\n4\n5\n6\nB\n", "@@ -1,8 +1,8 @@\n-a\n+A\n 1\n 2\n 3\n 4\n 5\n 6\n-b\n+B\n"},
		{"far changes are two hunks", "0\na\n1\n2\n3\n4\n5\n6\n7\nb\n8\n9\n10\n11\n", "0\nx\ny\nz\n1\n2\n3\n4\n5\n6\n7\nb\nc\nd\n8\n9\n10\n11\n",
			"@@ -1,5 +1,7 @@\n 0\n-a\n+x\n+y\n+z\n 1\n 2\n 3\n@@ -8,6 +10,8 @@\n 6\n 7\n b\n+c\n+d\n 8\n 9\n 10\n"},
		{"no newline at the end", "a\nb", "a\nc", "@@ -1,2 +1,2 @@\n a\n-b\n+c\n"},
		{"the most changes that are looked for", numbers(diffLimit) + "a\n", "a\n", "@@ -1,2001 +1,1 @@\n" + strings.Repeat("-1\n", diffLimit) + " a\n"},
		{"more changes are a replacement", numbers(diffLimit+1) + "a\n", "a\n", "@@ -1,2002 +1,1 @@\n" + strings.Repeat("-1\n", diffLimit+1) + "-a\n+a\n"},
	} {
		if got := textDiff(tc.before, tc.after); got != tc.want {
			t.Errorf("%s: got %.300q, want %.300q", tc.name, got, tc.want)
		}
	}
}

// The way has the lines of both texts in their order, and no shorter one exists.
func TestDiffLinesIsTheShortestWay(t *testing.T) {
	texts := []string{"", "a", "b", "ab", "ba", "aab", "abab", "babba", "abcabba", "cbabac", "xaybzc", "abc"}
	for _, before := range texts {
		for _, after := range texts {
			a, b := strings.Split(before, ""), strings.Split(after, "")
			way := diffLines(a, b)
			was := slices.DeleteFunc(slices.Clone(way), func(line string) bool { return line[0] == '+' })
			is := slices.DeleteFunc(slices.Clone(way), func(line string) bool { return line[0] == '-' })
			text := func(lines []string) string {
				var out strings.Builder
				for _, line := range lines {
					out.WriteString(line[1:])
				}
				return out.String()
			}
			codexEqual(t, []string{text(was), text(is)}, []string{before, after})
			codexEqual(t, signs(way, ' '), longestCommon(a, b))
		}
	}
}

// longestCommon counts the lines that a and b can keep, by trying every way.
func longestCommon(a, b []string) int {
	switch {
	case len(a) == 0 || len(b) == 0:
		return 0
	case a[0] == b[0]:
		return 1 + longestCommon(a[1:], b[1:])
	}
	return max(longestCommon(a[1:], b), longestCommon(a, b[1:]))
}
