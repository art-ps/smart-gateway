package main

import (
	"net/netip"
	"testing"
)

func TestValidGateway(t *testing.T) {
	for addr, want := range map[string]bool{
		"10.77.0.1": true, "172.16.1.1": true, "192.168.0.1": true, "100.64.0.1": true,
		"100.128.0.1": false, "8.8.8.8": false, "0.0.0.0": false, "127.0.0.1": false, "fd00::1": false,
	} {
		if validGateway(netip.MustParseAddr(addr)) != want {
			t.Errorf("unexpected policy for %s", addr)
		}
	}
}
