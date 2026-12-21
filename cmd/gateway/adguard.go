package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/bcrypt"
)

// Initial configuration for the pinned AdGuard Home image on Docker's backend network.
const adguardConfig = `schema_version: 29
http:
  address: 0.0.0.0:80
users:
  - name: admin
    password: "%s"
dns:
  bind_hosts:
    - 0.0.0.0
  port: 53
  upstream_dns:
    - gateway:5353
  bootstrap_dns:
    - 127.0.0.11:53
  fallback_dns: []
  use_private_ptr_resolvers: false
`

func writeAdGuardConfig(in io.Reader, out io.Writer) error {
	raw, err := io.ReadAll(io.LimitReader(in, 75))
	if err != nil {
		return err
	}
	defer clear(raw)
	password := bytes.TrimSuffix(raw, []byte("\n"))
	password = bytes.TrimSuffix(password, []byte("\r"))
	if len(password) < 12 || len(password) > 72 || bytes.ContainsAny(password, "\r\n\x00") {
		return errors.New("expected a single password of 12 to 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword(password, 12)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, adguardConfig, hash)
	return err
}
