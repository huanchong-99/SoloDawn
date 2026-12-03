package node

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/peer"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// acctServer is a rendezvous that says ready, and then hands over each frame
// it reads and writes each frame it is given.
type acctServer struct {
	got  chan string
	send chan string
}

func startAcctServer(t *testing.T, ready string) (*acctServer, string) {
	t.Helper()
	s := &acctServer{got: make(chan string, 64), send: make(chan string, 64)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ctx := r.Context()
		ws.Write(ctx, websocket.MessageText, []byte(`{"t":"challenge","nonce":"n"}`))
		if _, _, err := ws.Read(ctx); err != nil {
			return
		}
		ws.Write(ctx, websocket.MessageText, []byte(ready))
		go func() {
			for f := range s.send {
				ws.Write(ctx, websocket.MessageText, []byte(f))
			}
		}()
		for {
			_, raw, err := ws.Read(ctx)
			if err != nil {
				return
			}
			s.got <- string(raw)
		}
	}))
	t.Cleanup(srv.Close)
	return s, "ws" + strings.TrimPrefix(srv.URL, "http")
}

func (s *acctServer) next(t *testing.T) string {
	t.Helper()
	select {
	case f := <-s.got:
		return f
	case <-time.After(5 * time.Second):
		t.Fatal("no frame from the node")
	}
	panic("unreachable")
}

func acctDevlogFrame(user string, entries ...proto.Envelope) string {
	return string(dvlMustEncode(proto.Devlog{Type: "devlog", User: user, Entries: entries}))
}

type acctNode struct {
	n                         *nodeRuntime
	logs                      *Logs
	nodeKey, ownerKey, newKey identity.Key
}

// newAcctNode is a node owned by a person whose log has the person's browser
// and the node, with its sessions telling it of every change of a log.
func newAcctNode(t *testing.T) acctNode {
	t.Helper()
	db := sesOpenStore(t)
	a := acctNode{nodeKey: sesKey("node"), ownerKey: sesKey("owner"), newKey: sesKey("tablet")}
	a.logs = seedOwnedLogs(t, db, a.nodeKey, a.ownerKey)
	now := time.UnixMilli(1763600000000)
	loop, h := newTestHomeAndHost(t, db, a.nodeKey, a.logs, now, nil)
	a.n = &nodeRuntime{ctx: t.Context(), db: db, logs: a.logs, host: h, rvPaths: map[string]*peer.Path{}}
	a.n.sessions = NewSessions(SessionConfig{ID: a.nodeKey.ID(), Store: db, Logs: a.logs, Home: loop, Host: h, OnLog: a.n.acctLog, Now: func() time.Time { return now }})
	return a
}

func (a acctNode) dial(t *testing.T, url string) *peer.Path {
	t.Helper()
	path, err := peer.Dial(t.Context(), url, a.nodeKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { path.Close() })
	a.n.mu.Lock()
	a.n.rvPaths[url] = path
	a.n.mu.Unlock()
	return path
}

func (a acctNode) serve(t *testing.T, path *peer.Path) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); path.Serve(ctx, nil, a.n.rvEvents(ctx, path)) }()
	t.Cleanup(func() { cancel(); path.Close(); <-done })
}

func TestAccountServiceGetsTheOwnersLogAndItsNewEntries(t *testing.T) {
	a := newAcctNode(t)
	srv, url := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	path := a.dial(t, url)
	owner := a.ownerKey.ID()
	a.n.acctHello(path)
	mustEqual(t, srv.next(t), `{"t":"acct","user":"`+owner+`"}`)
	mustEqual(t, srv.next(t), acctDevlogFrame(owner, a.logs.Log(owner).Entries...))

	e3 := sesAddEntry(a.ownerKey, owner, 3, a.newKey.ID(), "browser", "tablet")
	mustNoErr(t, a.logs.dvlReceive(proto.Devlog{Type: "devlog", User: owner, Entries: []proto.Envelope{e3}}, nil))
	mustEqual(t, srv.next(t), acctDevlogFrame(owner, e3))

	a.n.acctLog(owner, nil, true)
	mustEqual(t, srv.next(t), `{"t":"acct","user":"`+owner+`"}`)
	mustEqual(t, srv.next(t), acctDevlogFrame(owner, a.logs.Log(owner).Entries...))
}

