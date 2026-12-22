package host

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	Register[Driver](Drivers, "codex", codexDriver{})
	Register(DriverCaps, "codex", codexCapabilities())
}

func codexCapabilities() Capabilities {
	return Capabilities{
		Accounts:  []string{AccountPersonal, AccountTeam, AccountAPIKey},
		Levels:    []int{1, 2, 3},
		Approvals: ApprovalConn,
		Takeover:  TakeoverResume,
		Usage:     []string{},
	}
}

type codexDriver struct{}

func (codexDriver) Models(ctx context.Context) []proto.Model {
	return probeModels(ctx, "codex", []string{"app-server"}, readCodexModels)
}

var (
	errCodexClosed       = errors.New("codex: process closed")
	errCodexNotSteerable = errors.New("codex: no active turn to steer")
)

// Interactive returns the codex resume command line for a terminal takeover
// (contracts/drivers.md 1.3). Codex requires an existing thread id.
func (codexDriver) Interactive(l Launch) ([]string, string, error) {
	if l.Session == "" {
		return nil, "", errors.New("codex: interactive takeover requires an existing thread id")
	}
	flags, err := codexBaseFlags(l)
	if err != nil {
		return nil, "", err
	}
	sandbox, approval, err := codexLevel(l.Level)
	if err != nil {
		return nil, "", err
	}
	argv := []string{
		"codex", "resume", l.Session,
		"--no-alt-screen", "--no-daemon",
		"-C", l.Folder,
	}
	argv = append(argv, flags...)
	argv = append(argv, codexModelFlags(l)...)
	argv = append(argv,
		"-s", sandbox,
		"-a", approval,
		"-c", "sandbox_workspace_write.exclude_slash_tmp=true",
		"-c", "sandbox_workspace_write.exclude_tmpdir_env_var=true",
	)
	if !l.RepoConfig {
		argv = append(argv, "-c", "project_doc_max_bytes=0")
	}
	return argv, l.Session, nil
}

// Start launches codex app-server over stdio JSON-RPC (contracts/drivers.md 1.2).
func (codexDriver) Start(ctx context.Context, l Launch) (Process, error) {
	flags, err := codexBaseFlags(l)
	if err != nil {
		return nil, err
	}
	sandbox, approval, err := codexLevel(l.Level)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "codex", append([]string{"app-server", "-c", "mcp_servers.solodawn.required=true"}, flags...)...)
	cmd.Dir = l.Folder
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	detachTerminal(cmd)
	cmd.WaitDelay = time.Second
	var stderr outputTail
	cmd.Stderr = &stderr
	stdin, stdout, err := startCodexCmd(cmd)
	if err != nil {
		return nil, err
	}
	kill := treeKiller(cmd)
	p := &codexProcess{
		launch:    l,
		sandbox:   sandbox,
		approval:  approval,
		startedNs: time.Now().UnixNano(),
		stdin:     stdin,
		events:    make(chan Event, 16),
		ready:     make(chan struct{}),
		nextID:    3,
		asks:      map[string]json.RawMessage{},
		inputs:    map[string]json.RawMessage{},
		files:     map[string]codexFileItem{},
		steers:    map[int64]chan error{},
	}
	p.send(codexRPCRequest{
		ID:     1,
		Method: "initialize",
		Params: map[string]any{"clientInfo": map[string]string{"name": "solodawn", "version": "1"}},
	})
	wait := func() (error, string) {
		stdout.Close()
		waitErr := cmd.Wait()
		kill()
		return waitErr, lastNonEmptyLine(string(stderr))
	}
	go p.readLoop(stdout, wait)
	return p, nil
}

func startCodexCmd(cmd *exec.Cmd) (stdin, stdout *os.File, err error) {
	inR, inW, _ := os.Pipe()
	outR, outW, _ := os.Pipe()
	cmd.Stdin, cmd.Stdout = inR, outW
	err = cmd.Start()
	inR.Close()
	outW.Close()
	if err != nil {
		inW.Close()
		outR.Close()
	}
	return inW, outR, err
}

