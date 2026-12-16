//go:build acceptance && dshlive

package features

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// watchWindows makes every window that opens before the end of t an error of t.
// Only on Windows can a program without windows of its own open one: a console.
var watchWindows = func(*testing.T) {}

// TestDSHLive drives the DSH desktop app installed on this computer, with a
// DSH home of its own and a model endpoint that the test scripts: no key, no
// vendor. The temporary folder has a space and Chinese characters in its name,
// as a person's has where it lies under their name, and the configuration in
// the DSH home asks for another permission preset than the levels do.
func TestDSHLive(t *testing.T) {
	if path, err := exec.LookPath("dsh"); err == nil {
		t.Fatalf("%s is on PATH: this test is about a desktop app that put nothing there", path)
	}
	dir, err := os.MkdirTemp("", "临 时")
	dshLiveCheck(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })
	home := filepath.Join(dir, "home")
	dshLiveCheck(t, os.Mkdir(home, 0o700))
	dshLiveCheck(t, os.WriteFile(filepath.Join(home, "cordis.patch.yml"), []byte(`- id: permission
  config:
    presets:
      workspace-write: {sandbox: workspace-write, approval: ask}
    defaultPreset: workspace-write
`), 0o600))
	model := &dshLiveEndpoint{t: t, replies: make(chan dshLiveReply, 8)}
	server := httptest.NewServer(model)
	t.Cleanup(server.Close)
	for name, value := range map[string]string{
		"TMPDIR": dir, "TMP": dir, "TEMP": dir,
		"DSH_HOME": home, "DEEPSEEK_API_KEY": "sk-none", "DEEPSEEK_BASE_URL": server.URL, "DSH_TELEMETRY_MODE": "DISABLED",
	} {
		t.Setenv(name, value)
	}
	caps := host.DriverCaps
	t.Cleanup(func() { host.DriverCaps = caps })
	host.DriverCaps = map[string]host.Capabilities{"dsh": caps["dsh"]}
	watchWindows(t)
	t.Run("group", func(t *testing.T) { dshLiveGroup(t, model, dir) })
	t.Run("driver", func(t *testing.T) { dshLiveDriver(t, model, dir) })
}

func dshLiveCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// dshLiveGroup has the node find DSH, first without a key and then with one,
// adds it to a group as an owner does, and gives it one turn, and after its idle
// process has closed another one. Its model is left to DSH.
func dshLiveGroup(t *testing.T, model *dshLiveEndpoint, dir string) {
	group := &m3World{
		f: fixtures{t: t, fakeCLIs: t.TempDir()}, cleanup: t.Cleanup, tb: scenarioTB{TB: t, cleanup: t.Cleanup},
		groups: map[string]string{}, homeView: newHomeView(),
	}
	dshLiveCheck(t, group.startCluster())
	found := func(key string) proto.HostAgent {
		t.Setenv("DEEPSEEK_API_KEY", key)
		agents, err := group.activeHost.Agents(t.Context(), true)
		dshLiveCheck(t, err)
		if agents[0].Agent != "dsh" {
			t.Fatalf("DSH is not found: %+v", agents)
		}
		return agents[0]
	}
	if dsh := found(""); dsh.LoginOK || len(dsh.Models) != 0 {
		t.Errorf("without a key DSH is reported as %+v", dsh)
	}
	dsh := found("sk-none")
	t.Logf("found DSH %s with %+v", dsh.CLIVersion, dsh.Models)
	if !dsh.LoginOK || !slices.ContainsFunc(dsh.Models, func(m proto.Model) bool { return m.Model == "deepseek-official/deepseek-v4-pro" && len(m.Efforts) > 0 }) {
		t.Error("with a key DeepSeek-V4-Pro and its thinking levels are not offered")
	}
	dshLiveCheck(t, group.createGroup("Website"))
	dshLiveCheck(t, group.writeSetting("idle_minutes", "1"))
	dshLiveCheck(t, (&hostCapsWorld{f: group.f, cleanup: t.Cleanup, m3: group}).whenConfigureAPIKeyAI("小深", "dsh"))

	// turn has the owner ask, and the model use the node's tool post to answer.
	turn := func(ask, answer string) host.Session {
		t.Helper()
		model.call("mcp__solodawn__post", map[string]string{"text": answer})
		model.say("完成")
		dshLiveCheck(t, group.whenOwnerPosts("@小深 "+ask, "Website"))
		dshLiveCheck(t, group.drainBrowserUntil(time.Minute, func() bool {
			worker := group.aiByName["小深"]
			return viewHasMsgFrom(&group.homeView, worker.ID, answer) && worker.State == "waiting"
		}, nil))
		return group.activeHost.Sessions.All()[0]
	}
	page := filepath.Join(dir, "页面 1.html") // outside the workspace, where only level 3 writes
	model.call("write", map[string]string{"file_path": page, "content": "<p>你好</p>\n"})
	first := turn("请写一个“你好”页面", "页面写好了 ✅")
	if data, err := os.ReadFile(page); string(data) != "<p>你好</p>\n" {
		t.Errorf("the page holds %q: %v", data, err)
	}
	dshLiveCheck(t, waitUntil(90*time.Second, "the idle process closed", func() error { return sessionsDormant(group.activeHost) }))
	second := turn("还记得写了什么吗？", "记得，是“你好”。")
	if first.CLISession == "" || first.CLISession != second.CLISession {
		t.Errorf("the second turn is in session %q, the first in %q", second.CLISession, first.CLISession)
	}
	_, id, _ := strings.Cut(dsh.Models[0].Model, "/")
	model.expect(`"model":"`+id+`"`, "请写一个“你好”页面", "页面写好了 ✅", "还记得写了什么吗？")
}

