package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/miekg/dns"
)

var hostnameLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validHostname(name string) bool {
	if len(name) > 253 {
		return false
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return false
	}
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !hostnameLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func writeDoT(out io.Writer, host string) error {
	if !validHostname(host) {
		return fmt.Errorf("invalid DOT_HOSTNAME")
	}
	_, err := fmt.Fprintf(out, `tls:
  enabled: true
  server_name: "%s"
  force_https: false
  port_https: 0
  port_dns_over_tls: 853
  port_dns_over_quic: 0
  certificate_path: /etc/adguard-tls/fullchain.pem
  private_key_path: /etc/adguard-tls/privkey.pem
  strict_sni_check: true
`, host)
	return err
}

func checkDoT(ip netip.Addr, rule, host string) error {
	if !validHostname(host) {
		return fmt.Errorf("invalid DOT_HOSTNAME")
	}
	client := dns.Client{Net: "tcp-tls", Timeout: 4 * time.Second, TLSConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
	return probeDNS(&client, "adguard:853", ip, rule)
}
