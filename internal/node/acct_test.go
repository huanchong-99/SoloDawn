package node

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/home"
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
	a.n = &nodeRuntime{ctx: t.Context(), db: db, logs: a.logs, loop: loop, host: h, rvPaths: map[string]*peer.Path{}}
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

	a.n.acctLog(owner, nil, true, nil)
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
	a.n.acctLog(other.ID(), []proto.Envelope{sesAddEntry(other, other.ID(), 1, other.ID(), "browser", "m")}, false, nil)
	mustNoErr(t, path.Write(t.Context(), proto.RVFrame{Type: "mark"}))
	mustEqual(t, srv.next(t), `{"t":"mark"}`)
}

func TestNodeAppliesTheServicesDevlogOnlyToTheOwnersKeptLog(t *testing.T) {
	a := newAcctNode(t)
	srv, url := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	path := a.dial(t, url)
	second, secondURL := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	secondPath := a.dial(t, secondURL)
	for _, p := range []*peer.Path{path, secondPath} {
		a.n.acctHello(p)
	}
	for range 2 {
		srv.next(t)
		second.next(t)
	}
	a.serve(t, path)
	owner := a.ownerKey.ID()
	other := sesKey("stranger")

	// A frame for another person is dropped, and starts no log.
	srv.send <- acctDevlogFrame(other.ID(), sesAddEntry(other, other.ID(), 1, other.ID(), "browser", "s"))
	// An invalid append (a gap in the versions) and a malformed frame change nothing.
	srv.send <- acctDevlogFrame(owner, sesAddEntry(a.ownerKey, owner, 9, a.newKey.ID(), "browser", "gap"))
	srv.send <- `{"t":"devlog","user":"` + owner + `","entries":5}`
	// A valid append is applied, and passed on to the other service but not
	// back to the one that sent it.
	e3 := sesAddEntry(a.ownerKey, owner, 3, a.newKey.ID(), "browser", "tablet")
	srv.send <- acctDevlogFrame(owner, e3)
	mustEqual(t, second.next(t), acctDevlogFrame(owner, e3))
	mustNoErr(t, path.Write(t.Context(), proto.RVFrame{Type: "mark"}))
	mustEqual(t, srv.next(t), `{"t":"mark"}`)
	if !a.logs.IsOwner(a.newKey.ID()) || len(a.logs.Log(owner).Entries) != 3 || a.logs.Log(other.ID()) != nil {
		t.Fatalf("logs after the service's frames: owner %d entries, stranger %v", len(a.logs.Log(owner).Entries), a.logs.Log(other.ID()))
	}
}

func TestServiceDevlogOfAnUnknownPersonStartsNoLog(t *testing.T) {
	a := newAcctNode(t)
	other := sesKey("stranger")
	a.n.acctDevlog(nil, []byte(acctDevlogFrame(other.ID(), sesAddEntry(other, other.ID(), 1, other.ID(), "browser", "s"))))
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
	a.n.acctDevlog(nil, []byte(acctDevlogFrame(owner, sesAddEntry(a.ownerKey, owner, 3, a.newKey.ID(), "browser", "tablet"))))
	if !strings.Contains(buf.String(), "node: device log from the account service: ") || a.logs.IsOwner(a.newKey.ID()) {
		t.Fatalf("log = %q", buf.String())
	}
}

func TestRelayTerminalNeedsPTYFromEveryConfiguredRendezvous(t *testing.T) {
	a := newAcctNode(t)
	_, withPTY := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"pty":true}`)
	_, without := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600}`)
	mustEqual(t, a.n.relayTerminal(), false) // no rendezvous configured

	mustNoErr(t, a.n.saveRendezvous([]string{withPTY}))
	mustEqual(t, a.n.relayTerminal(), false) // not connected yet
	a.dial(t, withPTY)
	mustEqual(t, a.n.relayTerminal(), true)

	mustNoErr(t, a.n.saveRendezvous([]string{withPTY, without}))
	mustEqual(t, a.n.relayTerminal(), false) // the second is connecting
	a.dial(t, without)
	mustEqual(t, a.n.relayTerminal(), false) // the second did not say pty
}

// A revoke the account service sends ends the revoked browser's connection,
// as one from a browser does.
func TestServiceRevokeDisconnectsTheRevokedDevice(t *testing.T) {
	n, err := openNode(t.Context(), socketRoot(t))
	mustNoErr(t, err)
	t.Cleanup(n.Close)
	owner, second := adoptTestBrowser(t, n), sesKey("second-browser")
	_, err = n.logs.dvlCommit(owner.ID(), []proto.Envelope{sesAddEntry(owner, owner.ID(), 3, second.ID(), "browser", "Second")})
	mustNoErr(t, err)
	revoked := startAdoptedConn(t, n, second.ID())
	n.acctDevlog(nil, []byte(acctDevlogFrame(owner.ID(), sesRevokeEntry(owner, owner.ID(), 4, second.ID()))))
	select {
	case <-revoked.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("a device the service revoked stayed connected")
	}
}

type acctPushTransport struct{ base http.RoundTripper }

func (tr acctPushTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = "127.0.0.1:" + req.URL.Port()
	return tr.base.RoundTrip(clone)
}

