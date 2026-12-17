package host

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/host/fakecli"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const testMCPSockEnv = "SOLODAWN_TEST_MCP_SOCK"

// TestMain lets tests start this binary as "solodawn mcp --token <t>" so that
// mcp.CommandTransport and fakecli run the real stdio shim over a Unix socket.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		dial := func() (net.Conn, error) {
			return net.Dial("unix", os.Getenv(testMCPSockEnv))
		}
		os.Exit(RunShim(os.Args[2:], dial, os.Stdin, os.Stdout, os.Stderr))
	}
	// No PATH of a test hides the desktop app, whose DSH would run with the account of its user.
	dshAppCLI = filepath.Join(string(filepath.Separator), "no app", "dsh")
	code := m.Run()
	// Only a run that started a session made runRoot: a helper that re-executes
	// this binary leaves through os.Exit before this line and must make nothing.
	if runRoot != "" {
		os.RemoveAll(runRoot)
	}
	os.Exit(code)
}

// runRoot holds the folders of the sessions the tests start, since nothing
// starts in a folder that is gone. It is made on first use.
var (
	runRoot     string
	runRootOnce sync.Once
)

// runFolder returns the folder name under runRoot, made if it is not there.
func runFolder(name string) string {
	runRootOnce.Do(func() { runRoot, _ = os.MkdirTemp("", "host-test") })
	path := filepath.Join(runRoot, name)
	os.MkdirAll(path, 0o700)
	return path
}

func saveTools(t *testing.T, next map[string]Tool) {
	t.Helper()
	before := maps.Clone(Tools)
	Tools = next
	t.Cleanup(func() { Tools = before })
}

func shortSocketPath(t *testing.T) string {
	t.Helper()
	base := os.TempDir()
	if runtime.GOOS == "darwin" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "sdm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "sock")
}

// startTestSocket listens on a Unix socket, reads the {"mcp":"<token>"} opening
// line on each connection, and hands the stream to h.ServeMCP.
func startTestSocket(t *testing.T, h *Host) string {
	t.Helper()
	path := shortSocketPath(t)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	t.Cleanup(func() {
		cancel()
		ln.Close()
		wg.Wait()
	})
	wg.Add(1)
	go acceptTestMCPConnections(ctx, ln, h, &wg)
	return path
}

func acceptTestMCPConnections(ctx context.Context, ln net.Listener, h *Host, wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		wg.Add(1)
		go serveTestMCPConn(ctx, conn, h, wg)
	}
}

func serveTestMCPConn(ctx context.Context, c net.Conn, h *Host, wg *sync.WaitGroup) {
	defer wg.Done()
	r := bufio.NewReader(c)
	line, err := r.ReadBytes('\n')
	if err != nil {
		c.Close()
		return
	}
	var open shimOpening
	if proto.Decode(line, &open) != nil || open.MCP == "" {
		c.Close()
		return
	}
	h.ServeMCP(ctx, open.MCP, r, c)
}

func connectSDKClient(t *testing.T, sockPath, token string) *mcp.ClientSession {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "mcp", "--token", token)
	cmd.Env = append(os.Environ(), testMCPSockEnv+"="+sockPath)
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func loadGoldenToolLists(t *testing.T) proto.ToolLists {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "proto", "testdata", "tools.json"))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var lists proto.ToolLists
	if err := dec.Decode(&lists); err != nil {
		t.Fatal(err)
	}
	return lists
}