func TestNodeSendsNoOtherPersonsLog(t *testing.T) {
	a := newAcctNode(t)
	srv, url := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	path := a.dial(t, url)
	a.n.acctHello(path)
	srv.next(t)
	srv.next(t)
	other := sesKey("member")
	a.n.acctLog(other.ID(), []proto.Envelope{sesAddEntry(other, other.ID(), 1, other.ID(), "browser", "m")}, false)
	mustNoErr(t, path.Write(t.Context(), proto.RVFrame{Type: "mark"}))
	mustEqual(t, srv.next(t), `{"t":"mark"}`)
}

func TestNodeAppliesTheServicesDevlogOnlyToTheOwnersKeptLog(t *testing.T) {
	a := newAcctNode(t)
	srv, url := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	path := a.dial(t, url)
	a.n.acctHello(path)
	srv.next(t)
	srv.next(t)
	a.serve(t, path)
	owner := a.ownerKey.ID()
	other := sesKey("stranger")

	// A frame for another person is dropped, and starts no log.
	srv.send <- acctDevlogFrame(other.ID(), sesAddEntry(other, other.ID(), 1, other.ID(), "browser", "s"))
	// An invalid append (a gap in the versions) and a malformed frame change nothing.
	srv.send <- acctDevlogFrame(owner, sesAddEntry(a.ownerKey, owner, 9, a.newKey.ID(), "browser", "gap"))
	srv.send <- `{"t":"devlog","user":"` + owner + `","entries":5}`
	// A valid append is applied, and passed on to the service as a new entry.
	e3 := sesAddEntry(a.ownerKey, owner, 3, a.newKey.ID(), "browser", "tablet")
	srv.send <- acctDevlogFrame(owner, e3)
	mustEqual(t, srv.next(t), acctDevlogFrame(owner, e3))
	if !a.logs.IsOwner(a.newKey.ID()) || len(a.logs.Log(owner).Entries) != 3 || a.logs.Log(other.ID()) != nil {
		t.Fatalf("logs after the service's frames: owner %d entries, stranger %v", len(a.logs.Log(owner).Entries), a.logs.Log(other.ID()))
	}
}

func TestServiceDevlogOfAnUnknownPersonStartsNoLog(t *testing.T) {
	a := newAcctNode(t)
	other := sesKey("stranger")
	a.n.acctDevlog([]byte(acctDevlogFrame(other.ID(), sesAddEntry(other, other.ID(), 1, other.ID(), "browser", "s"))))
	if a.logs.Log(other.ID()) != nil || a.logs.Known(other.ID()) {
		t.Fatal("a log was started from the service's frame")
	}
}

func TestServiceDevlogThatCannotBeStoredIsReported(t *testing.T) {
	a := newAcctNode(t)
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	owner := a.ownerKey.ID()
	mustNoErr(t, a.n.db.Write(func(tx *store.Tx) error { _, err := tx.Exec("DROP TABLE device_log"); return err }))
	a.n.acctDevlog([]byte(acctDevlogFrame(owner, sesAddEntry(a.ownerKey, owner, 3, a.newKey.ID(), "browser", "tablet"))))
	if !strings.Contains(buf.String(), "node: device log from the account service: ") || a.logs.IsOwner(a.newKey.ID()) {
		t.Fatalf("log = %q", buf.String())
	}
}

func TestRelayTerminalNeedsPTYFromEveryRendezvous(t *testing.T) {
	a := newAcctNode(t)
	mustEqual(t, RelayTerminal(nil), false)
	_, withPTY := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"pty":true}`)
	paths := []*peer.Path{a.dial(t, withPTY)}
	mustEqual(t, RelayTerminal(paths), true)
	_, without := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600}`)
	mustEqual(t, RelayTerminal(append(paths, a.dial(t, without))), false)
	mustEqual(t, a.n.relayTerminal(), false)
}
