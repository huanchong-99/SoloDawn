package host

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// DSH runs as `dsh --profile acp`, one stdio JSON-RPC 2.0 process per session
// (planning/contracts/step-3/drivers.md section 8).
func init() {
	Register[Driver](Drivers, "dsh", dshDriver{})
	Register(DriverCaps, "dsh", Capabilities{
		Accounts:  []string{AccountAPIKey},
		Levels:    []int{1, 3},
		Approvals: ApprovalConn,
		Takeover:  TakeoverNone,
		Usage:     []string{},
	})
}

// dshLevels holds DSH's permission preset by level: at level 1 its sandbox
// refuses every write, at level 3 it refuses nothing and asks nothing.
var dshLevels = map[int]string{1: "read-only", 3: "danger-full-access"}

// dshPermission is the entry of the --patch file that sets the preset of a new
// session, whose name follows it. The file ranks above the user's own DSH
// configuration, and an entry replaces all of the one below it: without the
// table DSH has no read-only.
const dshPermission = `- id: permission
  config:
    presets:
      read-only: {sandbox: read-only, approval: ask}
      workspace-write: {sandbox: workspace-write, approval: ask}
      danger-full-access: {sandbox: danger-full-access, approval: never}
    defaultPreset: `

type dshDriver struct{}

// dshAppCLI is the CLI inside DSH's desktop app, which puts dsh on PATH only
// when its user asks for it. It is empty on Linux, where the app has no fixed
// place. Overridden only in unit tests.
var dshAppCLI = map[string]string{
	"darwin":  "/Applications/DeepSeek Harness.app/Contents/Resources/runtime/cli/bin/dsh",
	"windows": os.Getenv("LocalAppData") + `\Programs\DeepSeek Harness\resources\runtime\cli\bin\dsh.cmd`,
}[runtime.GOOS]

// Binary returns "dsh" when found on PATH, else the desktop app's CLI when
// that file exists.
func (dshDriver) Binary() string {
	if _, err := exec.LookPath("dsh"); err == nil {
		return "dsh"
	}
	if _, err := os.Stat(dshAppCLI); err == nil {
		return dshAppCLI
	}
	return "dsh"
}

func (dshDriver) Interactive(Launch) ([]string, string, error) {
	return nil, "", fmt.Errorf("dsh: no terminal takeover")
}

func (d dshDriver) Start(ctx context.Context, l Launch) (Process, error) {
	preset, ok := dshLevels[l.Level]
	if !ok {
		return nil, fmt.Errorf("dsh: level %d is not declared", l.Level)
	}
	patch, cleanup, err := dshPatchFile(dshPatch(preset, l.RepoConfig))
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, d.Binary(), "--profile", "acp", "--patch", patch)
	cmd.Dir = l.Folder
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	detachTerminal(cmd)
	cmd.WaitDelay = commandWaitDelay
	var stderr outputTail
	cmd.Stderr = &stderr
	stdin, stdout, err := startCodexCmd(cmd)
	if err != nil {
		cleanup()
		return nil, err
	}
	return startDSHProcess(l, cmd, stdin, stdout, &stderr, cleanup), nil
}

func startDSHProcess(l Launch, cmd *exec.Cmd, stdin, stdout *os.File, stderr *outputTail, cleanup func()) *dshProcess {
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
	go p.run(stdout, sync.OnceValue(func() string {
		stdout.Close()
		cmd.Wait()
		kill()
		p.cleanUp()
		return dshEndReason(string(*stderr))
	}))
	return p
}

// dshReason is a line of DSH's error output that says why it ended. Notices
// stand before the last one; a stack, Node's version or the path of a report
// may follow it.
var dshReason = regexp.MustCompile(`(?m)^(?:dsh: |\w*Error\b).*`)

func dshEndReason(stderr string) string {
	return lastNonEmptyLine(cmp.Or(strings.Join(dshReason.FindAllString(stderr, -1), "\n"), stderr))
}

