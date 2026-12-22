package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// dshMember is a host with one DSH member in a task session, as a group
// leaves it, whose CLI is the fake one replaying steps after its first prompt.
func dshMember(t *testing.T, steps string) (*Host, *runHome, Session) {
	t.Helper()
	h, rh, _, _ := setupRunEnv(t)
	Drivers = map[string]Driver{"dsh": dshDriver{}}
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, agtExeName("dsh")), "./fakecli/dsh").CombinedOutput(); err != nil {
		t.Fatalf("build fake dsh: %v\n%s", err, out)
	}
	script := filepath.Join(t.TempDir(), "dsh.json")
	agtCheck(t, os.WriteFile(script, []byte(`{"session":"dsh-task","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session"}}},
		`+steps+`
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"stopReason":"end_turn"}}},
		{"dir":"eof"}
	]}`), 0o600))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SOLODAWN_FAKE_DSH_SCRIPT", script)
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(t.TempDir(), "log"))
	folder := filepath.Join(t.TempDir(), "work")
	agtCheck(t, os.Mkdir(folder, 0o700))
	s := makeRunSession(SessionKey{Group: runGroup1, Member: runAI1, Task: runTask1}, TaskSession, folder)
	s.Agent = "dsh"
	agtCheck(t, h.Sessions.Create(s))
	return h, rh, s
}

// A group starts every session at level 3 when nothing is configured (R-40).
// The driver knew only level 1 until 2026-12-16, so no DSH member ever took a
// turn, while every test of the driver passed: each chose level 1 itself.
func TestDSHMemberTakesATurnAtTheLevelOfItsGroup(t *testing.T) {
	for _, tc := range []struct {
		setting, inside, outside string // default_level, and the files after the turn
	}{
		{"", "made by DSH", "made by DSH"},
		{"3", "made by DSH", "made by DSH"},
		{"1", "", ""},
	} {
		t.Run("default_level "+tc.setting, func(t *testing.T) {
			h, rh, s := dshMember(t, `
				{"dir":"dsh-write","msg":{"path":"inside.txt","text":"made by DSH"}},
				{"dir":"dsh-write","msg":{"path":"../outside.txt","text":"made by DSH"}},`)
			if tc.setting != "" {
				putSetting(t, h.Store, "default_level", tc.setting)
			}
			agtCheck(t, Runner.Turn(t.Context(), h, s.SessionKey, "write the files", Turn{Kind: ItemsTurn, Thread: s.Task}))
			assertMemberStatusCmd(t, rh, "working", s.Task)
			assertMemberStatusCmd(t, rh, "waiting", s.Task)
			read := func(path string) string {
				data, _ := os.ReadFile(filepath.Join(s.Folder, path))
				return string(data)
			}
			agtEqual(t, [2]string{read("inside.txt"), read("../outside.txt")}, [2]string{tc.inside, tc.outside})
		})
	}
}

// Measured on 2026-12-22 with the real DSH: a correction interrupted the first
// turn of a task 7 ms after its prompt. DSH had not asked its model yet and
// forgot the prompt, and "Continue the task." was all that the model ever got.
func TestDSHIsToldAgainWhatItWasInterruptedBeforeItsModelRead(t *testing.T) {
	h, _, s := dshMember(t, `
		{"dir":"stdin","msg":{"method":"session/cancel"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":3,"result":{"stopReason":"cancelled"}}},
		{"dir":"stdin","msg":{"method":"session/prompt"}},
		{"dir":"dsh-recall"},`)
	Instructions = func(Session) string { return "Be brief." }
	said := make(chan string, 1)
	Listeners["test"] = func(_ *Host, _ SessionKey, e Event) {
		if e.Kind == Said {
			said <- e.Words
		}
	}
	agtCheck(t, Runner.Turn(t.Context(), h, s.SessionKey, "The plan.", Turn{Kind: ItemsTurn, Thread: s.Task}))
	agtEqual(t, interruptSessionTurn(h, s.SessionKey, "jump", ""), true)
	waitForState(t, h, s.SessionKey, Waiting)
	agtCheck(t, Runner.Turn(t.Context(), h, s.SessionKey, "Continue the task.", Turn{Kind: ContinueTurn, Thread: s.Task}))
	agtEqual(t, <-said, "Be brief.\nThe plan.\n\nContinue the task.")
}
