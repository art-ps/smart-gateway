package dns

import (
	"net"
	"testing"

	"github.com/miekg/dns"
)

func TestForward(t *testing.T) {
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

	handler := dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
		a := new(dns.Msg).SetReply(q)
		switch q.Question[0].Name {
		case "retry.example.":
			if w.RemoteAddr().Network() == "udp" {
				a.Truncated = true
			} else {
				a.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: "retry.example.", Rrtype: dns.TypeA, Class: dns.ClassINET}, A: net.IPv4(192, 0, 2, 1)}}
			}
		case "wrong.example.":
			a.Question[0].Name = "other.example."
		case "missing.example.":
			a.Rcode = dns.RcodeNameError
		}
		if err := w.WriteMsg(a); err != nil {
			t.Error(err)
		}
	})
	for _, srv := range []*dns.Server{{Listener: tcp}, {PacketConn: udp}} {
		ready := make(chan struct{})
		srv.NotifyStartedFunc = func() { close(ready) }
		srv.Handler = handler
		done := make(chan error, 1)
		go func() { done <- srv.ActivateAndServe() }()
		select {
		case <-ready:
		case err := <-done:
			t.Fatal(err)
		}
		defer func() {
			if err := srv.Shutdown(); err != nil {
				t.Error(err)
			}
			if err := <-done; err != nil {
				t.Error(err)
			}
		}()
	}
	r := Router{Upstream: addr}
	for _, tc := range []struct {
		name        string
		code, count int
	}{
		{"retry.example.", dns.RcodeSuccess, 1},
		{"wrong.example.", dns.RcodeServerFailure, 0},
		{"missing.example.", dns.RcodeNameError, 0},
	} {
		q := new(dns.Msg).SetQuestion(tc.name, dns.TypeA)
		w := new(writer)
		r.ServeDNS(w, q)
		if w.msg == nil || w.msg.Id != q.Id || w.msg.Truncated || w.msg.Rcode != tc.code || len(w.msg.Answer) != tc.count {
			t.Errorf("%s: unexpected reply %v", tc.name, w.msg)
		}
	}
}