func codexBaseFlags(l Launch) ([]string, error) {
	if len(l.Shim) == 0 || l.Shim[0] == "" {
		return nil, errors.New("codex: missing MCP shim command")
	}
	timeout := fmt.Sprintf("%d", int64(l.ToolTimeout.Seconds()))
	flags := []string{
		"-c", "mcp_servers.solodawn.command=" + marshalWire(l.Shim[0]),
		"-c", "mcp_servers.solodawn.args=" + marshalWire(l.Shim[1:]),
		"-c", `mcp_servers.solodawn.default_tools_approval_mode="approve"`,
		"-c", "mcp_servers.solodawn.tool_timeout_sec=" + timeout,
		"-c", "notify=[]",
		"-c", "features.default_mode_request_user_input=true",
	}
	if l.RepoConfig && l.Folder != "" {
		flags = append(flags, "-c", "projects={"+marshalWire(l.Folder)+`={trust_level="trusted"}}`)
	}
	return flags, nil
}

func codexLevel(level int) (sandbox, approval string, err error) {
	switch level {
	case 1:
		return "read-only", "never", nil
	case 2:
		return "workspace-write", "on-request", nil
	case 3:
		return "danger-full-access", "never", nil
	default:
		return "", "", fmt.Errorf("codex: invalid permission level %d", level)
	}
}

func codexThreadConfig(l Launch) map[string]any {
	cfg := map[string]any{}
	if l.Effort != "" {
		cfg["model_reasoning_effort"] = l.Effort
	}
	if l.Level == 2 {
		cfg["sandbox_workspace_write"] = map[string]bool{
			"exclude_slash_tmp":      true,
			"exclude_tmpdir_env_var": true,
		}
	}
	if !l.RepoConfig {
		cfg["project_doc_max_bytes"] = 0
	}
	return cfg
}

// codexProcess drives one running codex app-server child.
// wmu guards stdin and closed; mu guards protocol, turn, approval, user-input
// and file-change state. The two locks are never nested.
type codexProcess struct {
	launch    Launch
	sandbox   string
	approval  string
	startedNs int64

	wmu    sync.Mutex
	stdin  *os.File
	closed bool

	// events is written only by readLoop and read only by the caller of Start.
	events chan Event
	// ready is closed once by finishReady; Turn is its single waiter per turn.
	ready     chan struct{}
	readyOnce sync.Once
	// lastErr holds the latest active-turn error notification message, read and reset only by readLoop.
	lastErr string

	mu               sync.Mutex
	threadID         string
	startErr         error
	nextID           int64
	turnReqID        int64
	turnActive       bool
	turnID           string
	windowResets     *int64
	interruptPending bool
	asks             map[string]json.RawMessage
	inputs           map[string]json.RawMessage
	files            map[string]codexFileItem
	steers           map[int64]chan error
}

func (p *codexProcess) Events() <-chan Event { return p.events }

func (p *codexProcess) Close() error {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	return p.stdin.Close()
}

func (p *codexProcess) send(v any) error {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	if p.closed {
		return errCodexClosed
	}
	_, err := p.stdin.WriteString(marshalWire(v) + "\n")
	return err
}

func (p *codexProcess) finishReady(threadID string, err error) bool {
	ran := false
	done := func() {
		ran = true
		p.mu.Lock()
		p.threadID = threadID
		p.startErr = err
		p.mu.Unlock()
		close(p.ready)
	}
	p.readyOnce.Do(done)
	return ran
}

func (p *codexProcess) Turn(text string) error {
	<-p.ready
	id, threadID, err := p.beginTurn()
	if err != nil {
		return err
	}
	req := codexRPCRequest{
		ID:     id,
		Method: "turn/start",
		Params: map[string]any{
			"threadId": threadID,
			"input":    []map[string]string{{"type": "text", "text": text}},
		},
	}
	if err := p.send(req); err != nil {
		p.finishTurn()
		return err
	}
	return nil
}

func (p *codexProcess) beginTurn() (int64, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.threadID == "" {
		return 0, "", p.startErr
	}
	if p.turnActive {
		return 0, "", errors.New("codex: a turn is already running")
	}
	id := p.nextID
	p.nextID++
	p.turnReqID = id
	p.turnActive = true
	p.turnID = ""
	p.interruptPending = false
	clear(p.files)
	return id, p.threadID, nil
}

