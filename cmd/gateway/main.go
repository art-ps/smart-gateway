package main
import (
 "log"
 "net"
 "net/netip"
 "os"
 "strings"
 "github.com/miekg/dns"
 router "github.com/art-ps/smart-gateway/internal/dns"
 "github.com/art-ps/smart-gateway/internal/proxy"
)
func main(){
 ip,e:=netip.ParseAddr(os.Getenv("GATEWAY_IP"));if e!=nil||!ip.Is4()||ip.IsUnspecified(){log.Fatal("valid GATEWAY_IP required")}
 rules:=strings.Fields(os.Getenv("ROUTED_DOMAINS"));if len(rules)==0{log.Fatal("ROUTED_DOMAINS required")}
 upstream:=os.Getenv("DNS_UPSTREAM");if upstream==""{upstream="1.1.1.1:53"}
 r:=router.Router{Rules:rules,Gateway:ip,Upstream:upstream}
 errs:=make(chan error,3)
 for _,network:=range []string{"udp","tcp"}{go func(n string){errs<-(&dns.Server{Addr:":5353",Net:n,Handler:r}).ListenAndServe()}(network)}
 l,e:=net.Listen("tcp",":8443");if e!=nil{log.Fatal(e)}
 defer l.Close()
 p:=proxy.Server{Rules:rules,Gateway:ip}
 sem:=make(chan struct{},128)
 go func(){for{c,e:=l.Accept();if e!=nil{errs<-e;return};select{case sem<-struct{}{}:go func(){defer func(){<-sem}();p.Handle(c)}();default:c.Close()}}}()
 log.Fatal(<-errs)
}
