package fakecli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const session = "7dc7f589-d9e4-45ba-9974-b043cf19969a"

// replay runs one start in this process against a script given as text.
func replay(t *testing.T, script, stdin string, args ...string) (code int, stdout, stderr, log string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "script.json"), []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOLODAWN_FAKE_CLAUDE_SCRIPT", filepath.Join(dir, "script.json"))
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(dir, "log"))
	var out, errs bytes.Buffer
	code = Run("claude", "9.9.9 (Test)", args, strings.NewReader(stdin), &out, &errs)
	written, _ := os.ReadFile(filepath.Join(dir, "log"))
	return code, out.String(), errs.String(), string(written)
}

func TestVersionNeedsNoScript(t *testing.T) {
	var out, errs bytes.Buffer
	code := Run("claude", "9.9.9 (Test)", []string{"--version"}, strings.NewReader(""), &out, &errs)
	if code != 0 || out.String() != "9.9.9 (Test)\n" || errs.String() != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errs.String())
	}
}

func TestAScriptIsReplayedStepByStep(t *testing.T) {
	code, stdout, stderr, log := replay(t, `{"session":"unused","exit":3,"steps":[
		{"dir":"stdin","msg":{"method":"turn","params":{"input":[{"text":"go"}]}}},
		{"dir":"stdout","msg":{ "id" : "$id", "session_id":"$session", "text":"<user> & 检查", "cost":1.50 }},
		{"dir":"stderr","msg":"\u001b[31mERROR\u001b[0m rejected"},
		{"dir":"stdin","msg":{"id":"reply-1"}},
		{"dir":"stdout","msg":{"id":"$id","result":{}}},
		{"dir":"eof"}]}`,
		`{"id":7,"method":"turn","params":{"cwd":"here","input":[{"text":"go"}]}}`+"\n"+`{"id":"reply-1","result":null}`+"\n",
		"-p", "--session-id", session)
	if code != 3 || stderr != "\x1b[31mERROR\x1b[0m rejected\n" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if want := `{"id":7,"session_id":"` + session + `","text":"<user> & 检查","cost":1.50}` + "\n" + `{"id":"reply-1","result":{}}` + "\n"; stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
	if want := "start claude " + session + "\nexit claude " + session + "\n"; log != want {
		t.Fatalf("log %q, want %q", log, want)
	}
}

func TestTheMCPServersStderrIsInTheLog(t *testing.T) {
	t.Setenv("TEST_MCP_PEER", "no-port")
	program, _ := os.Executable()
	config, _ := json.Marshal(map[string]any{"mcpServers": map[string]server{"solodawn": {program, []string{"mcp"}}}})
	code, _, stderr, log := replay(t, `{"steps":[{"dir":"mcp->cli","msg":{}}]}`, "", "--session-id", session, "--mcp-config", string(config))
	if code != 1 || stderr != "fake claude: step 1 (mcp->cli): EOF\n" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(log, "dial tcp: address no-port: missing port in address") {
		t.Fatalf("log %q", log)
	}
}

func TestTheSessionIdComesFromTheStartOrTheScript(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"-p", "--session-id", "first"}, "first"},
		{[]string{"-p", "--resume", "again"}, "again"},
		{[]string{"--resume", "terminal"}, "terminal"},
		{[]string{"resume", "thread"}, "thread"},
		{[]string{"app-server"}, "scripted"},
	} {
		code, stdout, stderr, log := replay(t, `{"session":"scripted","steps":[{"dir":"eof"}]}`, "", tt.args...)
		if want := "start claude " + tt.want + "\nexit claude " + tt.want + "\n"; code != 0 || stdout != "" || stderr != "" || log != want {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, log %q", tt.args, code, stdout, stderr, log)
		}
	}
}

