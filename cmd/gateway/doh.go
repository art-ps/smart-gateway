package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/art-ps/smart-gateway/internal/doh"
	"github.com/miekg/dns"
)

func checkDoH(ip netip.Addr, rule, host string) error {
	if !validHostname(host) {
		return fmt.Errorf("invalid DOH_HOSTNAME")
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:8443")
		},
		TLSClientConfig:   &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2: true,
	}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	q := probeQuestion(rule)
	raw, err := q.Pack()
	if err != nil {
		return err
	}
	resp, err := client.Post("https://"+host+"/dns-query", doh.MediaType, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != doh.MediaType {
		return fmt.Errorf("unexpected DoH response: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, dns.MaxMsgSize+1))
	if err != nil {
		return err
	}
	a := new(dns.Msg)
	if len(data) > dns.MaxMsgSize || a.Unpack(data) != nil || !a.Response || a.Id != q.Id || len(a.Question) != 1 || a.Question[0] != q.Question[0] {
		return fmt.Errorf("invalid DoH reply")
	}
	return checkAnswer(a, ip, "DoH", q.Question[0].Name)
}
