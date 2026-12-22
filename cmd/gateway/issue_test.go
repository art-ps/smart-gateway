package main

import (
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIssueRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	ip := netip.MustParseAddr("10.147.17.10")
	notAfter, err := issueProfile(dir, ip, "dns.smart-gateway.internal", []string{"*.claude.ai"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !notAfter.After(now) {
		t.Errorf("notAfter %v", notAfter)
	}
	files := []string{"tls/ca.pem", "tls/fullchain.pem", "tls/privkey.pem", "smart-gateway.mobileconfig"}
	saved := map[string][]byte{}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		saved[f] = data
	}
	if info, err := os.Stat(filepath.Join(dir, "tls/privkey.pem")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("privkey mode %v %v", info.Mode(), err)
	}
	if _, err := issueProfile(dir, ip, "dns.smart-gateway.internal", []string{"*.claude.ai"}, now); err == nil {
		t.Fatal("overwrote existing files")
	}
	for _, f := range files {
		data, _ := os.ReadFile(filepath.Join(dir, f))
		if !bytes.Equal(data, saved[f]) {
			t.Errorf("%s changed", f)
		}
	}
}

func TestIssueRefusesPartialExisting(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "tls"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tls/privkey.pem"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := issueProfile(dir, netip.MustParseAddr("10.147.17.10"), "dns.smart-gateway.internal", []string{"claude.ai"}, time.Now()); err == nil {
		t.Fatal("accepted existing privkey")
	}
	if _, err := os.Stat(filepath.Join(dir, "tls/ca.pem")); err == nil {
		t.Error("wrote ca.pem despite refusal")
	}
}
