package node

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/peer"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/rendezvous"
	"github.com/huanchong-99/SoloDawn/internal/store"
	"github.com/pion/turn/v5"
	"github.com/pion/webrtc/v4"
)

func TestBrowserCommandsAndLogRotation(t *testing.T) {
	checkBrowserCommands(t)
	checkLogErrors(t)
	checkLogRotation(t)
}

func checkBrowserCommands(t *testing.T) {
	t.Helper()
	for _, tc := range []struct {
		goos, exe string
		argc      int
	}{
		{"darwin", "open", 1},
		{"windows", "rundll32", 2},
		{"linux", "xdg-open", 1},
	} {
		exe, args := browserCommand(tc.goos, "http://localhost:1/")
		if exe != tc.exe || len(args) != tc.argc {
			t.Fatalf("%s browserCommand = %q %v", tc.goos, exe, args)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if err := openBrowserURL("http://localhost:1/"); err == nil {
		t.Fatal("expected openBrowserURL error with empty PATH")
	}
}

func checkLogErrors(t *testing.T) {
	t.Helper()
	badRoot := t.TempDir()
	mustNoErr(t, os.WriteFile(filepath.Join(badRoot, "logs"), []byte("x"), 0o600))
	if _, err := openLog(badRoot, 10); err == nil {
		t.Fatal("expected openLog error when logs is a file")
	}
	badFileRoot := t.TempDir()
	mustNoErr(t, os.MkdirAll(filepath.Join(badFileRoot, "logs", "node.log"), 0o700))
	if _, err := openLog(badFileRoot, 10); err == nil {
		t.Fatal("expected openLog error when node.log is a directory")
	}
}

func checkLogRotation(t *testing.T) {
	t.Helper()
	bigDir := t.TempDir()
	bigLog, err := openLog(bigDir, 10)
	mustNoErr(t, err)
	_, err = bigLog.Write([]byte("0123456789ab"))
	mustNoErr(t, err)
	if _, err := os.Stat(filepath.Join(bigDir, "logs", "node.log.1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected rotation on empty file: %v", err)
	}
	mustNoErr(t, bigLog.Close())

	exact, err := openLog(t.TempDir(), 10)
	mustNoErr(t, err)
	_, err = exact.Write([]byte("01234"))
	mustNoErr(t, err)
	_, err = exact.Write([]byte("56789"))
	mustNoErr(t, err)
	checkImage(t, exact.path, "0123456789")
	if _, err := os.Stat(exact.path + ".1"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rotation at exactly the limit: %v", err)
	}
	mustNoErr(t, exact.Close())

	lf, err := openLog(t.TempDir(), 10)
	mustNoErr(t, err)
	_, err = lf.Write([]byte("0123456789"))
	mustNoErr(t, err)
	_, err = lf.Write([]byte("next"))
	mustNoErr(t, err)
	checkImage(t, lf.path+".1", "0123456789")
	checkImage(t, lf.path, "next")
	_, err = lf.Write([]byte("0123456"))
	mustNoErr(t, err)
	checkImage(t, lf.path+".1", "next")
	checkImage(t, lf.path, "0123456")

	checkLogRotateFailure(t, lf)
}

func checkLogRotateFailure(t *testing.T, lf *logFile) {
	t.Helper()
	mustNoErr(t, os.Remove(lf.path+".1"))
	mustNoErr(t, os.MkdirAll(filepath.Join(lf.path+".1", "sub"), 0o700))
	if _, err := lf.Write([]byte("overflow..")); err == nil {
		t.Fatal("expected rotate error when .1 is a non-empty directory")
	}
	mustNoErr(t, lf.Close())
}

func TestNodeAddrs(t *testing.T) {
	savedIfaces := ifaceAddrs
	t.Cleanup(func() { ifaceAddrs = savedIfaces })

	ifaceAddrs = func() ([]net.Addr, error) { return nil, errors.New("no ifaces") }
	empty := nodeAddrs(47800, nil)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty nodeAddrs = %#v, want non-nil []string{}", empty)
	}
	ifaceAddrs = sampleIfaceAddrs(t)
	got := nodeAddrs(47800, []string{"wss://rv.example/rv"})
	want := []string{
		"ws://192.0.2.10:47800/rv",
		"ws://[2001:db8::1]:47800/rv",
		"wss://rv.example/rv",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("nodeAddrs = %v, want %v", got, want)
	}
}

func sampleIfaceAddrs(t *testing.T) func() ([]net.Addr, error) {
	t.Helper()
	cidrs := []string{
		"127.0.0.1/8", "::1/128", "169.254.10.20/16", "fe80::1/64",
		"0.0.0.0/0", "192.0.2.10/24", "192.0.2.10/24", "2001:db8::1/64",
	}
	list := []net.Addr{
		&net.TCPAddr{IP: net.IPv4(192, 0, 2, 99), Port: 80},
		&net.IPNet{IP: net.IP{1, 2}},
	}
	for _, s := range cidrs {
		ip, ipnet, err := net.ParseCIDR(s)
		mustNoErr(t, err)
		ipnet.IP = ip
		list = append(list, ipnet)
	}
	return func() ([]net.Addr, error) { return list, nil }
}

func TestOpenNodeStartupErrors(t *testing.T) {
	t.Run("stepLog and stepIdentity errors", checkIdentityAndLogStartupErrors)
	t.Run("stepServices errors", checkServicesStartupErrors)
	t.Run("stepNetwork and stepStartup errors", checkNetworkAndStartupErrors)
}

func checkIdentityAndLogStartupErrors(t *testing.T) {
	dir := socketRoot(t)
	mustNoErr(t, os.WriteFile(filepath.Join(dir, "logs"), []byte("x"), 0o600))
	if err := runNodeOut(t.Context(), dir, nil, io.Discard); err == nil {
		t.Fatal("expected stepLog error")
	}

	savedExe := executablePath
	t.Cleanup(func() { executablePath = savedExe })
	executablePath = func() (string, error) { return "", io.ErrUnexpectedEOF }
	if _, err := openNode(t.Context(), socketRoot(t)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("got %v", err)
	}
	executablePath = savedExe

	badKeyDir := socketRoot(t)
	mustNoErr(t, os.WriteFile(filepath.Join(badKeyDir, "device.key"), []byte("short"), 0o600))
	if _, err := openNode(t.Context(), badKeyDir); err == nil {
		t.Fatal("expected LoadKey error")
	}

	badDBDir := socketRoot(t)
	mustNoErr(t, os.MkdirAll(filepath.Join(badDBDir, "node.db"), 0o700))
	if _, err := openNode(t.Context(), badDBDir); err == nil {
		t.Fatal("expected store.Open error")
	}
}

func checkServicesStartupErrors(t *testing.T) {
	badOwner := seedNodeDB(t, func(tx *store.Tx) error {
		_, err := tx.Exec("INSERT INTO setting(key, value) VALUES('owner', 'not-json')")
		return err
	})
	if _, err := openNode(t.Context(), badOwner); err == nil {
		t.Fatal("expected OpenLogs error")
	}

	badLoop := seedNodeDB(t, seedInvalidGroupRow)
	if _, err := openNode(t.Context(), badLoop); err == nil {
		t.Fatal("expected StartLoop error")
	}

	badHost := seedNodeDB(t, func(tx *store.Tx) error {
		_, err := tx.Exec("DROP TABLE session")
		return err
	})
	if _, err := openNode(t.Context(), badHost); err == nil {
		t.Fatal("expected host.New error")
	}
}

func seedInvalidGroupRow(tx *store.Tx) error {
	stmts := []string{
		`INSERT INTO grp(g, seq, num) VALUES('g1', 2, 0)`,
		`INSERT INTO row(g, r, id, seq, pos, ts, mt, data) VALUES('g1', 'group', 'g1', 1, 1, 1, 1, '{"r":"group","id":"g1"}')`,
		`INSERT INTO row(g, r, id, seq, pos, ts, mt, data) VALUES('g1', 'member', 'u1', 2, 2, 1, 1, '{"r":"member","kind":"unknown"}')`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func checkNetworkAndStartupErrors(t *testing.T) {
	socks, err := listenNodePeer(0, 0, "test")
	mustNoErr(t, err)
	socks.Close()
	ln, err := listenNodeHTTP("0")
	mustNoErr(t, err)
	ln.Close()

	savedPeer, savedTCP := peerListen, tcpListen
	t.Cleanup(func() {
		peerListen = savedPeer
		tcpListen = savedTCP
	})
	peerListen = func(int, int, string) (*peer.Sockets, error) { return nil, io.ErrClosedPipe }
	if _, err := openNode(t.Context(), socketRoot(t)); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("peerListen error = %v", err)
	}
	peerListen = savedPeer
	tcpListen = func(string, string) (net.Listener, error) { return nil, io.ErrNoProgress }
	if _, err := openNode(t.Context(), socketRoot(t)); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("tcpListen error = %v", err)
	}
	tcpListen = savedTCP

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := openNode(ctx, socketRoot(t)); err == nil {
		t.Fatal("expected canceled peer.Dial error")
	}

	badHomes := seedNodeDB(t, func(tx *store.Tx) error {
		_, err := tx.Exec("INSERT INTO setting(key, value) VALUES('homes', 'bad-json')")
		return err
	})
	if _, err := openNode(t.Context(), badHomes); err == nil {
		t.Fatal("expected EnsureHomeConnections error")
	}
}

func seedNodeDB(t *testing.T, fn func(*store.Tx) error) string {
	t.Helper()
	dir := socketRoot(t)
	db, err := store.Open(filepath.Join(dir, "node.db"))
	mustNoErr(t, err)
	mustNoErr(t, db.Write(fn))
	mustNoErr(t, db.Close())
	return dir
}

// Another process holding the web port on 127.0.0.1 only makes the node fall
// back to a free port instead of dialing that process as its own rendezvous.
func TestNodeWebPortShadowedOnLoopback(t *testing.T) {
	stranger := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(stranger.Close)
	port := strconv.Itoa(stranger.Listener.Addr().(*net.TCPAddr).Port)
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	tcpListen = func(network, addr string) (net.Listener, error) {
		return saved(network, strings.Replace(addr, strconv.Itoa(defaultWebPort), port, 1))
	}
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	if strconv.Itoa(n.httpPort) == port {
		t.Fatalf("the node serves on the stranger's port %s", port)
	}
	checkLocalWebServer(t, n.httpPort)
}

// setWildcardExclusive gives the test the port picks of Linux (true) or of
// macOS and Windows (false).
func setWildcardExclusive(t *testing.T, exclusive bool) {
	saved := wildcardExclusive
	t.Cleanup(func() { wildcardExclusive = saved })
	wildcardExclusive = exclusive
}

// When the web port is taken, macOS can hand a wildcard bind on port 0 a port
// that another process holds on 127.0.0.1 only (the fake below does that on
// every system); the node must not dial that process as its own rendezvous.
func TestNodeFallbackPortShadowedOnLoopback(t *testing.T) {
	stranger := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(stranger.Close)
	port := strconv.Itoa(stranger.Listener.Addr().(*net.TCPAddr).Port)
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	first := true
	tcpListen = func(network, addr string) (net.Listener, error) {
		switch addr {
		case ":" + strconv.Itoa(defaultWebPort):
			return nil, io.ErrNoProgress
		case ":0":
			if first {
				first = false
				addr = ":" + port
			}
		}
		return saved(network, addr)
	}
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	if strconv.Itoa(n.httpPort) == port {
		t.Fatalf("the node serves on the stranger's port %s", port)
	}
	checkLocalWebServer(t, n.httpPort)
}

// A fallback port that turns out to be held on the wildcard address gives way
// to another pick.
func TestNodeFallbackPortHeldElsewherePicksAgain(t *testing.T) {
	holder, err := net.Listen("tcp", ":0")
	mustNoErr(t, err)
	t.Cleanup(func() { holder.Close() })
	held := ":" + strconv.Itoa(holder.Addr().(*net.TCPAddr).Port)
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	first := true
	tcpListen = func(network, addr string) (net.Listener, error) {
		if addr == ":"+strconv.Itoa(defaultWebPort) {
			return nil, io.ErrNoProgress
		}
		if addr == ":0" && first {
			first = false
			addr = held
		}
		return saved(network, addr)
	}
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	if ":"+strconv.Itoa(n.httpPort) == held {
		t.Fatalf("the node serves on the held port %s", held)
	}
	checkLocalWebServer(t, n.httpPort)
}

// On Linux (wildcardExclusive) a wildcard listen on port 0 suffices without
// probing 127.0.0.1; a node whose web port is taken starts on a free port.
func TestNodeFallbackPortFreeOnEveryAddress(t *testing.T) {
	setWildcardExclusive(t, true)
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	tcpListen = func(network, addr string) (net.Listener, error) {
		if addr == ":0" {
			return saved(network, addr)
		}
		return nil, addrInUse
	}
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	checkLocalWebServer(t, n.httpPort)
}

// The picks of a free port are bounded, and the last error is the start's.
func TestListenNodeHTTPStopsPicking(t *testing.T) {
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	listens := 0
	tcpListen = func(string, string) (net.Listener, error) {
		listens++
		return nil, addrInUse
	}
	if _, err := listenNodeHTTP("0"); !errors.Is(err, addrInUse) {
		t.Fatalf("error = %v", err)
	}
	mustEqual(t, listens, 1+freePicks)
}

// A web port that nothing holds is the one the node serves on.
func TestListenNodeHTTPTakesAFreePort(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	mustNoErr(t, err)
	port := strconv.Itoa(probe.Addr().(*net.TCPAddr).Port)
	mustNoErr(t, probe.Close())
	ln, err := listenNodeHTTP(port)
	mustNoErr(t, err)
	t.Cleanup(func() { ln.Close() })
	mustEqual(t, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), port)
}

