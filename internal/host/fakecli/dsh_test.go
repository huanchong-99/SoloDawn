package fakecli

import (
	"bytes"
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
