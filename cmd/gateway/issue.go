package main

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/art-ps/smart-gateway/internal/profile"
)

func issueProfile(dir string, ip netip.Addr, host string, rules []string, now time.Time) (time.Time, error) {
	files := []string{"tls/ca.pem", "tls/fullchain.pem", "tls/privkey.pem", "smart-gateway.mobileconfig"}
	for _, f := range files {
		if _, err := os.Lstat(filepath.Join(dir, f)); !errors.Is(err, fs.ErrNotExist) {
			return time.Time{}, errors.New(filepath.Join(dir, f) + " already exists or is unreadable; remove old files to reissue")
		}
	}
	b, err := profile.Issue(host, now)
	if err != nil {
		return time.Time{}, err
	}
	block, _ := pem.Decode(b.CA)
	config, err := profile.Mobileconfig(block.Bytes, ip, host, profile.MatchDomains(rules))
	if err != nil {
		return time.Time{}, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "tls"), 0o700); err != nil {
		return time.Time{}, err
	}
	modes := []os.FileMode{0o644, 0o644, 0o600, 0o644}
	for i, data := range [][]byte{b.CA, b.Cert, b.Key, config} {
		if err := writeNew(filepath.Join(dir, files[i]), data, modes[i]); err != nil {
			return time.Time{}, err
		}
	}
	leaf, _ := pem.Decode(b.Cert)
	cert, err := x509.ParseCertificate(leaf.Bytes)
	if err != nil {
		return time.Time{}, err
	}
	return cert.NotAfter, nil
}

func writeNew(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
