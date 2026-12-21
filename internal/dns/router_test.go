package dns

import (
 "net"
 "net/netip"
 "testing"
 "github.com/miekg/dns"
)
type writer struct { msg *dns.Msg }
func(w *writer) LocalAddr() net.Addr{return &net.UDPAddr{}}
func(w *writer) RemoteAddr() net.Addr{return &net.UDPAddr{}}
func(w *writer) WriteMsg(m *dns.Msg) error {w.msg=m;return nil}
func(w *writer) Write(b []byte)(int,error){return len(b),nil}
func(w *writer) Close()error{return nil}
func(w *writer) TsigStatus()error{return nil}
func(w *writer) TsigTimersOnly(bool){}
func(w *writer) Hijack(){}
func TestRouting(t *testing.T){
 r:=Router{Rules:[]string{"*.example.com"},Gateway:netip.MustParseAddr("10.77.0.1")}
 for _,typ:=range []uint16{dns.TypeA,dns.TypeAAAA,dns.TypeHTTPS,dns.TypeSVCB}{
  q:=new(dns.Msg);q.SetQuestion("api.example.com.",typ)
  w:=new(writer);r.ServeDNS(w,q)
  if w.msg==nil||w.msg.Rcode!=dns.RcodeSuccess{t.Fatal("invalid response")}
  if typ==dns.TypeA {if len(w.msg.Answer)!=1||w.msg.Answer[0].(*dns.A).A.String()!="10.77.0.1"{t.Fatal("wrong A record")}} else if len(w.msg.Answer)!=0{t.Fatal("unexpected answer")}
 }
}
func TestMalformed(t *testing.T){
 w:=new(writer);Router{}.ServeDNS(w,new(dns.Msg))
 if w.msg.Rcode!=dns.RcodeFormatError{t.Fatal("expected FORMERR")}
}
