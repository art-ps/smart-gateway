package main

import "testing"

func TestValidateConfig(t *testing.T) {
	rules := []string{"EXAMPLE.org.", "*.example.org", "xn--e1afmkfd.xn--p1ai"}
	for _, upstream := range []string{"1.1.1.1:53", "[::1]:5353", "resolver:53", "resolver.example.org:53"} {
		if err := validateConfig(rules, upstream, "dns.example.org"); err != nil {
			t.Error(err)
		}
	}
	for _, bad := range []string{"*", "*.", "*.*.org", "*example.org", "https://example.org", "example.org,", "a..org", "127.0.0.1", "example.org:443"} {
		if validateConfig([]string{"example.org", bad}, "1.1.1.1:53", "") == nil {
			t.Errorf("accepted domain %q", bad)
		}
	}
	for _, bad := range []string{"1.1.1.1", ":53", "resolver:0", "resolver:65536", "https://dns.example.org:443"} {
		if validateConfig(rules, bad, "") == nil {
			t.Errorf("accepted upstream %q", bad)
		}
	}
}
