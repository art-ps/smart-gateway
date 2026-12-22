package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"github.com/art-ps/smart-gateway/internal/routing"
	"io"
	"log"
	"net"
	"net/netip"
	"strings"
	"time"
)

var denied = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
}

func PublicIPv4(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range denied {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

type capture struct {
	net.Conn
	b bytes.Buffer
}

func (c *capture) Read(p []byte) (int, error) {
	if c.b.Len() >= 65536 {
		return 0, errors.New("hello too large")
	}
	if len(p) > 65536-c.b.Len() {
		p = p[:65536-c.b.Len()]
	}
	n, e := c.Conn.Read(p)
	c.b.Write(p[:n])
	return n, e
}
func (c *capture) Write([]byte) (int, error) { return 0, errors.New("passthrough only") }

type Server struct {
	Rules    []string
	Gateway  netip.Addr
	Resolver *net.Resolver
	DoHHost  string
	DoHAddr  string
	Idle     time.Duration // zero means 5 minutes
	Log      *log.Logger   // nil means log.Default()
}

// idleConn extends the deadline of both ends of a relay before each Read and
// Write, so traffic in either direction keeps the whole session alive.
type idleConn struct {
	net.Conn
	peer net.Conn
	idle time.Duration
}

func (c idleConn) touch() {
	d := time.Now().Add(c.idle)
	c.Conn.SetDeadline(d)
	c.peer.SetDeadline(d)
}
func (c idleConn) Read(p []byte) (int, error) {
	c.touch()
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.touch()
	}
	return n, err
}
func (c idleConn) Write(p []byte) (int, error) {
	c.touch()
	return c.Conn.Write(p)
}

// deny logs one rejected connection. SNI is quoted so client bytes cannot forge log lines.
func (s Server) deny(c net.Conn, sni, reason string) {
	l := s.Log
	if l == nil {
		l = log.Default()
	}
	l.Printf("deny client=%s sni=%q reason=%s", c.RemoteAddr(), sni, reason)
}

func (s Server) Handle(c net.Conn) {
	resolver := s.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	s.handle(c, resolver.LookupNetIP, d.DialContext)
}

type lookupFunc func(context.Context, string, string) ([]netip.Addr, error)
type dialFunc func(context.Context, string, string) (net.Conn, error)

func (s Server) handle(c net.Conn, lookup lookupFunc, dial dialFunc) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	cap := &capture{Conn: c}
	var host string
	t := tls.Server(cap, &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		host = h.ServerName
		return nil, errors.New("inspect only")
	}})
	_ = t.Handshake()
	if cap.b.Len() == 0 {
		return // closed without a byte, e.g. health probe: not a client denial
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var upstream net.Conn
	if s.DoHHost != "" && strings.EqualFold(host, s.DoHHost) {
		// Only the configured SNI can reach the internal HTTPS listener.
		var err error
		upstream, err = dial(ctx, "tcp", s.DoHAddr)
		if err != nil {
			s.deny(c, host, "dial_failed")
			return
		}
	} else {
		if host == "" {
			s.deny(c, host, "no_sni")
			return
		}
		if !routing.Match(host, s.Rules) {
			s.deny(c, host, "not_routed")
			return
		}
		ips, e := lookup(ctx, "ip4", host+".")
		if e != nil || len(ips) == 0 {
			s.deny(c, host, "resolve_failed")
			return
		}
		for _, ip := range ips {
			if !PublicIPv4(ip) || ip.Unmap() == s.Gateway.Unmap() {
				s.deny(c, host, "private_address")
				return
			}
		}
		for _, ip := range ips {
			conn, err := dial(ctx, "tcp", net.JoinHostPort(ip.String(), "443"))
			if err == nil {
				upstream = conn
				break
			}
		}
		if upstream == nil {
			s.deny(c, host, "dial_failed")
			return
		}
	}
	cancel()
	defer upstream.Close()
	idle := s.Idle
	if idle == 0 {
		idle = 5 * time.Minute
	}
	cc := idleConn{c, upstream, idle}
	uc := idleConn{upstream, c, idle}
	cc.touch()
	if _, e := io.Copy(uc, bytes.NewReader(cap.b.Bytes())); e != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		io.Copy(uc, cc)
		if tcp, ok := upstream.(*net.TCPConn); ok {
			tcp.CloseWrite()
		}
	}()
	io.Copy(cc, uc)
	c.Close()
	upstream.Close()
	<-done
}
