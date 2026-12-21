package doh

import (
	"bytes"
	"encoding/base64"
	"net"
	"net/http/httptest"
	"testing"

	"github.com/miekg/dns"
)

func TestRequests(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ready := make(chan struct{})
	srv := dns.Server{Listener: l, NotifyStartedFunc: func() { close(ready) }, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
		a := new(dns.Msg).SetRcode(q, dns.RcodeNameError)
		if q.Question[0].Name == "mismatch.example." {
			a.Question[0].Name = "different.example."
		}
		w.WriteMsg(a)
	})}
	done := make(chan error, 1)
	go func() { done <- srv.ActivateAndServe() }()
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	}
	defer func() { srv.Shutdown(); <-done }()
	const host = "dns.example.org"
	handler := Handler{Host: host, Upstream: l.Addr().String()}
	q := new(dns.Msg).SetQuestion("demo.example.", dns.TypeA)
	raw, _ := q.Pack()
	bad, _ := new(dns.Msg).SetQuestion("mismatch.example.", dns.TypeA).Pack()
	for _, tc := range []struct {
		method, path, typ, sni string
		body                   []byte
		status                 int
	}{
		{"GET", "/dns-query?dns=" + base64.RawURLEncoding.EncodeToString(raw), "", host, nil, 200},
		{"POST", "/dns-query", MediaType, host, raw, 200},
		{"POST", "/dns-query", MediaType, "wrong.example", raw, 421},
		{"GET", "/control/status", "", host, nil, 404},
		{"GET", "/dns-query?dns=!!!", "", host, nil, 400},
		{"POST", "/dns-query", MediaType, host, bad, 502},
		{"POST", "/dns-query", MediaType, host, make([]byte, 65536), 413},
		{"POST", "/dns-query", "text/plain", host, raw, 415},
		{"PUT", "/dns-query", MediaType, host, raw, 405},
	} {
		req := httptest.NewRequest(tc.method, "https://"+host+tc.path, bytes.NewReader(tc.body))
		req.TLS.ServerName = tc.sni
		req.Header.Set("Content-Type", tc.typ)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("%s %s: got %d want %d", tc.method, tc.path, w.Code, tc.status)
		}
		if tc.status == 200 {
			var answer dns.Msg
			if w.Header().Get("Content-Type") != MediaType || answer.Unpack(w.Body.Bytes()) != nil || answer.Id != q.Id || answer.Rcode != dns.RcodeNameError {
				t.Error("DNS response was not preserved")
			}
		}
	}
}