func TestAScriptWritesAFileAndWaitsForOne(t *testing.T) {
	dir := t.TempDir()
	rules, sign := filepath.Join(dir, "docs", "rules.md"), filepath.Join(dir, "go-on")
	step := func(dir string, msg any) string {
		raw, _ := json.Marshal(map[string]any{"dir": dir, "msg": msg})
		return string(raw)
	}
	script := func(seconds float64) string {
		return `{"steps":[` + step("write", map[string]string{"path": rules, "text": "Split it.\n"}) + "," +
			step("wait", map[string]any{"path": sign, "seconds": seconds}) + "," + step("stdout", map[string]bool{"went_on": true}) + `]}`
	}
	code, stdout, stderr, _ := replay(t, script(0.02), "", "--resume", session)
	if want := "fake claude: step 2 (wait): timed out after 20ms waiting for " + sign + "; saw no such file\n"; code != 1 || stdout != "" || stderr != want {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if text, err := os.ReadFile(rules); string(text) != "Split it.\n" {
		t.Fatalf("the file holds %q: %v", text, err)
	}
	later := time.AfterFunc(30*time.Millisecond, func() { os.WriteFile(sign, nil, 0600) })
	defer later.Stop()
	if code, stdout, stderr, _ := replay(t, script(60), "", "--resume", session); code != 0 || stdout != `{"went_on":true}`+"\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestAScriptStopsAtTheFirstStepThatDoesNotHold(t *testing.T) {
	const released = `,{"dir":"stdout","msg":{"released":true}}]}`
	for _, tt := range []struct {
		name, steps, stdin, want string
	}{
		{"another decision", `{"dir":"stdin","msg":{"id":0,"result":{"decision":"decline"}}}`, `{"id":0,"result":{"decision":"accept"}}` + "\n",
			`step 1 (stdin): expected {"id":0,"result":{"decision":"decline"}}, got {"id":0,"result":{"decision":"accept"}}`},
		{"closed before the line", `{"dir":"eof"},{"dir":"stdin","msg":{}}`, "", "step 2 (stdin): EOF"},
		{"a line that is not JSON", `{"dir":"stdin","msg":{}}`, "nope\n", "step 1 (stdin): invalid character 'o' in literal null (expecting 'u')"},
		{"input where the end is due", `{"dir":"eof"}`, "{}\n", "step 1 (eof): expected closed stdin"},
		{"unknown direction", `{"dir":"eof"},{"dir":"sideways","msg":{}}`, "", `step 2 (sideways): unknown direction "sideways"`},
		{"no message", `{"dir":"stdout"}`, "", "step 1 (stdout): unexpected end of JSON input"},
		{"no expectation", `{"dir":"stdin"}`, "{}\n", "step 1 (stdin): unexpected end of JSON input"},
		{"reply without a request", `{"dir":"stdout","msg":{"id":"$id"}}`, "", "step 1 (stdout): invalid character '}' looking for beginning of value"},
		{"stderr that is no string", `{"dir":"stderr","msg":5}`, "", "step 1 (stderr): json: cannot unmarshal number into Go value of type string"},
		{"a file that is no object", `{"dir":"write","msg":5}`, "", "step 1 (write): json: cannot unmarshal number into Go value of type struct { Path string; Text string }"},
		{"a wait that is no object", `{"dir":"wait","msg":5}`, "", "step 1 (wait): json: cannot unmarshal number into Go value of type struct { Path string; Seconds float64 }"},
		{"no MCP server", `{"dir":"mcp<-cli","msg":{}}`, "", "step 1 (mcp<-cli): exec: no command"},
	} {
		code, stdout, stderr, log := replay(t, `{"steps":[`+tt.steps+released, tt.stdin, "--resume", session)
		if want := "start claude " + session + "\nexit claude " + session + "\n"; code != 1 || stdout != "" || stderr != "fake claude: "+tt.want+"\n" || log != want {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, log %q", tt.name, code, stdout, stderr, log)
		}
	}
}

func TestAStartThatCannotRunSaysWhy(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.json")
	broken := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(broken, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	// The text of a missing file differs by platform, so each want takes it from the call that
	// the start makes, after checking that the platform reports the file as missing.
	_, noScript := os.ReadFile("")
	_, noLog := os.OpenFile("", os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	_, noMCP := os.ReadFile(missing)
	const mcp = `{"steps":[{"dir":"mcp->cli","msg":{}}]}`
	started := "start claude " + session + "\nexit claude " + session + "\n"
	for _, tt := range []struct {
		name, script, env, value string
		args                     []string
		want, log                string
	}{
		{"no script", `{}`, "SOLODAWN_FAKE_CLAUDE_SCRIPT", "", []string{"--resume", session},
			"SOLODAWN_FAKE_CLAUDE_SCRIPT: " + notFound(t, noScript), ""},
		{"broken script", `{`, "", "", []string{"--resume", session},
			"SOLODAWN_FAKE_CLAUDE_SCRIPT: unexpected end of JSON input", ""},
		{"no session id", `{}`, "", "", []string{"-p"}, "no session id in the arguments or the script", ""},
		{"session id cut off", `{}`, "", "", []string{"-p", "--resume"}, "no session id in the arguments or the script", ""},
		{"no log", `{}`, "SOLODAWN_FAKECLI_LOG", "", []string{"--resume", session},
			"SOLODAWN_FAKECLI_LOG: " + notFound(t, noLog), ""},
		{"no MCP file", mcp, "", "", []string{"--resume", session, "--mcp-config", missing},
			"step 1 (mcp->cli): " + notFound(t, noMCP), started},
		{"broken MCP file", mcp, "", "", []string{"--resume", session, "--mcp-config", broken},
			"step 1 (mcp->cli): unexpected end of JSON input", started},
		{"broken MCP JSON", mcp, "", "", []string{"--resume", session, "--mcp-config", "{"},
			"step 1 (mcp->cli): unexpected end of JSON input", started},
		{"MCP command that is no string", mcp, "", "", []string{"resume", session, "-c", "mcp_servers.solodawn.command=7"},
			"step 1 (mcp->cli): json: cannot unmarshal number into Go value of type string", started},
		{"MCP arguments that are no list", mcp, "", "", []string{"resume", session, "-c", "mcp_servers.solodawn.args=7"},
			"step 1 (mcp->cli): json: cannot unmarshal number into Go value of type []string", started},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("SOLODAWN_FAKE_CLAUDE_SCRIPT", filepath.Join(dir, "script.json"))
			t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(dir, "log"))
			if err := os.WriteFile(filepath.Join(dir, "script.json"), []byte(tt.script), 0600); err != nil {
				t.Fatal(err)
			}
			if tt.env != "" {
				t.Setenv(tt.env, tt.value)
			}
			var out, errs bytes.Buffer
			code := Run("claude", "9.9.9 (Test)", tt.args, strings.NewReader(""), &out, &errs)
			log, _ := os.ReadFile(filepath.Join(dir, "log"))
			if code != 1 || out.String() != "" || errs.String() != "fake claude: "+tt.want+"\n" || string(log) != tt.log {
				t.Fatalf("exit %d, stdout %q, stderr %q, log %q", code, out.String(), errs.String(), log)
			}
		})
	}
}

