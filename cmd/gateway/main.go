package main

import (
	"crypto/rand"
	"fmt"
	router "github.com/art-ps/smart-gateway/internal/dns"
	"github.com/art-ps/smart-gateway/internal/doh"
	"github.com/art-ps/smart-gateway/internal/proxy"
	"github.com/miekg/dns"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"
)

func validGateway(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip))
}

func main() {
	ip, e := netip.ParseAddr(os.Getenv("GATEWAY_IP"))
	if e != nil || !validGateway(ip) {
		log.Fatal("GATEWAY_IP must be an RFC 1918 or shared (100.64.0.0/10) tunnel IPv4")
	}
	dir := os.Getenv("PANEL_DIR")
	rules, err := readRules(dir, strings.Fields(os.Getenv("ROUTED_DOMAINS")))
	if err != nil {
		log.Fatal(err)
	}
	upstream := os.Getenv("DNS_UPSTREAM")
	if upstream == "" {
		upstream = "1.1.1.1:53"
	}
	if err := validateConfig(rules, upstream, os.Getenv("DOT_HOSTNAME")); err != nil {
		log.Fatal(err)
	}
	dohHost := os.Getenv("DOH_HOSTNAME")
	if dohHost != "" && !validHostname(dohHost) {
		log.Fatal("invalid DOH_HOSTNAME")
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 2 {
			log.Fatal("expected one command")
		}
		switch os.Args[1] {
		case "--check-config":
		case "--adguard-config":
			if err := writeAdGuardConfig(os.Stdin, os.Stdout); err != nil {
				log.Fatal(err)
			}
			if host := os.Getenv("DOT_HOSTNAME"); host != "" {
				if err := writeDoT(os.Stdout, host); err != nil {
					log.Fatal(err)
				}
			}
		case "--check-doh":
			if err := checkDoH(ip, rules[0], dohHost); err != nil {
				log.Fatal(err)
			}
		case "--check-dot":
			if err := checkDoT(ip, rules[0], os.Getenv("DOT_HOSTNAME")); err != nil {
				log.Fatal(err)
			}
		case "--issue-profile":
			host := os.Getenv("DOT_HOSTNAME")
			if host == "" {
				log.Fatal("DOT_HOSTNAME is required")
			}
			notAfter, err := issueProfile("data", ip, host, rules, time.Now())
			if err != nil {
				log.Fatal(err)
			}
			fmt.Println("NotAfter:", notAfter.Format(time.RFC3339))
		case "--healthcheck":
			if err := health(ip, rules[0], "127.0.0.1:5353", "127.0.0.1:8443"); err != nil {
				log.Fatal(err)
			}
		default:
			log.Fatal("unknown command")
		}
		return
	}
	r := router.Router{Rules: rules, Gateway: ip, Upstream: upstream}
	admin := &panel{dir: dir, ip: ip, upstream: upstream, doh: dohHost, dot: os.Getenv("DOT_HOSTNAME")}
	admin.current.Store(&snapshot{Rules: rules, Revision: rand.Text()})
	errs := make(chan error, 5)
	if dir != "" {
		if err := admin.loadToken(); err != nil {
			log.Fatal(err)
		}
		server := &http.Server{Addr: ":9090", Handler: admin.handler(), ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
		go func() { errs <- server.ListenAndServe() }()
	}
	handler := dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
		active := r
		active.Rules = admin.current.Load().Rules
		active.ServeDNS(w, q)
	})
	for _, network := range []string{"udp", "tcp"} {
		go func(n string) { errs <- (&dns.Server{Addr: ":5353", Net: n, Handler: handler}).ListenAndServe() }(network)
	}
	l, e := net.Listen("tcp", ":8443")
	if e != nil {
		log.Fatal(e)
	}
	defer l.Close()
	p := proxy.Server{Rules: rules, Gateway: ip}
	if dohHost != "" {
		listener, srv, err := doh.Listen(dohHost)
		if err != nil {
			log.Fatal(err)
		}
		p.DoHHost = dohHost
		p.DoHAddr = listener.Addr().String()
		go func() { errs <- srv.ServeTLS(listener, "", "") }()
	}
	sem := make(chan struct{}, 128)
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				errs <- e
				return
			}
			select {
			case sem <- struct{}{}:
				go func() {
					defer func() { <-sem }()
					active := p
					active.Rules = admin.current.Load().Rules
					active.Handle(c)
				}()
			default:
				log.Printf("deny client=%s sni=\"\" reason=limit", c.RemoteAddr())
				c.Close()
			}
		}
	}()
	log.Fatal(<-errs)
}
