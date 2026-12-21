package proxy
import("net/netip";"testing")
func TestPublicIPv4(t *testing.T){
 for _,s:=range []string{"127.0.0.1","10.0.0.1","169.254.169.254","100.64.0.1","192.0.2.1","::1","::ffff:10.0.0.1","240.0.0.1"}{
 if PublicIPv4(netip.MustParseAddr(s)){t.Errorf("accepted %s",s)}
 }
 if !PublicIPv4(netip.MustParseAddr("8.8.8.8")){t.Fatal("public IP rejected")}
}
