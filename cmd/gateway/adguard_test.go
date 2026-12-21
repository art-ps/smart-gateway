package main

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestAdGuardConfig(t *testing.T) {
	var out bytes.Buffer
	const password = "local test password"
	if err := writeAdGuardConfig(strings.NewReader(password+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	cfg := out.String()
	if strings.Contains(cfg, password) || !strings.Contains(cfg, "- gateway:5353") || !strings.Contains(cfg, "fallback_dns: []") {
		t.Fatal("unexpected AdGuard configuration")
	}
	_, rest, ok := strings.Cut(cfg, `password: "`)
	hash, _, _ := strings.Cut(rest, `"`)
	if !ok || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		t.Fatal("invalid password hash")
	}
	for _, bad := range []string{"", "short", password + "\nsecond", strings.Repeat("x", 73)} {
		out.Reset()
		if writeAdGuardConfig(strings.NewReader(bad), &out) == nil || out.Len() != 0 {
			t.Fatal("invalid input accepted")
		}
	}
}
