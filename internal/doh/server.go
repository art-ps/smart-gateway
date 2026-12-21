// Package doh serves DNS over HTTPS for a single private gateway hostname.
package doh

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/miekg/dns"
)

const MediaType = "application/dns-message"

type Handler struct {
	Host     string
	Upstream string
	slots    chan struct{}
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/dns-query" {
		http.NotFound(w, r)
		return
	}
	if r.TLS == nil || !strings.EqualFold(r.TLS.ServerName, h.Host) ||
		(!strings.EqualFold(r.Host, h.Host) && !strings.EqualFold(r.Host, h.Host+":443")) {
		w.WriteHeader(http.StatusMisdirectedRequest)
		return
	}
	// A single HTTP/2 connection can carry many simultaneous queries.
	if h.slots != nil {
		select {
		case h.slots <- struct{}{}:
			defer func() { <-h.slots }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	var raw []byte
	var err error
	switch r.Method {
	case http.MethodGet:
		values := r.URL.Query()["dns"]
		if len(values) != 1 || len(values[0]) > base64.RawURLEncoding.EncodedLen(dns.MaxMsgSize) {
			w.WriteHeader(400)
			return
		}
		raw, err = base64.RawURLEncoding.Strict().DecodeString(values[0])
	case http.MethodPost:
		typ, _, parseErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if parseErr != nil || typ != MediaType {
			w.WriteHeader(415)
			return
		}
		raw, err = io.ReadAll(http.MaxBytesReader(w, r.Body, dns.MaxMsgSize))
		if _, ok := err.(*http.MaxBytesError); ok {
			w.WriteHeader(413)
			return
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		w.WriteHeader(405)
		return
	}
	q := new(dns.Msg)
	if err != nil || q.Unpack(raw) != nil || q.Response || q.Opcode != dns.OpcodeQuery || len(q.Question) != 1 || q.Question[0].Qclass != dns.ClassINET {
		w.WriteHeader(400)
		return
	}
	client := dns.Client{Net: "tcp", Timeout: 5 * time.Second}
	a, _, err := client.ExchangeContext(r.Context(), q, h.Upstream)
	if err != nil || !a.Response || len(a.Question) != 1 || a.Question[0] != q.Question[0] {
		w.WriteHeader(502)
		return
	}
	data, err := a.Pack()
	if err != nil {
		w.WriteHeader(502)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", MediaType)
	w.Write(data)
}

// Listen binds only to loopback. The public-facing listener passes through
// the original TLS stream for the configured DoH hostname.
func Listen(host string) (net.Listener, *http.Server, error) {
	cert, err := tls.LoadX509KeyPair("/etc/doh/fullchain.pem", "/etc/doh/privkey.pem")
	if err != nil {
		return nil, nil, err
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, nil, err
	}
	if err := leaf.VerifyHostname(host); err != nil {
		return nil, nil, fmt.Errorf("DoH certificate: %w", err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	srv := &http.Server{
		Handler:           Handler{Host: host, Upstream: "adguard:53", slots: make(chan struct{}, 128)},
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}},
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 96 << 10,
	}
	return l, srv, nil
}