func registerSupersetTools(t *testing.T, lists proto.ToolLists) {
	t.Helper()
	find := func(list proto.ToolList, name string) json.RawMessage {
		i := slices.IndexFunc(list.Tools, func(tl proto.Tool) bool { return tl.Name == name })
		if i < 0 {
			t.Fatalf("missing tool %s", name)
		}
		raw, err := json.Marshal(list.Tools[i].InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	noop := func(context.Context, *Host, Caller, json.RawMessage) (any, error) {
		return map[string]bool{"ok": true}, nil
	}
	saveTools(t, map[string]Tool{
		"post":                {Description: "post a message", Schema: find(lists.Secretary, "post"), Call: noop},
		"ask":                 {Description: "ask an AI", Schema: find(lists.Secretary, "ask"), Call: noop},
		"reply":               {Description: "reply to a call", Schema: find(lists.Secretary, "reply"), Call: noop},
		"read_thread":         {Description: "read a thread", Schema: find(lists.Secretary, "read_thread"), Call: noop},
		"list_members":        {Description: "list members", Schema: nil, Call: noop},
		"list_tasks":          {Description: "list tasks", Schema: find(lists.Secretary, "list_tasks"), Call: noop},
		"note_put":            {Description: "save a note", Schema: find(lists.Secretary, "note_put"), Call: noop},
		"note_list":           {Description: "list notes", Schema: find(lists.Secretary, "note_list"), Call: noop},
		"kb_put":              {Description: "save a kb doc", Schema: find(lists.Secretary, "kb_put"), Call: noop},
		"kb_search":           {Description: "search kb", Schema: find(lists.Secretary, "kb_search"), Call: noop},
		"start_task":          {Description: "start a task", Schema: find(lists.Group, "start_task"), For: func(c Caller) bool { return c.Kind == GroupSession && !c.Secretary }, Call: noop},
		"submit_task":         {Description: "submit task", Schema: find(lists.Task, "submit_task"), For: func(c Caller) bool { return c.Kind == TaskSession }, Call: noop},
		"request_decision":    {Description: "request a decision", Schema: find(lists.Secretary, "request_decision"), Call: noop},
		"net_status":          {Description: "network status", Schema: nil, Call: noop},
		"propose_brief":       {Description: "propose a brief", Schema: find(lists.Secretary, "propose_brief"), For: func(c Caller) bool { return c.Secretary }, Call: noop},
		"set_task":            {Description: "update a task", Schema: find(lists.Secretary, "set_task"), For: func(c Caller) bool { return c.Secretary }, Call: noop},
		"answer_decision":     {Description: "answer a decision", Schema: find(lists.Secretary, "answer_decision"), For: func(c Caller) bool { return c.Secretary }, Call: noop},
		"board_put":           {Description: "put a board entry", Schema: find(lists.Secretary, "board_put"), Call: noop},
		"board_read":          {Description: "read a board section", Schema: find(lists.Secretary, "board_read"), Call: noop},
		"meeting_pass":        {Description: "pass meeting turn", Schema: find(lists.Secretary, "meeting_pass"), For: func(c Caller) bool { return c.Kind == GroupSession }, Call: noop},
		"offer_meeting":       {Description: "offer a meeting", Schema: find(lists.Secretary, "offer_meeting"), For: func(c Caller) bool { return c.Secretary }, Call: noop},
		"add_task":            {Description: "add a task", Schema: find(lists.Secretary, "add_task"), For: func(c Caller) bool { return c.Secretary }, Call: noop},
		"archive_requirement": {Description: "archive a requirement", Schema: find(lists.Secretary, "archive_requirement"), For: func(c Caller) bool { return c.Secretary }, Call: noop},
		"next_item":           {Description: "next external item", Schema: find(lists.External, "next_item"), For: onlyExternal, Call: noop},
		"done":                {Description: "end external run", Schema: find(lists.External, "done"), For: onlyExternal, Call: noop},
		"report_usage":        {Description: "report usage", Schema: find(lists.External, "report_usage"), For: onlyExternal, Call: noop},
	})
}

func TestToolListsMatchGoldenSchemas(t *testing.T) {
	lists := loadGoldenToolLists(t)
	registerSupersetTools(t, lists)

	h, _ := seamHost(t, seamStore(t))
	sock := startTestSocket(t, h)

	cases := []struct {
		name    string
		session Session
		level   int
		want    proto.ToolList
	}{
		{
			name:    "secretary",
			session: Session{SessionKey: SessionKey{Group: "g1", Member: "m1"}, Kind: GroupSession, Folder: "repo", Agent: "claude", Home: "h1", Name: "Secretary", Secretary: true},
			level:   1,
			want:    lists.Secretary,
		},
		{
			name:    "group",
			session: Session{SessionKey: SessionKey{Group: "g1", Member: "m2"}, Kind: GroupSession, Folder: "repo", Agent: "codex", Home: "h1", Name: "Codex"},
			level:   1,
			want:    lists.Group,
		},

		{
			name:    "task_level_1",
			session: Session{SessionKey: SessionKey{Group: "g1", Member: "m3", Task: "t1"}, Kind: TaskSession, Folder: "repo", Agent: "claude", Home: "h1", Name: "Claude"},
			level:   1,
			want:    lists.Task,
		},
		{
			name:    "task_level_3",
			session: Session{SessionKey: SessionKey{Group: "g1", Member: "m3", Task: "t3"}, Kind: TaskSession, Folder: "repo", Agent: "claude", Home: "h1", Name: "Claude"},
			level:   3,
			want:    lists.Task,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := h.Sessions.Create(tc.session); err != nil {
				t.Fatal(err)
			}
			token := h.Sessions.Admit(tc.session.SessionKey, tc.level, false)
			got := decodeListedToolsByName(t, rawToolsListOverSocket(t, sock, token))
			want := slices.Clone(tc.want.Tools)
			slices.SortFunc(want, compareProtoTools)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got  %+v\nwant %+v", got, want)
			}
		})
	}

	t.Run("external", func(t *testing.T) {
		r := newExternalRig(t, false)
		registerSupersetTools(t, lists)
		extSock := startTestSocket(t, r.h)
		got := decodeListedToolsByName(t, rawToolsListOverSocket(t, extSock, testAI1))
		want := slices.Clone(lists.External.Tools)
		slices.SortFunc(want, compareProtoTools)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got  %+v\nwant %+v", got, want)
		}
	})
}

