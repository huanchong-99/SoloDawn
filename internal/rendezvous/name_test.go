package rendezvous

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// answers opens a connection with opts, answers its challenge with what sign
// makes of the nonce, and holds that the server lets the device in or not.
func answers(t *testing.T, url string, opts *websocket.DialOptions, in bool, sign func(nonce string) string) {
	t.Helper()
	c, _, err := websocket.Dial(t.Context(), url+"/rv", opts)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	var challenge proto.Challenge
	if _, b, err := read(t, c); err != nil || proto.Decode(b, &challenge) != nil || !challenge.Named {
		t.Fatalf("challenge %s, %v", b, err)
	}
	send(t, c, proto.Auth{Type: "auth", Key: key(1).ID(), Signature: sign(challenge.Nonce)})
	if !in {
		closed(t, c)
		return
	}
	if _, b, err := read(t, c); err != nil || !strings.HasPrefix(string(b), `{"t":"ready",`) {
		t.Fatalf("ready %s, %v", b, err)
	}
}

// An answer must name the server that asked, by a name the server knows
// itself: the Host of the request, which whoever connects chooses, changes
// nothing.
func TestAnswerNamesTheServer(t *testing.T) {
	computer, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	computer = strings.TrimSuffix(strings.ToLower(computer), ".local")
	serve := func(network, address, domain string) string {
		l, err := net.Listen(network, address)
		if err != nil {
			t.Fatal(err)
		}
		s := &httptest.Server{Listener: l, Config: &http.Server{Handler: handler(fstest.MapFS{}, 5*time.Second, &relay{domain: domain})}}
		s.Start()
		t.Cleanup(s.Close)
		return "ws://" + l.Addr().String()
	}
	plain, plain6, named := serve("tcp4", "127.0.0.1:0", ""), serve("tcp6", "[::1]:0", ""), serve("tcp4", "127.0.0.1:0", "rv.example")
	for _, tc := range []struct {
		name, url, host string
		in              bool
	}{
		{"localhost", plain, "localhost", true},
		{"the IPv4 loopback address", plain, "127.0.0.1", true},
		{"the name of the computer", plain, computer, true},
		{"its name on the local network", plain, computer + ".local", true},
		{"the address the connection reached", plain6, "::1", true},
		{"another address", plain, "::1", false},
		{"another name", plain, "evil.example", false},
		{"no name", plain, "", false},
		{"the domain of the service", named, "rv.example", true},
		{"another name at a service with a domain", named, "evil.example", false},
		{"the address of a service with a domain", named, "127.0.0.1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := &websocket.DialOptions{Host: tc.host}
			answers(t, tc.url, opts, tc.in, func(nonce string) string { return key(1).SignChallenge(tc.host, nonce) })
			// The answer of a device up to v3.0.0-rc.16 is read until v3.0.0.
			answers(t, tc.url, opts, true, key(1).SignOldChallenge)
		})
	}
}

// A service with TLS knows its own name from --domain.
func TestDomainIsTheNameOfTheService(t *testing.T) {
	o, roots := testCert(t)
	o.Domain = "Example.com."
	l := listenLocal(t)
	done := make(chan error, 1)
	go func() { done <- o.serveICE(fstest.MapFS{}, l, nil) }()
	tr := &http.Transport{TLSClientConfig: &tls.Config{ServerName: "example.com", RootCAs: roots}}
	opts := &websocket.DialOptions{HTTPClient: &http.Client{Transport: tr}}
	for host, in := range map[string]bool{"example.com": true, "127.0.0.1": false} {
		answers(t, "wss://"+l.Addr().String(), opts, in, func(nonce string) string { return key(1).SignChallenge(host, nonce) })
	}
	tr.CloseIdleConnections()
	l.Close()
	<-done
}
