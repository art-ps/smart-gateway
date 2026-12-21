package main

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// Probe a routed name so health checks never depend on a public resolver.
func health(ip netip.Addr, rule, dnsAddr, tlsAddr string) error {
	for _, network := range []string{"udp", "tcp"} {
		c := dns.Client{Net: network, Timeout: time.Second}
		if err := probeDNS(&c, dnsAddr, ip, rule); err != nil {
			return err
		}
	}
	conn, err := net.DialTimeout("tcp", tlsAddr, time.Second)
	if err != nil {
		return fmt.Errorf("TLS listener: %w", err)
	}
	return conn.Close()
}

func probeDNS(c *dns.Client, dnsAddr string, ip netip.Addr, rule string) error {
	network := c.Net
	name := dns.Fqdn(strings.Replace(rule, "*.", "probe.", 1))
	q := new(dns.Msg).SetQuestion(name, dns.TypeA)
	a, _, err := c.Exchange(q, dnsAddr)
	if err != nil {
		return fmt.Errorf("DNS %s: %w", network, err)
	}
	if a.Rcode != dns.RcodeSuccess || len(a.Answer) != 1 {
		return fmt.Errorf("unexpected DNS %s response for %s", network, name)
	}
	rr, ok := a.Answer[0].(*dns.A)
	if !ok || !rr.A.Equal(net.IP(ip.AsSlice())) {
		return fmt.Errorf("wrong DNS %s address for %s", network, name)
	}
	return nil
}