func compareProtoTools(a, b proto.Tool) int {
	return cmp.Compare(a.Name, b.Name)
}

func decodeListedToolsByName(t *testing.T, raw json.RawMessage) []proto.Tool {
	t.Helper()
	var wire struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	got := make([]proto.Tool, 0, len(wire.Tools))
	for _, entry := range wire.Tools {
		if entry.Description == "" {
			t.Fatalf("missing description for %s", entry.Name)
		}
		got = append(got, proto.Tool{
			Name:        entry.Name,
			InputSchema: decodeStrictToolInput(t, entry.Name, entry.InputSchema),
		})
	}
	slices.SortFunc(got, compareProtoTools)
	return got
}

func decodeStrictToolInput(t *testing.T, name string, raw json.RawMessage) proto.ToolInput {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var in proto.ToolInput
	if err := dec.Decode(&in); err != nil {
		t.Fatalf("strict decode %s inputSchema: %v\n%s", name, err, raw)
	}
	return in
}

func rawToolsListOverSocket(t *testing.T, sockPath, token string) json.RawMessage {
	t.Helper()
	conn, err := net.Dial("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := writeOpeningLine(conn, token); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(conn)
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	readJSONRPCResult(t, dec, "initialize")
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	return readJSONRPCResult(t, dec, "tools/list")
}

func readJSONRPCResult(t *testing.T, dec *json.Decoder, label string) json.RawMessage {
	t.Helper()
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  any             `json:"error"`
	}
	if err := dec.Decode(&resp); err != nil || resp.Error != nil {
		t.Fatalf("%s: %v (%v)", label, err, resp.Error)
	}
	return resp.Result
}