// finishTurn ends the turn and returns when the latest rate-limit window
// resets, in Unix milliseconds, or 0.
func (p *codexProcess) finishTurn() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resetTurnLocked()
	return p.resetsMS()
}

func (p *codexProcess) resetsMS() int64 {
	if p.windowResets == nil {
		return 0
	}
	return *p.windowResets
}

func (p *codexProcess) resetTurnLocked() {
	p.turnReqID = 0
	p.turnActive = false
	p.turnID = ""
	p.interruptPending = false
	clear(p.asks)
	clear(p.inputs)
	clear(p.files)
	p.failSteersLocked(errCodexNotSteerable)
}

func (p *codexProcess) failSteersLocked(err error) {
	for id, ch := range p.steers {
		ch <- err
		delete(p.steers, id)
	}
}

func (p *codexProcess) resolveSteer(id int64, err error) bool {
	p.mu.Lock()
	ch, ok := p.steers[id]
	delete(p.steers, id)
	p.mu.Unlock()
	if ok {
		ch <- err
	}
	return ok
}

func (p *codexProcess) Steer(text string) error {
	p.mu.Lock()
	if !p.turnActive || p.turnID == "" {
		p.mu.Unlock()
		return errCodexNotSteerable
	}
	id := p.nextID
	p.nextID++
	threadID, turnID := p.threadID, p.turnID
	ch := make(chan error, 1)
	p.steers[id] = ch
	p.mu.Unlock()
	req := codexRPCRequest{
		ID:     id,
		Method: "turn/steer",
		Params: map[string]any{
			"threadId":       threadID,
			"expectedTurnId": turnID,
			"input":          []map[string]string{{"type": "text", "text": text}},
		},
	}
	if err := p.send(req); err != nil {
		p.mu.Lock()
		delete(p.steers, id)
		p.mu.Unlock()
		return err
	}
	return <-ch
}

func (p *codexProcess) Interrupt() error {
	p.mu.Lock()
	if !p.turnActive {
		p.mu.Unlock()
		return errors.New("codex: no turn is running")
	}
	if p.turnID == "" {
		p.interruptPending = true
		p.mu.Unlock()
		return nil
	}
	id := p.nextID
	p.nextID++
	threadID, turnID := p.threadID, p.turnID
	p.mu.Unlock()
	return p.sendInterrupt(id, threadID, turnID)
}

func (p *codexProcess) sendInterrupt(id int64, threadID, turnID string) error {
	return p.send(codexRPCRequest{
		ID:     id,
		Method: "turn/interrupt",
		Params: map[string]string{"threadId": threadID, "turnId": turnID},
	})
}

func takeCodexPending(mu *sync.Mutex, table map[string]json.RawMessage, id string) (json.RawMessage, bool) {
	mu.Lock()
	rawID, ok := table[id]
	delete(table, id)
	mu.Unlock()
	return rawID, ok
}

func (p *codexProcess) recordPending(table map[string]json.RawMessage, rawID json.RawMessage) string {
	askID := fmt.Sprintf("%x:%s", p.startedNs, rawID)
	p.mu.Lock()
	table[askID] = rawID
	p.mu.Unlock()
	return askID
}

func (p *codexProcess) Answer(ask string, allow bool) error {
	rawID, ok := takeCodexPending(&p.mu, p.asks, ask)
	if !ok {
		return fmt.Errorf("codex: unknown approval request %q", ask)
	}
	decision := "decline"
	if allow {
		decision = "accept"
	}
	return p.send(codexRPCResult{ID: rawID, Result: map[string]string{"decision": decision}})
}

func (p *codexProcess) replyUserInput(askID string, answers map[string][]string) error {
	rawID, ok := takeCodexPending(&p.mu, p.inputs, askID)
	if !ok {
		return fmt.Errorf("codex: unknown user input request %q", askID)
	}
	out := make(map[string]codexUserInputAnswer, len(answers))
	for qid, list := range answers {
		out[qid] = codexUserInputAnswer{Answers: list}
	}
	return p.send(codexRPCResult{ID: rawID, Result: map[string]any{"answers": out}})
}

