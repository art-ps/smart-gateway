package profile

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const host = "dns.smart-gateway.internal"

func TestMatchDomains(t *testing.T) {
	got := MatchDomains([]string{"*.chatgpt.com", "chatgpt.com", "Claude.AI.", "*.oaistatic.com"})
	want := []string{"chatgpt.com", "claude.ai", "oaistatic.com"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

func parse(t *testing.T, data []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatal("no certificate PEM")
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func forge(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, now time.Time, dns []string, ips []net.IP) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "forged"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     dns,
		IPAddresses:  ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func verify(leaf, ca *x509.Certificate, name string, now time.Time) error {
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	_, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, CurrentTime: now})
	return err
}

func TestIssueChain(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	b, caKey, err := issue(host, now)
	if err != nil {
		t.Fatal(err)
	}
	ca, leaf := parse(t, b.CA), parse(t, b.Cert)
	if !bytes.Contains(b.Cert, b.CA) {
		t.Error("fullchain lacks CA")
	}
	if err := verify(leaf, ca, host, now); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*x509.Certificate{ca, leaf} {
		if c.NotAfter.Sub(c.NotBefore) > 825*24*time.Hour {
			t.Errorf("validity %v", c.NotAfter.Sub(c.NotBefore))
		}
	}
	if !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) || !slices.Equal(leaf.DNSNames, []string{host}) {
		t.Errorf("leaf EKU %v SAN %v", leaf.ExtKeyUsage, leaf.DNSNames)
	}
	if !ca.IsCA || !ca.PermittedDNSDomainsCritical || !slices.Equal(ca.PermittedDNSDomains, []string{host}) {
		t.Errorf("CA constraints critical=%v permitted=%v", ca.PermittedDNSDomainsCritical, ca.PermittedDNSDomains)
	}
	var excluded []string
	for _, r := range ca.ExcludedIPRanges {
		excluded = append(excluded, r.String())
	}
	if !slices.Contains(excluded, "0.0.0.0/0") || !slices.Contains(excluded, "::/0") {
		t.Errorf("excluded IP ranges %v", excluded)
	}
	if verify(forge(t, ca, caKey, now, []string{"example.com"}, nil), ca, "example.com", now) == nil {
		t.Error("CA signs example.com")
	}
	if verify(forge(t, ca, caKey, now, nil, []net.IP{net.ParseIP("1.1.1.1")}), ca, "1.1.1.1", now) == nil {
		t.Error("CA signs IP 1.1.1.1")
	}
}

func TestIssueKeepsNoCAKey(t *testing.T) {
	b, err := Issue(host, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(b.Key)
	if block == nil {
		t.Fatal("no key PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	pub := key.(*ecdsa.PrivateKey).Public()
	if !parse(t, b.Cert).PublicKey.(*ecdsa.PublicKey).Equal(pub) {
		t.Error("key does not match leaf")
	}
	if parse(t, b.CA).PublicKey.(*ecdsa.PublicKey).Equal(pub) {
		t.Error("key is the CA key")
	}
}

func TestMobileconfig(t *testing.T) {
	b, err := Issue(host, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out, err := Mobileconfig(parse(t, b.CA).Raw, netip.MustParseAddr("10.147.17.10"), host, []string{"chatgpt.com", "claude.ai"})
	if err != nil {
		t.Fatal(err)
	}
	d := xml.NewDecoder(bytes.NewReader(out))
	for {
		if _, err := d.Token(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	s := string(out)
	for _, want := range []string{"<string>com.apple.dnsSettings.managed</string>", "<string>com.apple.security.root</string>", "<key>DNSProtocol</key><string>TLS</string>", "<string>10.147.17.10</string>", "<key>ServerName</key><string>" + host + "</string>", "<string>claude.ai</string>", "<string>chatgpt.com</string>"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s", want)
		}
	}
	uuids := regexp.MustCompile(`<key>PayloadUUID</key><string>([0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12})</string>`).FindAllStringSubmatch(s, -1)
	if len(uuids) != 3 || uuids[0][1] == uuids[1][1] || uuids[1][1] == uuids[2][1] || uuids[0][1] == uuids[2][1] {
		t.Errorf("PayloadUUIDs %v", uuids)
	}
	if strings.Count(s, "<key>PayloadUUID</key>") != 3 {
		t.Error("unexpected PayloadUUID count")
	}
	if runtime.GOOS != "darwin" {
		t.Skip("plutil only on darwin")
	}
	file := filepath.Join(t.TempDir(), "p.mobileconfig")
	if err := os.WriteFile(file, out, 0o600); err != nil {
		t.Fatal(err)
	}
	if msg, err := exec.Command("plutil", "-lint", file).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v %s", err, msg)
	}
}

func TestMobileconfigEscapes(t *testing.T) {
	out, err := Mobileconfig([]byte{1}, netip.MustParseAddr("10.147.17.10"), host, []string{"a<b>&c"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "a&lt;b&gt;&amp;c") {
		t.Error("domain not escaped")
	}
}

func TestAppleRejectsOutsideConstraint(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin only")
	}
	if _, err := exec.LookPath("security"); err != nil {
		t.Skip("no security tool")
	}
	now := time.Now()
	b, caKey, err := issue(host, now)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	caFile := write("ca.pem", b.CA)
	leafFile := write("leaf.pem", b.Cert[:len(b.Cert)-len(b.CA)])
	evil := forge(t, parse(t, b.CA), caKey, now, []string{"example.com"}, nil)
	evilFile := write("evil.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: evil.Raw}))
	run := func(leaf, name string) error {
		return exec.Command("security", "verify-cert", "-c", leaf, "-r", caFile, "-p", "ssl", "-s", name).Run()
	}
	if run(evilFile, "example.com") == nil {
		t.Error("macOS accepted example.com outside name constraint")
	}
	if err := run(leafFile, host); err != nil {
		t.Errorf("macOS rejected real leaf: %v", err)
	}
}

func TestMobileconfigSystemScope(t *testing.T) {
	out, err := Mobileconfig([]byte{1}, netip.MustParseAddr("10.147.17.10"), host, []string{"claude.ai"})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	top := s[strings.LastIndex(s, "</array>"):]
	if !strings.Contains(top, "<key>PayloadScope</key><string>System</string>") || strings.Count(s, "PayloadScope") != 1 {
		t.Errorf("top-level dict lacks PayloadScope System: %s", top)
	}
}
