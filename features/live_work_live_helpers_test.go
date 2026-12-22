//go:build acceptance

package features

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The run of TestLiveWork with scripted CLIs: what it measures and says, before a real CLI is asked.

// liveWorkScripted runs the work with a CLI of fakes, whose scripts are for its detection and then for its work, and
// returns the file that the run leaves, or why the CLI cannot be tried.
func liveWorkScripted(t *testing.T, fakes string, cli liveWorkCLI, limit time.Duration, detected string, script func(path, folder string) string) string {
	t.Helper()
	folder := t.TempDir()
	path := filepath.Join(folder, "script.json")
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(detected)
	t.Setenv("SOLODAWN_FAKE_"+strings.ToUpper(cli.agent)+"_SCRIPT", path)
	w, missing, err := startLiveWork(t, folder, fakes, cli)
	if err != nil {
		t.Fatal(err)
	}
	if missing != "" {
		return missing
	}
	write(script(path, w.workspaces["Nova"]))
	if err := w.work(limit); err != nil {
		t.Fatal(err)
	}
	if _, err := w.save(folder); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(folder, "live-work-"+cli.agent+".md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(saved)
}

func liveWorkHolds(t *testing.T, saved string, patterns ...string) {
	t.Helper()
	for _, pattern := range patterns {
		if !regexp.MustCompile("(?m)" + pattern).MatchString(saved) {
			t.Errorf("no line matches %s in\n%s", pattern, saved)
		}
	}
}

// liveWorkTaskScript starts a task, whose own session then has these turns.
func liveWorkTaskScript(turns ...cliTurn) func(path, folder string) string {
	return func(path, folder string) string {
		return claudeWorkScript(folder, cliTurn{acts: []cliAct{
			{file: path, text: claudeWorkScript(folder, turns...), untold: true},
			{call: "start_task", arguments: map[string]any{"title": "Split the bill", "plan": "Write the rules, then the program."}},
		}})
	}
}

func TestLiveWorkScripted(t *testing.T) {
	fakes := buildFakeCLIs(t)
	rules := cliAct{file: "docs/rules.md", text: "# Rules\n\n" + liveWorkSentence + "\n"}
	t.Run("a task that is corrected", func(t *testing.T) {
		saved := liveWorkScripted(t, fakes, liveWorkCLIs[0], time.Minute, `{}`, liveWorkTaskScript(
			cliTurn{acts: []cliAct{{say: "I write the rules.\nThen the program."}, rules}, interrupted: true},
			cliTurn{acts: []cliAct{{file: "docs/rules.md", text: "# Rules\n\nEveryone pays for what they ordered.\n"}}},
			cliTurn{acts: []cliAct{{run: "python3 split.py", text: "secret of the output\n"}, {say: "It works."},
				{call: "submit_task", arguments: map[string]any{"summary": "The rules and the program are there."}}}},
		))
		liveWorkHolds(t, saved,
			`^\| claude +\| its own model \|$`,
			`^\| paragraphs of words +\| 2 \|$`,
			`^\| actions +\| edit 2, run 1 \|$`,
			`^\| versions of documents +\| docs/rules.md 2 \|$`,
			`^\| corrected words +\| `+regexp.QuoteMeta(liveWorkSentence)+` \|$`,
			`^\| from the correction to the change +\| \d+\.\d s \|$`,
			"^\\| from the correction to `done` +\\| \\d+\\.\\d s \\|$",
			`^\| the task +\| T-1 done `,
			"^\\| `live.put` to the home +\\| \\d{3,} bytes, \\d+ kB an hour \\|$",
			`^\| pushes to one watcher +\| \d{3,} bytes, \d+ kB an hour \|$`,
			`^ +\d+\.\ds  task   say I write the rules\.\n {17}Then the program\.$`,
			`^ +\d+\.\ds  task   edit docs/rules.md \+3 -3$`,
			`^ +\d+\.\ds  group  end completed, 0 edits$`)
		if strings.Contains(saved, "secret of the output") || strings.Contains(saved, "NOTE") {
			t.Errorf("the file holds what it leaves out:\n%s", saved)
		}
	})
	t.Run("a CLI that does not stop", func(t *testing.T) {
		start := time.Now()
		t.Run("run", func(t *testing.T) {
			saved := liveWorkScripted(t, fakes, liveWorkCLIs[0], 3*time.Second, `{}`, liveWorkTaskScript(
				cliTurn{acts: []cliAct{{say: "I think about it."}, {waitFor: "nothing"}}},
			))
			liveWorkHolds(t, saved,
				`^\| corrected words +\| none: no document came, so there was nothing to correct \|$`,
				`^\| from the correction to the change +\| it did not come \|$`,
				`^\| the task +\| stopped by the test after 3s; T-1 active `)
		})
		// The script waits for a minute: the end of the run has stopped the CLI.
		if took := time.Since(start); took > 40*time.Second {
			t.Errorf("the run took %v", took)
		}
	})
	t.Run("a driver that hands on nothing", func(t *testing.T) {
		dsh, err := ensureFakeDSH()
		if err != nil {
			t.Fatal(err)
		}
		const flash = `["deepseek-official","deepseek-flash"]`
		listed := dshProbeScript(","+dshListed, "", dshSetModelSteps(flash, "")+dshSetModelSteps(`["deepseek-official","deepseek-v4-pro"]`, ""))
		saved := liveWorkScripted(t, dsh, liveWorkCLIs[1], time.Minute, listed, func(string, string) string {
			const current = `["deepseek-official","deepseek-v4-flash"]`
			return `{"session":"dsh-live","steps":[
				{"dir":"stdin","msg":{"method":"initialize"}},
				{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
				{"dir":"stdin","msg":{"method":"session/new"}},
				{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[` + dshModelOption(current, dshListed, "") + `]}}},
				` + dshSetModelSteps(current, "") + dshSetModelSteps(flash, "") + `
				{"dir":"stdin","msg":{"method":"session/prompt"}},
				{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"stopReason":"end_turn"}}},
				{"dir":"eof"}]}`
		})
		liveWorkHolds(t, saved,
			`^\| dsh +\| deepseek-official/deepseek-flash \|$`,
			"^\\| NOTE +\\| only `msg` and `end` steps came: the driver of dsh hands on no words and no actions, or the AI did nothing \\|$",
			`^\| the task +\| none: the AI's turn ended as completed before it started one \|$`)
		if missing := liveWorkScripted(t, dsh, liveWorkCLIs[1], time.Minute, dshProbeScript("", "", ""), nil); missing != "dsh is not signed in here" {
			t.Errorf("without a sign-in: %s", missing)
		}
	})
	t.Run("a CLI that is not installed", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if missing := liveWorkScripted(t, "", liveWorkCLIs[2], time.Minute, `{}`, nil); missing != "codex is not installed here" {
			t.Error(missing)
		}
	})
}

func TestLiveWorkIsChosenByName(t *testing.T) {
	clis, err := liveWorkChosen(liveWorkDefault)
	if err != nil || len(clis) != 2 || clis[0].agent != "claude" || clis[1].model != "deepseek-flash" {
		t.Errorf("by default %+v, %v", clis, err)
	}
	if _, err := liveWorkChosen("claude,cloud"); err == nil || !strings.Contains(err.Error(), `"cloud"`) {
		t.Errorf("an unknown name gives %v", err)
	}
}