func (p *codexProcess) readLoop(stdout *os.File, wait func() (error, string)) {
	defer close(p.events)
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadBytes('\n')
		p.handleLine(line)
		if err != nil {
			break
		}
	}
	waitErr, stderrText := wait()
	p.finishExit(waitErr, stderrText)
}

func lastNonEmptyLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

func (p *codexProcess) finishExit(waitErr error, stderrText string) {
	p.mu.Lock()
	p.failSteersLocked(errCodexClosed)
	p.mu.Unlock()
	if p.finishReady("", cmp.Or(errFromText(stderrText), errCodexClosed)) {
		p.emitStartupDetail(stderrText)
		return
	}
	detail := cmp.Or(stderrText, p.lastErr)
	if waitErr != nil && detail != "" && p.isTurnActive() {
		p.emitExitDetail(detail)
	}
}

func errFromText(text string) error {
	if text == "" {
		return nil
	}
	return errors.New(text)
}

func (p *codexProcess) emitStartupDetail(detail string) {
	if detail == "" {
		return
	}
	if p.launch.Session != "" && codexSessionMissing(detail) {
		p.events <- Event{Kind: NoSession, Text: detail}
		return
	}
	p.emitExitDetail(detail)
}

func (p *codexProcess) emitExitDetail(detail string) {
	if isCodexAuthText(detail) {
		p.events <- Event{Kind: LoginInvalid, Text: detail}
		return
	}
	p.events <- Event{Kind: Active, Text: detail}
}

func (p *codexProcess) handleLine(line []byte) {
	var msg codexMessage
	if json.Unmarshal(line, &msg) != nil {
		return
	}
	if msg.Method != "" {
		if len(msg.ID) != 0 {
			p.handleRequest(msg)
			return
		}
		p.handleNotification(msg)
		return
	}
	if len(msg.ID) != 0 {
		p.handleResponse(msg)
	}
}

func (p *codexProcess) handleResponse(msg codexMessage) {
	var id int64
	if json.Unmarshal(msg.ID, &id) != nil {
		return
	}
	if msg.Error != nil {
		p.handleResponseError(id, msg.Error.Message)
		return
	}
	switch id {
	case 1:
		p.sendThreadOpen()
	case 2:
		p.onThreadReady(msg.Result)
	default:
		if p.resolveSteer(id, nil) {
			return
		}
		p.onTurnStarted(id, msg.Result)
	}
}

func (p *codexProcess) sendThreadOpen() {
	p.send(map[string]string{"method": "initialized"})
	params := map[string]any{
		"cwd":                   p.launch.Folder,
		"sandbox":               p.sandbox,
		"approvalPolicy":        p.approval,
		"developerInstructions": p.launch.Instructions,
		"config":                codexThreadConfig(p.launch),
	}
	method := "thread/start"
	if p.launch.Model != "" {
		params["model"] = p.launch.Model
	}
	if p.launch.Session != "" {
		method = "thread/resume"
		params["threadId"] = p.launch.Session
	}
	p.send(codexRPCRequest{ID: 2, Method: method, Params: params})
}

func (p *codexProcess) onThreadReady(raw json.RawMessage) {
	var res struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if json.Unmarshal(raw, &res) != nil || res.Thread.ID == "" {
		p.finishReady("", errors.New("codex: missing thread id"))
		return
	}
	p.finishReady(res.Thread.ID, nil)
	p.events <- Event{Kind: Ready, Session: res.Thread.ID}
}

func (p *codexProcess) onTurnStarted(id int64, raw json.RawMessage) {
	var res struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	if json.Unmarshal(raw, &res) != nil || res.Turn.ID == "" {
		return
	}
	reqID, threadID, interrupt := p.recordTurnID(id, res.Turn.ID)
	if interrupt {
		p.sendInterrupt(reqID, threadID, res.Turn.ID)
	}
}

func (p *codexProcess) recordTurnID(id int64, turnID string) (int64, string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id != p.turnReqID {
		return 0, "", false
	}
	p.turnID = turnID
	if !p.interruptPending {
		return 0, "", false
	}
	p.interruptPending = false
	reqID := p.nextID
	p.nextID++
	return reqID, p.threadID, true
}

