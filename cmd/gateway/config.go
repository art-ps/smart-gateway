package main

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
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

func validateConfig(rules []string, upstream, dot string) error {
	if len(rules) == 0 {
		return fmt.Errorf("ROUTED_DOMAINS required")
	}
	for i, rule := range rules {
		name := strings.TrimSuffix(rule, ".")
		if len(name) > 253 || !validHostname(strings.TrimPrefix(name, "*.")) {
			return fmt.Errorf("invalid ROUTED_DOMAINS entry %d: expected example.org or *.example.org", i+1)
		}
	}
	if dot != "" && !validHostname(dot) {
		return fmt.Errorf("invalid DOT_HOSTNAME")
	}
	host, port, err := net.SplitHostPort(upstream)
	if err != nil || host == "" {
		return fmt.Errorf("DNS_UPSTREAM must be host:port")
	}
	if _, err := netip.ParseAddr(host); err != nil && !validHostname(strings.TrimSuffix(host, ".")) && !hostnameLabel.MatchString(host) {
		return fmt.Errorf("invalid DNS_UPSTREAM host")
	}
	if p, err := strconv.ParseUint(port, 10, 16); err != nil || p == 0 {
		return fmt.Errorf("invalid DNS_UPSTREAM port")
	}
	return nil
}