// dshLiveDriver interrupts a turn, runs a command in the next turn of the same
// process, has DeepSeek refuse the key, has level 1 refuse a write, and resumes
// that session with its model and thinking level left to DSH again.
func dshLiveDriver(t *testing.T, model *dshLiveEndpoint, dir string) {
	start := func(l host.Launch) host.Process {
		l.Folder = dir
		p, err := host.Drivers["dsh"].Start(t.Context(), l)
		dshLiveCheck(t, err)
		t.Cleanup(func() {
			p.Close()
			for range p.Events() {
			}
		})
		return p
	}
	// turn returns the events to the end of the turn, which it interrupts when the model hangs.
	turn := func(p host.Process, hangs <-chan struct{}) []host.Event {
		t.Helper()
		dshLiveCheck(t, p.Turn("你好"))
		var events []host.Event
		for len(events) == 0 || events[len(events)-1].Kind != host.TurnEnded {
			select {
			case e, ok := <-p.Events():
				if !ok {
					t.Fatalf("DSH exits in the turn: %+v", events)
				}
				events = append(events, e)
			case <-hangs:
				hangs = nil
				dshLiveCheck(t, p.Interrupt())
			case <-time.After(time.Minute):
				t.Fatalf("the turn does not end: %+v", events)
			}
		}
		return events
	}
	p := start(host.Launch{Level: 3})
	hangs := make(chan struct{})
	model.replies <- dshLiveReply{text: "我想想", hangs: hangs}
	if events := turn(p, hangs); !hasEnded(events, "interrupted") {
		t.Errorf("the interrupted turn: %+v", events)
	}
	shell := map[bool]string{true: "pwsh", false: "bash"}[runtime.GOOS == "windows"]
	model.call(shell, map[string]string{"description": "Write a file", "command": "echo 1 > shell.txt"})
	model.say("好")
	if events := turn(p, nil); !hasEnded(events, "completed") {
		t.Errorf("the turn after it: %+v", events)
	}
	if _, err := os.Stat(filepath.Join(dir, "shell.txt")); err != nil {
		t.Errorf("the command did not run: %v", err)
	}
	model.replies <- dshLiveReply{refusal: "Authentication Fails, Your api key: ****none is invalid"}
	events := turn(p, nil)
	if i := slices.IndexFunc(events, func(e host.Event) bool { return e.Kind == host.LoginInvalid }); i < 0 || !strings.HasPrefix(events[i].Text, "Authentication Fails") {
		t.Errorf("the turn with a refused key: %+v", events)
	}
	file := filepath.Join(dir, "level 1.txt")
	model.call("write", map[string]string{"file_path": file, "content": "no"})
	model.say("写不了")
	p = start(host.Launch{Level: 1, Model: "deepseek-v4-pro", Effort: "max"})
	events = turn(p, nil)
	if !hasEnded(events, "completed") {
		t.Errorf("the turn at level 1: %+v", events)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("DSH wrote a file at level 1")
	}
	model.expect("deepseek-v4-pro", `"effort":"max"`, "level 1.txt")
	p.Close()
	for range p.Events() {
	}
	model.say("好")
	turn(start(host.Launch{Level: 1, Session: events[0].Session}), nil)
	model.expect("deepseek-flash", `"effort":"high"`, "写不了")
}