func (p *codexProcess) handleResponseError(id int64, text string) {
	if id <= 2 {
		p.handleStartupError(id, text)
		return
	}
	if p.resolveSteer(id, errors.New(text)) {
		return
	}
	if p.clearTurnOnError(id) {
		p.events <- Event{Kind: TurnEnded, Status: "failed", Text: text}
	}
}

func (p *codexProcess) handleStartupError(id int64, text string) {
	defer p.Close()
	p.finishReady("", errors.New(text))
	if id == 2 && p.launch.Session != "" && codexSessionMissing(text) {
		p.events <- Event{Kind: NoSession, Text: text}
		return
	}
	if isCodexAuthText(text) {
		p.events <- Event{Kind: LoginInvalid, Text: text}
	}
}

func isCodexAuthText(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "auth") || strings.Contains(lower, "login")
}

func (p *codexProcess) clearTurnOnError(id int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id != p.turnReqID {
		return false
	}
	p.resetTurnLocked()
	return true
}

func (p *codexProcess) isTurnActive() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.turnActive
}

func (p *codexProcess) handleNotification(msg codexMessage) {
	if msg.Method == "turn/completed" {
		p.onTurnCompleted(msg.Params)
		return
	}
	if msg.Method == "error" {
		p.onErrorNotification(msg.Params)
		return
	}
	if p.isTurnActive() {
		p.events <- Event{Kind: Active}
	}
	if msg.Method == "account/rateLimits/updated" {
		p.onRateLimits(msg.Params)
		return
	}
	p.onItemNotification(msg.Method, msg.Params)
}

func (p *codexProcess) onErrorNotification(raw json.RawMessage) {
	text := codexNotificationError(raw)
	if text != "" {
		p.lastErr = text
	}
	if p.isTurnActive() {
		p.events <- Event{Kind: Active, Text: text}
	}
}

func codexNotificationError(raw json.RawMessage) string {
	var note struct {
		Error *codexTurnError `json:"error"`
	}
	if json.Unmarshal(raw, &note) != nil || note.Error == nil {
		return ""
	}
	return strings.TrimSpace(note.Error.Message)
}

func (p *codexProcess) onItemNotification(method string, raw json.RawMessage) {
	var note codexItemParams
	if json.Unmarshal(raw, &note) != nil {
		return
	}
	switch method {
	case "item/started":
		p.onItemStarted(note.Item)
	case "item/completed":
		p.onItemCompleted(note.Item)
	}
}

func (p *codexProcess) onItemStarted(item codexItem) {
	if item.Type != "fileChange" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files[item.ID] = item.codexFileItem
}

func (p *codexProcess) onItemCompleted(item codexItem) {
	p.mu.Lock()
	delete(p.files, item.ID)
	p.mu.Unlock()
	if item.Type == "agentMessage" {
		p.events <- Event{Kind: Said, Words: item.Text}
	}
	for _, act := range codexActions(item) {
		act.OK = item.worked()
		p.events <- Event{Kind: Did, Action: &act}
	}
}

// worked says whether the item ended well; a web search has no status.
func (item codexItem) worked() bool {
	return cmp.Or(item.Status, "completed") == "completed"
}

func codexActions(item codexItem) []Action {
	switch item.Type {
	case "commandExecution":
		return codexCommands(item)
	case "fileChange":
		return codexEdits(item)
	case "mcpToolCall":
		return codexToolCall(item)
	case "webSearch":
		return []Action{{Act: "search", Name: item.Query}}
	}
	return nil
}

// codexCommands is one action for each part of a command that Codex names:
// the files it reads, what it searches for, or else the command itself.
func codexCommands(item codexItem) []Action {
	var acts []Action
	for _, part := range item.CommandActions {
		switch part.Type {
		case "read":
			acts = append(acts, Action{Act: "read", Path: part.Path})
		case "search":
			acts = append(acts, Action{Act: "search", Name: cmp.Or(part.Query, part.Command)})
		default:
			acts = append(acts, Action{Act: "run", Name: part.Command, Out: item.Output})
		}
	}
	return acts
}

