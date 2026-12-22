// Package profile issues the DoT certificate chain and the Apple DNS profile.
package profile

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"strings"
	"text/template"
	"time"
)

// MatchDomains turns routing rules into Apple SupplementalMatchDomains.
func MatchDomains(rules []string) []string {
	var out []string
	for _, r := range rules {
		out = append(out, strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(r), "."), "*."))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Bundle holds PEM data; Cert is the leaf followed by the CA.
type Bundle struct{ CA, Cert, Key []byte }

// Issue creates a CA restricted to host and a server certificate for host.
// The CA private key is discarded.
func Issue(host string, now time.Time) (Bundle, error) {
	b, _, err := issue(host, now)
	return b, err
}

func issue(host string, now time.Time) (Bundle, *ecdsa.PrivateKey, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Bundle{}, nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Bundle{}, nil, err
	}
	start := now.Add(-time.Hour)
	end := start.Add(825 * 24 * time.Hour)
	caTmpl := &x509.Certificate{
		Subject:                     pkix.Name{CommonName: "Smart Gateway DoT CA " + host},
		NotBefore:                   start,
		NotAfter:                    end,
		IsCA:                        true,
		BasicConstraintsValid:       true,
		MaxPathLenZero:              true,
		KeyUsage:                    x509.KeyUsageCertSign,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         []string{host},
		ExcludedIPRanges: []*net.IPNet{
			{IP: net.IPv4zero.To4(), Mask: net.CIDRMask(0, 32)},
			{IP: net.IPv6zero, Mask: net.CIDRMask(0, 128)},
		},
	}
	leafTmpl := &x509.Certificate{
		Subject:     pkix.Name{CommonName: host},
		NotBefore:   start,
		NotAfter:    end,
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{host},
	}
	for _, t := range []*x509.Certificate{caTmpl, leafTmpl} {
		if t.SerialNumber, err = rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127)); err != nil {
			return Bundle{}, nil, err
		}
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return Bundle{}, nil, err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return Bundle{}, nil, err
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return Bundle{}, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return Bundle{}, nil, err
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	return Bundle{
		CA:   caPEM,
		Cert: append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), caPEM...),
		Key:  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}, caKey, nil
}

var mobileconfig = template.Must(template.New("p").Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>PayloadContent</key>
	<array>
		<dict>
			<key>DNSSettings</key>
			<dict>
				<key>DNSProtocol</key><string>TLS</string>
				<key>ServerAddresses</key>
				<array>
					<string>{{html .Server}}</string>
				</array>
				<key>ServerName</key><string>{{html .Host}}</string>
				<key>SupplementalMatchDomains</key>
				<array>
{{- range .Domains}}
					<string>{{html .}}</string>
{{- end}}
				</array>
			</dict>
			<key>PayloadDisplayName</key><string>Smart Gateway DNS over TLS</string>
			<key>PayloadIdentifier</key><string>top.pisarev.smart-gateway.dns</string>
			<key>PayloadType</key><string>com.apple.dnsSettings.managed</string>
			<key>PayloadUUID</key><string>{{index .UUIDs 1}}</string>
			<key>PayloadVersion</key><integer>1</integer>
		</dict>
		<dict>
			<key>PayloadCertificateFileName</key><string>smart-gateway-ca.cer</string>
			<key>PayloadContent</key><data>{{.CA}}</data>
			<key>PayloadDisplayName</key><string>Smart Gateway DoT CA</string>
			<key>PayloadIdentifier</key><string>top.pisarev.smart-gateway.ca</string>
			<key>PayloadType</key><string>com.apple.security.root</string>
			<key>PayloadUUID</key><string>{{index .UUIDs 2}}</string>
			<key>PayloadVersion</key><integer>1</integer>
		</dict>
	</array>
	<key>PayloadDisplayName</key><string>Smart Gateway DNS</string>
	<key>PayloadIdentifier</key><string>top.pisarev.smart-gateway</string>
	<key>PayloadScope</key><string>System</string>
	<key>PayloadType</key><string>Configuration</string>
	<key>PayloadUUID</key><string>{{index .UUIDs 0}}</string>
	<key>PayloadVersion</key><integer>1</integer>
</dict>
</plist>
`))

// Mobileconfig renders an Apple profile with the root CA and a DoT DNS payload for domains.
func Mobileconfig(caDER []byte, server netip.Addr, host string, domains []string) ([]byte, error) {
	uuids := make([]string, 3)
	for i := range uuids {
		u := make([]byte, 16)
		if _, err := rand.Read(u); err != nil {
			return nil, err
		}
		u[6], u[8] = u[6]&0x0f|0x40, u[8]&0x3f|0x80
		uuids[i] = fmt.Sprintf("%X-%X-%X-%X-%X", u[:4], u[4:6], u[6:8], u[8:10], u[10:])
	}
	var out bytes.Buffer
	err := mobileconfig.Execute(&out, map[string]any{
		"Server":  server.String(),
		"Host":    host,
		"Domains": domains,
		"CA":      base64.StdEncoding.EncodeToString(caDER),
		"UUIDs":   uuids,
	})
	return out.Bytes(), err
}
