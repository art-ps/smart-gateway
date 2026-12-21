package dns

import (
	"github.com/art-ps/smart-gateway/internal/routing"
	"github.com/miekg/dns"
	"net"
	"net/netip"
	"strings"
)

type Router struct {
	Rules    []string
	Gateway  netip.Addr
	Upstream string
}

func (r Router) ServeDNS(w dns.ResponseWriter, q *dns.Msg) {
	m := new(dns.Msg)
	m.SetReply(q)
	m.RecursionAvailable = true
	if len(q.Question) != 1 || q.Opcode != dns.OpcodeQuery {
		m.Rcode = dns.RcodeFormatError
		w.WriteMsg(m)
		return
	}
	x := q.Question[0]
	if x.Qclass != dns.ClassINET {
		m.Rcode = dns.RcodeRefused
		w.WriteMsg(m)
		return
	}
	if routing.Match(x.Name, r.Rules) {
		if x.Qtype == dns.TypeA {
			m.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: x.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: net.IP(r.Gateway.AsSlice())}}
		}
		// Suppress AAAA, HTTPS and SVCB to avoid direct IPv6/QUIC/ECH hints.
		w.WriteMsg(m)
		return
	}
	c := &dns.Client{Net: "udp"}
	a, _, e := c.Exchange(q, r.Upstream)
	if e == nil && a != nil && a.Truncated {
		c.Net = "tcp"
		a, _, e = c.Exchange(q, r.Upstream)
	}
	if e != nil || !matchesQuery(q, a) {
		m.Rcode = dns.RcodeServerFailure
		w.WriteMsg(m)
		return
	}
	if strings.HasPrefix(w.RemoteAddr().Network(), "udp") {
		size := 512
		if opt := q.IsEdns0(); opt != nil {
			size = int(opt.UDPSize())
			if size > 1232 {
				size = 1232
			}
		}
		a.Truncate(size)
	}
	w.WriteMsg(a)
}

// The client checks the transaction ID. Also verify the echoed question.
func matchesQuery(q, a *dns.Msg) bool {
	if a == nil || !a.Response || a.Opcode != q.Opcode || len(a.Question) != 1 {
		return false
	}
	want, got := q.Question[0], a.Question[0]
	return want.Qtype == got.Qtype && want.Qclass == got.Qclass && dns.CanonicalName(want.Name) == dns.CanonicalName(got.Name)
}