func codexToolCall(item codexItem) []Action {
	if item.Server == "solodawn" {
		return nil
	}
	return []Action{{Act: "other", Name: "mcp__" + item.Server + "__" + item.Tool}}
}

func codexEdits(item codexItem) []Action {
	var changes []codexFileChange
	json.Unmarshal(item.RawChanges, &changes)
	acts := make([]Action, 0, len(changes))
	for _, ch := range changes {
		act := Action{Act: "edit", Path: cmp.Or(ch.Kind.MovePath, ch.Path)}
		if item.worked() {
			act.Diff, act.Before = codexDiff(ch, act.Path)
		}
		acts = append(acts, act)
	}
	return acts
}

// codexDiff is the hunks of a change and the text before it. Codex gives the
// whole text of a new or a deleted file in place of a diff. For an update the
// text before is worked out from the file as it is now, because item/started
// does not wait for its reader: the file may have changed by then.
func codexDiff(ch codexFileChange, path string) (diff, before string) {
	switch ch.Kind.Type {
	case "add":
		return signed("+", ch.Diff), ""
	case "delete":
		return signed("-", ch.Diff), ch.Diff
	}
	diff, _, _ = strings.Cut(ch.Diff, "\n\nMoved to: ")
	after, _ := os.ReadFile(path)
	return diff, textBefore(string(after), diff)
}

// textBefore undoes the hunks of diff in after, the text they led to.
func textBefore(after, diff string) string {
	rest := strings.SplitAfter(after, "\n")
	next := 1 // the line number of rest[0]
	var before strings.Builder
	skip := func(n int) string {
		n = min(max(n, 0), len(rest))
		skipped := strings.Join(rest[:n], "")
		rest = rest[n:]
		next += n
		return skipped
	}
	for line := range strings.Lines(diff) {
		switch line[0] {
		case '@':
			before.WriteString(skip(hunkStart(line) - next))
		case '-':
			before.WriteString(line[1:])
		case ' ':
			before.WriteString(skip(1))
		case '+':
			skip(1)
		}
	}
	return before.String() + strings.Join(rest, "")
}

// hunkStart is the first line of a hunk in the new text: 7 in "@@ -4,2 +7,3 @@".
func hunkStart(header string) int {
	_, after, _ := strings.Cut(header, "+")
	var start int
	fmt.Sscanf(after, "%d", &start)
	return start
}

func (p *codexProcess) onRateLimits(raw json.RawMessage) {
	var note struct {
		RateLimits codexRateLimits `json:"rateLimits"`
	}
	if json.Unmarshal(raw, &note) != nil {
		return
	}
	usage, resets, hasWindow, limited := p.updateRateLimits(note.RateLimits)
	if hasWindow {
		p.events <- Event{Kind: Used, Usage: usage}
	}
	if limited {
		p.events <- Event{Kind: RateLimited, Resets: resets}
	}
}

func (p *codexProcess) updateRateLimits(rl codexRateLimits) (Usage, int64, bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	win := selectRateWindow(rl.Primary, rl.Secondary)
	var usage Usage
	if win != nil {
		p.windowResets = codexWindowResetsMs(win.ResetsAt)
		usage = Usage{
			Window:       codexWindowKind(win.WindowDurationMins),
			WindowPct:    new(win.UsedPercent),
			WindowResets: p.windowResets,
		}
	}
	return usage, p.resetsMS(), win != nil, codexRateLimited(rl, win)
}

func codexWindowKind(mins int) string {
	switch mins {
	case 300:
		return "5h"
	case 10080:
		return "week"
	default:
		return ""
	}
}

// selectRateWindow is the fuller window, the first one on a tie.
func selectRateWindow(windows ...*codexLimitWindow) *codexLimitWindow {
	windows = slices.DeleteFunc(windows, func(w *codexLimitWindow) bool { return w == nil })
	if len(windows) == 0 {
		return nil
	}
	return slices.MaxFunc(windows, func(a, b *codexLimitWindow) int { return cmp.Compare(a.UsedPercent, b.UsedPercent) })
}

