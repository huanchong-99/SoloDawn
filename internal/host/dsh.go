package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// DSH runs as `dsh --profile acp`, one stdio JSON-RPC 2.0 process per session
// (planning/contracts/step-3/drivers.md section 8).
func init() {
	Register[Driver](Drivers, "dsh", dshDriver{})
	Register(DriverCaps, "dsh", Capabilities{
		Accounts:  []string{AccountAPIKey},
		Levels:    []int{1},
		Approvals: ApprovalConn,
		Takeover:  TakeoverNone,
		Usage:     []string{},
	})
}

// dshLevels maps SoloDawn permission levels to DSH_PERMISSION_MODE values
// verified from `dsh --profile acp --dump-config`.
var dshLevels = map[int]string{
	1: "read-only",
}

type dshDriver struct{}

// dshAppBundle is the CLI path inside DSH's macOS desktop app bundle
// (verified on macOS with DSH 0.2.2-rc.5). Overridden only in unit tests.
var dshAppBundle = "/Applications/DeepSeek Harness.app/Contents/Resources/runtime/cli/bin/dsh"

// Binary returns "dsh" when found on PATH, else the macOS desktop app bundle
// CLI when that file exists.
func (dshDriver) Binary() string {
	if _, err := exec.LookPath("dsh"); err == nil {
		return "dsh"
	}
	if _, err := os.Stat(dshAppBundle); err == nil {
		return dshAppBundle
	}
	return "dsh"
}

func (dshDriver) Interactive(Launch) ([]string, string, error) {
	return nil, "", fmt.Errorf("dsh: no terminal takeover")
}

func (d dshDriver) Start(ctx context.Context, l Launch) (Process, error) {
	mode, ok := dshLevels[l.Level]
	if !ok {
		return nil, fmt.Errorf("dsh: level %d is not declared", l.Level)
	}
	args, cleanup, err := dshLaunchArgs(l)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, d.Binary(), args...)
	cmd.Dir = l.Folder
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "DSH_PERMISSION_MODE="+mode)
	detachTerminal(cmd)
	cmd.WaitDelay = commandWaitDelay
	stdin, stdout, err := startCodexCmd(cmd)
	if err != nil {
		cleanup()
		return nil, err
	}
	return startDSHProcess(l, cmd, stdin, stdout, cleanup), nil
}

func startDSHProcess(l Launch, cmd *exec.Cmd, stdin, stdout *os.File, cleanup func()) *dshProcess {
	kill := treeKiller(cmd)
	p := &dshProcess{
		launch:  l,
		stdin:   stdin,
		events:  make(chan Event, 16),
		ready:   make(chan struct{}),
		asks:    map[string]json.RawMessage{},
		tools:   map[string]dshTool{},
		cleanUp: cleanup,
	}
	if l.Session == "" {
		p.instructions = l.Instructions
	}
	go p.run(stdout, func() {
		stdout.Close()
		cmd.Wait()
		kill()
		p.cleanUp()
	})
	return p
}

func dshLaunchArgs(l Launch) ([]string, func(), error) {
	args := []string{"--profile", "acp"}
	if l.RepoConfig {
		return args, func() {}, nil
	}
	path, cleanup, err := dshPatchFile("- id: agent-instructions\n  disabled: true\n")
	if err != nil {
		return nil, nil, err
	}
	return append(args, "--patch", path), cleanup, nil
}

var dshWriteFile = os.WriteFile

func dshPatchFile(content string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "solodawn-dsh-")
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "patch.yml")
	if err := dshWriteFile(path, []byte(content), 0o600); err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	return path, func() { os.RemoveAll(dir) }, nil
}

type dshTool struct {
	name  string
	input json.RawMessage
}

type dshProcess struct {
	launch       Launch
	instructions string
	stdin        *os.File
	events       chan Event
	ready        chan struct{}
	cleanUp      func()

	mu       sync.Mutex
	closed   bool
	nextID   int64
	promptID int64
	asks     map[string]json.RawMessage

	session  string
	startErr error
	askSeq   int64
	tools    map[string]dshTool
}

type dshRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type dshRPCNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type dshRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type dshRPCFrame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *dshRPCError    `json:"error"`
}

func (p *dshProcess) Events() <-chan Event { return p.events }

func (p *dshProcess) Turn(text string) error {
	<-p.ready
	if p.startErr != nil {
		return p.startErr
	}
	prompt := []map[string]string{{"type": "text", "text": text}}
	if p.instructions != "" {
		prompt = append([]map[string]string{{"type": "text", "text": p.instructions}}, prompt...)
		p.instructions = ""
	}
	p.mu.Lock()
	p.nextID++
	id := p.nextID
	p.promptID = id
	err := p.writeLocked(dshRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  "session/prompt",
		Params:  map[string]any{"sessionId": p.session, "prompt": prompt},
	})
	p.mu.Unlock()
	return err
}