func TestToolCallsTrackLiveCallerCountAndErrors(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	secKey := SessionKey{Group: "g1", Member: "m1"}
	err := h.Sessions.Create(Session{
		SessionKey: secKey,
		Kind:       GroupSession,
		Folder:     "repo",
		Agent:      "claude",
		Home:       "h1",
		Name:       "Secretary",
		Secretary:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Sessions.Move(secKey, Dormant, Working); err != nil {
		t.Fatal(err)
	}
	h.Sessions.SetTurn(secKey, Turn{Kind: ItemsTurn, Thread: "t1", Depth: 1})

	// arrived is read by verifyConcurrentCallerCount; release is closed there.
	arrived := make(chan struct{}, 2)
	release := make(chan struct{})
	registerCallTestTools(t, h, arrived, release)

	sock := startTestSocket(t, h)
	token := h.Sessions.Admit(secKey, 1, false)
	cs := connectSDKClient(t, sock, token)

	verifyLiveCallerAndArgs(t, h, cs, secKey)
	verifyConcurrentCallerCount(t, h, cs, secKey, arrived, release)
	verifyToolErrorsAndRevocation(t, h, cs, secKey, token)
}

func registerCallTestTools(t *testing.T, h *Host, arrived chan<- struct{}, release <-chan struct{}) {
	t.Helper()
	saveTools(t, map[string]Tool{
		"inspect": {
			Description: "inspect caller and args",
			Schema:      json.RawMessage(`{"type":"object","properties":{"n":{"type":"integer","minimum":1},"raw":{"type":"string"}},"additionalProperties":false}`),
			Call: func(_ context.Context, gotH *Host, c Caller, args json.RawMessage) (any, error) {
				return map[string]any{
					"same_host": gotH == h,
					"turn_n":    c.Turn.N,
					"turn_kind": c.Turn.Kind,
					"thread":    c.Turn.Thread,
					"depth":     c.Turn.Depth,
					"calls":     gotH.Sessions.Calls(c.SessionKey),
					"args":      string(args),
					"html":      "<tag>&",
				}, nil
			},
		},
		"barrier": {
			Call: func(context.Context, *Host, Caller, json.RawMessage) (any, error) {
				arrived <- struct{}{}
				<-release
				return map[string]bool{"ok": true}, nil
			},
		},
		"sec_only": {
			For: func(c Caller) bool { return c.Secretary },
			Call: func(context.Context, *Host, Caller, json.RawMessage) (any, error) {
				return map[string]bool{"ok": true}, nil
			},
		},
		"domain_err": {
			Call: func(context.Context, *Host, Caller, json.RawMessage) (any, error) {
				return nil, fmt.Errorf("outer: %w", &Error{Code: "secret", Message: "this looks like a secret"})
			},
		},
		"unexpected_err": {
			Call: func(context.Context, *Host, Caller, json.RawMessage) (any, error) {
				return nil, errors.New("sensitive sqlite path /private/db")
			},
		},
	})
}

func verifyLiveCallerAndArgs(t *testing.T, h *Host, cs *mcp.ClientSession, secKey SessionKey) {
	t.Helper()
	ctx := t.Context()
	if _, unlistedErr := cs.CallTool(ctx, &mcp.CallToolParams{Name: "unlisted_tool"}); unlistedErr == nil {
		t.Fatal("unlisted_tool unexpectedly succeeded")
	}

	text1 := callToolText(t, cs, &mcp.CallToolParams{
		Name:      "inspect",
		Arguments: json.RawMessage(`{"n":1500000,"raw":"<a>&<b>"}`),
	})
	assertInspectInitial(t, h, secKey, text1)

	h.Sessions.SetTurn(secKey, Turn{Kind: HandbackTurn, Thread: "t2", Depth: 0})
	text2 := callToolText(t, cs, &mcp.CallToolParams{Name: "inspect"})
	if !strings.Contains(text2, `"turn_n":2`) || !strings.Contains(text2, `"turn_kind":"handback"`) || !strings.Contains(text2, `"thread":"t2"`) {
		t.Fatalf("live turn was not observed: %s", text2)
	}
}

func assertInspectInitial(t *testing.T, h *Host, secKey SessionKey, text string) {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"same_host": true,
		"turn_n":    1.0,
		"turn_kind": string(ItemsTurn),
		"thread":    "t1",
		"depth":     1.0,
		"calls":     1.0,
		"args":      `{"n":1500000,"raw":"<a>&<b>"}`,
		"html":      "<tag>&",
	}
	if !strings.Contains(text, `"html":"<tag>&"`) || !reflect.DeepEqual(out, want) {
		t.Fatalf("unexpected inspect output: %s", text)
	}
	if h.Sessions.Calls(secKey) != 0 {
		t.Fatalf("calls after return = %d", h.Sessions.Calls(secKey))
	}
}

func callToolText(t *testing.T, cs *mcp.ClientSession, params *mcp.CallToolParams) string {
	t.Helper()
	res, err := cs.CallTool(t.Context(), params)
	if err != nil || res.IsError {
		t.Fatalf("%s failed: %v, %+v", params.Name, err, res)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

func verifyConcurrentCallerCount(t *testing.T, h *Host, cs *mcp.ClientSession, secKey SessionKey, arrived <-chan struct{}, release chan struct{}) {
	t.Helper()
	var wg sync.WaitGroup
	defer wg.Wait()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, callErr := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "barrier"})
			if callErr != nil || r.IsError {
				t.Errorf("barrier: %v, %+v", callErr, r)
			}
		}()
	}
	<-arrived
	<-arrived
	if got := h.Sessions.Calls(secKey); got != 2 {
		t.Fatalf("concurrent calls = %d, want 2", got)
	}
	unblock()
	wg.Wait()
	if got := h.Sessions.Calls(secKey); got != 0 {
		t.Fatalf("calls after barrier = %d, want 0", got)
	}
}

func verifyToolErrorsAndRevocation(t *testing.T, h *Host, cs *mcp.ClientSession, secKey SessionKey, token string) {
	t.Helper()
	badArg := callToolErrorText(t, cs, &mcp.CallToolParams{
		Name:      "inspect",
		Arguments: map[string]any{"unknown_field": 1},
	})
	if !strings.HasPrefix(badArg, "bad_request: ") {
		t.Fatalf("expected bad_request tool error, got %q", badArg)
	}

	assertExactToolError(t, cs, "domain_err", "secret: this looks like a secret")
	assertExactToolError(t, cs, "unexpected_err", "internal: "+internalToolMessage)

	clearSecretary := func(s *Session) { s.Secretary = false }
	if err := h.Sessions.Update(secKey, clearSecretary); err != nil {
		t.Fatal(err)
	}
	assertExactToolError(t, cs, "sec_only", "forbidden: tool is not available in this session")

	h.Sessions.Forget(token)
	assertExactToolError(t, cs, "inspect", "forbidden: unknown session token")
}