func codexWindowResetsMs(sec *int64) *int64 {
	if sec == nil {
		return nil
	}
	return new(*sec * 1000)
}

func codexRateLimited(rl codexRateLimits, win *codexLimitWindow) bool {
	if win != nil && win.UsedPercent >= 100 {
		return true
	}
	return rl.RateLimitReachedType != "" || rl.SpendControlReached
}

func (p *codexProcess) onTurnCompleted(raw json.RawMessage) {
	var note codexTurnCompleted
	if json.Unmarshal(raw, &note) != nil {
		return
	}
	p.lastErr = ""
	resets := p.finishTurn()
	var errText string
	if note.Turn.Error != nil {
		errText = note.Turn.Error.Message
		p.emitTurnError(note.Turn.Error.CodexErrorInfo, errText, resets)
	}
	p.events <- Event{Kind: TurnEnded, Status: note.Turn.Status, Text: errText}
}

func (p *codexProcess) emitTurnError(info json.RawMessage, text string, resets int64) {
	switch codexTurnErrorKind(info) {
	case LoginInvalid:
		p.events <- Event{Kind: LoginInvalid, Text: text}
	case RateLimited:
		p.events <- Event{Kind: RateLimited, Resets: resets}
	}
}

func codexTurnErrorKind(info json.RawMessage) EventKind {
	var code string
	json.Unmarshal(info, &code)
	switch {
	case code == "unauthorized" || codexHTTPStatus(info) == 401:
		return LoginInvalid
	case code == "usageLimitExceeded":
		return RateLimited
	}
	return ""
}

func codexHTTPStatus(info json.RawMessage) int {
	var detail map[string]struct {
		Status int `json:"httpStatusCode"`
	}
	if json.Unmarshal(info, &detail) != nil {
		return 0
	}
	for _, v := range detail {
		return v.Status
	}
	return 0
}

func (p *codexProcess) handleRequest(msg codexMessage) {
	switch msg.Method {
	case "item/commandExecution/requestApproval":
		p.onCommandApproval(msg.ID, msg.Params)
	case "item/fileChange/requestApproval":
		p.onFileApproval(msg.ID, msg.Params)
	case "item/tool/requestUserInput":
		p.onUserInputRequest(msg.ID, msg.Params)
	default:
		p.declineRequest(msg.ID)
	}
}

func (p *codexProcess) onCommandApproval(rawID, raw json.RawMessage) {
	var req struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
		Reason  string `json:"reason"`
	}
	if json.Unmarshal(raw, &req) != nil {
		p.declineRequest(rawID)
		return
	}
	input := json.RawMessage(marshalWire(codexCommandInput{Command: req.Command, Cwd: req.Cwd}))
	ask := p.registerAsk(rawID, Ask{
		Tool:     "commandExecution",
		Category: "command",
		Command:  req.Command,
		Why:      req.Reason,
		Input:    input,
	})
	p.events <- Event{Kind: Asked, Ask: ask}
}