// A second node probing an already-bound web port must not transiently bind
// 127.0.0.1:<port> over the running node's wildcard listener and reset its
// loopback connections on macOS and Windows.
func TestListenNodeHTTPDoesNotShadowRunningNode(t *testing.T) {
	ln0, err := listenNodeHTTP("0")
	mustNoErr(t, err)
	port := strconv.Itoa(ln0.Addr().(*net.TCPAddr).Port)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})}
	go srv.Serve(ln0)
	t.Cleanup(func() { srv.Close() })

	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	var wg sync.WaitGroup
	errCh := make(chan error, 1)
	recordErr := func(err error) {
		select {
		case errCh <- err:
		default:
		}
	}
	tcpListen = func(network, addr string) (net.Listener, error) {
		ln, err := saved(network, addr)
		if err != nil || addr != "127.0.0.1:"+port {
			return ln, err
		}
		// While the probe listener is bound on 127.0.0.1:<port> over ln0, a
		// loopback dial lands in the probe's backlog and gets RST on Close.
		c, derr := net.Dial("tcp", addr)
		if derr != nil {
			recordErr(derr)
			return ln, err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer c.Close()
			_, _ = io.WriteString(c, "GET / HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n")
			resp, rerr := http.ReadResponse(bufio.NewReader(c), nil)
			if rerr != nil {
				recordErr(rerr)
				return
			}
			resp.Body.Close()
		}()
		return ln, err
	}

	ln1, err := listenNodeHTTP(port)
	mustNoErr(t, err)
	got := strconv.Itoa(ln1.Addr().(*net.TCPAddr).Port)
	ln1.Close()
	wg.Wait()
	if got == port {
		t.Fatalf("fallback listener reused running port %s", port)
	}
	select {
	case err := <-errCh:
		t.Fatalf("loopback request to running node failed while probing port %s: %v", port, err)
	default:
	}
}

type stubListener struct {
	addr   net.Addr
	closed bool
}

func (s *stubListener) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (s *stubListener) Close() error              { s.closed = true; return nil }
func (s *stubListener) Addr() net.Addr            { return s.addr }

// Cross-platform coverage of non-Linux wildcard-first listenUnshadowed
// ordering without relying on host OS socket semantics.
func TestListenUnshadowedWildcardFirst(t *testing.T) {
	setWildcardExclusive(t, false)
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })

	addrOf := func(port int) *net.TCPAddr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port} }

	t.Run("binds wildcard then probes bound loopback port", func(t *testing.T) {
		var calls []string
		var wild, probe *stubListener
		tcpListen = func(_, addr string) (net.Listener, error) {
			calls = append(calls, addr)
			s := &stubListener{addr: addrOf(51234)}
			if addr == ":0" {
				wild = s
			} else {
				probe = s
			}
			return s, nil
		}
		ln, err := listenUnshadowed("0")
		mustNoErr(t, err)
		mustEqual(t, strings.Join(calls, ","), ":0,127.0.0.1:51234")
		if ln != wild || wild.closed || !probe.closed {
			t.Fatalf("ln=%v wild.closed=%v probe.closed=%v", ln, wild.closed, probe.closed)
		}
	})

	t.Run("held wildcard fails before touching loopback", func(t *testing.T) {
		var calls []string
		tcpListen = func(_, addr string) (net.Listener, error) {
			calls = append(calls, addr)
			return nil, addrInUse
		}
		if _, err := listenUnshadowed("47800"); !errors.Is(err, addrInUse) {
			t.Fatalf("error = %v", err)
		}
		mustEqual(t, strings.Join(calls, ","), ":47800")
	})

	t.Run("shadowed loopback closes wildcard and returns error", func(t *testing.T) {
		var wild *stubListener
		tcpListen = func(_, addr string) (net.Listener, error) {
			if addr == ":47800" {
				wild = &stubListener{addr: addrOf(47800)}
				return wild, nil
			}
			return nil, addrInUse
		}
		if _, err := listenUnshadowed("47800"); !errors.Is(err, addrInUse) {
			t.Fatalf("error = %v", err)
		}
		if wild == nil || !wild.closed {
			t.Fatalf("wildcard listener not closed on loopback shadow")
		}
	})
}

func TestMultiNodePortFallbackWebAndLocalCommands(t *testing.T) {
	dir1, dir2 := socketRoot(t), socketRoot(t)
	l1 := openSocket(t, dir1)
	openSocket(t, dir2)

	n1, err := openNode(t.Context(), dir1)
	mustNoErr(t, err)
	t.Cleanup(n1.Close)
	n2, err := openNode(t.Context(), dir2)
	mustNoErr(t, err)
	t.Cleanup(n2.Close)

	if n1.httpPort == n2.httpPort {
		t.Fatalf("two nodes bound the same HTTP port %d", n1.httpPort)
	}
	checkLocalWebServer(t, n1.httpPort)

	done1 := make(chan struct{}) // single reader: TestMultiNodePortFallbackWebAndLocalCommands
	go func() {
		n1.serve(l1)
		close(done1)
	}()
	checkLocalSocketAndMCP(t, dir1, n1)
	checkUnownedLocalCommands(t, dir1, n1)
	// Last opened, first closed: each node puts back the log output it found,
	// and n1 found the process's own.
	n2.Close()
	n1.Close()
	<-done1
}

func checkLocalWebServer(t *testing.T, port int) {
	t.Helper()
	resp, err := http.Get("http://localhost:" + strconv.Itoa(port) + "/")
	mustNoErr(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("localhost GET / = %d", resp.StatusCode)
	}
}

