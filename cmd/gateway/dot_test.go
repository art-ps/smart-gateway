package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDoTSettings(t *testing.T) {
	var out bytes.Buffer
	for _, bad := range []string{"", "a..example", "127.0.0.1", "-a.test", "a-.test", "*.example.org", "test\ntls:", "dns.example.org.", strings.Repeat("a", 64) + ".org"} {
		if writeDoT(&out, bad) == nil || out.Len() != 0 {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := writeDoT(&out, "dns.example.org"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`server_name: "dns.example.org"`, "port_https: 0", "port_dns_over_tls: 853", "strict_sni_check: true"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}
