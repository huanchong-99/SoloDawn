package rendezvous

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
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

// reachedAt is a listener whose connections arrived at address.
type reachedAt struct {
	net.Listener
	address net.Addr
}

func (l reachedAt) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	return arrived{c, l.address}, err
}

type arrived struct {
	net.Conn
	address net.Addr
}

func (c arrived) LocalAddr() net.Addr { return c.address }

// An answer must name the server that asked, by a name the server knows
// itself: the Host of the request, which whoever connects chooses, changes
// nothing.
func TestAnswerNamesTheServer(t *testing.T) {
	computer, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	computer, _, _ = strings.Cut(strings.ToLower(computer), ".")
	serve := func(l net.Listener, domain string) string {
		s := &httptest.Server{Listener: l, Config: &http.Server{Handler: handler(fstest.MapFS{}, 5*time.Second, &relay{domain: domain})}}
		s.Start()
		t.Cleanup(s.Close)
		return "ws://" + l.Addr().String()
	}
	l6, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Fatal(err)
	}
	loopback, loopback6, named := serve(listenLocal(t), ""), serve(l6, ""), serve(listenLocal(t), "rv.example")
	lan := serve(reachedAt{listenLocal(t), &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 47800}}, "")
	link := serve(reachedAt{listenLocal(t), &net.TCPAddr{IP: net.ParseIP("fe80::1"), Port: 47800, Zone: "en0"}}, "")
	for _, tc := range []struct {
		name, url, host string
		in              bool
	}{
		{"localhost", loopback, "localhost", true},
		{"the IPv4 loopback address", loopback, "127.0.0.1", true},
		{"the name of the computer", loopback, computer, true},
		{"another address", loopback, "::1", false},
		{"another name", loopback, "evil.example", false},
		{"no name", loopback, "", false},
		{"localhost over IPv6", loopback6, "localhost", true},
		{"the IPv6 loopback address", loopback6, "::1", true},
		{"the address on the network", lan, "192.0.2.10", true},
		{"the name of the computer on the network", lan, computer, true},
		{"its .local name on the network", lan, computer + ".local", true},
		{"localhost at an address on the network", lan, "localhost", false},
		{"the IPv4 loopback address at one on the network", lan, "127.0.0.1", false},
		{"the IPv6 loopback address at one on the network", lan, "::1", false},
		{"a link-local address without its zone", link, "fe80::1", true},
		{"the domain of the service", named, "rv.example", true},
		{"another name at a service with a domain", named, "evil.example", false},
		{"the address of a service with a domain", named, "127.0.0.1", false},
		{"localhost at a service with a domain", named, "localhost", false},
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

func TestComputerNames(t *testing.T) {
	for hostname, want := range map[string][]string{
		"box":                   {"box", "box", "box.local"},
		"Box.local":             {"box.local", "box", "box.local"},
		"box.home.lan":          {"box.home.lan", "box", "box.local"},
		"localhost":             nil,
		"localhost.localdomain": nil,
		"":                      nil,
	} {
		if got := computerNames(hostname); !slices.Equal(got, want) {
			t.Errorf("computerNames(%q) = %q, want %q", hostname, got, want)
		}
	}
}
