package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

// Use an in-memory client connection and keep real outbound traffic on loopback.
func proxyConn(t *testing.T, s Server, lookup lookupFunc, dial dialFunc) net.Conn {
	t.Helper()
	client, gateway := net.Pipe()
	client.SetDeadline(time.Now().Add(5 * time.Second))
	done := make(chan struct{})
	go func() { defer close(done); s.handle(gateway, lookup, dial) }()
	t.Cleanup(func() {
		client.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("proxy did not release connection")
		}
	})
	return client
}

func TestTLSPassthrough(t *testing.T) {
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS.ServerName != "example.com" {
			t.Errorf("unexpected SNI: %s", r.TLS.ServerName)
		}
		io.WriteString(w, "from origin")
	}))
	defer origin.Close()
	roots := x509.NewCertPool()
	roots.AddCert(origin.Certificate())
	lookup := func(_ context.Context, network, name string) ([]netip.Addr, error) {
		if network != "ip4" || name != "example.com." {
			t.Errorf("unexpected lookup: %s %s", network, name)
		}
		return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("8.8.8.8")}, nil
	}
	attempt := 0
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		attempt++
		if attempt == 1 && network == "tcp" && addr == "1.1.1.1:443" {
			return nil, errors.New("simulated unreachable first address")
		}
		if attempt != 2 || network != "tcp" || addr != "8.8.8.8:443" {
			t.Errorf("unexpected attempt %d: %s %s", attempt, network, addr)
			return nil, errors.New("expected validated IP on port 443")
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", origin.Listener.Addr().String())
	}
	s := Server{Rules: []string{"example.com"}}
	conn := proxyConn(t, s, lookup, dial)
	transport := &http.Transport{
		TLSClientConfig:   &tls.Config{RootCAs: roots},
		DialContext:       func(context.Context, string, string) (net.Conn, error) { return conn, nil },
		DisableKeepAlives: true,
	}
	client := http.Client{Transport: transport, Timeout: 5 * time.Second}
	resp, err := client.Get("https://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !resp.TLS.PeerCertificates[0].Equal(origin.Certificate()) {
		t.Fatal("origin certificate changed")
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "from origin" {
		t.Fatalf("unexpected response: %q, %v", body, err)
	}
}

func TestRejectBeforeDial(t *testing.T) {
	for _, tc := range []struct {
		name, sni string
		answers   []string
	}{
		{"no SNI", "127.0.0.1", nil},
		{"unlisted", "other.example.net", nil},
		{"wildcard apex", "example.com", nil},
		{"private", "api.example.com", []string{"10.0.0.1"}},
		{"mixed", "api.example.com", []string{"8.8.8.8", "127.0.0.1"}},
		{"gateway", "api.example.com", []string{"1.1.1.1"}},
		{"empty", "api.example.com", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var lookedUp, dialed atomic.Bool
			lookup := func(context.Context, string, string) ([]netip.Addr, error) {
				lookedUp.Store(true)
				var ips []netip.Addr
				for _, ip := range tc.answers {
					ips = append(ips, netip.MustParseAddr(ip))
				}
				return ips, nil
			}
			dial := func(context.Context, string, string) (net.Conn, error) {
				dialed.Store(true)
				return nil, errors.New("unexpected dial")
			}
			s := Server{Rules: []string{"*.example.com"}, Gateway: netip.MustParseAddr("1.1.1.1")}
			conn := proxyConn(t, s, lookup, dial)
			// Go omits SNI when ServerName is an IP literal.
			client := tls.Client(conn, &tls.Config{ServerName: tc.sni})
			if err := client.Handshake(); !errors.Is(err, io.EOF) {
				t.Fatalf("expected immediate EOF, got %v", err)
			}
			if lookedUp.Load() != (tc.answers != nil) || dialed.Load() {
				t.Errorf("lookup=%t dial=%t", lookedUp.Load(), dialed.Load())
			}
		})
	}
}
