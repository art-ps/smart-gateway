package main

import (
	router "github.com/art-ps/smart-gateway/internal/dns"
	"github.com/art-ps/smart-gateway/internal/doh"
	"github.com/art-ps/smart-gateway/internal/proxy"
	"github.com/miekg/dns"
	"log"
	"net"
	"net/netip"
	"os"
	"strings"
)

func validGateway(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip))
}

func main() {
	ip, e := netip.ParseAddr(os.Getenv("GATEWAY_IP"))
	if e != nil || !validGateway(ip) {
		log.Fatal("GATEWAY_IP must be an RFC 1918 or shared (100.64.0.0/10) tunnel IPv4")
	}
	rules := strings.Fields(os.Getenv("ROUTED_DOMAINS"))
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
	errs := make(chan error, 4)
	for _, network := range []string{"udp", "tcp"} {
		go func(n string) { errs <- (&dns.Server{Addr: ":5353", Net: n, Handler: r}).ListenAndServe() }(network)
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
				go func() { defer func() { <-sem }(); p.Handle(c) }()
			default:
				c.Close()
			}
		}
	}()
	log.Fatal(<-errs)
}