func checkLocalSocketAndMCP(t *testing.T, dir string, n *nodeRuntime) {
	t.Helper()
	badReply := dialRawLocal(t, dir, "{}\n")
	if !strings.Contains(badReply, `"error"`) {
		t.Fatalf("bad opening reply = %q", badReply)
	}
	dialRawLocal(t, dir, "{\"mcp\":\"bad-token\"}\n")

	sesKey := host.SessionKey{Group: "g1", Member: "m1"}
	mustNoErr(t, n.host.Sessions.Create(host.Session{SessionKey: sesKey, Kind: host.GroupSession, Folder: "repo", Agent: "claude", Home: n.key.ID(), Name: "Claude"}))
	mustNoErr(t, n.host.Sessions.Move(sesKey, host.Dormant, host.Working))
	mustNoErr(t, n.host.Sessions.Move(sesKey, host.Working, host.Waiting))
	tok := n.host.Sessions.Admit(sesKey, 3, false)
	mcpConn, err := net.Dial("unix", filepath.Join(dir, "sock"))
	mustNoErr(t, err)
	io.WriteString(mcpConn, fmt.Sprintf("{\"mcp\":%q}\n{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2024-11-05\",\"capabilities\":{},\"clientInfo\":{\"name\":\"t\",\"version\":\"1\"}}}\n", tok))
	mcpLine, err := bufio.NewReader(mcpConn).ReadString('\n')
	mcpConn.Close()
	if err != nil || !strings.Contains(mcpLine, `"solodawn"`) {
		t.Fatalf("MCP initialize = %q (%v)", mcpLine, err)
	}
}

// A tool call that waits ends with the node, which would otherwise wait for it
// before it closes.
func TestNodeStopEndsAWaitingToolCall(t *testing.T) {
	called, ended := make(chan struct{}), make(chan struct{})
	saved := host.Tools
	host.Tools = map[string]host.Tool{"hold": {Call: func(ctx context.Context, _ *host.Host, _ host.Caller, _ json.RawMessage) (any, error) {
		close(called)
		<-ctx.Done()
		close(ended)
		return nil, ctx.Err()
	}}}
	t.Cleanup(func() { host.Tools = saved })
	dir := socketRoot(t)
	l := openSocket(t, dir)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	n, err := openNode(ctx, dir)
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	served := make(chan struct{}) // single reader: this test
	go func() { n.serve(l); close(served) }()
	key := host.SessionKey{Group: "g1", Member: "m1"}
	mustNoErr(t, n.host.Sessions.Create(host.Session{SessionKey: key, Kind: host.GroupSession, Folder: "repo", Agent: "claude", Home: n.key.ID(), Name: "Claude"}))
	conn, err := net.Dial("unix", filepath.Join(dir, "sock"))
	mustNoErr(t, err)
	defer conn.Close()
	fmt.Fprintf(conn, "{\"mcp\":%q}\n", n.host.Sessions.Admit(key, 3, false))
	io.WriteString(conn, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"hold"}}
