package fakecli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDSHReplaysACPAndStartsSessionMCPServer(t *testing.T) {
	dir := t.TempDir()
	var ver bytes.Buffer
	if code := Run("dsh", "0.2.2-rc.5", []string{"--version"}, strings.NewReader(""), &ver, &bytes.Buffer{}); code != 0 || ver.String() != "0.2.2-rc.5\n" {
		t.Fatalf("version code=%d out=%q", code, ver.String())
	}
	script := `{"session":"dsh-1","steps":[
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[]}}},
		{"dir":"mcp<-cli","msg":{"jsonrpc":"2.0","id":0,"method":"initialize"}}
	]}`
	os.WriteFile(filepath.Join(dir, "script.json"), []byte(script), 0600)
	t.Setenv("SOLODAWN_FAKE_DSH_SCRIPT", filepath.Join(dir, "script.json"))
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(dir, "log"))
	missing := filepath.ToSlash(filepath.Join(dir, "missing-mcp"))
	in := `{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/w","mcpServers":[{"name":"other","command":"other-mcp","args":[],"env":[]},{"name":"solodawn","command":"` + missing + `","args":[],"env":[]}]}}` + "\n"
	var stdout, stderr bytes.Buffer
	code := Run("dsh", "0.2.2-rc.5", []string{"--profile", "acp"}, strings.NewReader(in), &stdout, &stderr)
	if code != 1 || !strings.Contains(stdout.String(), `"sessionId":"dsh-1"`) || !strings.Contains(stderr.String(), "step 3 (mcp<-cli)") || !strings.Contains(stderr.String(), "missing-mcp") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestDSHListsTheModelsOfAnAccountOnlyAfterItsFirstAnswer(t *testing.T) {
	const reply = `{"dir":"stdout","msg":{"id":"$id","result":{"sessionId":"s1","configOptions":[{"id":"model","options":[{"group":"deepseek-official"},{"group":"deepseek-account"}]}]}}}`
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "script.json"), []byte(`{"session":"s1","steps":[
		{"dir":"stdin","msg":{"method":"session/new"}},`+reply+`,
		{"dir":"stdin","msg":{"method":"session/set_config_option"}},`+reply+`
	]}`), 0600)
	t.Setenv("SOLODAWN_FAKE_DSH_SCRIPT", filepath.Join(dir, "script.json"))
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(dir, "log"))
	var stdout, stderr bytes.Buffer
	in := strings.NewReader(`{"id":2,"method":"session/new"}` + "\n" + `{"id":3,"method":"session/set_config_option"}` + "\n")
	if code := Run("dsh", "", nil, in, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	first, later, _ := strings.Cut(stdout.String(), "\n")
	if strings.Contains(first, "deepseek-account") || !strings.Contains(first, "deepseek-official") || !strings.Contains(later, "deepseek-account") {
		t.Fatalf("first answer %q, later %q", first, later)
	}
}

// The real DSH lost a prompt so on 2026-12-22 (dshAsked).
func TestDSHForgetsAPromptThatIsCancelledBeforeItsModelAnswers(t *testing.T) {
	const prompt, cancel = `{"dir":"stdin","msg":{"method":"session/prompt"}},`, `{"dir":"stdin","msg":{"method":"session/cancel"}},`
	const recall, write = `{"dir":"dsh-recall"}`, `{"dir":"dsh-write","msg":{"path":"../a.md"}},`
	for _, tc := range []struct{ name, steps, want string }{
		{"answered", prompt + write + cancel + prompt + recall, "one two"},
		{"ended", prompt + `{"dir":"stdout","msg":{}},` + prompt + recall, "one two"},
		{"cancelled at once", prompt + cancel + prompt + recall, " two"},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "script.json"), []byte(`{"session":"s1","steps":[`+tc.steps+`]}`), 0600)
		t.Setenv("SOLODAWN_FAKE_DSH_SCRIPT", filepath.Join(dir, "script.json"))
		t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(dir, "log"))
		in := `{"id":1,"method":"session/prompt","params":{"prompt":[{"text":"o"},{"text":"ne"}]}}` + "\n"
		if strings.Contains(tc.steps, cancel) {
			in += `{"method":"session/cancel"}` + "\n"
		}
		in += `{"id":2,"method":"session/prompt","params":{"prompt":[{"text":" two"}]}}` + "\n"
		var stdout, stderr bytes.Buffer
		code := Run("dsh", "", nil, strings.NewReader(in), &stdout, &stderr)
		if code != 0 || !strings.Contains(stdout.String(), `"content":{"text":"`+tc.want+`","type":"text"}`) {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", tc.name, code, stdout.String(), stderr.String())
		}
	}
}

// DSH names a write before it makes it, so what reads the call can still read
// the file as it was.
func TestDSHNamesAWriteBeforeItMakesIt(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var stdout bytes.Buffer
	var called, before string
	heard := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		text, _ := os.ReadFile("a.md")
		called, before = stdout.String(), string(text)
	}))
	defer heard.Close()
	os.WriteFile("a.md", []byte("old"), 0600)
	os.WriteFile("read-only.yml", []byte("defaultPreset: read-only\n"), 0600)
	t.Setenv("SOLODAWN_FAKE_DSH_SCRIPT", filepath.Join(dir, "script.json"))
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(dir, "log"))
	for _, tc := range []struct {
		write, patch string
		code         int
		want         string // the end of what DSH prints, or the reason why it stops
	}{
		{`{"path":"a.md","text":"new","after":"` + heard.URL + `"}`, "", 0, `"text":"Created file"`},
		{`{"path":"a.md","text":"newer"}`, "read-only.yml", 0, `under read-only mode]"`},
		{`{"path":"../a.md","text":"new"}`, "", 0, `under workspace-write mode]"`},
		{`{"path":"none/a.md","text":"new"}`, "", 1, "none"},
		{`{"path":"a.md","after":"none://"}`, "", 1, "unsupported protocol scheme"},
		{`{"path":1}`, "", 1, "cannot unmarshal"},
	} {
		os.WriteFile("script.json", []byte(`{"session":"s1","steps":[{"dir":"dsh-write","msg":`+tc.write+`}]}`), 0600)
		stdout.Reset()
		var stderr bytes.Buffer
		code := Run("dsh", "", []string{"--patch", tc.patch}, strings.NewReader(""), &stdout, &stderr)
		if code != tc.code || !strings.Contains(stdout.String()+stderr.String(), tc.want) {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", tc.write, code, stdout.String(), stderr.String())
		}
	}
	os.WriteFile("script.json", []byte(`{"session":"s1","steps":[{"dir":"dsh-write","msg":{"path":"a.md","text":"newest"}}]}`), 0600)
	gone, _ := os.Open("a.md") // nobody reads what DSH prints: it cannot be written to
	defer gone.Close()
	if code := Run("dsh", "", nil, strings.NewReader(""), gone, &bytes.Buffer{}); code != 1 {
		t.Errorf("a call that nobody could hear ends with code %d", code)
	}
	after, _ := os.ReadFile("a.md")
	if !strings.Contains(called, `"sessionUpdate":"tool_call"`) || strings.Contains(called, "tool_call_update") || before != "old" || string(after) != "new" {
		t.Fatalf("at the call %q the file was %q, at the end %q", called, before, after)
	}
}
