package main

import (
	"net"
	"reflect"
	"testing"
)

// the QR code holds the address of the home network first, not Hamachi, a VPN or Docker
func TestLinkAddrRanking(t *testing.T) {
	up := net.FlagUp | net.FlagBroadcast
	ip := func(s ...string) []net.IP {
		var out []net.IP
		for _, x := range s {
			out = append(out, net.ParseIP(x))
		}
		return out
	}
	got := rankLinkAddrs([]linkIface{
		{"Hamachi", up, ip("25.10.0.4")},
		{"vEthernet (WSL)", up, ip("172.24.112.1")},
		{"VirtualBox Host-Only Network", up, ip("192.168.56.1")},
		{"docker0", up, ip("172.17.0.1")},
		{"ProtonVPN", up | net.FlagPointToPoint, ip("10.2.0.2")},
		{"Loopback", up | net.FlagLoopback, ip("127.0.0.1")},
		{"Ethernet 2", 0, ip("192.168.0.50")}, // down
		{"Wi-Fi", up, ip("fe80::1", "169.254.3.3", "192.168.1.23")},
		{"Ethernet", up, ip("203.0.113.7", "10.0.0.8", "192.168.1.23")},
	})
	want := []string{"192.168.1.23", "10.0.0.8", "203.0.113.7", "172.24.112.1", "192.168.56.1", "172.17.0.1", "10.2.0.2", "25.10.0.4"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	if rankLinkAddrs(nil) != nil {
		t.Fatal("no network: no address")
	}
}
