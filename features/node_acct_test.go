//go:build acceptance

package features

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/node/nodetest"
	"github.com/huanchong-99/SoloDawn/internal/peer"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["node_acct"] = nodeAcctSteps
}

// acctRV stands in for a rendezvous with accounts: it passes every frame on
// to a rendezvous without them, adds acct to ready and to the answers to ice,
// and keeps the acct and devlog frames each device sends.
type acctRV struct {
	url  string
	mu   sync.Mutex
	sent map[string]chan acctSent // by device id
}

type acctSent struct {
	conn  *websocket.Conn
	frame string
}

func startAcctRV(cleanup func(func()), backURL string) *acctRV {
	rv := &acctRV{sent: map[string]chan acctSent{}}
	front := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { rv.serve(rw, r, backURL) }))
	cleanup(front.Close)
	rv.url = "ws" + strings.TrimPrefix(front.URL, "http") + "/rv"
	return rv
}

func (rv *acctRV) of(device string) chan acctSent {
	rv.mu.Lock()
	defer rv.mu.Unlock()
	if rv.sent[device] == nil {
		rv.sent[device] = make(chan acctSent, 256)
	}
	return rv.sent[device]
}

func (rv *acctRV) serve(rw http.ResponseWriter, r *http.Request, backURL string) {
	client, err := websocket.Accept(rw, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer client.CloseNow()
	back, _, err := websocket.Dial(r.Context(), backURL, &websocket.DialOptions{HTTPClient: http.DefaultClient})
	if err != nil {
		return
	}
	defer back.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go pumpAcceptanceWS(ctx, cancel, back, client, saying("acct"))
	var device string
	for {
		typ, msg, err := client.Read(ctx)
		if err != nil {
			return
		}
		var f proto.Auth
		json.Unmarshal(msg, &f)
		switch f.Type {
		case "auth":
			device = f.Key
		case "acct", "devlog":
			rv.of(device) <- acctSent{client, string(msg)}
			continue
		}
		if back.Write(ctx, typ, msg) != nil {
			return
		}
	}
}

// next returns the first frame device sends from now on that match accepts.
func (rv *acctRV) next(ctx context.Context, device, what string, match func(acctSent) bool) (acctSent, error) {
	for {
		s, err := recvCtx(ctx, rv.of(device), what, nil)
		if err != nil || match(s) {
			return s, err
		}
	}
}

type nodeAcctWorld struct {
	f       fixtures
	cleanup func(func())
	n       *nodeScenarioWorld
	rv      *acctRV
	node    *runningNodeProc
	nodeID  string
	conn    *peer.Connection
	tablet  proto.Envelope
	phone   proto.Envelope
}

func nodeAcctSteps(sc *godog.ScenarioContext, f fixtures) {
	w := &nodeAcctWorld{f: f, cleanup: afterScenario(sc)}
	sc.Step(`^a node paired by its owner over a rendezvous that says acct$`, w.givenPairedNode)
	sc.Step(`^the node sends that rendezvous acct naming its owner and then its owner's whole log$`, w.thenNamesOwnerAndSendsLog)
	sc.Step(`^the owner's browser adds a tablet to the owner's log over its ctl connection$`, w.whenBrowserAddsTablet)
	sc.Step(`^the node sends that rendezvous a devlog holding just the tablet's entry$`, w.thenSendsTabletEntry)
	sc.Step(`^that rendezvous sends the node a devlog of another person, an append signed by no device of the owner, and a valid append of a tablet$`, w.whenServiceSendsDevlogs)
	sc.Step(`^the node keeps (\d+) entries of its owner's log and no log of the other person$`, w.thenNodeKeeps)
	sc.Step(`^the owner's browser adds a phone to the owner's log over its ctl connection$`, w.whenBrowserAddsPhone)
	sc.Step(`^the next devlog the node sends that rendezvous after the owner's whole log holds just the phone's entry, so the tablet's entry did not go back$`, w.thenSendsOnlyPhoneEntry)
}

func (w *nodeAcctWorld) owner() identity.Key { return w.n.browser.key }

func (w *nodeAcctWorld) givenPairedNode() error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	w.cleanup(cancel)
	back, err := startAcceptanceRelayRV(w.cleanup)
	if err != nil {
		return err
	}
	w.rv = startAcctRV(w.cleanup, back)
	w.n = &nodeScenarioWorld{f: w.f, cleanup: w.cleanup, ctx: ctx, rvURL: w.rv.url}
	if w.node, err = startAcceptanceNode(w.f.t, w.f.bin, w.cleanup); err != nil {
		return err
	}
	b, err := newPeerBrowser(ctx, w.cleanup, exampleKey("acct-owner-browser"), w.rv.url, nil)
	if err != nil {
		return err
	}
	w.n.browser = b
	w.n.entries = []proto.Envelope{
		nodetest.SignDeviceAdd(b.key, b.key.ID(), 1, "browser", "Owner Browser", b.key.ID(), time.Now().UnixMilli()),
	}
	if w.conn, err = w.n.pairRunningNode(w.node, "alpha"); err != nil {
		return err
	}
	w.nodeID = w.conn.Device
	w.tablet = nodetest.SignDeviceAdd(b.key, b.key.ID(), len(w.n.entries)+1, "browser", "Tablet", exampleKey("acct-tablet").ID(), time.Now().UnixMilli())
	w.phone = nodetest.SignDeviceAdd(b.key, b.key.ID(), len(w.n.entries)+2, "browser", "Phone", exampleKey("acct-phone").ID(), time.Now().UnixMilli())
	return nil
}