func (p *codexProcess) onFileApproval(rawID, raw json.RawMessage) {
	var req struct {
		ItemID string `json:"itemId"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(raw, &req) != nil {
		p.declineRequest(rawID)
		return
	}
	item := p.lookupFileItem(req.ItemID)
	input := item.RawChanges
	if len(input) == 0 {
		input = json.RawMessage("[]")
	}
	var changes []codexFileChange
	json.Unmarshal(input, &changes)
	ask := p.registerAsk(rawID, Ask{
		Tool:     "fileChange",
		Category: "file",
		Command:  formatFileChanges(changes),
		Why:      req.Reason,
		Input:    input,
	})
	p.events <- Event{Kind: Asked, Ask: ask}
}

func (p *codexProcess) onUserInputRequest(rawID, raw json.RawMessage) {
	var req codexUserInputParams
	if json.Unmarshal(raw, &req) != nil || !validCodexQuestions(req.Questions) {
		p.declineRequest(rawID)
		return
	}
	askID := p.recordPending(p.inputs, rawID)
	reply := func(answers map[string][]string) error {
		return p.replyUserInput(askID, answers)
	}
	p.events <- Event{Kind: Asked, Ask: &Ask{
		ID:    askID,
		Tool:  "requestUserInput",
		Input: raw,
		Reply: reply,
	}}
}

func validCodexQuestions(qs []codexUserQuestion) bool {
	if len(qs) == 0 {
		return false
	}
	for _, q := range qs {
		if q.ID == "" || q.Question == "" {
			return false
		}
	}
	return true
}

func (p *codexProcess) lookupFileItem(itemID string) codexFileItem {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.files[itemID]
}

func (p *codexProcess) registerAsk(rawID json.RawMessage, ask Ask) *Ask {
	ask.ID = p.recordPending(p.asks, rawID)
	return &ask
}

func formatFileChanges(changes []codexFileChange) string {
	lines := make([]string, 0, len(changes))
	for _, ch := range changes {
		head := ch.Kind.Type + " " + ch.Path
		if ch.Kind.MovePath != "" {
			head += " -> " + ch.Kind.MovePath
		}
		if ch.Diff != "" {
			head += "\n" + strings.TrimSuffix(ch.Diff, "\n")
		}
		lines = append(lines, head)
	}
	return strings.Join(lines, "\n")
}

func (p *codexProcess) declineRequest(rawID json.RawMessage) {
	p.send(codexRPCErrorReply{
		ID:    rawID,
		Error: codexRPCError{Code: -32601, Message: "unsupported server request"},
	})
}

type codexRateLimits struct {
	Primary              *codexLimitWindow `json:"primary"`
	Secondary            *codexLimitWindow `json:"secondary"`
	SpendControlReached  bool              `json:"spendControlReached"`
	RateLimitReachedType string            `json:"rateLimitReachedType"`
}

type codexLimitWindow struct {
	UsedPercent        float64 `json:"usedPercent"`
	ResetsAt           *int64  `json:"resetsAt"`
	WindowDurationMins int     `json:"windowDurationMins"`
}

type codexRPCRequest struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params"`
}

type codexRPCResult struct {
	ID     json.RawMessage `json:"id"`
	Result any             `json:"result"`
}

type codexRPCErrorReply struct {
	ID    json.RawMessage `json:"id"`
	Error codexRPCError   `json:"error"`
}

type codexRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type codexMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *codexRPCError  `json:"error"`
}

type codexCommandInput struct {
	Command string `json:"command"`
	Cwd     string `json:"cwd"`
}

type codexItemParams struct {
	Item codexItem `json:"item"`
}

type codexFileItem struct {
	Type       string          `json:"type"`
	ID         string          `json:"id"`
	RawChanges json.RawMessage `json:"changes"`
}

type codexItem struct {
	codexFileItem
	Status         string               `json:"status"`
	Text           string               `json:"text"`             // agentMessage
	CommandActions []codexCommandAction `json:"commandActions"`   // commandExecution
	Output         string               `json:"aggregatedOutput"` // commandExecution
	Server         string               `json:"server"`           // mcpToolCall
	Tool           string               `json:"tool"`             // mcpToolCall
	Query          string               `json:"query"`            // webSearch
}

type codexCommandAction struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Path    string `json:"path"`
	Query   string `json:"query"`
}

type codexFileChange struct {
	Path string `json:"path"`
	Kind struct {
		Type     string `json:"type"`
		MovePath string `json:"move_path"`
	} `json:"kind"`
	Diff string `json:"diff"`
}

type codexTurnCompleted struct {
	Turn struct {
		Status string          `json:"status"`
		Error  *codexTurnError `json:"error"`
	} `json:"turn"`
}

type codexTurnError struct {
	Message        string          `json:"message"`
	CodexErrorInfo json.RawMessage `json:"codexErrorInfo"`
}

type codexUserInputParams struct {
	Questions []codexUserQuestion `json:"questions"`
}

type codexUserQuestion struct {
	ID       string                `json:"id"`
	Header   string                `json:"header"`
	Question string                `json:"question"`
	IsSecret bool                  `json:"isSecret"`
	Options  []codexQuestionOption `json:"options"`
}

type codexQuestionOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

type codexUserInputAnswer struct {
	Answers []string `json:"answers"`
}