`)
	<-called
	stop()
	for _, done := range []chan struct{}{ended, served} {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("a waiting tool call kept the node from stopping")
		}
	}
}

func dialRawLocal(t *testing.T, dir, payload string) string {
	t.Helper()
	conn, err := net.Dial("unix", filepath.Join(dir, "sock"))
	mustNoErr(t, err)
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	io.WriteString(conn, payload)
	line, _ := bufio.NewReader(conn).ReadString('\n')
	return line
}

func checkUnownedLocalCommands(t *testing.T, dir string, n *nodeRuntime) {
	t.Helper()
	checkNodeStatusLine(t, dir, n)
	checkRoomFullPairError(t, dir, n.httpPort)
	if got := ReadRendezvous(n.db); !slices.Equal(got, []string{officialRendezvous}) {
		t.Fatalf("rendezvous after a pairing without --rendezvous = %v, want the official one", got)
	}
	checkUnownedRefusalCommands(t, dir)
	if err := n.waitRVPath("ws://unconfigured.example/rv"); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("waitRVPath unconfigured = %v, want net.ErrClosed", err)
	}
	if err := (Command{Cmd: "bogus"}).send(dir, io.Discard); errText(err) != "unknown command: bogus" {
		t.Fatalf("bogus cmd = %v", err)
	}
}

// A pairing without --rendezvous saves the official rendezvous when the node
// has none and does not wait for it (it points at a closed port here); a saved
// list is kept, and a given URL replaces it and is awaited.
func TestPairRendezvousDefault(t *testing.T) {
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	official := []string{officialRendezvous}
	mustNoErr(t, n.preparePairRV(nil))
	mustEqual(t, ReadRendezvous(n.db), official)
	mustNoErr(t, n.preparePairRV(nil))
	mustEqual(t, ReadRendezvous(n.db), official)
	given := []string{"ws://127.0.0.1:1/given"}
	if err := n.preparePairRV(given); err == nil {
		t.Fatal("a given rendezvous that refuses the dial was not awaited")
	}
	mustEqual(t, ReadRendezvous(n.db), given)
	mustNoErr(t, n.preparePairRV(nil))
	mustEqual(t, ReadRendezvous(n.db), given)
}

func checkRoomFullPairError(t *testing.T, dir string, port int) {
	t.Helper()
	secret := identity.NewSecret()
	rv := "ws://127.0.0.1:" + strconv.Itoa(port) + "/rv"
	j1 := startRoomMember(t, rv, "fill-1", secret.Room())
	j2 := startRoomMember(t, rv, "fill-2", secret.Room())
	<-j1
	<-j2
	name := "desk"
	if err := (Command{Cmd: "pair", Secret: secret.String(), Name: &name}).send(dir, io.Discard); !strings.Contains(errText(err), "pairing room is full") {
		t.Fatalf("full room pair = %v", err)
	}
}

func startRoomMember(t *testing.T, rv, tag, room string) <-chan struct{} {
	t.Helper()
	key := sesKey(tag)
	p, err := peer.Dial(t.Context(), rv, key)
	mustNoErr(t, err)
	t.Cleanup(func() { p.Close() })
	socks, err := peer.Listen(0, 0, "test")
	mustNoErr(t, err)
	t.Cleanup(func() { socks.Close() })
	pr := peer.New(key, socks, sesOpenStore(t), identity.IsDevice, func(string) []peer.Route { return nil }, func(*peer.Connection) {}, nil)
	joined := make(chan struct{}, 1) // single reader: checkRoomFullPairError
	go p.Serve(t.Context(), pr, func(kind string, _ []byte) error {
		if kind == "joined" {
			joined <- struct{}{}
		}
		return nil
	})
	mustNoErr(t, p.Write(t.Context(), proto.RoomID{Type: "join", Room: room}))
	return joined
}

func checkNodeStatusLine(t *testing.T, dir string, n *nodeRuntime) {
	t.Helper()
	var statusOut bytes.Buffer
	mustNoErr(t, (Command{Cmd: "status"}).send(dir, &statusOut))
	got := statusOut.String()
	for _, sub := range []string{"version " + Version, "fingerprint " + n.key.Fingerprint(), "session g1 m1 waiting"} {
		if !strings.Contains(got, sub) {
			t.Fatalf("status output %q missing %q", got, sub)
		}
	}
}

func checkUnownedRefusalCommands(t *testing.T, dir string) {
	t.Helper()
	for _, cmd := range []string{"pair-browser", "open"} {
		if err := (Command{Cmd: cmd}).send(dir, io.Discard); !strings.Contains(errText(err), "node has no owner") {
			t.Fatalf("unowned %s = %v", cmd, err)
		}
	}
	name := "desk"
	if err := (Command{Cmd: "pair", Secret: "bad", Name: &name}).send(dir, io.Discard); !strings.Contains(errText(err), "not a pairing secret") {
		t.Fatalf("bad secret pair = %v", err)
	}
	validSecret := identity.NewSecret().String()
	if err := (Command{Cmd: "pair", Secret: validSecret, Name: &name, Rendezvous: "ws://127.0.0.1:1/rv"}).send(dir, io.Discard); err == nil {
		t.Fatal("expected unreachable rendezvous pair error")
	}
}

func TestPairingSurfaceClientAndForegroundStop(t *testing.T) {
	savedInstall, savedOpen := installService, openURL
	t.Cleanup(func() {
		installService = savedInstall
		openURL = savedOpen
	})
	var serviceCalls int
	var failService bool
	installService = func(string, string) error {
		serviceCalls++
		if failService {
			return errors.New("service registration failed")
		}
		return nil
	}

	rvURL := startTestRVWithRelay(t)
	dir := socketRoot(t)
	l := openSocket(t, dir)
	n, err := openNode(t.Context(), dir)
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	done := make(chan struct{}) // single reader: TestPairingSurfaceClientAndForegroundStop
	go func() {
		n.serve(l)
		close(done)
	}()

	browserKey, rtcConn, entries := pairNodeOverRendezvous(t, dir, n, rvURL, "office-mac")
	if serviceCalls != 1 {
		t.Fatalf("serviceCalls = %d, want 1", serviceCalls)
	}
	failService = true
	n.onAdopt(browserKey.ID())

	gid := verifySurfaceAndGroupCreate(t, rtcConn, browserKey, n.key.ID(), "office-mac")
	checkOwnedBrowserCommands(t, dir, n)
	checkWorkerClientAndRVReconnect(t, n, browserKey, entries, rvURL, gid)

	rtcConn.Close()
	n.Close()
	<-done
	n.syncRendezvous()

	checkSaveRendezvousError(t, rvURL)
	checkForegroundContextStop(t)
}

func TestNodeBundlePermissionsWiring(t *testing.T) {
	savedOps := openPermitOps
	t.Cleanup(func() { openPermitOps = savedOps })

	var probes atomic.Int64
	allowNet := false
	ticker := newFakeTicker()
	openPermitOps = func(string) *permitOps {
		return &permitOps{
			probeAll: func() proto.Permissions {
				probes.Add(1)
				return proto.Permissions{LocalNetwork: allowNet, Incoming: true, FullDisk: false}
			},
			openSettings: func(string) error { return nil },
			startHelper:  func(context.Context, string) (permitHelper, error) { return newFakeHelper("en"), nil },
			probeFolder:  func(context.Context, string) error { return nil },
			now:          time.Now,
			newTicker:    func(time.Duration) permitTicker { return ticker },
		}
	}

	dir := socketRoot(t)
	n, err := openNode(t.Context(), dir)
	mustNoErr(t, err)
	t.Cleanup(n.Close)

	if probes.Load() != 1 || n.host.Access == nil {
		t.Fatalf("initial probes=%d access=%v", probes.Load(), n.host.Access != nil)
	}
	mustNoErr(t, n.host.Access(t.TempDir()))

	ownerKey := adoptTestBrowser(t, n)
	fc := serveConn(t, n.sessions, ownerKey.ID(), false)
	fc.push(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "browser", Name: "b", Addrs: []string{}})
	fc.next(t) // welcome
	fc.next(t) // devlog

	allowNet = true
	fc.push(proto.HostPermit{Request: proto.Request{Type: "host.permit", ID: 2}})
	var push proto.HostInfoPush
	mustNoErr(t, proto.Decode(fc.next(t), &push))
	if push.Type != "host.info" || push.Permissions == nil || !push.Permissions.LocalNetwork {
		t.Fatalf("node permit push = %+v", push)
	}
	var ok proto.Success
	mustNoErr(t, proto.Decode(fc.next(t), &ok))
	if ok.Re != 2 || !ok.OK {
		t.Fatalf("node permit ok = %+v", ok)
	}
}

func TestOnAdoptReportsAFailedServiceInstall(t *testing.T) {
	saved := installService
	t.Cleanup(func() { installService = saved })
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	n := &nodeRuntime{}
	installService = func(string, string) error { return nil }
	n.onAdopt("")
	mustEqual(t, buf.String(), "")
	installService = func(string, string) error { return errors.New("service registration failed") }
	n.onAdopt("")
	if !strings.HasSuffix(buf.String(), "node: install service: service registration failed\n") {
		t.Fatalf("log = %q", buf.String())
	}
}

// A rendezvous path that closed is no longer one of the node's while the node
// cannot reach the server again.
func TestRendezvousPathLeavesWhenItClosesAndTheServerIsGone(t *testing.T) {
	srv := httptest.NewServer(rendezvous.Handler(fstest.MapFS{}))
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	mustNoErr(t, n.saveRendezvous([]string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/rv"}))
	n.syncRendezvous()
	waitCond(t, func() bool { return len(n.remoteRVPaths()) == 1 })
	path := n.remoteRVPaths()[0]
	srv.Close()
	path.Close()
	waitCond(t, func() bool { return len(n.remoteRVPaths()) == 0 })
}

func TestPairRoutesShareSignallingPath(t *testing.T) {
	n := &nodeRuntime{localPath: &peer.Path{}, pairer: newPairer(PairConfig{})}
	stale := n.localPath.Route()
	stale.ICE = []proto.ICEServer{{URLs: []string{"stun:expired.invalid"}}}
	n.pairer.attempts[&pairAttempt{
		peer: proto.Pair{Key: "browser"}, link: PairLink{Expires: time.Now().Add(pairWindow).UnixMilli()},
		routes: []peer.Route{stale, {ID: "pair-only"}},
	}] = true
	routes := n.routesFor("browser")
	if len(routes) != 2 || routes[0].ID != stale.ID || len(routes[0].ICE) != 0 || routes[1].ID != "pair-only" {
		t.Fatalf("routes = %+v, want current shared route followed by pair-only", routes)
	}
}

func pairNodeOverRendezvous(t *testing.T, dir string, n *nodeRuntime, rvURL, label string) (identity.Key, *peer.Connection, []proto.Envelope) {
	t.Helper()
	browserKey := sesKey("owner-browser")
	secret := identity.NewSecret()
	bPeer, bPath := newTestBrowserPeer(t, browserKey, rvURL)
	gotPeer := startBrowserRoomJoin(t, bPath, bPeer, browserKey, secret)

	pairErr := make(chan error, 1) // single reader: pairNodeOverRendezvous
	var pairOut bytes.Buffer
	go func() {
		pairErr <- (Command{Cmd: "pair", Secret: secret.String(), Name: &label, Rendezvous: rvURL}).send(dir, &pairOut)
	}()

	roomMsg := <-gotPeer
	if roomMsg.Key != n.key.ID() {
		t.Fatalf("room peer key = %q, want %q", roomMsg.Key, n.key.ID())
	}
	rtcConn := dialTestRTC(t, bPeer, n.key.ID())
	sendBrowserHello(t, rtcConn, false)

	e1 := sesAddEntry(browserKey, browserKey.ID(), 1, browserKey.ID(), "browser", "b1")
	e2 := sesAddEntry(browserKey, browserKey.ID(), 2, n.key.ID(), "node", label)
	mustNoErr(t, rtcConn.Send(proto.Devlog{Type: "devlog", User: browserKey.ID(), Entries: []proto.Envelope{e1, e2}}))
	mustNoErr(t, <-pairErr)
	if !strings.Contains(pairOut.String(), label) || !strings.Contains(pairOut.String(), n.key.Fingerprint()) {
		t.Fatalf("pair output = %q", pairOut.String())
	}
	sendBrowserHello(t, rtcConn, true)
	return browserKey, rtcConn, []proto.Envelope{e1, e2}
}

func newTestBrowserPeer(t *testing.T, key identity.Key, rvURL string) (*peer.Peer, *peer.Path) {
	t.Helper()
	bPath, err := peer.Dial(t.Context(), rvURL, key)
	mustNoErr(t, err)
	t.Cleanup(func() { bPath.Close() })
	bSocks, err := peer.Listen(0, 0, "test")
	mustNoErr(t, err)
	t.Cleanup(func() { bSocks.Close() })
	bDB := sesOpenStore(t)
	routes := func(string) []peer.Route { return []peer.Route{bPath.Route()} }
	bPeer := peer.New(key, bSocks, bDB, identity.IsDevice, routes, func(*peer.Connection) {}, nil)
	return bPeer, bPath
}

func startBrowserRoomJoin(t *testing.T, bPath *peer.Path, bPeer *peer.Peer, key identity.Key, secret identity.Secret) <-chan proto.Pair {
	t.Helper()
	room := secret.Room()
	self := proto.Pair{Type: "pair", Key: key.ID(), Kind: "browser", Name: "b1", Role: "a"}
	self.MAC = secret.MAC(self)
	rawSelf := json.RawMessage(dvlMustEncode(self))
	gotPeer := make(chan proto.Pair, 1) // single reader: pairNodeOverRendezvous
	var once atomic.Bool
	event := func(kind string, data []byte) error {
		if kind == "joined" {
			bPath.Write(t.Context(), proto.RoomData{RoomID: proto.RoomID{Type: "room", Room: room}, Data: rawSelf})
		}
		if kind == "room" {
			if m, ok := decodeVerifiedRoomPeer(data, room, secret); ok && once.CompareAndSwap(false, true) {
				gotPeer <- m
			}
		}
		return nil
	}
	go bPath.Serve(t.Context(), bPeer, event)
	mustNoErr(t, bPath.Write(t.Context(), proto.RoomID{Type: "join", Room: room}))
	return gotPeer
}

func decodeVerifiedRoomPeer(data []byte, room string, secret identity.Secret) (proto.Pair, bool) {
	var rd proto.RoomData
	var m proto.Pair
	if proto.Decode(data, &rd) != nil || rd.Room != room || proto.Decode(rd.Data, &m) != nil {
		return proto.Pair{}, false
	}
	return m, secret.Verify(m, "b")
}

func dialTestRTC(t *testing.T, bPeer *peer.Peer, nodeID string) *peer.Connection {
	t.Helper()
	rtcConn, err := bPeer.Offer(t.Context(), nodeID)
	mustNoErr(t, err)
	t.Cleanup(func() { rtcConn.Close() })
	select {
	case <-rtcConn.Ready():
	case <-time.After(10 * time.Second):
		t.Fatal(timedOut(10*time.Second, "the WebRTC ctl connection to open", nil))
	}
	go func() {
		for {
			if _, err := rtcConn.Read(t.Context()); err != nil {
				return
			}
		}
	}()
	return rtcConn
}

func sendBrowserHello(t *testing.T, conn *peer.Connection, wantOwner bool) {
	t.Helper()
	raw, err := conn.Request(t.Context(), func(id int64) any {
		return proto.Hello{Request: proto.Request{Type: "hello", ID: id}, V: wireVersion, Kind: "browser", Name: "b1", Addrs: []string{}}
	})
	mustNoErr(t, err)
	var w proto.Welcome
	if err := proto.Decode(raw, &w); err != nil || w.Owner != wantOwner || w.Addrs == nil {
		t.Fatalf("welcome = %+v (%v), wantOwner=%v", w, err, wantOwner)
	}
}

func verifySurfaceAndGroupCreate(t *testing.T, conn *peer.Connection, browserKey identity.Key, nodeID, wantName string) proto.ID {
	t.Helper()
	checkNodeHostInfo(t, conn, nodeID, wantName)
	gid := sesID("grp-adopted")
	createEnv := browserKey.Sign(fmt.Sprintf(`{"t":"group","op":"create","n":%q,"ts":%d,"g":%q,"name":"Main","member_name":"Owner"}`, gid, time.Now().UnixMilli(), gid))
	rawCreate, err := conn.Request(t.Context(), func(id int64) any {
		return proto.Cmd{Request: proto.Request{Type: "cmd", ID: id}, Env: createEnv}
	})
	mustNoErr(t, err)
	var okAns proto.Success
	mustNoErr(t, proto.Decode(rawCreate, &okAns))
	if !okAns.OK {
		t.Fatalf("group create = %+v", okAns)
	}
	return gid
}

func checkNodeHostInfo(t *testing.T, conn *peer.Connection, nodeID, wantName string) {
	t.Helper()
	rawInfo, err := conn.Request(t.Context(), func(id int64) any {
		return proto.Request{Type: "host.info", ID: id}
	})
	mustNoErr(t, err)
	var info struct {
		proto.Success
		proto.HostState
	}
	mustNoErr(t, proto.Decode(rawInfo, &info))
	wantOS := runtime.GOOS + "/" + runtime.GOARCH
	if info.Device != nodeID || info.Name != wantName || info.OS != wantOS || info.Version != Version {
		t.Fatalf("host.info = %+v", info)
	}
}

func checkOwnedBrowserCommands(t *testing.T, dir string, n *nodeRuntime) {
	t.Helper()
	name := "desk"
	validSecret := identity.NewSecret().String()
	if err := (Command{Cmd: "pair", Secret: validSecret, Name: &name}).send(dir, io.Discard); errText(err) != ErrOwned.Error() {
		t.Fatalf("owned pair = %v, want %v", err, ErrOwned)
	}

	var pbOut bytes.Buffer
	mustNoErr(t, (Command{Cmd: "pair-browser"}).send(dir, &pbOut))
	pbLines := strings.Split(strings.TrimSuffix(pbOut.String(), "\n"), "\n")
	if len(pbLines) != 2 || !strings.Contains(pbLines[0], "/#pair=") || pbLines[1] != "fingerprint "+n.key.Fingerprint() {
		t.Fatalf("pair-browser = %q, want link and fingerprint %q", pbOut.String(), n.key.Fingerprint())
	}

	var opened string
	openURL = func(u string) error {
		opened = u
		return nil
	}
	var openOut bytes.Buffer
	mustNoErr(t, (Command{Cmd: "open"}).send(dir, &openOut))
	wantOpen := opened + "\nfingerprint " + n.key.Fingerprint() + "\n"
	if !strings.HasPrefix(opened, n.localWebURL()+"/#pair=") || openOut.String() != wantOpen {
		t.Fatalf("open = %q (opened %q), want %q", openOut.String(), opened, wantOpen)
	}

	openURL = func(string) error { return errors.New("browser launch failed") }
	if err := (Command{Cmd: "open"}).send(dir, io.Discard); errText(err) != "browser launch failed" {
		t.Fatalf("open error = %v", err)
	}
}

func checkWorkerClientAndRVReconnect(t *testing.T, n *nodeRuntime, browserKey identity.Key, entries []proto.Envelope, rvURL string, gid proto.ID) {
	t.Helper()
	hostDir := socketRoot(t)
	hostKey, err := identity.LoadKey(hostDir)
	mustNoErr(t, err)
	e3 := sesAddEntry(browserKey, browserKey.ID(), 3, hostKey.ID(), "node", "worker")
	fc := serveConn(t, n.sessions, browserKey.ID(), false)
	defer fc.Close()
	fc.push(proto.Devlog{Type: "devlog", User: browserKey.ID(), Entries: []proto.Envelope{e3}})
	waitCond(t, func() bool { return n.logs.Known(hostKey.ID()) })

	seedWorkerNode(t, hostDir, browserKey.ID(), append(entries, e3), rvURL, []proto.Home{
		{Group: gid, Home: n.key.ID()},
		{Group: sesID("grp-self"), Home: hostKey.ID()},
	}, hostKey)
	nHost, err := openNode(t.Context(), hostDir)
	mustNoErr(t, err)
	waitCond(t, func() bool {
		_, ok := nHost.host.Home(n.key.ID())
		return ok
	})
	nHost.Close()
	lines, node := diagLines(t, hostDir), "node="+hostKey.ID()[:8]
	diagOnce(t, lines, "home.dial "+node+" home="+n.key.ID()[:8])
	for _, event := range []string{"bg.start", "bg.stop"} {
		mustEqual(t, slices.Contains(lines, event+" "+node+" name=home_session"), true)
	}
	nHost.dialHome(t.Context(), n.key.ID(), func(clientCtl) {})

	firstPath := n.remoteRVPaths()[0]
	firstPath.Close()
	waitCond(t, func() bool {
		paths := n.remoteRVPaths()
		return len(paths) == 1 && paths[0] != firstPath
	})

	mustNoErr(t, n.saveRendezvous([]string{}))
	n.syncRendezvous()
	waitCond(t, func() bool { return len(n.remoteRVPaths()) == 0 })
	if got := n.defaultWebURL(); got != n.localWebURL() {
		t.Fatalf("defaultWebURL without RV = %q, want %q", got, n.localWebURL())
	}
}

func checkSaveRendezvousError(t *testing.T, rvURL string) {
	t.Helper()
	errDir := socketRoot(t)
	errL := openSocket(t, errDir)
	errNode, err := openNode(t.Context(), errDir)
	mustNoErr(t, err)
	errDone := make(chan struct{}) // single reader: checkSaveRendezvousError
	go func() {
		errNode.serve(errL)
		close(errDone)
	}()
	dropSetting := func(tx *store.Tx) error {
		_, err := tx.Exec("DROP TABLE setting")
		return err
	}
	mustNoErr(t, errNode.db.Write(dropSetting))
	name := "desk"
	if err := (Command{Cmd: "pair", Secret: identity.NewSecret().String(), Name: &name, Rendezvous: rvURL}).send(errDir, io.Discard); err == nil {
		t.Fatal("expected pair error when setting table is missing")
	}
	errNode.Close()
	<-errDone
}

func checkForegroundContextStop(t *testing.T) {
	t.Helper()
	defCtx, defStop := foregroundContext()
	defStop()
	<-defCtx.Done()

	savedFg := foregroundContext
	t.Cleanup(func() { foregroundContext = savedFg })
	stopCtx, stopNode := context.WithCancel(t.Context())
	foregroundContext = func() (context.Context, context.CancelFunc) { return stopCtx, func() {} }
	sigDir := socketRoot(t)
	sigL := openSocket(t, sigDir)
	sigErr := make(chan error, 1) // single reader: checkForegroundContextStop
	go func() { sigErr <- runForegroundNode(sigDir, sigL, io.Discard) }()
	waitCond(t, func() bool {
		return (Command{Cmd: "status"}).send(sigDir, io.Discard) == nil
	})
	stopNode()
	mustNoErr(t, <-sigErr)
}

func waitCond(t *testing.T, fn func() bool) {
	t.Helper()
	poll(t, 5*time.Second, "the condition", func() string {
		if !fn() {
			return "not met"
		}
		return ""
	})
}

func seedWorkerNode(t *testing.T, dir, owner string, entries []proto.Envelope, rvURL string, homes []proto.Home, key identity.Key) {
	t.Helper()
	db, err := store.Open(filepath.Join(dir, "node.db"))
	mustNoErr(t, err)
	ownerRaw, _ := json.Marshal(owner)
	rvRaw, _ := json.Marshal([]string{rvURL})
	homesRaw, _ := json.Marshal(homes)
	err = db.Write(func(tx *store.Tx) error {
		if _, err := tx.Exec("INSERT INTO setting(key, value) VALUES('owner', ?), ('rendezvous', ?), ('homes', ?)", string(ownerRaw), string(rvRaw), string(homesRaw)); err != nil {
			return err
		}
		for i, env := range entries {
			raw, _ := json.Marshal(env)
			if _, err := tx.Exec("INSERT INTO device_log(user, ver, env) VALUES(?, ?, ?)", owner, i+1, string(raw)); err != nil {
				return err
			}
		}
		return nil
	})
	mustNoErr(t, err)
	h, _, err := host.New(db, key, time.Now)
	mustNoErr(t, err)
	mustNoErr(t, h.Sessions.Create(host.Session{
		SessionKey: host.SessionKey{Group: string(homes[0].Group), Member: string(sesID("worker-ai"))},
		Home:       homes[0].Home, Kind: host.GroupSession, Agent: "claude", Folder: "repo",
	}))
	mustNoErr(t, db.Close())
}

func startTestRVWithRelay(t *testing.T) string {
	t.Helper()
	iceJSON := startLoopbackTURN(t)
	back := httptest.NewServer(rendezvous.Handler(os.DirFS(t.TempDir())))
	t.Cleanup(back.Close)
	backURL := "ws" + strings.TrimPrefix(back.URL, "http") + "/rv"
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relayRVProxy(w, r, backURL, iceJSON)
	}))
	t.Cleanup(front.Close)
	return "ws" + strings.TrimPrefix(front.URL, "http") + "/rv"
}

func startLoopbackTURN(t *testing.T) string {
	t.Helper()
	pkt, err := net.ListenPacket("udp4", "127.0.0.1:0")
	mustNoErr(t, err)
	lo := net.IPv4(127, 0, 0, 1)
	gen := &turn.RelayAddressGeneratorStatic{RelayAddress: lo, Address: "127.0.0.1"}
	srv, err := turn.NewServer(turn.ServerConfig{
		Realm: "test",
		AuthHandler: func(r *turn.RequestAttributes) (string, []byte, bool) {
			return "peer", turn.GenerateAuthKey("peer", "test", "pw"), r.Username == "peer"
		},
		PacketConnConfigs: []turn.PacketConnConfig{{PacketConn: pkt, RelayAddressGenerator: gen}},
	})
	mustNoErr(t, err)
	t.Cleanup(func() { srv.Close() })
	raw, _ := json.Marshal([]proto.ICEServer{{
		URLs:       []string{"turn:" + pkt.LocalAddr().String() + "?transport=udp"},
		Username:   "peer",
		Credential: "pw",
	}})
	return string(raw)
}

func relayRVProxy(w http.ResponseWriter, r *http.Request, backURL, iceJSON string) {
	cConn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer cConn.CloseNow()
	bConn, _, err := websocket.Dial(r.Context(), backURL, nil)
	if err != nil {
		return
	}
	defer bConn.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go pumpWS(ctx, cancel, cConn, bConn, nil)
	pumpWS(ctx, cancel, bConn, cConn, func(b []byte) []byte {
		return bytes.Replace(b, []byte(`"ice":[]`), []byte(`"ice":`+iceJSON), 1)
	})
}

func pumpWS(ctx context.Context, cancel context.CancelFunc, src, dst *websocket.Conn, mapFn func([]byte) []byte) {
	defer cancel()
	for {
		typ, msg, err := src.Read(ctx)
		if err != nil {
			return
		}
		if mapFn != nil {
			msg = mapFn(msg)
		}
		if dst.Write(ctx, typ, msg) != nil {
			return
		}
	}
}

func TestCloseWaitsForInflightHostCmd(t *testing.T) {
	dir := socketRoot(t)
	n, err := openNode(t.Context(), dir)
	mustNoErr(t, err)
	t.Cleanup(n.Close)

	browserKey := adoptTestBrowser(t, n)
	started := make(chan struct{}) // single reader: TestCloseWaitsForInflightHostCmd
	release := make(chan struct{}) // single reader: host.join handler
	n.sessions.Commands["host.join"] = func(ctx context.Context, _ Ctl, _ string, _ json.RawMessage) (any, error) {
		close(started)
		<-ctx.Done()
		<-release
		return nil, nil
	}

	fc := startAdoptedConn(t, n, browserKey.ID())
	nonce := sesID("inflight-close")
	joinEnv := browserKey.Sign(fmt.Sprintf(`{"t":"host.join","n":%q,"ts":%d,"to":%q}`, nonce, time.Now().UnixMilli(), n.key.ID()))
	fc.push(proto.Cmd{Request: proto.Request{Type: "cmd", ID: 2}, Env: joinEnv})
	<-started

	closed := make(chan struct{}) // single reader: TestCloseWaitsForInflightHostCmd
	go func() {
		n.Close()
		close(closed)
	}()
	<-n.ctx.Done()
	<-fc.Done()
	select {
	case <-closed:
		t.Fatal("Close returned while host command was still running")
	default:
	}
	close(release)
	<-closed
	verifyStoredReceipt(t, filepath.Join(dir, "node.db"), browserKey.ID(), string(nonce))
}

// A node that stops ends its connections while its sockets are still open. Here
// the session that serves the connection is held in its hello until the node has
// stopped, so that the close by the session itself comes too late every time.
func TestStopIsNoticedAtOnce(t *testing.T) {
	savedIfaces := ifaceAddrs
	t.Cleanup(func() { ifaceAddrs = savedIfaces })
	inHello := make(chan struct{}) // single reader: TestStopIsNoticedAtOnce
	release := make(chan struct{}) // single reader: the session's hello
	ifaceAddrs = func() ([]net.Addr, error) {
		close(inHello)
		<-release
		return savedIfaces()
	}

	srv := httptest.NewServer(rendezvous.Handler(fstest.MapFS{}))
	t.Cleanup(srv.Close)
	rvURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/rv"
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	owner := adoptTestBrowser(t, n)
	mustNoErr(t, n.saveRendezvous([]string{rvURL}))
	n.syncRendezvous()
	waitCond(t, func() bool { return len(n.remoteRVPaths()) == 1 })
	browser, path := newTestBrowserPeer(t, owner, rvURL)
	go path.Serve(t.Context(), browser, func(string, []byte) error { return nil })
	conn := dialTestRTC(t, browser, n.key.ID())
	mustNoErr(t, conn.Send(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "browser", Name: "b1", Addrs: []string{}}))
	<-inHello

	go n.Close()
	select {
	case <-conn.Done():
	case <-time.After(5 * time.Second):
		t.Error(timedOut(5*time.Second, "the browser to notice that the node has stopped", nil))
	}
	close(release)
}

func adoptTestBrowser(t *testing.T, n *nodeRuntime) identity.Key {
	t.Helper()
	saved := installService
	t.Cleanup(func() { installService = saved })
	installService = func(string, string) error { return nil }
	browserKey := sesKey("browser")
	e1 := sesAddEntry(browserKey, browserKey.ID(), 1, browserKey.ID(), "browser", "b1")
	e2 := sesAddEntry(browserKey, browserKey.ID(), 2, n.key.ID(), "node", "desk")
	cand, err := identity.Replay(browserKey.ID(), []proto.Envelope{e1, e2})
	mustNoErr(t, err)
	adopted, err := n.logs.dvlAdopt(browserKey.ID(), cand, nil)
	mustNoErr(t, err)
	mustEqual(t, adopted, true)
	return browserKey
}

func startAdoptedConn(t *testing.T, n *nodeRuntime, device string) *fakeCtl {
	t.Helper()
	fc := newFakeCtl()
	n.spawn("test", func() { n.sessions.Serve(n.ctx, device, false, fc) })
	fc.push(proto.Hello{Request: proto.Request{Type: "hello", ID: 1}, V: wireVersion, Kind: "browser", Name: "b1", Addrs: []string{}})
	fc.next(t)
	fc.next(t)
	return fc
}

func verifyStoredReceipt(t *testing.T, dbPath, signer, nonce string) {
	t.Helper()
	db, err := store.Open(dbPath)
	mustNoErr(t, err)
	defer db.Close()
	var out store.Outcome
	read := func(tx *store.Tx) error {
		var err error
		out, err = tx.Receipt(signer, nonce)
		return err
	}
	mustNoErr(t, db.Write(read))
	mustEqual(t, out, store.Outcome{OK: true})
}

type nodePTYTestDriver struct {
	exe string
}

func (d nodePTYTestDriver) Start(context.Context, host.Launch) (host.Process, error) {
	return nil, errors.New("unused structured start")
}

func (d nodePTYTestDriver) Interactive(host.Launch) ([]string, string, error) {
	return []string{d.exe, "-test.run=^TestNodePTYHelperProcess$", "--", "node-pty-echo"}, "sess-node-pty", nil
}

func TestNodePTYHelperProcess(t *testing.T) {
	if t == nil {
		return
	}
	sep := slices.Index(os.Args, "--")
	if sep < 0 || sep+1 >= len(os.Args) || os.Args[sep+1] != "node-pty-echo" {
		return
	}
	fmt.Println("NODE-PTY-READY")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err == nil {
		fmt.Printf("ECHO:%s\n", strings.TrimRight(line, "\r\n"))
	}
	os.Exit(0)
}

func TestNodePTYChannelBridge(t *testing.T) {
	dir := socketRoot(t)
	n, err := openNode(t.Context(), dir)
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	browserKey := adoptTestBrowser(t, n)

	exe, err := os.Executable()
	mustNoErr(t, err)
	host.Drivers["node-pty-drv"] = nodePTYTestDriver{exe: exe}
	t.Cleanup(func() { delete(host.Drivers, "node-pty-drv") })

	ptyDone := make(chan struct{}) // single reader: TestNodePTYChannelBridge
	p, _, err := n.host.StartPTY("g1", "m1", "node-pty-drv", host.Launch{Folder: t.TempDir(), Level: 3}, func() {
		close(ptyDone)
	})
	mustNoErr(t, err)

	member := sesKey("terminal-member")
	log, err := identity.Replay(member.ID(), []proto.Envelope{sesAddEntry(member, member.ID(), 1, member.ID(), "browser", "Member")})
	mustNoErr(t, err)
	n.logs.dvlKeep(log, nil)
	_, _, _, rejected := dialBrowserPTYChannel(t, n, member, "pty:g1:m1")
	select {
	case <-rejected:
	case <-time.After(5 * time.Second):
		t.Fatal(timedOut(5*time.Second, "the member terminal channel to close", nil))
	}
	if p.Attached() {
		t.Fatal("member terminal channel attached")
	}
	dc, recvCh, opened, _ := dialBrowserPTYChannel(t, n, browserKey, "pty:g1:m1")
	<-opened
	waitPTYBytes(t, recvCh, "NODE-PTY-READY")
	mustNoErr(t, dc.Send([]byte("hello-node\r")))
	waitPTYBytes(t, recvCh, "ECHO:hello-node")
	mustNoErr(t, dc.Close())
	<-ptyDone
}

func TestNodeWatchChannelWithoutGrant(t *testing.T) {
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	browser := adoptTestBrowser(t, n)
	_, _, _, closed := dialBrowserPTYChannel(t, n, browser, "watch:g:m")
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal(timedOut(5*time.Second, "the ungranted watch channel to close", nil))
	}
}

func seedWatchGrant(t *testing.T, h *host.Host, group, member, user, device string, item int64) {
	t.Helper()
	seedWatchSession(t, h, group, member, user, device)
	addWatchGrant(t, h, group, member, user, item)
}

// seedWatchSession writes the rows of a person and their device, and opens
// the session of the AI they are to watch: it is taken over.
func seedWatchSession(t *testing.T, h *host.Host, group, member, user, device string) {
	t.Helper()
	mustNoErr(t, h.Store.Write(func(tx *store.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO setting(key, value) VALUES('homes', ?)", string(dvlMustEncode([]proto.Home{{Group: proto.ID(group), Home: "watch-home"}})))
		return err
	}))
	h.Rows.Put(group, "member", "by", json.RawMessage(dvlMustEncode(proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: "by"}, Kind: "human", User: user})))
	h.Rows.Put(group, "device", user+":1", json.RawMessage(dvlMustEncode(proto.DeviceRow{RowHeader: proto.RowHeader{Type: "device", ID: user + ":1"}, DeviceChange: proto.DeviceChange{User: user, Device: device, Version: 1, Op: "add"}})))
	key := host.SessionKey{Group: group, Member: member}
	mustNoErr(t, h.Sessions.Create(host.Session{SessionKey: key, Kind: host.GroupSession, Agent: "external"}))
	mustNoErr(t, h.Sessions.Move(key, host.Dormant, host.Takeover))
	exe, err := os.Executable()
	mustNoErr(t, err)
	driver := "node-watch-drv-" + member
	host.Drivers[driver] = nodePTYTestDriver{exe: exe}
	t.Cleanup(func() { delete(host.Drivers, driver) })
	p, _, err := h.StartPTY(group, member, driver, host.Launch{Folder: t.TempDir(), Level: 3}, nil)
	mustNoErr(t, err)
	t.Cleanup(func() { p.Close() })
}

// addWatchGrant gives the person of seedWatchSession a watch grant for the AI.
func addWatchGrant(t *testing.T, h *host.Host, group, member, user string, item int64) {
	t.Helper()
	card := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: "card"}, By: "by", Kind: "confirm", Mentions: []string{}}
	h.Push("watch-home", json.RawMessage(dvlMustEncode(proto.Inbox{Type: "inbox", Group: proto.ID(group), Items: []proto.InboxItem{{Item: proto.Item{Item: item, AI: proto.ID(member), Why: "watch"}, Msg: json.RawMessage(dvlMustEncode(card))}}})))
	mustEqual(t, h.Watchers(group, member), []string{user})
}

func TestNodePushesWatchers(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	owner := adoptTestBrowser(t, n)
	conn := startAdoptedConn(t, n, owner.ID())
	defer conn.Close()
	group, member := string(sesID("push-group")), string(sesID("push-member"))
	// The session of the AI opens before the grant is added: that is one
	// push, of the number of open sessions, and the grant's is the next.
	seedWatchSession(t, n.host, group, member, "watcher", "dev")
	var opened proto.HostInfoPush
	mustNoErr(t, proto.Decode(conn.next(t), &opened))
	mustEqual(t, opened.Type, "host.info")
	mustEqual(t, opened.Open, 1)
	addWatchGrant(t, n.host, group, member, "watcher", 1)
	checkWatchersPush(t, conn, []string{"watcher"})
	endWatchGrant(t, n.host, group, member, "watcher")
	checkWatchersPush(t, conn, []string{})
	n.host.LoginChanged()
	var loginPush proto.HostInfoPush
	mustNoErr(t, proto.Decode(conn.next(t), &loginPush))
	mustEqual(t, loginPush.Type, "host.info")
	n.Close()
	n.host.WatchersChanged()
	n.host.LoginChanged()
}

func checkWatchersPush(t *testing.T, conn *fakeCtl, want []string) {
	t.Helper()
	var push proto.HostInfoPush
	mustNoErr(t, proto.Decode(conn.next(t), &push))
	mustEqual(t, push.Type, "host.info")
	external := push.Agents[len(push.Agents)-1]
	mustEqual(t, external.Groups[0].Watchers, want)
}

// host.info is pushed when one of its fields changes, and open is one of them
// (contracts/datachannel.md section 7). Before, nothing told the node that a
// session had opened or closed, and the owner's page kept the number of open
// AIs it had read first.
func TestNodePushesTheNumberOfOpenSessions(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	owner := adoptTestBrowser(t, n)
	conn := startAdoptedConn(t, n, owner.ID())
	defer conn.Close()
	key := host.SessionKey{Group: string(sesID("open-group")), Member: string(sesID("open-member"))}
	mustNoErr(t, n.host.Sessions.Create(host.Session{SessionKey: key, Kind: host.GroupSession, Agent: "external"}))
	for _, step := range []struct {
		from, to host.State
		open     int
	}{{host.Dormant, host.Working, 1}, {host.Working, host.Waiting, 1}, {host.Waiting, host.Dormant, 0}} {
		mustNoErr(t, n.host.Sessions.Move(key, step.from, step.to))
		if step.from != host.Dormant && step.to != host.Dormant {
			continue // the number is as it was: nothing is pushed, and the next push is the close
		}
		var push proto.HostInfoPush
		mustNoErr(t, proto.Decode(conn.next(t), &push))
		mustEqual(t, push.Type, "host.info")
		mustEqual(t, push.Open, step.open)
	}
}

func TestNodeWatchGrantAdmission(t *testing.T) {
	for _, known := range []bool{false, true} {
		t.Run(strconv.FormatBool(known), func(t *testing.T) {
			srv := httptest.NewServer(rendezvous.Handler(fstest.MapFS{}))
			t.Cleanup(srv.Close)
			rvURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/rv"
			n, err := openNode(t.Context(), socketRoot(t))
			mustNoErr(t, err)
			t.Cleanup(n.Close)
			owner := adoptTestBrowser(t, n)
			ownerConn := startAdoptedConn(t, n, owner.ID())
			defer ownerConn.Close()
			guest := sesKey("watch-guest")
			group, first, second := string(sesID("watch-group")), string(sesID("watch-first")), string(sesID("watch-second"))
			mustEqual(t, n.knownPeer(guest.ID()), false)
			seedWatchGrant(t, n.host, group, first, guest.ID(), guest.ID(), 1)
			seedWatchGrant(t, n.host, group, second, guest.ID(), guest.ID(), 2)
			mustEqual(t, n.knownPeer(guest.ID()), true)
			mustEqual(t, n.logs.Known(guest.ID()), false)
			mustEqual(t, n.pairer.Known(guest.ID()), false)
			mustNoErr(t, n.saveRendezvous([]string{rvURL}))
			n.syncRendezvous()
			waitCond(t, func() bool { return len(n.remoteRVPaths()) == 1 })
			browser, path := newTestBrowserPeer(t, guest, rvURL)
			go path.Serve(t.Context(), browser, func(string, []byte) error { return nil })
			conn := dialTestRTC(t, browser, n.key.ID())
			checkWatchWelcome(t, conn)
			entry := sesAddEntry(guest, guest.ID(), 1, guest.ID(), "browser", "Watcher")
			mustNoErr(t, conn.Send(proto.Devlog{Type: "devlog", User: guest.ID(), Entries: []proto.Envelope{entry}}))
			checkWatchStart(t, conn, group, first)
			mustEqual(t, n.logs.Known(guest.ID()), false)
			endWatchGrant(t, n.host, group, first, guest.ID())
			mustEqual(t, n.host.Watching(guest.ID()), true)
			checkWatchStart(t, conn, group, second)
			if known {
				log, err := identity.Replay(guest.ID(), []proto.Envelope{entry})
				mustNoErr(t, err)
				n.logs.dvlKeep(log, nil)
			}
			endWatchGrant(t, n.host, group, second, guest.ID())
			mustEqual(t, n.host.Watching(guest.ID()), false)
			mustEqual(t, n.knownPeer(guest.ID()), known)
			if known {
				checkWatchWelcome(t, conn)
				return
			}
			select {
			case <-conn.Done():
			case <-time.After(5 * time.Second):
				t.Fatal(timedOut(5*time.Second, "the watcher's connection to close after the last grant", nil))
			}
		})
	}
}

func checkWatchWelcome(t *testing.T, conn *peer.Connection) {
	t.Helper()
	raw, err := conn.Request(t.Context(), func(id int64) any {
		return proto.Hello{Request: proto.Request{Type: "hello", ID: id}, V: wireVersion, Kind: "browser", Name: "Watcher", Addrs: []string{}}
	})
	mustNoErr(t, err)
	var welcome proto.Welcome
	mustNoErr(t, proto.Decode(raw, &welcome))
	mustEqual(t, welcome.Owner, false)
	mustEqual(t, welcome.Groups, []proto.GroupSummary{})
}

func checkWatchStart(t *testing.T, conn *peer.Connection, group, member string) {
	t.Helper()
	raw, err := conn.Request(t.Context(), func(id int64) any {
		return proto.WatchStart{Request: proto.Request{Type: "watch.start", ID: id}, Group: proto.ID(group), Member: proto.ID(member)}
	})
	mustNoErr(t, err)
	var refusal proto.ErrorResponse
	if proto.Decode(raw, &refusal) == nil {
		t.Fatalf("watch.start answered %s: %s", refusal.Err.Code, refusal.Err.Message)
	}
	var ok proto.Success
	mustNoErr(t, proto.Decode(raw, &ok))
	mustEqual(t, ok.OK, proto.True(true))
}

func endWatchGrant(t *testing.T, h *host.Host, group, member, user string) {
	t.Helper()
	_, err := host.Surface["watch.end"](t.Context(), h, nil, "", json.RawMessage(dvlMustEncode(proto.WatchEnd{HostCommand: proto.HostCommand{Type: "watch.end", Nonce: proto.NewNonce()}, Group: proto.ID(group), Member: proto.ID(member), User: user})))
	mustNoErr(t, err)
}

func dialBrowserPTYChannel(t *testing.T, n *nodeRuntime, browserKey identity.Key, label string) (*webrtc.DataChannel, <-chan []byte, <-chan struct{}, <-chan struct{}) {
	t.Helper()
	var iceServers []proto.ICEServer
	mustNoErr(t, json.Unmarshal([]byte(startLoopbackTURN(t)), &iceServers))
	toBrowser := make(chan proto.Envelope, 64) // single reader: candidate/answer pump below
	route := peer.Route{
		ID:   "pty-test",
		ICE:  iceServers,
		Send: func(_ context.Context, _ string, env proto.Envelope) error { toBrowser <- env; return nil },
	}
	att := &pairAttempt{
		peer: proto.Pair{Key: browserKey.ID()}, link: PairLink{Expires: time.Now().Add(time.Hour).UnixMilli()},
		cancel: func() {}, outcome: make(chan error, 1), routes: []peer.Route{route},
	}
	n.pairer.mu.Lock()
	n.pairer.attempts[att] = true
	n.pairer.mu.Unlock()

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{
		ICEServers:         []webrtc.ICEServer{{URLs: iceServers[0].URLs, Username: iceServers[0].Username, Credential: iceServers[0].Credential}},
		ICETransportPolicy: webrtc.ICETransportPolicyRelay,
	})
	mustNoErr(t, err)
	t.Cleanup(func() { pc.Close() })
	_, err = pc.CreateDataChannel("ctl", nil)
	mustNoErr(t, err)
	ptyDC, err := pc.CreateDataChannel(label, nil)
	mustNoErr(t, err)
	opened := make(chan struct{}) // single reader: dialBrowserPTYChannel
	closed := make(chan struct{})
	recvCh := make(chan []byte, 32) // single reader: waitPTYBytes
	ptyDC.OnOpen(func() { close(opened) })
	ptyDC.OnClose(func() { close(closed) })
	ptyDC.OnMessage(func(m webrtc.DataChannelMessage) { recvCh <- m.Data })

	connID := string(sesID("pty-conn"))
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c != nil {
			sendBrowserSignal(t.Context(), n.peer, route, browserKey, n.key.ID(), connID, proto.ICECandidate{
				SignalHeader: browserSigHdr(n.key.ID(), connID, "ice"), Candidate: c.ToJSON().Candidate, MID: c.SDPMid,
			})
		}
	})
	offer, err := pc.CreateOffer(nil)
	mustNoErr(t, err)
	mustNoErr(t, pc.SetLocalDescription(offer))
	mustNoErr(t, sendBrowserSignal(t.Context(), n.peer, route, browserKey, n.key.ID(), connID, proto.Offer{
		SignalHeader: browserSigHdr(n.key.ID(), connID, "offer"), SDP: offer.SDP,
	}))
	go applyNodeSignals(t.Context(), pc, toBrowser)
	return ptyDC, recvCh, opened, closed
}

func browserSigHdr(to, connID, kind string) proto.SignalHeader {
	return proto.SignalHeader{
		PayloadHeader: proto.PayloadHeader{Type: kind, Nonce: proto.NewNonce(), Timestamp: time.Now().UnixMilli(), To: to},
		Conn:          connID,
	}
}

func sendBrowserSignal(ctx context.Context, p *peer.Peer, route peer.Route, key identity.Key, _, _ string, msg any) error {
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	env := key.Sign(string(raw))
	envRaw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return p.Receive(ctx, route, proto.Route{Type: "from", Key: key.ID(), Env: envRaw})
}

func applyNodeSignals(ctx context.Context, pc *webrtc.PeerConnection, in <-chan proto.Envelope) {
	var pending []webrtc.ICECandidateInit
	answered := false
	for {
		select {
		case <-ctx.Done():
			return
		case env := <-in:
			answered, pending = applyOneNodeSignal(pc, env, answered, pending)
		}
	}
}

func applyOneNodeSignal(pc *webrtc.PeerConnection, env proto.Envelope, answered bool, pending []webrtc.ICECandidateInit) (bool, []webrtc.ICECandidateInit) {
	var ans proto.Answer
	if !answered && proto.Decode([]byte(env.Payload), &ans) == nil && ans.Type == "answer" {
		pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: ans.SDP})
		for _, c := range pending {
			pc.AddICECandidate(c)
		}
		return true, nil
	}
	var ice proto.ICECandidate
	if proto.Decode([]byte(env.Payload), &ice) == nil && ice.Type == "ice" {
		init := webrtc.ICECandidateInit{Candidate: ice.Candidate, SDPMid: &ice.MID}
		if !answered {
			return false, append(pending, init)
		}
		pc.AddICECandidate(init)
	}
	return answered, pending
}

func waitPTYBytes(t *testing.T, recvCh <-chan []byte, sub string) {
	t.Helper()
	var buf strings.Builder
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for !strings.Contains(buf.String(), sub) {
		select {
		case b := <-recvCh:
			buf.Write(b)
		case <-timer.C:
			t.Fatal(timedOut(10*time.Second, fmt.Sprintf("%q in the PTY output", sub), []string{buf.String()}))
		}
	}
}

// The running node hosts the room of an open code on its own handler and on
// each rendezvous: when the code is made, when a rendezvous connects, when
// that connection is made again and when the node starts (A9.49).
func TestNodeHostsItsCodes(t *testing.T) {
	dir := socketRoot(t)
	n, err := openNode(t.Context(), dir)
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	admin, group := adoptTestBrowser(t, n), sesID("node-code-group")
	owner := startAdoptedConn(t, n, admin.ID())
	ph := &pairHarness{pairer: n.pairer, nodeKey: n.key, clock: newPairClock(time.Now())}
	create := proto.GroupCreate{
		GroupCommand: proto.GroupCommand{HomeCommand: inviteCommand(ph, "group", group, ""), Op: "create"},
		Name:         "Group", MemberName: "Admin",
	}
	create.Nonce = group
	sendInviteCmd(owner, admin, 7, create)
	mustEqual(t, bool(inviteJoinResult(t, owner).OK), true)
	hours := 24
	sendInviteCmd(owner, admin, 8, proto.Code{HomeCommand: inviteCommand(ph, "code", group, "node-code-new"), Op: "new", Hours: &hours})
	secret, err := identity.ParseSecret(inviteJoinResult(t, owner).Code)
	mustNoErr(t, err)
	local := func(n *nodeRuntime) string { return "ws://127.0.0.1:" + strconv.Itoa(n.httpPort) + "/rv" }
	waitHosted(t, local(n), secret, n.key.ID())

	rv := startRV(t)
	mustNoErr(t, n.saveRendezvous([]string{rv}))
	n.syncRendezvous()
	waitHosted(t, rv, secret, n.key.ID())
	first := n.remoteRVPaths()[0]
	first.Close()
	waitCond(t, func() bool {
		paths := n.remoteRVPaths()
		return len(paths) == 1 && paths[0] != first
	})
	waitHosted(t, rv, secret, n.key.ID())

	// A person who types the code there is let in by the running node.
	guest := sesKey("node-code-guest")
	path, err := peer.Dial(t.Context(), rv, guest)
	mustNoErr(t, err)
	t.Cleanup(func() { path.Close() })
	typeInRoom(t, path, guest, secret)
	waitCond(t, func() bool { return n.knownPeer(guest.ID()) })
	ctl := newFakeCtl()
	n.spawn("test", func() { n.pairer.Serve(n.ctx, guest.ID(), ctl) })
	mustEqual(t, codeHello(t, ctl).Join, string(group))
	ctl.push(proto.Devlog{Type: "devlog", User: guest.ID(), Entries: []proto.Envelope{sesAddEntry(guest, guest.ID(), 1, guest.ID(), "browser", "Guest")}})
	sendInviteCmd(ctl, guest, 2, proto.Join{HomeCommand: inviteCommand(ph, "join", group, "node-code-join"), Name: "Guest"})
	mustEqual(t, inviteJoinResult(t, ctl), proto.CmdResult{Success: proto.Success{Re: 2, OK: true}})

	n.Close()
	n, err = openNode(t.Context(), dir)
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	waitHosted(t, local(n), secret, n.key.ID())
	waitHosted(t, rv, secret, n.key.ID())
	owner = startAdoptedConn(t, n, admin.ID())
	sendInviteCmd(owner, admin, 9, proto.Code{HomeCommand: inviteCommand(ph, "code", group, "node-code-off"), Op: "off"})
	mustEqual(t, bool(inviteJoinResult(t, owner).OK), true)
	waitHosted(t, local(n), secret, "")
	waitHosted(t, rv, secret, "")
}

type syncOutBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncOutBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncOutBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type failingOut struct{ err error }

func (f failingOut) Write([]byte) (int, error) { return 0, f.err }

func stubPortFreeForeground(t *testing.T) context.CancelFunc {
	t.Helper()
	savedPeer, savedTCP, savedFg := peerListen, tcpListen, foregroundContext
	t.Cleanup(func() {
		peerListen, tcpListen, foregroundContext = savedPeer, savedTCP, savedFg
	})
	peerListen = func(_, _ int, id string) (*peer.Sockets, error) {
		return peer.Listen(0, 0, id)
	}
	tcpListen = func(network, addr string) (net.Listener, error) {
		return savedTCP(network, strings.Replace(addr, strconv.Itoa(defaultWebPort), "0", 1))
	}
	ctx, cancel := context.WithCancel(t.Context())
	foregroundContext = func() (context.Context, context.CancelFunc) { return ctx, func() {} }
	return cancel
}

func assertRunningURLLine(t *testing.T, got string) int {
	t.Helper()
	const prefix = "SoloDawn node is running: http://localhost:"
	body, hasEnd := strings.CutSuffix(got, "\n")
	portStr, hasPre := strings.CutPrefix(body, prefix)
	port, err := strconv.Atoi(portStr)
	if !hasEnd || !hasPre || err != nil || port <= 0 {
		t.Fatalf("foreground stdout = %q, want %q<port>\\n", got, prefix)
	}
	return port
}

func TestForegroundPrintsRunningURL(t *testing.T) {
	dir := nodeTestDir(t)
	cancel := stubPortFreeForeground(t)
	var out syncOutBuf
	errCh := make(chan error, 1) // single reader: TestForegroundPrintsRunningURL
	go func() { errCh <- Foreground(&out) }()
	waitCond(t, func() bool {
		return (Command{Cmd: "status"}).send(dir, io.Discard) == nil && out.String() != ""
	})
	port := assertRunningURLLine(t, out.String())
	checkLocalWebServer(t, port)
	cancel()
	mustNoErr(t, <-errCh)
	logBytes, err := os.ReadFile(filepath.Join(dir, "logs", "node.log"))
	mustNoErr(t, err)
	if strings.Contains(string(logBytes), "SoloDawn node is running") {
		t.Fatalf("node.log unexpectedly recorded foreground stdout line: %s", logBytes)
	}
}

func TestForegroundWritesErrorWhenStdoutFails(t *testing.T) {
	_ = stubPortFreeForeground(t)
	_, err := openNodeOut(t.Context(), socketRoot(t), failingOut{err: io.ErrClosedPipe})
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("openNodeOut stdout failure = %v, want %v", err, io.ErrClosedPipe)
	}
}

func TestForegroundAndRunNodePortFree(t *testing.T) {
	badDir := socketRoot(t)
	mustNoErr(t, os.WriteFile(filepath.Join(badDir, "logs"), []byte("x"), 0o600))
	if err := runNodeOut(t.Context(), badDir, nil, io.Discard); err == nil {
		t.Fatal("expected runNodeOut stepLog error")
	}
	if _, err := openNode(t.Context(), badDir); err == nil {
		t.Fatal("expected openNode stepLog error")
	}
	cancel := stubPortFreeForeground(t)
	sigDir := socketRoot(t)
	sigL := openSocket(t, sigDir)
	sigErr := make(chan error, 1) // single reader: TestForegroundAndRunNodePortFree
	go func() { sigErr <- runForegroundNode(sigDir, sigL, io.Discard) }()
	waitCond(t, func() bool {
		return (Command{Cmd: "status"}).send(sigDir, io.Discard) == nil
	})
	cancel()
	mustNoErr(t, <-sigErr)
}