// dshLiveReply is one answer of the model: a call of tool; text, which with
// hangs never ends and closes it; or the refusal of the key.
type dshLiveReply struct {
	tool    string
	input   any
	text    string
	hangs   chan struct{}
	refusal string
}

// dshLiveEndpoint is the part of DeepSeek's API that DSH uses: the list of
// models, and the Messages API. A request without tools is not from a turn
// (DSH names its sessions that way) and takes none of the replies.
type dshLiveEndpoint struct {
	t       *testing.T
	replies chan dshLiveReply
	mu      sync.Mutex
	turns   []string // the requests with tools
}

func (m *dshLiveEndpoint) call(tool string, input any) {
	m.replies <- dshLiveReply{tool: tool, input: input}
}

func (m *dshLiveEndpoint) say(text string) { m.replies <- dshLiveReply{text: text} }

// expect checks that one request had all texts in it.
func (m *dshLiveEndpoint) expect(texts ...string) {
	m.t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, body := range m.turns {
		if !slices.ContainsFunc(texts, func(text string) bool { return !strings.Contains(body, text) }) {
			return
		}
	}
	m.t.Errorf("no request holds all of %q: %q", texts, m.turns)
}

func (m *dshLiveEndpoint) next(body []byte) dshLiveReply {
	var request struct{ Tools []json.RawMessage }
	if err := json.Unmarshal(body, &request); err != nil {
		m.t.Errorf("a request of DSH: %v", err)
	}
	if len(request.Tools) == 0 {
		return dshLiveReply{text: "标题"}
	}
	m.mu.Lock()
	m.turns = append(m.turns, string(body))
	m.mu.Unlock()
	return <-m.replies
}

func (m *dshLiveEndpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		fmt.Fprint(w, `{"object":"list","data":[{"id":"deepseek-v4-flash","object":"model","owned_by":"deepseek"}]}`)
		return
	}
	body, _ := io.ReadAll(r.Body)
	reply := m.next(body)
	if reply.refusal != "" {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintf(w, `{"error":{"message":%q,"type":"authentication_error","param":null,"code":"invalid_request_error"}}`, reply.refusal)
		return
	}
	block, delta, stop := map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta", "text": reply.text}, "end_turn"
	if reply.tool != "" {
		block = map[string]any{"type": "tool_use", "id": rand.Text(), "name": reply.tool, "input": map[string]any{}}
		delta = map[string]any{"type": "input_json_delta", "partial_json": string(mustMarshalNoEscape(reply.input))}
		stop = "tool_use"
	}
	send := func(event string, data map[string]any) {
		data["type"] = event
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, mustMarshalNoEscape(data))
		w.(http.Flusher).Flush()
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send("message_start", map[string]any{"message": map[string]any{
		"id": rand.Text(), "type": "message", "role": "assistant", "model": "deepseek-v4-flash", "content": []any{},
		"usage": map[string]int{"input_tokens": 1, "output_tokens": 1},
	}})
	send("content_block_start", map[string]any{"index": 0, "content_block": block})
	send("content_block_delta", map[string]any{"index": 0, "delta": delta})
	if reply.hangs != nil {
		close(reply.hangs)
		<-r.Context().Done()
		return
	}
	send("content_block_stop", map[string]any{"index": 0})
	send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop}, "usage": map[string]int{"output_tokens": 1}})
	send("message_stop", map[string]any{})
}