// dshPatch is the configuration of a session: its permission preset, and
// without repoConfig the switch that keeps the repository's instructions out.
func dshPatch(preset string, repoConfig bool) string {
	patch := dshPermission + preset + "\n"
	if !repoConfig {
		patch += "- id: agent-instructions\n  disabled: true\n"
	}
	return patch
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

// A dshTool is a tool call without a result. acts is what it does; an edit has
// in Before the text its file had when DSH named the call.
type dshTool struct {
	name  string
	input json.RawMessage
	acts  []Action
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
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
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

// run talks to DSH until it ends. wait waits for the process and returns the
// line of its error output that says why a DSH that answers nothing ended.
func (p *dshProcess) run(out io.Reader, wait func() string) {
	defer close(p.events)
	defer wait()
	in := bufio.NewReader(out)
	err := p.open(in)
	if err != nil {
		p.Close()
	}
	if err == io.EOF {
		err = cmp.Or(errFromText(wait()), err)
	}
	if err != nil && dshAuthError(err.Error()) {
		p.events <- Event{Kind: LoginInvalid, Text: err.Error()}
	}
	p.startErr = err
	close(p.ready)
	if err == nil {
		p.events <- Event{Kind: Ready, Session: p.session}
		p.readLoop(in)
	}
}

func (p *dshProcess) open(in *bufio.Reader) error {
	if _, err := p.call(in, "initialize", dshInitParams()); err != nil {
		return err
	}
	opts, err := p.openSession(in)
	if err != nil {
		return err
	}
	if err := p.setModel(in, opts); err != nil || p.launch.Effort == "" {
		return err
	}
	_, err = p.set(in, "reasoning_effort", p.launch.Effort)
	return err
}

func (p *dshProcess) openSession(in *bufio.Reader) ([]dshConfigOption, error) {
	mcp := dshMCPServers(p.launch.Shim)
	if p.launch.Session != "" {
		return p.resumeSession(in, mcp)
	}
	created, err := p.configCall(in, "session/new", map[string]any{"cwd": p.launch.Folder, "mcpServers": mcp})
	if err == nil && created.SessionID == "" {
		err = errors.New("dsh: session/new returned no sessionId")
	}
	p.session = created.SessionID
	return created.ConfigOptions, err
}

func (p *dshProcess) resumeSession(in *bufio.Reader, mcp []map[string]any) ([]dshConfigOption, error) {
	p.session = p.launch.Session
	resumed, err := p.configCall(in, "session/resume", map[string]any{"sessionId": p.session, "cwd": p.launch.Folder, "mcpServers": mcp})
	if err != nil && dshNoSessionError(err.Error()) {
		p.events <- Event{Kind: NoSession, Text: err.Error()}
	}
	return resumed.ConfigOptions, err
}

// setModel gives the session its model, with that model's default effort. Every
// session gets one: DSH resumes with the last model and effort of the session,
// and starts a new one with a model that its user may have no credential for.
func (p *dshProcess) setModel(in *bufio.Reader, opts []dshConfigOption) error {
	set := func(model string) (dshConfigReply, error) { return p.set(in, "model", model) }
	models, current, err := dshList(opts, set)
	if err != nil {
		return err
	}
	if p.launch.Model == "" {
		return dshSetDefault(models, current, set)
	}
	value, err := dshChosen(models, p.launch.Model)
	if err == nil {
		_, err = set(value)
	}
	return err
}

// dshChosen is DSH's value of the model with the id name. A person who types a
// model may leave its provider out when only one has it; with more the choice is
// theirs, since it is also one of the account that pays. DSH lists a provider's
// models only with a credential, so nothing but the model in use means neither a
// sign-in nor a key.
func dshChosen(models []dshModel, name string) (string, error) {
	fits := slices.DeleteFunc(slices.Clone(models), func(m dshModel) bool { return m.id != name && path.Base(m.id) != name })
	switch {
	case len(fits) == 1:
		return fits[0].value, nil
	case len(fits) != 0:
		return "", fmt.Errorf("dsh: model %q is offered by more than one provider: %s", name, dshIDs(fits))
	case len(models) < 2:
		return "", fmt.Errorf("dsh: no sign-in and no API key for model %q", name)
	}
	return "", fmt.Errorf("dsh: no model %q, only %s", name, dshIDs(models))
}

func dshIDs(models []dshModel) string {
	ids := []string{}
	for _, m := range models {
		ids = append(ids, m.id)
	}
	return strings.Join(ids, ", ")
}

// dshSetDefault chooses the first model of DSH's list. The one in use may be
// there only because it is in use, so the list is read while another one is.
// With no other one, the model in use stays.
func dshSetDefault(models []dshModel, current string, set func(model string) (dshConfigReply, error)) error {
	other := slices.IndexFunc(models, func(m dshModel) bool { return m.value != current })
	if other < 0 {
		return nil
	}
	reply, err := set(models[other].value)
	if err != nil {
		return err
	}
	_, err = set(append(dshModels(reply.ConfigOptions), models[other])[0].value)
	return err
}

func (p *dshProcess) set(in *bufio.Reader, option, value string) (dshConfigReply, error) {
	return p.configCall(in, "session/set_config_option", dshSetParams(p.session, option, value))
}

// configCall is a call that is answered with the session's configuration.
func (p *dshProcess) configCall(in *bufio.Reader, method string, params any) (dshConfigReply, error) {
	var reply dshConfigReply
	result, err := p.call(in, method, params)
	if err == nil {
		err = json.Unmarshal(result, &reply)
	}
	return reply, err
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
		// An "Internal error" has its reason in the details.
		var data struct {
			Details string `json:"details"`
		}
		_ = json.Unmarshal(frame.Error.Data, &data)
		return nil, errors.New(cmp.Or(data.Details, frame.Error.Message))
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
			Status     string          `json:"status"`
			Content    json.RawMessage `json:"content"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &note) != nil {
		return
	}
	u := note.Update
	switch u.Kind {
	case "tool_call":
		p.tools[u.ToolCallID] = dshTool{name: u.Title, input: u.RawInput, acts: p.actions(u.Title, u.RawInput)}
		p.events <- Event{Kind: Active}
	case "tool_call_update":
		p.events <- Event{Kind: Active}
		p.endCall(u.ToolCallID, u.Status, dshResultText(u.Content))
	case "agent_message_chunk":
		p.events <- Event{Kind: Active}
		p.said(u.Content)
	case "agent_thought_chunk", "usage_update":
		p.events <- Event{Kind: Active}
	}
}

type dshContent struct {
	Text string `json:"text"`
}

// said reports what the AI wrote. A chunk of DSH is no piece: it is the whole
// text of a message, or of its part before a tool call.
func (p *dshProcess) said(content json.RawMessage) {
	var words dshContent
	json.Unmarshal(content, &words)
	p.events <- Event{Kind: Said, Words: words.Text}
}

// dshActs is what DSH's own tools do. DSH calls every tool "other" in kind and
// names it in title; one that is not here is told by that name.
var dshActs = map[string]string{
	"read": "read", "read_image": "read",
	"write": "edit", "edit": "edit", "apply_patch": "edit",
	"bash": "run", "pwsh": "run",
	"grep": "search", "glob": "search", "web_search": "search",
}

type dshInput struct {
	FilePath string   `json:"file_path"`
	Patch    string   `json:"input"`   // apply_patch
	Command  string   `json:"command"` // bash, pwsh
	Pattern  string   `json:"pattern"` // grep, glob
	Queries  []string `json:"queries"` // web_search
}

// actions is what a call will have done when it has ended. The files it
// changes are read here: DSH never tells the text before a change, and names a
// call just before it makes it (contracts/step-3/drivers.md section 8).
func (p *dshProcess) actions(tool string, raw json.RawMessage) []Action {
	if strings.HasPrefix(tool, "mcp__solodawn__") {
		return nil
	}
	var in dshInput
	json.Unmarshal(raw, &in)
	switch act := dshActs[tool]; act {
	case "read":
		return []Action{{Act: act, Path: p.file(in.FilePath)}}
	case "edit":
		return p.edits(in)
	case "run", "search":
		return []Action{{Act: act, Name: cmp.Or(in.Command, in.Pattern, strings.Join(in.Queries, ", "))}}
	}
	return []Action{{Act: "other", Name: tool}}
}

// dshPatched is a line of an apply_patch that names a file. A file that is
// moved has two, the old name and the new one.
var dshPatched = regexp.MustCompile(`(?m)^\*\*\* (?:(?:Add|Update|Delete) File|Move to): (.*\S)`)

func (p *dshProcess) edits(in dshInput) []Action {
	names := [][]string{{"", in.FilePath}}
	if in.FilePath == "" {
		names = dshPatched.FindAllStringSubmatch(in.Patch, -1)
	}
	var acts []Action
	for _, name := range names {
		path := p.file(name[1])
		before, _ := os.ReadFile(path)
		acts = append(acts, Action{Act: "edit", Path: path, Before: string(before)})
	}
	return acts
}

// file is the absolute path of a file that the AI named.
func (p *dshProcess) file(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(p.launch.Folder, name)
}

func dshResultText(content json.RawMessage) string {
	var blocks []struct {
		Content dshContent `json:"content"`
	}
	json.Unmarshal(content, &blocks)
	var text strings.Builder
	for _, b := range blocks {
		text.WriteString(b.Content.Text)
	}
	return text.String()
}

// dshExit is the last line of the output of a command that did not end well.
// DSH calls the call "completed" all the same.
var dshExit = regexp.MustCompile(`\n\[(?:exit code: \d+|killed by signal: \w+)\]$`)

// endCall reports what a call did, once.
func (p *dshProcess) endCall(id, status, text string) {
	for _, act := range p.tools[id].acts {
		act.OK = status == "completed"
		switch act.Act {
		case "run":
			act.OK = act.OK && !dshExit.MatchString(text)
			act.Out = text
		case "edit":
			dshEdited(&act, text)
		}
		p.events <- Event{Kind: Did, Action: &act}
	}
	delete(p.tools, id)
}

// dshEdited works out the change of a file from its text before and now. Of a
// patch that stopped half way only the files that changed are done. A file that
// looks unchanged was read too late, so its text before is not known.
func dshEdited(act *Action, text string) {
	after, _ := os.ReadFile(act.Path)
	diff := textDiff(act.Before, string(after))
	if strings.HasPrefix(text, "Patch stopped") {
		act.OK = diff != ""
	}
	if !act.OK || diff == "" {
		act.Before = ""
		return
	}
	act.Diff = diff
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
		msg := strings.TrimPrefix(frame.Error.Message, "Internal error: turn failed: ")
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

// dshAuthError reports whether a failure is the fault of the sign-in: DSH passes
// on only the text, its own for a missing or unusable key or account and
// DeepSeek's for a refused key.
func dshAuthError(msg string) bool {
	return containsClaudeFold(msg, "no api key", "no credential", "api key resolved from", "authentication fails", "invalid api key", "unauthorized", "sign in to deepseek")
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
	return []map[string]any{{
		"name":    "solodawn",
		"command": shim[0],
		"args":    shim[1:],
		"env":     []any{},
	}}
}