func (p *dshProcess) Interrupt() error {
	<-p.ready
	return p.write(dshRPCNotification{
		JSONRPC: "2.0",
		Method:  "session/cancel",
		Params:  map[string]string{"sessionId": p.session},
	})
}

func (p *dshProcess) Answer(ask string, allow bool) error {
	<-p.ready
	p.mu.Lock()
	rpcID, ok := p.asks[ask]
	delete(p.asks, ask)
	if !ok {
		p.mu.Unlock()
		return fmt.Errorf("dsh: unknown permission request %q", ask)
	}
	option := map[bool]string{true: "allow-once", false: "reject-once"}[allow]
	err := p.writeLocked(map[string]any{
		"jsonrpc": "2.0",
		"id":      rpcID,
		"result":  map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": option}},
	})
	p.mu.Unlock()
	return err
}

func (p *dshProcess) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	return p.stdin.Close()
}

func (p *dshProcess) write(frame any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.writeLocked(frame)
}

func (p *dshProcess) writeLocked(frame any) error {
	if p.closed {
		return io.ErrClosedPipe
	}
	return json.NewEncoder(p.stdin).Encode(frame)
}

func (p *dshProcess) run(out io.Reader, wait func()) {
	defer close(p.events)
	defer wait()
	in := bufio.NewReader(out)
	err := p.open(in)
	p.startErr = err
	close(p.ready)
	if err != nil {
		p.Close()
		return
	}
	p.events <- Event{Kind: Ready, Session: p.session}
	p.readLoop(in)
}

func (p *dshProcess) open(in *bufio.Reader) error {
	if _, err := p.call(in, "initialize", dshInitParams()); err != nil {
		return err
	}
	if err := p.openSession(in); err != nil {
		return err
	}
	return p.configure(in)
}

func (p *dshProcess) openSession(in *bufio.Reader) error {
	mcp := dshMCPServers(p.launch.Shim)
	if p.launch.Session != "" {
		return p.resumeSession(in, mcp)
	}
	res, err := p.call(in, "session/new", map[string]any{"cwd": p.launch.Folder, "mcpServers": mcp})
	if err != nil {
		return err
	}
	var created struct{ SessionID string }
	if err := json.Unmarshal(res, &created); err != nil || created.SessionID == "" {
		return errors.New("dsh: session/new returned no sessionId")
	}
	p.session = created.SessionID
	return nil
}

func (p *dshProcess) resumeSession(in *bufio.Reader, mcp []map[string]any) error {
	p.session = p.launch.Session
	_, err := p.call(in, "session/resume", map[string]any{"sessionId": p.session, "cwd": p.launch.Folder, "mcpServers": mcp})
	if err != nil && dshNoSessionError(err.Error()) {
		p.events <- Event{Kind: NoSession, Text: err.Error()}
	}
	return err
}

