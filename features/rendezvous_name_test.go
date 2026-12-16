//go:build acceptance

package features

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/peer"
)

func init() {
	stepSets["rendezvous name"] = func(sc *godog.ScenarioContext, _ fixtures) {
		rendezvousNameSteps(sc)
	}
}

// The steps drive the browser and the rendezvous of the rendezvous steps. That
// rendezvous is the service at the domain localhost, and the other server is
// at 127.0.0.1: the browser dials two names.
func rendezvousNameSteps(sc *godog.ScenarioContext) {
	var other string
	var signedIn error
	sc.Step(`^the browser is signed in at that rendezvous$`, func(ctx context.Context) error {
		w := ctx.Value(rvKey{}).(*rvWorld)
		if err := w.answerChallenge("browser", "its signature of that challenge"); err != nil {
			return err
		}
		return receiveStart(w, "browser", `{"t":"ready",`)
	})
	sc.Step(`^another server that passes every frame on to that rendezvous$`, func(ctx context.Context) {
		w := ctx.Value(rvKey{}).(*rvWorld)
		srv := httptest.NewServer(passOn(w.ws, w.httpClient))
		w.addCleanup(srv.Close)
		other = "ws" + strings.TrimPrefix(srv.URL, "http") + "/rv"
	})
	sc.Step(`^the browser signs in at that other server$`, func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var path *peer.Path
		if path, signedIn = peer.Dial(ctx, other, exampleKey("browser")); signedIn == nil {
			path.Close()
		}
	})
	sc.Step(`^the other server is refused, and the browser's own connection stays$`, func(ctx context.Context) error {
		if signedIn == nil || errors.Is(signedIn, context.DeadlineExceeded) {
			return fmt.Errorf("the other server was signed in as the browser: %v", signedIn)
		}
		w := ctx.Value(rvKey{}).(*rvWorld)
		if err := w.write("browser", `{"t":"ice"}`); err != nil {
			return err
		}
		return receiveStart(w, "browser", `{"t":"ice",`)
	})
}

// passOn is a server that shows each device the rendezvous at url as itself.
func passOn(url string, client *http.Client) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		device, err := websocket.Accept(rw, r, nil)
		if err != nil {
			return
		}
		defer device.CloseNow()
		server, _, err := websocket.Dial(r.Context(), url, &websocket.DialOptions{HTTPClient: client})
		if err != nil {
			return
		}
		defer server.CloseNow()
		ctx, cancel := context.WithCancel(r.Context())
		go pumpAcceptanceWS(ctx, cancel, device, server, nil)
		pumpAcceptanceWS(ctx, cancel, server, device, nil)
	}
}

// receiveStart holds that the next frame a device is sent begins so.
func receiveStart(w *rvWorld, name, start string) error {
	if _, b, err := rvRead(w.conns[name]); err != nil || !bytes.HasPrefix(b, []byte(start)) {
		return fmt.Errorf("the %s received %s, %v; want %s…", name, b, err, start)
	}
	return nil
}