func callToolErrorText(t *testing.T, cs *mcp.ClientSession, params *mcp.CallToolParams) string {
	t.Helper()
	res, err := cs.CallTool(t.Context(), params)
	if err != nil || !res.IsError {
		t.Fatalf("%s expected tool error, got %v / %+v", params.Name, err, res)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

func assertExactToolError(t *testing.T, cs *mcp.ClientSession, name, want string) {
	t.Helper()
	if got := callToolErrorText(t, cs, &mcp.CallToolParams{Name: name}); got != want {
		t.Fatalf("%s = %q, want %q", name, got, want)
	}
}

func TestOmittedArgumentsDeliverEmptyObjectAndContextCancelsServer(t *testing.T) {
	var seenArgs string
	saveTools(t, map[string]Tool{
		"no_args": {
			Call: func(context.Context, *Host, Caller, json.RawMessage) (any, error) {
				return map[string]bool{"ok": true}, nil
			},
		},
		"capture": {
			Call: func(_ context.Context, _ *Host, _ Caller, args json.RawMessage) (any, error) {
				seenArgs = string(args)
				return map[string]bool{"ok": true}, nil
			},
		},
	})
	h, _ := seamHost(t, seamStore(t))
	seamIn(t, h.Sessions, seamTask, Working)
	token := h.Sessions.Admit(seamTask, 2, false)

	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	ctx, cancel := context.WithCancel(t.Context())
	// errCh is read once below after cancel closes the server.
	errCh := make(chan error, 1)
	go func() {
		errCh <- h.ServeMCP(ctx, token, bufio.NewReader(serverConn), serverConn)
	}()

	clientConn.SetDeadline(time.Now().Add(5 * time.Second))
	dec := json.NewDecoder(clientConn)
	verifyDiscoverProbe(t, clientConn, dec)
	verifyInitializeAndOmittedArgs(t, clientConn, dec, &seenArgs)

	cancel()
	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("ServeMCP after cancel = %v, want context.Canceled", err)
	}
}

func verifyDiscoverProbe(t *testing.T, conn net.Conn, dec *json.Decoder) {
	t.Helper()
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","id":"probe-1","method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`)
	var probe struct {
		ID    string `json:"id"`
		Error *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if err := dec.Decode(&probe); err != nil || probe.ID != "probe-1" || probe.Error == nil || probe.Error.Code != -32601 {
		t.Fatalf("probe reply = %+v (%v)", probe, err)
	}
}

func verifyInitializeAndOmittedArgs(t *testing.T, conn net.Conn, dec *json.Decoder, seenArgs *string) {
	t.Helper()
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"codex","version":"1"}}}`)
	var initReply map[string]any
	if err := dec.Decode(&initReply); err != nil || initReply["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatalf("initialize = %v (%v)", initReply, err)
	}
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	verifyOmittedArgsCall(t, conn, dec, seenArgs)
}