func (p *dshProcess) configure(in *bufio.Reader) error {
	if p.launch.Model != "" {
		if _, err := p.call(in, "session/set_config_option", map[string]string{
			"sessionId": p.session, "configId": "model", "value": p.launch.Model,
		}); err != nil {
			return err
		}
	}
	if p.launch.Effort != "" {
		if _, err := p.call(in, "session/set_config_option", map[string]string{
			"sessionId": p.session, "configId": "reasoning_effort", "value": p.launch.Effort,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (p *dshProcess) call(in *bufio.Reader, method string, params any) (json.RawMessage, error) {
	p.mu.Lock()
	p.nextID++
	id := p.nextID
	err := p.writeLocked(dshRPCRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return dshReadReply(in, id)
}

func dshReadReply(in *bufio.Reader, id int64) (json.RawMessage, error) {
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		var frame dshRPCFrame
		if err := json.Unmarshal(line, &frame); err != nil {
			return nil, err
		}
		if frame.Method != "" {
			continue
		}
		return dshCheckReply(frame, id)
	}
}

func dshCheckReply(frame dshRPCFrame, id int64) (json.RawMessage, error) {
	var got int64
	if err := json.Unmarshal(frame.ID, &got); err != nil || got != id {
		return nil, fmt.Errorf("dsh: unexpected reply id %s", frame.ID)
	}
	if frame.Error != nil {
		return nil, errors.New(frame.Error.Message)
	}
	return frame.Result, nil
}

func (p *dshProcess) readLoop(in *bufio.Reader) {
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return
		}
		var frame dshRPCFrame
		if json.Unmarshal(line, &frame) == nil {
			p.handle(frame, line)
		}
	}
}

func (p *dshProcess) handle(frame dshRPCFrame, raw []byte) {
	switch frame.Method {
	case "session/update":
		p.handleUpdate(frame.Params)
	case "session/request_permission":
		p.handleAsk(frame.ID, frame.Params, raw)
	case "":
		p.handleResponse(frame)
	}
}

func (p *dshProcess) handleUpdate(params json.RawMessage) {
	var note struct {
		Update struct {
			Kind       string          `json:"sessionUpdate"`
			ToolCallID string          `json:"toolCallId"`
			Title      string          `json:"title"`
			RawInput   json.RawMessage `json:"rawInput"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &note) != nil {
		return
	}
	u := note.Update
	switch u.Kind {
	case "tool_call":
		p.tools[u.ToolCallID] = dshTool{name: u.Title, input: u.RawInput}
		p.events <- Event{Kind: Active}
	case "agent_message_chunk", "agent_thought_chunk", "tool_call_update", "usage_update":
		p.events <- Event{Kind: Active}
	}
}

func (p *dshProcess) handleAsk(rpcID, params json.RawMessage, raw []byte) {
	var req struct {
		ToolCall struct {
			ToolCallID string `json:"toolCallId"`
		} `json:"toolCall"`
	}
	if json.Unmarshal(params, &req) != nil {
		return
	}
	p.askSeq++
	askID := fmt.Sprintf("dsh-%d", p.askSeq)
	p.mu.Lock()
	p.asks[askID] = append(json.RawMessage(nil), rpcID...)
	p.mu.Unlock()
	tool := p.tools[req.ToolCall.ToolCallID]
	input := tool.input
	if len(input) == 0 {
		input = append(json.RawMessage(nil), raw...)
	}
	p.events <- Event{Kind: Asked, Ask: &Ask{
		ID:       askID,
		Tool:     tool.name,
		Category: dshCategory(tool.name),
		Command:  dshCommand(tool.input),
		Input:    input,
	}}
}

func (p *dshProcess) handleResponse(frame dshRPCFrame) {
	var id int64
	if json.Unmarshal(frame.ID, &id) != nil {
		return
	}
	p.mu.Lock()
	match := id != 0 && id == p.promptID
	if match {
		p.promptID = 0
	}
	p.mu.Unlock()
	if !match {
		return
	}
	p.finishPrompt(frame)
}

func (p *dshProcess) finishPrompt(frame dshRPCFrame) {
	clear(p.tools)
	if frame.Error != nil {
		msg := frame.Error.Message
		if dshAuthError(msg) {
			p.events <- Event{Kind: LoginInvalid, Text: msg}
		}
		p.events <- Event{Kind: TurnEnded, Status: "failed", Text: msg}
		return
	}
	var res struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(frame.Result, &res)
	status, text := dshStopStatus(res.StopReason)
	p.events <- Event{Kind: TurnEnded, Status: status, Text: text}
}

func dshStopStatus(reason string) (string, string) {
	switch reason {
	case "end_turn":
		return "completed", ""
	case "cancelled":
		return "interrupted", ""
	default:
		return "failed", reason
	}
}

func dshNoSessionError(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "not found") || strings.Contains(lower, "not resumable")
}

func dshAuthError(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "no api key") ||
		strings.Contains(lower, "deepseek_api_key") ||
		strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "invalid api key")
}

var dshCategoryTokens = []struct {
	token, category string
}{
	{"bash", "command"}, {"shell", "command"}, {"pwsh", "command"},
	{"edit", "file"}, {"write", "file"}, {"fs", "file"},
	{"fetch", "network"}, {"web", "network"},
}

func dshCategory(tool string) string {
	lower := strings.ToLower(tool)
	for _, entry := range dshCategoryTokens {
		if strings.Contains(lower, entry.token) {
			return entry.category
		}
	}
	return "other"
}

func dshCommand(raw json.RawMessage) string {
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return strings.TrimSpace(string(raw))
	}
	for _, key := range []string{"command", "cmd", "path", "url"} {
		if s, ok := fields[key].(string); ok && s != "" {
			return s
		}
	}
	return strings.TrimSpace(string(raw))
}

func dshInitParams() map[string]any {
	return map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{},
		"clientInfo":         map[string]string{"name": "solodawn", "version": "1"},
	}
}

func dshMCPServers(shim []string) []map[string]any {
	if len(shim) == 0 {
		return []map[string]any{}
	}
	args := []string{}
	if len(shim) > 1 {
		args = shim[1:]
	}
	return []map[string]any{{
		"name":    "solodawn",
		"command": shim[0],
		"args":    args,
		"env":     []any{},
	}}
}