// named waits for the node's acct frame that names its owner.
func (w *nodeAcctWorld) named() (acctSent, error) {
	want := `{"t":"acct","user":"` + w.owner().ID() + `"}`
	return w.rv.next(w.n.ctx, w.nodeID, "the node's acct naming its owner", func(s acctSent) bool { return s.frame == want })
}

func acctDevlogHolds(s acctSent, user string, entries []proto.Envelope) bool {
	var dl proto.Devlog
	return proto.Decode([]byte(s.frame), &dl) == nil && dl.Type == "devlog" && dl.User == user && reflect.DeepEqual(dl.Entries, entries)
}

func (w *nodeAcctWorld) thenNamesOwnerAndSendsLog() error {
	acct, err := w.named()
	if err != nil {
		return err
	}
	log, err := w.rv.next(w.n.ctx, w.nodeID, "the owner's log after acct", func(s acctSent) bool { return s.conn == acct.conn })
	if err != nil {
		return err
	}
	if !acctDevlogHolds(log, w.owner().ID(), w.n.entries) {
		return fmt.Errorf("after acct the node sent %s, want the owner's %d entries", log.frame, len(w.n.entries))
	}
	return nil
}

func (w *nodeAcctWorld) whenBrowserAddsTablet() error {
	return w.conn.Send(proto.Devlog{Type: "devlog", User: w.owner().ID(), Entries: []proto.Envelope{w.tablet}})
}

func (w *nodeAcctWorld) thenSendsTabletEntry() error {
	_, err := w.rv.next(w.n.ctx, w.nodeID, "a devlog of just the tablet's entry", func(s acctSent) bool {
		return acctDevlogHolds(s, w.owner().ID(), []proto.Envelope{w.tablet})
	})
	return err
}

func (w *nodeAcctWorld) whenServiceSendsDevlogs() error {
	acct, err := w.named()
	if err != nil {
		return err
	}
	owner, other := w.owner().ID(), exampleKey("acct-other-person")
	ver := len(w.n.entries) + 1
	frames := []proto.Devlog{
		{Type: "devlog", User: other.ID(), Entries: []proto.Envelope{nodetest.SignDeviceAdd(other, other.ID(), 1, "browser", "Other", other.ID(), time.Now().UnixMilli())}},
		{Type: "devlog", User: owner, Entries: []proto.Envelope{nodetest.SignDeviceAdd(other, owner, ver, "browser", "Intruder", other.ID(), time.Now().UnixMilli())}},
		{Type: "devlog", User: owner, Entries: []proto.Envelope{w.tablet}},
	}
	for _, f := range frames {
		raw, _ := json.Marshal(f)
		if err := acct.conn.Write(w.n.ctx, websocket.MessageText, raw); err != nil {
			return err
		}
	}
	return nil
}

func (w *nodeAcctWorld) whenBrowserAddsPhone() error {
	return w.conn.Send(proto.Devlog{Type: "devlog", User: w.owner().ID(), Entries: []proto.Envelope{w.phone}})
}

func (w *nodeAcctWorld) thenSendsOnlyPhoneEntry() error {
	owner := w.owner().ID()
	s, err := w.rv.next(w.n.ctx, w.nodeID, "a devlog after the owner's whole log", func(s acctSent) bool {
		return strings.Contains(s.frame, `"t":"devlog"`) && !acctDevlogHolds(s, owner, w.n.entries)
	})
	if err == nil && !acctDevlogHolds(s, owner, []proto.Envelope{w.phone}) {
		err = fmt.Errorf("the node sent %s, want a devlog of just the phone's entry", s.frame)
	}
	return err
}

func (w *nodeAcctWorld) thenNodeKeeps(want int) error {
	return waitUntil(10*time.Second, "the node to keep the service's valid append", func() error { return w.countEntries(want) })
}

func (w *nodeAcctWorld) countEntries(want int) error {
	db, err := store.Open(filepath.Join(filepath.Dir(w.node.sock), "node.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	var owner, other int
	err = db.Write(func(tx *store.Tx) error {
		const count = "SELECT count(*) FROM device_log WHERE user=?"
		if err := tx.QueryRow(count, w.owner().ID()).Scan(&owner); err != nil {
			return err
		}
		return tx.QueryRow(count, exampleKey("acct-other-person").ID()).Scan(&other)
	})
	if err == nil && (owner != want || other != 0) {
		err = fmt.Errorf("the node keeps %d entries of its owner's log and %d of the other person's, want %d and 0", owner, other, want)
	}
	return err
}
