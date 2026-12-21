package main

import (
	"net"
	"net/netip"
	"testing"

	router "github.com/art-ps/smart-gateway/internal/dns"
	"github.com/miekg/dns"
)

func TestHealth(t *testing.T) {
	ip := netip.MustParseAddr("10.77.0.1")
	rule := "*.example.org"
	handler := router.Router{Rules: []string{rule}, Gateway: ip}
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	addr := tcp.Addr().String()
	udp, err := net.ListenPacket("udp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	for _, server := range []*dns.Server{{Listener: tcp}, {PacketConn: udp}} {
		server.Handler = handler
		ready := make(chan struct{})
		server.NotifyStartedFunc = func() { close(ready) }
		done := make(chan error, 1)
		go func() { done <- server.ActivateAndServe() }()
		select {
		case err := <-done:
			t.Fatal(err)
		case <-ready:
		}
		defer func() { server.Shutdown(); <-done }()
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	tlsAddr := l.Addr().String()
	if err := health(ip, rule, addr, tlsAddr); err != nil {
		t.Fatal(err)
	}
	if health(netip.MustParseAddr("10.77.0.2"), rule, addr, tlsAddr) == nil {
		t.Fatal("accepted incorrect DNS response")
	}
	l.Close()
	if health(ip, rule, addr, tlsAddr) == nil {
		t.Fatal("accepted closed listener")
	}
}
