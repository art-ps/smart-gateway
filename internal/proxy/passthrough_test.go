package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync"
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
		reason    string
	}{
		{"no SNI", "127.0.0.1", nil, "no_sni"},
		{"unlisted", "other.example.net", nil, "not_routed"},
		{"wildcard apex", "example.com", nil, "not_routed"},
		{"private", "api.example.com", []string{"10.0.0.1"}, "private_address"},
		{"mixed", "api.example.com", []string{"8.8.8.8", "127.0.0.1"}, "private_address"},
		{"gateway", "api.example.com", []string{"1.1.1.1"}, "private_address"},
		{"empty", "api.example.com", []string{}, "resolve_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var lookedUp, dialed atomic.Bool
			var buf syncBuf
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
			s := Server{Rules: []string{"*.example.com"}, Gateway: netip.MustParseAddr("1.1.1.1"), Log: log.New(&buf, "", 0)}
			conn := proxyConn(t, s, lookup, dial)
			// Go omits SNI when ServerName is an IP literal.
			client := tls.Client(conn, &tls.Config{ServerName: tc.sni})
			if err := client.Handshake(); !errors.Is(err, io.EOF) {
				t.Fatalf("expected immediate EOF, got %v", err)
			}
			if lookedUp.Load() != (tc.answers != nil) || dialed.Load() {
				t.Errorf("lookup=%t dial=%t", lookedUp.Load(), dialed.Load())
			}
			waitLog(t, &buf, "reason="+tc.reason)
			out := buf.String()
			if strings.Count(out, "\n") != 1 || !strings.Contains(out, "client=pipe ") {
				t.Errorf("want exactly one line, got %q", out)
			}
			if tc.reason != "no_sni" && !strings.Contains(out, "sni=\""+tc.sni+"\"") {
				t.Errorf("sni missing: %q", out)
			}
		})
	}
}

// clientHello returns the bytes a TLS client sends first for the given SNI.
func clientHello(t *testing.T, sni string) []byte {
	t.Helper()
	cl, sv := net.Pipe()
	defer sv.Close()
	go func() { tls.Client(cl, &tls.Config{ServerName: sni}).Handshake(); cl.Close() }()
	sv.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 65536)
	n, err := sv.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	return buf[:n]
}

// idleSetup returns a Server with a 200 ms idle timeout, plus lookup/dial stubs
// that connect to a fresh loopback origin; accepted origin conns arrive on the channel.
func idleSetup(t *testing.T) (Server, lookupFunc, dialFunc, <-chan net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	conns := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			t.Cleanup(func() { c.Close() })
			conns <- c
		}
	}()
	lookup := func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", ln.Addr().String())
	}
	return Server{Rules: []string{"example.com"}, Idle: 200 * time.Millisecond}, lookup, dial, conns
}

func TestIdleCountsBothDirections(t *testing.T) {
	s, lookup, dial, conns := idleSetup(t)
	client := proxyConn(t, s, lookup, dial)
	hello := clientHello(t, "example.com")
	if _, err := client.Write(hello); err != nil {
		t.Fatal(err)
	}
	origin := <-conns
	if _, err := io.ReadFull(origin, make([]byte, len(hello))); err != nil {
		t.Fatal(err)
	}
	go func() {
		for i := 0; i < 12; i++ {
			origin.Write([]byte{'x'})
			time.Sleep(50 * time.Millisecond)
		}
	}()
	// Client stays silent for 600 ms, 3x the idle timeout.
	if n, err := io.ReadFull(client, make([]byte, 12)); err != nil {
		t.Fatalf("got %d of 12 bytes: %v", n, err)
	}
	// The silent client must not have been timed out and half-closed upstream.
	origin.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if _, err := origin.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("origin read = %v, want timeout (no EOF from proxy)", err)
	}
}

func TestIdleClosesQuietConnection(t *testing.T) {
	s, lookup, dial, _ := idleSetup(t)
	client := proxyConn(t, s, lookup, dial)
	if _, err := client.Write(clientHello(t, "example.com")); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err := client.Read(make([]byte, 1))
	el := time.Since(start)
	if err == nil {
		t.Fatal("expected closed connection")
	}
	if el < 200*time.Millisecond || el > time.Second {
		t.Fatalf("closed after %v, want 200ms..1s", el)
	}
}

func TestHalfCloseDrainsResponse(t *testing.T) {
	s, lookup, dial, conns := idleSetup(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		g, err := ln.Accept()
		if err == nil {
			s.handle(g, lookup, dial)
		}
	}()
	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(5 * time.Second))
	client.Write(clientHello(t, "example.com"))
	client.Write([]byte("request"))
	client.(*net.TCPConn).CloseWrite()
	origin := <-conns
	go func() {
		io.Copy(io.Discard, origin) // returns once the proxy half-closes upstream
		time.Sleep(50 * time.Millisecond)
		origin.Write([]byte("reply"))
		origin.Close()
	}()
	got, err := io.ReadAll(client)
	if err != nil || string(got) != "reply" {
		t.Fatalf("got %q, %v", got, err)
	}
	<-done
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// waitLog waits for the proxy goroutine to log; the client sees EOF before the log line is written.
func waitLog(t *testing.T, b *syncBuf, want string) {
	t.Helper()
	for i := 0; i < 200 && !strings.Contains(b.String(), want); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(b.String(), want) {
		t.Fatalf("log %q lacks %q", b.String(), want)
	}
}

func TestDialFailureLogged(t *testing.T) {
	var buf syncBuf
	s := Server{Rules: []string{"*.example.com"}, Gateway: netip.MustParseAddr("1.1.1.1"), Log: log.New(&buf, "", 0)}
	lookup := func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	dial := func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") }
	conn := proxyConn(t, s, lookup, dial)
	tls.Client(conn, &tls.Config{ServerName: "api.example.com"}).Handshake()
	waitLog(t, &buf, "reason=dial_failed")
	if !strings.Contains(buf.String(), `sni="api.example.com"`) {
		t.Errorf("got %q", buf.String())
	}
}

func TestDenyLogQuotesSNI(t *testing.T) {
	var buf syncBuf
	c, c2 := net.Pipe()
	defer c.Close()
	defer c2.Close()
	Server{Log: log.New(&buf, "", 0)}.deny(c, "a\nb", "not_routed")
	out := buf.String()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, `sni="a\nb"`) {
		t.Errorf("got %q", out)
	}
}

// A connection closed before any byte (health probe) is not a client denial.
func TestEmptyConnectionNotLogged(t *testing.T) {
	var buf syncBuf
	client, gateway := net.Pipe()
	s := Server{Rules: []string{"*.example.com"}, Log: log.New(&buf, "", 0)}
	done := make(chan struct{})
	go func() { defer close(done); s.handle(gateway, nil, nil) }()
	client.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("handle did not return")
	}
	if out := buf.String(); out != "" {
		t.Errorf("want no log, got %q", out)
	}
}