// notFound is the text this platform gives for err, which must report a missing file.
func notFound(t *testing.T, err error) string {
	t.Helper()
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%v does not report a missing file", err)
	}
	return err.Error()
}

func TestAnExpectationNamesTheFieldsThatMatter(t *testing.T) {
	const line = `{"id":2,"result":{"content":[{"type":"text","text":"allow"}],"isError":false}}`
	for _, tt := range []struct {
		want string
		ok   bool
	}{
		{`{}`, true},
		{`{"id":2}`, true},
		{`{"result":{"isError":false}}`, true},
		{`{"result":{"content":[{"type":"text","text":"allow"}]}}`, true},
		{line, true},
		{`{"id":3}`, false},
		{`{"id":"2"}`, false},
		{`{"error":{}}`, false},
		{`{"id":{}}`, false},
		{`{"result":{"content":[{"type":"text"}]}}`, false},
		{`{"result":{"content":[{"text":"allow","type":"text"},{}]}}`, false},
		{`[]`, false},
		{`2`, false},
	} {
		var got, want any
		if err := json.Unmarshal([]byte(line), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
			t.Fatal(err)
		}
		if contains(got, want) != tt.ok {
			t.Errorf("%s: got %t, want %t", tt.want, !tt.ok, tt.ok)
		}
	}
}