func verifyOmittedArgsCall(t *testing.T, conn net.Conn, dec *json.Decoder, seenArgs *string) {
	t.Helper()
	fmt.Fprintln(conn, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"capture"}}`)
	var callReply struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError *bool `json:"isError"`
		} `json:"result"`
	}
	if err := dec.Decode(&callReply); err != nil || callReply.Result.IsError == nil || *callReply.Result.IsError || *seenArgs != "{}" {
		t.Fatalf("call without arguments = %+v, seenArgs = %q, err = %v", callReply, *seenArgs, err)
	}
}

type closeCounter struct {
	io.Reader
	io.Writer
	closes int
}

func (c *closeCounter) Close() error {
	c.closes++
	return nil
}

func TestRefusedTokenClosesOutputOnly(t *testing.T) {
	h, _ := seamHost(t, seamStore(t))
	shared := &closeCounter{Reader: strings.NewReader(""), Writer: io.Discard}
	err := h.ServeMCP(t.Context(), "unknown", shared, shared)
	seamCode(t, err, "forbidden")
	if shared.closes != 1 {
		t.Fatalf("shared stream closed %d times, want 1", shared.closes)
	}

	inCounter := &closeCounter{Reader: strings.NewReader("")}
	outCounter := &closeCounter{Writer: io.Discard}
	err = h.ServeMCP(t.Context(), "unknown", inCounter, outCounter)
	seamCode(t, err, "forbidden")
	if inCounter.closes != 0 || outCounter.closes != 1 {
		t.Fatalf("distinct streams closed %d and %d times, want 0 and 1", inCounter.closes, outCounter.closes)
	}
}

func TestFakeCLIClaudeAndCodexFlowsAgainstRealShimAndMCPServer(t *testing.T) {
	const denyText = `{"behavior": "deny", "message": "No decision yet. The request is still open. Stop this action and end your turn; you will be told when it is decided."}`
	calls := 0
	var whoamiTurns []int64
	saveTools(t, map[string]Tool{
		"approve": {
			Description: "permission prompt tool",
			Schema:      json.RawMessage(`{"type":"object","properties":{"tool_name":{"type":"string"},"input":{"type":"object"},"tool_use_id":{"type":"string"}},"required":["tool_name","input","tool_use_id"],"additionalProperties":false}`),
			Call: func(_ context.Context, _ *Host, c Caller, _ json.RawMessage) (any, error) {
				if c.SessionKey != seamTask || c.Level != 2 {
					return nil, &Error{Code: "forbidden", Message: "wrong caller"}
				}
				calls++
				if calls == 1 {
					return json.RawMessage(denyText), nil
				}
				return json.RawMessage(`{"behavior": "allow"}`), nil
			},
		},
		"whoami": {
			Description: "echo scripted resumed token after verifying caller",
			Call: func(_ context.Context, _ *Host, c Caller, _ json.RawMessage) (any, error) {
				if c.SessionKey != seamTask || c.Level != 2 {
					return nil, &Error{Code: "forbidden", Message: "wrong caller"}
				}
				whoamiTurns = append(whoamiTurns, c.Turn.N)
				return json.RawMessage(`{"token": "tok-resumed"}`), nil
			},
		},
	})

	h, _ := seamHost(t, seamStore(t))
	seamIn(t, h.Sessions, seamTask, Working)
	sock := startTestSocket(t, h)
	t.Setenv(testMCPSockEnv, sock)
	logPath := filepath.Join(t.TempDir(), "fakecli.log")
	t.Setenv("SOLODAWN_FAKECLI_LOG", logPath)

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	tokClaude1 := h.Sessions.Admit(seamTask, 2, false)
	cfgPath := writeTestClaudeMCPConfig(t, exe, tokClaude1)
	const claudeSession = "797fa93e-af8a-4768-b847-42582d5583a0"
	t.Setenv("SOLODAWN_FAKE_CLAUDE_SCRIPT", filepath.Join("fakecli", "testdata", "claude-approval.json"))
	runFakeClaude(t, []string{"-p", "--session-id", claudeSession, "--mcp-config", cfgPath},
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"try"}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"Approved."}]}}`)
	h.Sessions.Forget(tokClaude1)

	h.Sessions.SetTurn(seamTask, Turn{Kind: ItemsTurn})
	tokClaude2 := h.Sessions.Admit(seamTask, 2, false)
	cfgPath2 := writeTestClaudeMCPConfig(t, exe, tokClaude2)
	t.Setenv("SOLODAWN_FAKE_CLAUDE_SCRIPT", filepath.Join("fakecli", "testdata", "claude-resume.json"))
	runFakeClaude(t, []string{"-p", "--resume", claudeSession, "--mcp-config", cfgPath2},
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"whoami"}]}}`)
	h.Sessions.Forget(tokClaude2)

	h.Sessions.SetTurn(seamTask, Turn{Kind: ItemsTurn})
	tokCodex := h.Sessions.Admit(seamTask, 2, false)
	t.Setenv("SOLODAWN_FAKE_CODEX_SCRIPT", filepath.Join("fakecli", "testdata", "codex-resume.json"))
	runFakeCodexResume(t, exe, tokCodex)
	h.Sessions.Forget(tokCodex)

	if calls != 2 || !slices.Equal(whoamiTurns, []int64{1, 2}) {
		t.Fatalf("calls = %d, whoamiTurns = %v", calls, whoamiTurns)
	}
}

func writeTestClaudeMCPConfig(t *testing.T, exe, token string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mcp.json")
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"solodawn": map[string]any{
				"command": exe,
				"args":    []string{"mcp", "--token", token},
			},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runFakeClaude(t *testing.T, args []string, turns ...string) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var stderr bytes.Buffer
	// codeCh is read once at the end of runFakeClaude.
	codeCh := make(chan int, 1)
	go func() {
		code := fakecli.Run("claude", "test", args, inR, outW, &stderr)
		outW.Close()
		codeCh <- code
	}()
	dec := json.NewDecoder(outR)
	for _, turn := range turns {
		if _, err := fmt.Fprintln(inW, turn); err != nil {
			t.Fatal(err)
		}
		readUntilClaudeResult(t, dec, &stderr)
	}
	inW.Close()
	io.Copy(io.Discard, outR)
	if code := <-codeCh; code != 0 || stderr.Len() != 0 {
		t.Fatalf("fake claude exit %d, stderr %q", code, stderr.String())
	}
}

func readUntilClaudeResult(t *testing.T, dec *json.Decoder, stderr *bytes.Buffer) {
	t.Helper()
	for {
		var msg map[string]any
		if err := dec.Decode(&msg); err != nil {
			t.Fatalf("claude decode: %v (stderr: %s)", err, stderr.String())
		}
		if msg["type"] == "result" {
			return
		}
	}
}

func runFakeCodexResume(t *testing.T, exe, token string) {
	t.Helper()
	const thread = "01a1f63f-701c-78c1-bbf3-f1ac61c56b59"
	cmdJSON, _ := json.Marshal(exe)
	argsJSON, _ := json.Marshal([]string{"mcp", "--token", token})
	args := []string{
		"app-server",
		"-c", "mcp_servers.solodawn.command=" + string(cmdJSON),
		"-c", "mcp_servers.solodawn.args=" + string(argsJSON),
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var stderr bytes.Buffer
	// codeCh is read once at the end of runFakeCodexResume.
	codeCh := make(chan int, 1)
	go func() {
		code := fakecli.Run("codex", "test", args, inR, outW, &stderr)
		outW.Close()
		codeCh <- code
	}()
	dec := json.NewDecoder(outR)
	readUntil := func(match func(map[string]any) bool) {
		for {
			var msg map[string]any
			if err := dec.Decode(&msg); err != nil {
				t.Fatalf("codex decode: %v (stderr: %s)", err, stderr.String())
			}
			if match(msg) {
				return
			}
		}
	}
	fmt.Fprintln(inW, `{"method":"initialize","id":1,"params":{"clientInfo":{"name":"test","version":"0"}}}`)
	readUntil(func(m map[string]any) bool { return m["id"] == 1.0 })
	readUntil(func(m map[string]any) bool { return m["method"] == "remoteControl/status/changed" })
	fmt.Fprintln(inW, `{"method":"initialized"}`)
	fmt.Fprintf(inW, "{\"method\":\"thread/resume\",\"id\":2,\"params\":{\"threadId\":%q}}\n", thread)
	readUntil(func(m map[string]any) bool { return m["id"] == 2.0 })
	readUntil(func(m map[string]any) bool { return m["method"] == "thread/tokenUsage/updated" })
	fmt.Fprintf(inW, "{\"method\":\"turn/start\",\"id\":3,\"params\":{\"threadId\":%q,\"input\":[{\"type\":\"text\",\"text\":\"check\"}]}}\n", thread)
	readUntil(func(m map[string]any) bool { return m["method"] == "turn/completed" })
	inW.Close()
	io.Copy(io.Discard, outR)
	if code := <-codeCh; code != 0 || stderr.Len() != 0 {
		t.Fatalf("fake codex exit %d, stderr %q", code, stderr.String())
	}
}

type brokenWriteConn struct {
	net.Conn
	err    error
	closed bool
}

func (b *brokenWriteConn) Write([]byte) (int, error) { return 0, b.err }
func (b *brokenWriteConn) Close() error {
	b.closed = true
	return nil
}

type failWriter struct{ err error }

func (f failWriter) Write([]byte) (int, error) { return 0, f.err }

type halfCloseConn struct {
	net.Conn
	w *io.PipeWriter
}

func (h *halfCloseConn) Write(p []byte) (int, error) { return h.w.Write(p) }
func (h *halfCloseConn) CloseWrite() error           { return h.w.Close() }
func (h *halfCloseConn) Close() error {
	h.w.Close()
	return h.Conn.Close()
}

func TestRunShimArgumentsErrorsAndHalfClose(t *testing.T) {
	verifyShimUsageErrors(t)
	verifyShimIOFailures(t)
	verifyShimHalfClose(t)
	verifyShimPipeFallback(t)
}

func verifyShimUsageErrors(t *testing.T) {
	t.Helper()
	neverDial := func() (net.Conn, error) {
		t.Fatal("dial called on invalid arguments")
		return nil, nil
	}
	for _, badArgs := range [][]string{
		nil,
		{},
		{"--token", ""},
		{"--token"},
		{"--unknown"},
		{"--token", "tok", "extra"},
		{"--token", "tok", "--member", "m1"},
	} {
		var out, errBuf bytes.Buffer
		code := RunShim(badArgs, neverDial, strings.NewReader(""), &out, &errBuf)
		if code != 2 || out.Len() != 0 || errBuf.String() != shimUsage+"\n" {
			t.Fatalf("args %q: code %d, out %q, err %q", badArgs, code, out.String(), errBuf.String())
		}
	}
}

func verifyShimIOFailures(t *testing.T) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := RunShim([]string{"--token", "t1"}, func() (net.Conn, error) {
		return nil, errors.New("dial failed\r\nsecond line\nthird")
	}, strings.NewReader(""), &out, &errBuf)
	if code != 1 || errBuf.String() != "dial failed  second line third\n" {
		t.Fatalf("dial failure: code %d, err %q", code, errBuf.String())
	}

	bc := &brokenWriteConn{err: errors.New("broken opening write")}
	errBuf.Reset()
	code = RunShim([]string{"--token", "t1"}, func() (net.Conn, error) { return bc, nil }, strings.NewReader(""), &out, &errBuf)
	if code != 1 || !bc.closed || errBuf.String() != "broken opening write\n" {
		t.Fatalf("write failure: code %d, closed %v, err %q", code, bc.closed, errBuf.String())
	}
	verifyShimStdoutFailure(t)
}

func verifyShimStdoutFailure(t *testing.T) {
	t.Helper()
	c1, c2 := net.Pipe()
	go func() {
		bufio.NewReader(c2).ReadBytes('\n')
		c2.Write([]byte("reply\n"))
		c2.Close()
	}()
	var errBuf bytes.Buffer
	inR, inW := io.Pipe()
	defer inW.Close()
	code := RunShim([]string{"--token", "t1"}, func() (net.Conn, error) { return c1, nil }, inR, failWriter{err: errors.New("stdout broken")}, &errBuf)
	if code != 1 || errBuf.String() != "stdout broken\n" {
		t.Fatalf("stdout failure: code %d, err %q", code, errBuf.String())
	}
}

func verifyShimHalfClose(t *testing.T) {
	t.Helper()
	c1, c2 := net.Pipe()
	inR, inW := io.Pipe()
	// serverOpening is read once after RunShim returns.
	serverOpening := make(chan string, 1)
	go func() {
		defer c2.Close()
		r := bufio.NewReader(inR)
		first, _ := r.ReadString('\n')
		serverOpening <- first
		body, _ := io.ReadAll(r)
		c2.Write([]byte("echo:" + string(body)))
	}()

	var out, errBuf bytes.Buffer
	conn := &halfCloseConn{Conn: c1, w: inW}
	code := RunShim([]string{"--token", "tok<&>"}, func() (net.Conn, error) {
		return conn, nil
	}, strings.NewReader("ping\n"), &out, &errBuf)
	if code != 0 || errBuf.Len() != 0 || out.String() != "echo:ping\n" {
		t.Fatalf("half-close shim: code %d, out %q, err %q", code, out.String(), errBuf.String())
	}
	if gotOpen := <-serverOpening; gotOpen != "{\"mcp\":\"tok<&>\"}\n" {
		t.Fatalf("opening line = %q", gotOpen)
	}
}

func verifyShimPipeFallback(t *testing.T) {
	t.Helper()
	p1, p2 := net.Pipe()
	go func() {
		io.Copy(io.Discard, p2)
		p2.Close()
	}()
	var out, errBuf bytes.Buffer
	code := RunShim([]string{"--token", "pipe-tok"}, func() (net.Conn, error) { return p1, nil }, strings.NewReader("bye\n"), &out, &errBuf)
	if code != 0 || errBuf.Len() != 0 {
		t.Fatalf("pipe fallback: code %d, err %q", code, errBuf.String())
	}
}

// Removing an external AI ends its open MCP connections; an item does not.
func TestRemovalClosesExternalMCP(t *testing.T) {
	r := newExternalRig(t, false)
	client, server := net.Pipe()
	defer client.Close()
	served := make(chan error, 1) // single reader: this test
	go func() { served <- r.h.ServeMCP(t.Context(), testAI1, bufio.NewReader(server), server) }()
	client.SetDeadline(time.Now().Add(5 * time.Second))
	dec := json.NewDecoder(client)
	verifyDiscoverProbe(t, client, dec)
	r.pushExternalItem(proto.Item{Item: 5, Why: "mention", Msg: testMsg1})
	verifyDiscoverProbe(t, client, dec)
	leaveGoneMember(r.h, testGroup1, testAI1)
	if err := dec.Decode(new(any)); err != io.EOF {
		t.Fatalf("the stream of a removed member = %v, want io.EOF", err)
	}
	if err := <-served; !errors.Is(err, context.Canceled) {
		t.Fatalf("ServeMCP after removal = %v, want context.Canceled", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	r.h.untilRemoved(ctx, stop, aiGroupKey{group: testGroup1, member: testAI1})
	if ctx.Err() == nil {
		t.Fatal("a member that is gone already keeps its connection")
	}
}