type acctPushPeer struct {
	replies chan any
	done    chan struct{}
}

func (p *acctPushPeer) Send(frame any) error { p.replies <- frame; return nil }
func (p *acctPushPeer) Close()               { close(p.done) }
func (p *acctPushPeer) Done() <-chan struct{} {
	return p.done
}

func acctPushCmd(t *testing.T, loop *home.Loop, dev identity.Key, body any) {
	t.Helper()
	raw, err := json.Marshal(body)
	mustNoErr(t, err)
	peerConn := &acctPushPeer{replies: make(chan any, 4), done: make(chan struct{})}
	conn := loop.Attach(dev.ID(), peerConn)
	loop.Cmd(conn, 1, dev.Sign(string(raw)))
	<-peerConn.replies
	loop.Detach(conn)
	<-conn.Gone()
}

func acctPushKeys(t *testing.T, seed byte, srvURL string) (proto.PushSubscription, proto.VAPIDKeys) {
	t.Helper()
	ua, err := ecdh.P256().NewPrivateKey(bytes.Repeat([]byte{seed}, 32))
	mustNoErr(t, err)
	vp, err := ecdh.P256().NewPrivateKey(bytes.Repeat([]byte{seed + 1}, 32))
	mustNoErr(t, err)
	u, err := url.Parse(srvURL)
	mustNoErr(t, err)
	return proto.PushSubscription{
			Endpoint: "https://push.test:" + u.Port() + "/login",
			P256DH:   base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()),
			Auth:     base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{seed + 2}, 16)),
		}, proto.VAPIDKeys{
			Public:  base64.RawURLEncoding.EncodeToString(vp.PublicKey().Bytes()),
			Private: base64.RawURLEncoding.EncodeToString(vp.Bytes()),
		}
}

func TestNodeLoginFrameRemindsOfflineBrowser(t *testing.T) {
	a := newAcctNode(t)
	pushed := make(chan []byte, 4)
	pushSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		pushed <- body
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(pushSrv.Close)

	now := time.UnixMilli(1763600000000)
	loop, err := home.StartLoop(home.LoopConfig{
		Store: a.n.db, Home: a.nodeKey.ID(), OwnerFn: a.logs.Owner,
		Logs: a.logs.Log, Tables: home.NodeTables(), Now: func() time.Time { return now },
		PushClient: &http.Client{Transport: acctPushTransport{http.DefaultTransport}},
	})
	mustNoErr(t, err)
	t.Cleanup(loop.Close)
	a.n.loop = loop

	gid := proto.ID("rZNvy-1jH6Z-BcPqA5U5BQ")
	acctPushCmd(t, loop, a.ownerKey, proto.GroupCreate{
		GroupCommand: proto.GroupCommand{HomeCommand: proto.HomeCommand{Type: "group", Nonce: gid, Timestamp: now.UnixMilli(), Group: gid}, Op: "create"},
		Name:         "Website", MemberName: "Owner",
	})
	sub, vapid := acctPushKeys(t, 7, pushSrv.URL)
	acctPushCmd(t, loop, a.ownerKey, proto.PushOn{
		HomeCommand: proto.HomeCommand{Type: "push", Nonce: proto.ID("w8X1r2T3u4V5w6X7y8Z9aA"), Timestamp: now.UnixMilli(), Group: gid},
		Sub:         sub, VAPID: vapid, On: []string{},
	})

	srv, srvURL := startAcctServer(t, `{"t":"ready","ice":[],"ttl":3600,"acct":true}`)
	path := a.dial(t, srvURL)
	a.n.acctHello(path)
	srv.next(t)
	srv.next(t)
	a.serve(t, path)

	owner := a.ownerKey.ID()
	other := sesKey("stranger").ID()
	srv.send <- `{"t":"login","id":"bad","user":"` + owner + `"}`
	srv.send <- `{"t":"login","id":"WFMR02B3EruQAnjuP8MuJQ","user":"` + other + `","k":"` + a.newKey.ID() + `","device":"tablet","browser":"Firefox","zone":"Asia/Bangkok","at":1763600000000}`
	srv.send <- `{"t":"login","id":"WFMR02B3EruQAnjuP8MuJQ","user":"` + owner + `","k":"` + a.newKey.ID() + `","device":"tablet","browser":"Firefox","zone":"Asia/Bangkok","at":1763600000000}`
	srv.send <- `{"t":"login","id":"WFMR02B3EruQAnjuP8MuJQ","user":"` + owner + `","k":"` + a.newKey.ID() + `","device":"tablet","browser":"Firefox","zone":"Asia/Bangkok","at":1763600000000}`
	select {
	case <-pushed:
	case <-time.After(5 * time.Second):
		t.Fatal("offline browser did not receive login reminder")
	}
	mustNoErr(t, path.Write(t.Context(), proto.RVFrame{Type: "mark"}))
	mustEqual(t, srv.next(t), `{"t":"mark"}`)
	select {
	case extra := <-pushed:
		t.Fatalf("unexpected extra push: %d bytes", len(extra))
	case <-time.After(50 * time.Millisecond):
	}
}
