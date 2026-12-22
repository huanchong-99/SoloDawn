package host

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func buildFakeDSH(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, agtExeName("dsh"))
	if out, err := exec.Command("go", "build", "-o", bin, "./fakecli/dsh").CombinedOutput(); err != nil {
		t.Fatalf("build fake dsh: %v\n%s", err, out)
	}
	return dir
}

// dshUseTempDir makes dir the temporary directory of this process: TMPDIR names it on Unix, TMP and
// TEMP on Windows.
func dshUseTempDir(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
}

func useFakeDSH(t *testing.T, script string) {
	t.Helper()
	binDir := buildFakeDSH(t)
	scriptPath := filepath.Join(t.TempDir(), "dsh.json")
	codexNoErr(t, os.WriteFile(scriptPath, []byte(script), 0o600))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SOLODAWN_FAKE_DSH_SCRIPT", scriptPath)
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(t.TempDir(), "log"))
}

func dshLaunch(t *testing.T, session string, level int) Launch {
	t.Helper()
	return Launch{
		Folder:       t.TempDir(),
		Session:      session,
		Level:        level,
		Shim:         []string{"solodawn", "mcp", "--token", "t1"},
		Instructions: "Be concise.",
	}
}

func dshEvents(t *testing.T, ch <-chan Event) []Event {
	t.Helper()
	var got []Event
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e, ok := <-ch:
			if !ok {
				return got
			}
			got = append(got, e)
		case <-deadline:
			t.Fatalf("timed out waiting for dsh events; saw %+v", got)
		}
	}
}

func TestDSHDriverBinaryAndInteractive(t *testing.T) {
	if _, _, err := (dshDriver{}).Interactive(Launch{}); err == nil || !strings.Contains(err.Error(), "no terminal takeover") {
		t.Fatalf("Interactive = %v", err)
	}
	binDir := buildFakeDSH(t)
	t.Setenv("PATH", t.TempDir())
	codexEqual(t, (dshDriver{}).Binary(), "dsh")
	codexEqual(t, driverBinary("dsh"), "dsh")
	codexEqual(t, driverBinary("unknown"), "unknown")

	fakeApp := filepath.Join(t.TempDir(), "dsh")
	codexNoErr(t, os.WriteFile(fakeApp, []byte("#!/bin/sh\n"), 0o700))
	prev := dshAppCLI
	t.Cleanup(func() { dshAppCLI = prev })
	dshAppCLI = fakeApp
	codexEqual(t, (dshDriver{}).Binary(), fakeApp)

	t.Setenv("PATH", binDir)
	codexEqual(t, (dshDriver{}).Binary(), "dsh")
}

