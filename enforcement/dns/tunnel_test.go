package dns

import (
	"aegis/core/policy"
	"aegis/internal/config"
	"context"
	wire "github.com/miekg/dns"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestTunnelListenerServesOnlyThisPC(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	if r := query(t, s.Address(), "udp", "allowed.example", wire.TypeA); r == nil {
		t.Fatal("ordinary listener")
	}
	if !s.admits(&net.UDPAddr{IP: net.IPv4(10, 9, 9, 9)}) {
		t.Fatal("ordinary listener gained a peer rule")
	}
	s.onlyPeer = netip.MustParseAddr("10.2.0.2")
	for address, want := range map[string]bool{"10.2.0.2:5000": true, "10.2.0.1:5000": false, "127.0.0.1:5000": false, "[::ffff:10.2.0.2]:5000": true, "[::1]:5000": false} {
		a := netip.MustParseAddrPort(address)
		if s.admits(net.UDPAddrFromAddrPort(a)) != want || s.admits(net.TCPAddrFromAddrPort(a)) != want {
			t.Fatal(address)
		}
	}
}

func TestTunnelListenerRules(t *testing.T) {
	snapshot, err := policy.Compile(nil, policy.Options{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	c := config.Default().DNS
	local := netip.MustParseAddr("10.2.0.2")
	s, err := NewTunnel(c, policy.New(snapshot), local, []string{"10.2.0.1:53"})
	if err != nil || s.cfg.Listen != "10.2.0.2:53" || s.onlyPeer != local {
		t.Fatal(s, err)
	}
	for _, ok := range []string{"100.71.2.3", "127.0.0.1", "172.16.0.2"} {
		if _, err := NewTunnel(c, policy.New(snapshot), netip.MustParseAddr(ok), []string{"10.2.0.1:53"}); err != nil {
			t.Fatal(ok, err)
		}
	}
	for name, bad := range map[string]struct {
		local     string
		upstreams []string
	}{
		"loop to itself":  {"10.2.0.2", []string{"10.2.0.2:53"}},
		"loop to Aegis":   {"10.2.0.2", []string{"10.2.0.1:53", "127.0.0.1:53"}},
		"public address":  {"203.0.113.4", []string{"10.2.0.1:53"}},
		"other loopback":  {"127.0.0.2", []string{"10.2.0.1:53"}},
		"IPv6":            {"fd00::2", []string{"10.2.0.1:53"}},
		"nowhere to send": {"10.2.0.2", nil},
	} {
		if _, err := NewTunnel(c, policy.New(snapshot), netip.MustParseAddr(bad.local), bad.upstreams); err == nil {
			t.Fatal("accepted", name)
		}
	}
}

func TestForeignPeerGetsNoAnswer(t *testing.T) {
	snapshot, _ := policy.Compile(nil, policy.Options{Version: 1})
	c := config.Default().DNS
	c.Upstream = upstream(t)
	s, err := New(c, policy.New(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	s.onlyPeer = netip.MustParseAddr("10.2.0.2")
	if err = s.StartIsolated(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer s.Stop(context.Background())
	for _, network := range []string{"udp", "tcp"} {
		for i := 0; i < 3; i++ {
			q := new(wire.Msg)
			q.SetQuestion("allowed.example.", wire.TypeA)
			if r, _, err := (&wire.Client{Net: network, Timeout: 300 * time.Millisecond}).Exchange(q, s.Address()); err == nil {
				t.Fatal(network, "answered a foreign peer", r)
			}
		}
	}
	if !s.Running() {
		t.Fatal("refusing a peer stopped the listener")
	}
}
