package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"github.com/art-ps/smart-gateway/internal/routing"
	"io"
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
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var upstream net.Conn
	if s.DoHHost != "" && strings.EqualFold(host, s.DoHHost) {
		// Only the configured SNI can reach the internal HTTPS listener.
		var err error
		upstream, err = dial(ctx, "tcp", s.DoHAddr)
		if err != nil {
			return
		}
	} else {
		if !routing.Match(host, s.Rules) {
			return
		}
		ips, e := lookup(ctx, "ip4", host+".")
		if e != nil {
			return
		}
		for _, ip := range ips {
			if !PublicIPv4(ip) || ip.Unmap() == s.Gateway.Unmap() {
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
			return
		}
	}
	cancel()
	defer upstream.Close()
	deadline := time.Now().Add(30 * time.Minute)
	c.SetDeadline(deadline)
	upstream.SetDeadline(deadline)
	if _, e := io.Copy(upstream, bytes.NewReader(cap.b.Bytes())); e != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		io.Copy(upstream, c)
		if tcp, ok := upstream.(*net.TCPConn); ok {
			tcp.CloseWrite()
		}
	}()
	io.Copy(c, upstream)
	c.Close()
	upstream.Close()
	<-done
}
