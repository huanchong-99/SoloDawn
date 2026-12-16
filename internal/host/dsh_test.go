package host

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	prev := dshAppCLI
	t.Cleanup(func() { dshAppCLI = prev })
	dshAppCLI = filepath.Join(t.TempDir(), "missing")
	codexEqual(t, (dshDriver{}).Binary(), "dsh")
	codexEqual(t, driverBinary("dsh"), "dsh")
	codexEqual(t, driverBinary("unknown"), "unknown")

	fakeApp := filepath.Join(t.TempDir(), "dsh")
	codexNoErr(t, os.WriteFile(fakeApp, []byte("#!/bin/sh\n"), 0o700))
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
	prev := dshAppCLI
	dshAppCLI = filepath.Join(t.TempDir(), "missing")
	t.Cleanup(func() { dshAppCLI = prev })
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
		"Authentication Fails (auth header format should be Bearer sk-...)":                                                       true,
		"Authentication Fails, Your api key: ****0000 is invalid":                                                                 true,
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

func TestDSHFullTurnPermissionUsageCancelAndUTF8(t *testing.T) {
	script := `{"session":"dsh-s1","steps":[
		{"dir":"stdin","msg":{"jsonrpc":"2.0","method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"model","value":"[\"deepseek-account\",\"deepseek-flash\"]"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"configOptions":[]}}},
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
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":5,"result":{"stopReason":"end_turn"}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session","prompt":[{"type":"text","text":"second"}]}}},
		{"dir":"stdin","msg":{"method":"session/cancel","params":{"sessionId":"$session"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":6,"result":{"stopReason":"cancelled"}}},
		{"dir":"eof"}
	]}`
	useFakeDSH(t, script)
	l := dshLaunch(t, "", 1)
	l.Model = `["deepseek-account","deepseek-flash"]`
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
	codexEqual(t, <-proc.Events(), Event{Kind: Active})
	codexEqual(t, <-proc.Events(), Event{Kind: Active})
	codexEqual(t, <-proc.Events(), Event{Kind: Active})
	codexEqual(t, <-proc.Events(), Event{Kind: TurnEnded, Status: "completed"})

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

	t.Run("configure model and effort errors", func(t *testing.T) {
		script := `{"session":"e3","steps":[
			{"dir":"stdin","msg":{"method":"initialize"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
			{"dir":"stdin","msg":{"method":"session/new"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session"}}},
			{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"model"}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32602,"message":"bad model"}}},
			{"dir":"eof"}
		]}`
		useFakeDSH(t, script)
		l := dshLaunch(t, "", 1)
		l.Model = "bad"
		proc, err := (dshDriver{}).Start(t.Context(), l)
		codexNoErr(t, err)
		dshEvents(t, proc.Events())
		if err := proc.Turn("x"); err == nil {
			t.Fatal("expected model error")
		}

		script2 := `{"session":"e4","steps":[
			{"dir":"stdin","msg":{"method":"initialize"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
			{"dir":"stdin","msg":{"method":"session/new"}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session"}}},
			{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"reasoning_effort"}}},
			{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","error":{"code":-32602,"message":"bad effort"}}},
			{"dir":"eof"}
		]}`
		useFakeDSH(t, script2)
		l2 := dshLaunch(t, "", 1)
		l2.Effort = "bad"
		proc2, err := (dshDriver{}).Start(t.Context(), l2)
		codexNoErr(t, err)
		dshEvents(t, proc2.Events())
		if err := proc2.Turn("x"); err == nil {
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

func TestDSHModelsAndWorkspaces(t *testing.T) {
	script := `{"session":"m1","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[
			{"id":"model","currentValue":"[\"deepseek-official\",\"deepseek-v4-flash\"]","options":[
				{"group":"DeepSeek","options":[{"value":"[\"deepseek-official\",\"deepseek-v4-flash\"]","name":"deepseek-v4-flash"},{"value":""}]},
				{"group":"DeepSeek Account","options":[{"value":"[\"deepseek-account\",\"deepseek-flash\"]","name":"DeepSeek-V4.1-Flash"}]},
				{"value":"[\"deepseek-official\",\"deepseek-v4-pro\"]","name":"DeepSeek-V4-Pro"},
				{"value":"[\"deepseek-official\",\"deepseek-v4-reasoner\"]","name":"DeepSeek-V4-Reasoner"},
				"bad-entry"
			]},
			{"id":"reasoning_effort","currentValue":"high","options":[{"value":"off"},{"value":"low"},{"value":"high"},{"value":"max"}]}
		]}}},
		{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"model","value":"[\"deepseek-official\",\"deepseek-v4-pro\"]"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":3,"result":{"configOptions":[
			{"id":"reasoning_effort","currentValue":"high","options":[{"value":"low"},{"value":"max"}]}
		]}}},
		{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"model","value":"[\"deepseek-official\",\"deepseek-v4-reasoner\"]"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":4,"result":{"configOptions":[
			{"id":"reasoning_effort","currentValue":"high","options":[{"value":"high"},{"value":"max"}]}
		]}}},
		{"dir":"stdin","msg":{"method":"session/close","params":{"sessionId":"$session"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":5,"result":{}}},
		{"dir":"eof"}
	]}`
	useFakeDSH(t, script)
	models := agtModels(t.Context(), "dsh")
	codexEqual(t, dshAccountModel("[]"), false)
	codexEqual(t, models, []proto.Model{
		{Model: `["deepseek-official","deepseek-v4-flash"]`, Name: "deepseek-v4-flash", Efforts: []string{"off", "low", "high", "max"}, Tier: modelTier(`["deepseek-official","deepseek-v4-flash"]`)},
		{Model: `["deepseek-official","deepseek-v4-pro"]`, Name: "DeepSeek-V4-Pro", Efforts: []string{"low", "max"}, Tier: modelTier(`["deepseek-official","deepseek-v4-pro"]`)},
		{Model: `["deepseek-official","deepseek-v4-reasoner"]`, Name: "DeepSeek-V4-Reasoner", Efforts: []string{"high", "max"}, Tier: modelTier(`["deepseek-official","deepseek-v4-reasoner"]`)},
	})

	// Models error paths: no temporary directory, missing model option, failed set_config_option, init/new errors.
	t.Run("models error paths", func(t *testing.T) {
		dshUseTempDir(t, filepath.Join(t.TempDir(), "missing"))
		codexEqual(t, (dshDriver{}).Models(t.Context()), []proto.Model{})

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
		// Failed dshQueryEfforts & missing reasoning_effort
		codexEqual(t, dshQueryEfforts(bufio.NewReader(strings.NewReader("")), json.NewEncoder(&out), 3, "s", "m"), []string{})
		codexEqual(t, dshEffortValues(nil), []string{})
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