func TestDSHStartValidationAndErrors(t *testing.T) {
	if _, err := (dshDriver{}).Start(t.Context(), Launch{Level: 2}); err == nil {
		t.Fatal("expected undeclared level 2 error")
	}
	dshUseTempDir(t, filepath.Join(t.TempDir(), "missing"))
	if _, err := (dshDriver{}).Start(t.Context(), Launch{Level: 1}); err == nil {
		t.Fatal("expected patch temp dir error")
	}
	dshUseTempDir(t, t.TempDir())
	prevWrite := dshWriteFile
	dshWriteFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	_, _, writeErr := dshPatchFile("x")
	dshWriteFile = prevWrite
	if writeErr == nil {
		t.Fatal("expected patch write error")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := (dshDriver{}).Start(t.Context(), Launch{Level: 1}); err == nil {
		t.Fatal("expected missing binary error")
	}
}

// The patch ranks above the user's own DSH configuration, so a default preset
// there cannot take the level's place. features/host_dsh_live_test.go has the
// real DSH read it.
func TestDSHPatchCarriesTheLevel(t *testing.T) {
	permission := `- id: permission
  config:
    presets:
      read-only: {sandbox: read-only, approval: ask}
      workspace-write: {sandbox: workspace-write, approval: ask}
      danger-full-access: {sandbox: danger-full-access, approval: never}
    defaultPreset: `
	codexEqual(t, dshPatch(dshLevels[1], true), permission+"read-only\n")
	codexEqual(t, dshPatch(dshLevels[3], false), permission+"danger-full-access\n- id: agent-instructions\n  disabled: true\n")
}

// The texts are those of DSH 0.3.0 and of DeepSeek's API; nothing but the text
// of a failure reaches the driver.
func TestDSHAuthErrorKnowsTheTextsOfARefusedSignIn(t *testing.T) {
	for msg, want := range map[string]bool{
		`llm-deepseek: no API key for provider route "deepseek-official"; store DEEPSEEK_API_KEY through the credentials service`: true,
		`llm-deepseek: no credential for provider route "deepseek-official"`:                                                      true,
		"llm-deepseek: the API key resolved from DEEPSEEK_API_KEY is blank; set DEEPSEEK_API_KEY to the raw key":                  true,
		"llm-deepseek: the API key resolved from DEEPSEEK_API_KEY contains characters no HTTP header can carry":                   true,
		"Authentication Fails (auth header format should be Bearer sk-...)":                                                       true,
		"Authentication Fails, Your api key: ****0000 is invalid":                                                                 true,
		`dsh: no sign-in and no API key for model "deepseek-flash"`:                                                               true,
		"Invalid API key provided": true,
		"401 Unauthorized":         true,
		"Sign in to DeepSeek to use the account provider. The request destination must allow account authentication.":    true,
		"The DeepSeek account signed out before this request finished. Sign in to DeepSeek to use the account provider.": true,
		"Insufficient Balance":               false,
		"Rate Limit Reached":                 false,
		"Server Overloaded":                  false,
		"DeepSeek Messages transport failed": false,
	} {
		if got := dshAuthError(msg); got != want {
			t.Errorf("dshAuthError(%q) = %v, want %v", msg, got, want)
		}
	}
}

// The models of DeepSeek's API as DSH 0.3.0-rc.3 lists them, and the one that
// its acp profile starts a session with, which is in no list.
const (
	dshFlash   = `["deepseek-official","deepseek-flash"]`
	dshPro     = `["deepseek-official","deepseek-v4-pro"]`
	dshDefault = `["deepseek-official","deepseek-v4-flash"]`

	dshAccount = `["deepseek-account","deepseek-flash"]` // the same model, paid by another account
	dshOpenAI  = `["openai","gpt-5.1"]`
	dshGateway = `["gateway","openai/gpt-5.1"]` // another account's way to the same model
)

// dshOptions is the configuration of a session that uses the model current.
func dshOptions(current string, models ...string) string {
	providers := []any{}
	for _, m := range models {
		var route [2]string
		_ = json.Unmarshal([]byte(m), &route)
		providers = append(providers, map[string]any{"group": route[0], "name": route[0], "options": []any{map[string]string{"value": m, "name": m}}})
	}
	return marshalWire([]any{map[string]any{"id": "model", "currentValue": current, "options": providers}})
}

// dshSetModel is a request for model and its answer.
func dshSetModel(model, reply string) string {
	return `{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"model","value":` + marshalWire(model) + `}}},
		{"dir":"stdout","msg":{"id":"$id",` + reply + `}}`
}

// Every start gives the session a model that its user can use: the one chosen,
// or the first of DSH's list, whatever the session was started or left with.
func TestDSHGivesEverySessionItsModel(t *testing.T) {
	for name, c := range map[string]struct {
		session, model string
		current        string   // the model that the session is opened with
		listed         []string // what DSH lists while it is in use
		sets           []string // the models that DSH is told to use after that one, in this order
		refuse         bool     // DSH refuses the last of them
		err            string
		signIn         bool // the sign-in is at fault
	}{
		"default of a new session":          {current: dshDefault, listed: []string{dshDefault, dshFlash, dshPro}, sets: []string{dshFlash, dshFlash}},
		"default of a session with another": {session: "s1", current: dshPro, listed: []string{dshFlash, dshPro}, sets: []string{dshFlash, dshFlash}},
		"default of a session with it":      {session: "s1", current: dshFlash, listed: []string{dshFlash, dshPro}, sets: []string{dshPro, dshFlash}},
		"default with an account alone":     {current: dshDefault, listed: []string{dshDefault, dshAccount}, sets: []string{dshAccount, dshAccount}},
		"default without a sign-in":         {current: dshDefault, listed: []string{dshDefault}},
		"chosen":                            {model: "deepseek-official/deepseek-v4-pro", current: dshDefault, listed: []string{dshDefault, dshFlash, dshPro}, sets: []string{dshPro}},
		"chosen without its provider":       {session: "s1", model: "deepseek-flash", current: dshPro, listed: []string{dshFlash, dshPro}, sets: []string{dshFlash}},
		"chosen of an account":              {session: "s1", model: "deepseek-account/deepseek-flash", current: dshPro, listed: []string{dshFlash, dshPro, dshAccount}, sets: []string{dshAccount}},
		"not in the list": {
			model: "flash", current: dshFlash, listed: []string{dshFlash, dshPro},
			err: `dsh: no model "flash", only deepseek-official/deepseek-flash, deepseek-official/deepseek-v4-pro`,
		},
		"chosen without a sign-in": {
			model: "deepseek-official/deepseek-flash", current: dshDefault, listed: []string{dshDefault},
			err: `dsh: no sign-in and no API key for model "deepseek-official/deepseek-flash"`, signIn: true,
		},
		"chosen by an id that ends another": {model: "openai/gpt-5.1", current: dshDefault, listed: []string{dshGateway, dshOpenAI}, sets: []string{dshOpenAI}},
		"an id that only ends another": {
			model: "openai/gpt-5.1", current: dshFlash, listed: []string{dshFlash, dshGateway},
			err: `dsh: no model "openai/gpt-5.1", only deepseek-official/deepseek-flash, gateway/openai/gpt-5.1`,
		},
		"a name that two providers have": {
			model: "gpt-5.1", current: dshDefault, listed: []string{dshGateway, dshOpenAI},
			err: `dsh: model "gpt-5.1" is offered by more than one provider: gateway/openai/gpt-5.1, openai/gpt-5.1`,
		},
		"chosen and refused":  {model: "deepseek-flash", current: dshPro, listed: []string{dshFlash, dshPro}, sets: []string{dshFlash}, refuse: true, err: "refused"},
		"default and refused": {current: dshPro, listed: []string{dshFlash, dshPro}, sets: []string{dshFlash}, refuse: true, err: "refused"},
		"no list":             {current: dshPro, refuse: true, err: "refused"},
	} {
		t.Run(name, func(t *testing.T) {
			method := "session/new"
			if c.session != "" {
				method = "session/resume"
			}
			steps := []string{
				`{"dir":"stdin","msg":{"method":"initialize"}}`,
				`{"dir":"stdout","msg":{"id":"$id","result":{}}}`,
				`{"dir":"stdin","msg":{"method":"` + method + `"}}`,
				`{"dir":"stdout","msg":{"id":"$id","result":{"sessionId":"s1","configOptions":` + dshOptions(c.current, c.listed...) + `}}}`,
			}
			for i, model := range append([]string{c.current}, c.sets...) {
				// The leftover is listed only while it is in use.
				listed := slices.DeleteFunc(slices.Clone(c.listed), func(m string) bool { return m == dshDefault && m != model })
				reply := `"result":{"configOptions":` + dshOptions(model, listed...) + `}`
				if c.refuse && i == len(c.sets) {
					reply = `"error":{"message":"refused"}`
				}
				steps = append(steps, dshSetModel(model, reply))
			}
			if c.err == "" {
				steps = append(steps,
					`{"dir":"stdin","msg":{"method":"session/prompt"}}`,
					`{"dir":"stdout","msg":{"id":"$id","result":{"stopReason":"end_turn"}}}`)
			}
			useFakeDSH(t, `{"session":"s1","steps":[`+strings.Join(append(steps, `{"dir":"eof"}`), ",")+`]}`)
			l := dshLaunch(t, c.session, 1)
			l.Model = c.model
			p, err := (dshDriver{}).Start(t.Context(), l)
			codexNoErr(t, err)
			err = p.Turn("x")
			if c.err != "" {
				codexEqual(t, fmt.Sprint(err), c.err)
				var want []Event
				if c.signIn {
					want = []Event{{Kind: LoginInvalid, Text: c.err}}
				}
				codexEqual(t, dshEvents(t, p.Events()), want)
				return
			}
			codexNoErr(t, err)
			codexEqual(t, <-p.Events(), Event{Kind: Ready, Session: "s1"})
			codexEqual(t, <-p.Events(), Event{Kind: TurnEnded, Status: "completed"})
			codexNoErr(t, p.Close())
			codexEqual(t, len(dshEvents(t, p.Events())), 0)
		})
	}
}

// A DSH that ends before it answers says why on its error output. These are
// recorded from 0.3.0-rc.3, the stacks cut short, with one of its notices put
// before the second: neither that nor what follows the reason is the reason.
func TestDSHThatEndsAtTheStartSaysWhy(t *testing.T) {
	for stderr, want := range map[string]string{
		`file:///app/dsh-app-boot/lib/index.js:3098
		if (template === void 0) throw new Error(` + "`${binName}: profile ${JSON.stringify(name)} does not exist`" + `);
		                               ^

Error: dsh: profile "acp" does not exist; create it with 'dsh plugin --profile acp add <package>'
    at loadProfile (file:///app/dsh-app-boot/lib/index.js:3098:34)
    at async runCli (file:///app/dsh/lib/bin.js:21:2)

Node.js v24.22.3
`: `Error: dsh: profile "acp" does not exist; create it with 'dsh plugin --profile acp add <package>'`,
		`dsh: skipping profile bundle "mine": not installed
dsh: fatal uncaught exception: Error: dsh: overlay /tmp/patch.yml must be a top-level YAML array of loader patch entries
    at parsePatchList (file:///app/dsh-app-boot/lib/index.js:5236:36)
    at async runCli (file:///app/dsh/lib/bin.js:21:2)
`: "dsh: fatal uncaught exception: Error: dsh: overlay /tmp/patch.yml must be a top-level YAML array of loader patch entries",
		`dsh: startup failed: 1 required plugin did not activate

Failed plugins (1):
  acp (required)
    Package: @deepseek-ai/dsh-acp
    ValidationError: invalid config:
      - $.provider expected string but got 5 (at provider)

Full diagnostics: /home/me/.dsh/logs/startup.log
`: "dsh: startup failed: 1 required plugin did not activate",
		"usage: dsh\nerror: --profile <name> is required\n": "error: --profile <name> is required",
		"": "EOF",
	} {
		useFakeDSH(t, `{"session":"s1","steps":[{"dir":"stdin","msg":{"method":"initialize"}},{"dir":"stderr","msg":`+marshalWire(stderr)+`}],"exit":1}`)
		p, err := (dshDriver{}).Start(t.Context(), dshLaunch(t, "", 1))
		codexNoErr(t, err)
		if err := p.Turn("x"); err == nil || err.Error() != want {
			t.Errorf("a turn fails with %v, want %s", err, want)
		}
		codexEqual(t, len(dshEvents(t, p.Events())), 0)
	}
}

func TestDSHFullTurnPermissionUsageCancelAndUTF8(t *testing.T) {
	script := `{"session":"dsh-s1","steps":[
		{"dir":"stdin","msg":{"jsonrpc":"2.0","method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":` + dshOptions(dshFlash) + `}}},
		` + dshSetModel(dshFlash, `"result":{"configOptions":`+dshOptions(dshFlash, dshFlash, dshPro)+`}`) + `,
		` + dshSetModel(dshPro, `"result":{"configOptions":[]}`) + `,
		{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"reasoning_effort","value":"high"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session","prompt":[{"type":"text","text":"Be concise."},{"type":"text","text":"你好，请检查文件"}]}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"$session","update":{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"思考中"}}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"$session","update":{"sessionUpdate":"tool_call","toolCallId":"c1","title":"bash","rawInput":{"command":"ls -la"}}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":77,"method":"session/request_permission","params":{"sessionId":"$session","toolCall":{"toolCallId":"c1"},"options":[{"optionId":"allow-once","kind":"allow_once"},{"optionId":"reject-once","kind":"reject_once"}]}}},
		{"dir":"stdin","msg":{"jsonrpc":"2.0","id":77,"result":{"outcome":{"outcome":"selected","optionId":"allow-once"}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"$session","update":{"sessionUpdate":"tool_call_update","toolCallId":"c1","status":"completed"}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"$session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"已完成检查"}}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"$session","update":{"sessionUpdate":"usage_update","used":420,"size":128000}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":6,"result":{"stopReason":"end_turn"}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session","prompt":[{"type":"text","text":"second"}]}}},
		{"dir":"stdin","msg":{"method":"session/cancel","params":{"sessionId":"$session"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":7,"result":{"stopReason":"cancelled"}}},
		{"dir":"eof"}
	]}`
	useFakeDSH(t, script)
	l := dshLaunch(t, "", 1)
	l.Model = "deepseek-official/deepseek-v4-pro"
	l.Effort = "high"
	proc, err := (dshDriver{}).Start(t.Context(), l)
	codexNoErr(t, err)

	codexEqual(t, <-proc.Events(), Event{Kind: Ready, Session: "dsh-s1"})
	codexNoErr(t, proc.Turn("你好，请检查文件"))
	codexEqual(t, <-proc.Events(), Event{Kind: Active})
	codexEqual(t, <-proc.Events(), Event{Kind: Active})
	asked := <-proc.Events()
	codexEqual(t, asked.Kind, Asked)
	codexEqual(t, asked.Ask.ID, "dsh-1")
	codexEqual(t, asked.Ask.Tool, "bash")
	codexEqual(t, asked.Ask.Category, "command")
	codexEqual(t, asked.Ask.Command, "ls -la")
	if err := proc.Answer("missing-id", true); err == nil {
		t.Fatal("expected error for unknown ask id")
	}
	codexNoErr(t, proc.Answer(asked.Ask.ID, true))
	for _, want := range []Event{
		{Kind: Active}, {Kind: Did, Action: &Action{Act: "run", Name: "ls -la", OK: true}},
		{Kind: Active}, {Kind: Said, Words: "已完成检查"},
		{Kind: Active},
		{Kind: TurnEnded, Status: "completed"},
	} {
		codexEqual(t, <-proc.Events(), want)
	}

	codexNoErr(t, proc.Turn("second"))
	codexNoErr(t, proc.Interrupt())
	codexEqual(t, <-proc.Events(), Event{Kind: TurnEnded, Status: "interrupted"})
	codexNoErr(t, proc.Close())
	codexNoErr(t, proc.Close()) // idempotent
	codexEqual(t, len(dshEvents(t, proc.Events())), 0)
	if err := proc.Turn("after close"); err == nil {
		t.Fatal("expected closed pipe error")
	}
}

func TestDSHResumeNoSessionAndAuthError(t *testing.T) {
	t.Run("resume ok and auth error", func(t *testing.T) {
		script := `{"session":"dsh-r1","steps":[
			{"dir":"stdin","msg":{"method":"initialize"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
			{"dir":"stdin","msg":{"method":"session/resume","params":{"sessionId":"dsh-r1"}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"configOptions":[]}}},
			{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"dsh-r1","prompt":[{"type":"text","text":"hi"}]}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32603,"message":"Internal error: turn failed: llm-deepseek: no API key for provider route"}}},
			{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"dsh-r1","prompt":[{"type":"text","text":"again"}]}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32603,"message":"Internal error: turn failed: Insufficient Balance"}}},
			{"dir":"eof"}
		]}`
		useFakeDSH(t, script)
		l := dshLaunch(t, "dsh-r1", 1)
		l.RepoConfig = true
		proc, err := (dshDriver{}).Start(t.Context(), l)
		codexNoErr(t, err)
		codexEqual(t, <-proc.Events(), Event{Kind: Ready, Session: "dsh-r1"})
		codexNoErr(t, proc.Turn("hi"))
		codexEqual(t, <-proc.Events(), Event{Kind: LoginInvalid, Text: "llm-deepseek: no API key for provider route"})
		codexEqual(t, <-proc.Events(), Event{Kind: TurnEnded, Status: "failed", Text: "llm-deepseek: no API key for provider route"})
		codexNoErr(t, proc.Turn("again"))
		codexEqual(t, <-proc.Events(), Event{Kind: TurnEnded, Status: "failed", Text: "Insufficient Balance"})
		codexNoErr(t, proc.Close())
		dshEvents(t, proc.Events())
	})

	t.Run("resume fails with NoSession", func(t *testing.T) {
		script := `{"session":"dsh-gone","steps":[
			{"dir":"stdin","msg":{"method":"initialize"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
			{"dir":"stdin","msg":{"method":"session/resume","params":{"sessionId":"dsh-gone"}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32602,"message":"session is not resumable"}}},
			{"dir":"eof"}
		]}`
		useFakeDSH(t, script)
		proc, err := (dshDriver{}).Start(t.Context(), dshLaunch(t, "dsh-gone", 1))
		codexNoErr(t, err)
		evs := dshEvents(t, proc.Events())
		codexEqual(t, evs, []Event{{Kind: NoSession, Text: "session is not resumable"}})
		if err := proc.Turn("never"); err == nil {
			t.Fatal("expected start error on Turn")
		}
	})

	t.Run("resume transient error does not emit NoSession", func(t *testing.T) {
		script := `{"session":"dsh-busy","steps":[
			{"dir":"stdin","msg":{"method":"initialize"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
			{"dir":"stdin","msg":{"method":"session/resume","params":{"sessionId":"dsh-busy"}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32603,"message":"connection closed during session/resume"}}},
			{"dir":"eof"}
		]}`
		useFakeDSH(t, script)
		proc, err := (dshDriver{}).Start(t.Context(), dshLaunch(t, "dsh-busy", 1))
		codexNoErr(t, err)
		codexEqual(t, len(dshEvents(t, proc.Events())), 0)
		if err := proc.Turn("never"); err == nil {
			t.Fatal("expected transient start error on Turn")
		}
	})
}

func TestDSHOpenErrorsAndHelpers(t *testing.T) {
	t.Run("init error", func(t *testing.T) {
		script := `{"session":"e1","steps":[
			{"dir":"stdin","msg":{"method":"initialize"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32603,"message":"init failed"}}},
			{"dir":"eof"}
		]}`
		useFakeDSH(t, script)
		proc, err := (dshDriver{}).Start(t.Context(), dshLaunch(t, "", 1))
		codexNoErr(t, err)
		codexEqual(t, len(dshEvents(t, proc.Events())), 0)
		if err := proc.Turn("x"); err == nil {
			t.Fatal("expected init error")
		}
	})

	// The answer of 0.3.0-rc.3 to the resume of a session whose provider is gone.
	t.Run("the reason of an internal error is in its details", func(t *testing.T) {
		_, err := dshReadReply(bufio.NewReader(strings.NewReader(
			`{"jsonrpc":"2.0","id":2,"error":{"code":-32603,"message":"Internal error","data":{"details":"no adapter registered for provider \"gateway\""}}}`+"\n")), 2)
		codexEqual(t, fmt.Sprint(err), `no adapter registered for provider "gateway"`)
	})

	t.Run("session/new error and empty id", func(t *testing.T) {
		for _, reply := range []string{
			`{"jsonrpc":"2.0","id":"$id","error":{"code":-32603,"message":"boom"}}`,
			`{"jsonrpc":"2.0","id":"$id","result":{"sessionId":""}}`,
		} {
			script := `{"session":"e2","steps":[
				{"dir":"stdin","msg":{"method":"initialize"}},
				{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
				{"dir":"stdin","msg":{"method":"session/new"}},
				{"dir":"stdout","msg":` + reply + `},
				{"dir":"eof"}
			]}`
			useFakeDSH(t, script)
			proc, err := (dshDriver{}).Start(t.Context(), dshLaunch(t, "", 1))
			codexNoErr(t, err)
			dshEvents(t, proc.Events())
			if err := proc.Turn("x"); err == nil {
				t.Fatal("expected session/new error")
			}
		}
	})

	t.Run("effort error", func(t *testing.T) {
		script := `{"session":"e4","steps":[
			{"dir":"stdin","msg":{"method":"initialize"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
			{"dir":"stdin","msg":{"method":"session/new"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session"}}},
			{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"reasoning_effort"}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32602,"message":"bad effort"}}},
			{"dir":"eof"}
		]}`
		useFakeDSH(t, script)
		l := dshLaunch(t, "", 1)
		l.Effort = "bad"
		proc, err := (dshDriver{}).Start(t.Context(), l)
		codexNoErr(t, err)
		dshEvents(t, proc.Events())
		if err := proc.Turn("x"); err == nil {
			t.Fatal("expected effort error")
		}
	})

	t.Run("unit helpers and edge frames", func(t *testing.T) {
		codexEqual(t, dshCategory("bash"), "command")
		codexEqual(t, dshCategory("fs_write"), "file")
		codexEqual(t, dshCategory("web_fetch"), "network")
		codexEqual(t, dshCategory("mcp__solodawn__talk"), "other")
		codexEqual(t, dshCommand(json.RawMessage(`{"path":"/tmp/a"}`)), "/tmp/a")
		codexEqual(t, dshCommand(json.RawMessage(`{"other":1}`)), `{"other":1}`)
		codexEqual(t, dshCommand(json.RawMessage(`raw text`)), "raw text")
		codexEqual(t, len(dshMCPServers(nil)), 0)
		codexEqual(t, dshMCPServers([]string{"solodawn"}), []map[string]any{{"name": "solodawn", "command": "solodawn", "args": []string{}, "env": []any{}}})
		codexEqual(t, dshMCPServers([]string{"solodawn", "mcp"}), []map[string]any{{"name": "solodawn", "command": "solodawn", "args": []string{"mcp"}, "env": []any{}}})
		s, txt := dshStopStatus("max_tokens")
		codexEqual(t, [2]string{s, txt}, [2]string{"failed", "max_tokens"})

		// dshReadReply skips notifications, rejects bad JSON and wrong id, and EOF.
		in := bufio.NewReader(strings.NewReader("{\"method\":\"notify\"}\n{\"id\":2,\"result\":{}}\n"))
		if _, err := dshReadReply(in, 1); err == nil {
			t.Fatal("expected id mismatch")
		}
		if _, err := dshReadReply(bufio.NewReader(strings.NewReader("not-json\n")), 1); err == nil {
			t.Fatal("expected json error")
		}
		if _, err := dshReadReply(bufio.NewReader(strings.NewReader("")), 1); err == nil {
			t.Fatal("expected eof error")
		}

		// handleUpdate / handleAsk / handleResponse edge cases.
		p := &dshProcess{events: make(chan Event, 8), asks: map[string]json.RawMessage{}, tools: map[string]dshTool{}, closed: true}
		if _, err := p.call(bufio.NewReader(strings.NewReader("")), "x", nil); err == nil {
			t.Fatal("expected write error on closed process")
		}
		p.handleUpdate(json.RawMessage(`{bad`))
		p.handleAsk(json.RawMessage(`1`), json.RawMessage(`{bad`), []byte(`{bad`))
		p.handleAsk(json.RawMessage(`2`), json.RawMessage(`{"toolCall":{"toolCallId":"unknown"}}`), []byte(`{"raw":1}`))
		ev := <-p.events
		codexEqual(t, ev.Kind, Asked)
		codexEqual(t, string(ev.Ask.Input), `{"raw":1}`)
		p.handleResponse(dshRPCFrame{ID: json.RawMessage(`"bad"`)})
		p.handleResponse(dshRPCFrame{ID: json.RawMessage(`99`)})
		p.tools["c1"] = dshTool{name: "bash"}
		p.promptID = 5
		p.handleResponse(dshRPCFrame{ID: json.RawMessage(`5`), Result: json.RawMessage(`{"stopReason":"max_tokens"}`)})
		codexEqual(t, <-p.events, Event{Kind: TurnEnded, Status: "failed", Text: "max_tokens"})
		codexEqual(t, len(p.tools), 0)
	})
}

// The probe starts its session with a model that no provider has, so what DSH
// lists beside it is what its user has a credential for.
func TestDSHModelsAndWorkspaces(t *testing.T) {
	const none = `["deepseek-official","none"]`
	// probe is DSH asked for its models, which lists those of providers.
	probe := func(providers string, rest ...string) string {
		options := `"configOptions":[
			{"id":"model","currentValue":` + marshalWire(none) + `,"options":[{"group":"deepseek-official","name":"DeepSeek API","options":[{"value":` + marshalWire(none) + `,"name":"none"}]}` + providers + `]},
			{"id":"reasoning_effort","currentValue":"high","options":[{"value":"low"}]}
		]`
		steps := append([]string{
			`{"dir":"stdin","msg":{"method":"initialize"}}`,
			`{"dir":"stdout","msg":{"id":"$id","result":{"protocolVersion":1}}}`,
			`{"dir":"stdin","msg":{"method":"session/new"}}`,
			`{"dir":"stdout","msg":{"id":"$id","result":{"sessionId":"m1",` + options + `}}}`,
			dshSetModel(none, `"result":{`+options+`}`),
		}, rest...)
		return `{"session":"m1","steps":[` + strings.Join(steps, ",") + `,
			{"dir":"stdin","msg":{"id":` + strconv.Itoa(4+len(rest)) + `,"method":"session/close","params":{"sessionId":"m1"}}},
			{"dir":"stdout","msg":{"id":"$id","result":{}}},
			{"dir":"eof"}
		]}`
	}
	const account = `,{"group":"deepseek-account","name":"DeepSeek Account","options":[{"value":"[\"deepseek-account\",\"deepseek-flash\"]","name":"DeepSeek-V4.1-Flash"}]}`
	levels := `"result":{"configOptions":[{"id":"reasoning_effort","options":[{"value":"","name":"Provider default"},{"value":"off"},{"value":"max"}]}]}`

	// Neither a sign-in nor a key.
	useFakeDSH(t, probe(""))
	models, usable := agtModels(t.Context(), "dsh")
	codexEqual(t, models, []proto.Model{})
	codexEqual(t, usable, false)

	// An account alone is as good as a key.
	useFakeDSH(t, probe(account, dshSetModel(dshAccount, levels)))
	models, usable = agtModels(t.Context(), "dsh")
	codexEqual(t, models, []proto.Model{{Model: "deepseek-account/deepseek-flash", Name: "DeepSeek-V4.1-Flash", Efforts: []string{"off", "max"}, Tier: "light"}})
	codexEqual(t, usable, true)

	// An account, and a provider of the user's own with a model of the same name.
	const other = `["my-route","deepseek/flash"]`
	useFakeDSH(t, probe(account+`,{"group":"my-route","name":"My route","options":[
			{"value":`+marshalWire(other)+`,"name":"DeepSeek-V4.1-Flash"},{"value":`+marshalWire(dshOpenAI)+`,"name":"GPT-5.1"}]}`,
		dshSetModel(dshAccount, levels),
		dshSetModel(other, `"result":{"configOptions":[]}`),
		dshSetModel(dshOpenAI, `"error":{"message":"refused"}`),
	))
	models, usable = agtModels(t.Context(), "dsh")
	codexEqual(t, models, []proto.Model{
		{Model: "deepseek-account/deepseek-flash", Name: "DeepSeek-V4.1-Flash · DeepSeek Account", Efforts: []string{"off", "max"}, Tier: "light"},
		{Model: "my-route/deepseek/flash", Name: "DeepSeek-V4.1-Flash · My route", Efforts: []string{}, Tier: "light"},
		{Model: "openai/gpt-5.1", Name: "GPT-5.1", Efforts: []string{}, Tier: "standard"},
	})
	codexEqual(t, usable, true)

	// A DSH that does not answer is not one without a sign-in.
	useFakeDSH(t, `{"session":"m1","steps":[],"exit":1}`)
	models, usable = agtModels(t.Context(), "dsh")
	codexEqual(t, models, []proto.Model{})
	codexEqual(t, usable, true)

	// Models error paths: no temporary directory, missing model option, failed set_config_option, init/new errors.
	t.Run("models error paths", func(t *testing.T) {
		dshUseTempDir(t, filepath.Join(t.TempDir(), "missing"))
		models, usable := (dshDriver{}).UsableModels(t.Context())
		codexEqual(t, models, []proto.Model{})
		codexEqual(t, usable, true)

		// Missing model config option
		var out bytes.Buffer
		in := bufio.NewReader(strings.NewReader("{\"id\":1,\"result\":{}}\n{\"id\":2,\"result\":{\"sessionId\":\"s\",\"configOptions\":[]}}\n"))
		if _, err := readDSHModels(in, json.NewEncoder(&out)); err == nil {
			t.Fatal("expected missing model option error")
		}
		// Failed initialize
		if _, err := readDSHModels(bufio.NewReader(strings.NewReader("")), json.NewEncoder(&out)); err == nil {
			t.Fatal("expected init error")
		}
		// Failed session/new
		if _, err := readDSHModels(bufio.NewReader(strings.NewReader("{\"id\":1,\"result\":{}}\n")), json.NewEncoder(&out)); err == nil {
			t.Fatal("expected session/new error")
		}
		// No answer to the request that lists the models
		if _, err := readDSHModels(bufio.NewReader(strings.NewReader("{\"id\":1,\"result\":{}}\n{\"id\":2,\"result\":{\"configOptions\":[{\"id\":\"model\",\"currentValue\":\"m\"}]}}\n")), json.NewEncoder(&out)); err == nil {
			t.Fatal("expected list error")
		}
		// dshProbeRPC encode error
		r, w, _ := os.Pipe()
		w.Close()
		r.Close()
		if err := dshProbeRPC(bufio.NewReader(strings.NewReader("")), json.NewEncoder(w), 1, "initialize", nil, nil); err == nil {
			t.Fatal("expected encode error")
		}
	})

	// Workspaces via fake dsh
	wsDir, _ := filepath.EvalSymlinks(t.TempDir())
	wsScript := `{"session":"ws1","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/list"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":2,"result":{"sessions":[{"sessionId":"s1","cwd":` + marshalWire(wsDir) + `}]}}},
		{"dir":"eof"}
	]}`
	useFakeDSH(t, wsScript)
	got := slices.Collect(dshWorkspaces(t.Context()))
	codexEqual(t, len(got), 1)
	codexEqual(t, got[0].Path, wsDir)
	codexEqual(t, got[0].Used.IsZero(), true)
	codexEqual(t, workspaceUsed(got[0].Used), int64(0))
	if _, err := readDSHSessions(bufio.NewReader(strings.NewReader("")), json.NewEncoder(&bytes.Buffer{})); err == nil {
		t.Fatal("expected init error on readDSHSessions")
	}
}
