package home

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func TestWebPushPublicIPAndPrefixes(t *testing.T) {
	for _, allowed := range []string{"1.1.1.1", "8.8.8.8", "2606:4700::1", "::ffff:1.1.1.1"} {
		ip := netip.MustParseAddr(allowed)
		if !wpushPublicIP(ip) {
			t.Errorf("wpushPublicIP(%s) = false; want true", allowed)
		}
	}
	denied := []string{
		"127.0.0.1", "::1", "0.0.0.0", "::", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", "fe80::1", "fc00::1", "fd12::1", "224.0.0.1", "ff02::1",
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:100.64.0.1",
		"100.64.0.1", "0.1.2.3", "192.0.0.1", "198.18.0.1", "240.0.0.1",
		"192.0.2.1", "198.51.100.1", "203.0.113.1",
		"64:ff9b::1", "64:ff9b:1::1", "::1.2.3.4", "::ffff:0:1.2.3.4",
		"2002::1", "2001::1", "fec0::1", "2001:db8::1",
	}
	for _, raw := range denied {
		ip := netip.MustParseAddr(raw)
		if wpushPublicIP(ip) {
			t.Errorf("wpushPublicIP(%s) = true; want false", raw)
		}
	}
	if wpushPublicIP(netip.Addr{}) {
		t.Error("wpushPublicIP(zero) = true; want false")
	}
}

func TestWebPushControlAndNoRedirect(t *testing.T) {
	for _, okAddr := range []string{"1.1.1.1:443", "[2606:4700::1]:443"} {
		if err := wpushControl("tcp", okAddr, nil); err != nil {
			t.Errorf("wpushControl(%s) = %v; want nil", okAddr, err)
		}
	}
	for _, badAddr := range []string{"127.0.0.1:443", "[::1]:443", "100.64.0.1:443", "not-an-addr"} {
		if err := wpushControl("tcp", badAddr, nil); err == nil {
			t.Errorf("wpushControl(%s) = nil; want error", badAddr)
		}
	}

	if err := wpushNoRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("wpushNoRedirect = %v; want ErrUseLastResponse", err)
	}

	// wpushDefaultClient refuses loopback dials at socket level before hitting the server.
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		if req.URL.Path == "/redir" {
			http.Redirect(rw, req, "/dest", http.StatusFound)
			return
		}
		rw.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if resp, err := wpushDefaultClient.Get(srv.URL + "/redir"); err == nil {
		resp.Body.Close()
		t.Fatal("wpushDefaultClient unexpectedly connected to loopback server")
	}
	if hits.Load() != 0 {
		t.Fatalf("loopback server received %d hits; want 0", hits.Load())
	}

	// Verify wpushNoRedirect stops a 302 redirect on an HTTP client.
	noRedirClient := &http.Client{CheckRedirect: wpushNoRedirect}
	resp, err := noRedirClient.Get(srv.URL + "/redir")
	if err != nil {
		t.Fatalf("noRedirClient.Get: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || hits.Load() != 1 {
		t.Fatalf("got status %d and hits %d; want 302 and 1", resp.StatusCode, hits.Load())
	}
}

func TestWebPushDefaultClientIdleConnTimeout(t *testing.T) {
	tr, ok := wpushDefaultClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("wpushDefaultClient.Transport = %T; want *http.Transport", wpushDefaultClient.Transport)
	}
	if tr.IdleConnTimeout != 90*time.Second {
		t.Fatalf("wpushDefaultClient IdleConnTimeout = %v; want %v", tr.IdleConnTimeout, 90*time.Second)
	}
}
