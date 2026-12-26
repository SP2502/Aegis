package dns

import (
	"aegis/core/policy"
	"aegis/internal/config"
	"context"
	"net"
	"sync/atomic"
	"testing"

	wire "github.com/miekg/dns"
)

func TestOrderedUpstreamFallback(t *testing.T) {
	var primaryCode atomic.Int32
	primaryCode.Store(wire.RcodeServerFailure)
	var secondaryCalls atomic.Int32
	start := func(onQuery func() int) string {
		t.Helper()
		listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ready := make(chan struct{})
		server := &wire.Server{PacketConn: listener, NotifyStartedFunc: func() { close(ready) },
			Handler: wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
				r := new(wire.Msg)
				r.SetRcode(q, onQuery())
				w.WriteMsg(r)
			})}
		go server.ActivateAndServe()
		<-ready
		t.Cleanup(func() { server.Shutdown() })
		return listener.LocalAddr().String()
	}
	primary := start(func() int { return int(primaryCode.Load()) })
	secondary := start(func() int {
		secondaryCalls.Add(1)
		return wire.RcodeSuccess
	})
	cfg := config.Default()
	cfg.DNS.Upstream = primary
	snapshot, err := cfg.Compile()
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewWithFallbacks(cfg.DNS, policy.New(snapshot), []string{secondary})
	if err != nil {
		t.Fatal(err)
	}
	request := new(wire.Msg)
	request.SetQuestion("diagnostic.example.", wire.TypeA)
	reply, err := server.exchange(context.Background(), request, false)
	if err != nil || reply.Rcode != wire.RcodeSuccess || secondaryCalls.Load() != 1 {
		t.Fatalf("expected successful backup response, got %v, %v", reply, err)
	}
	primaryCode.Store(wire.RcodeNameError)
	reply, err = server.exchange(context.Background(), request, false)
	if err != nil || reply.Rcode != wire.RcodeNameError || secondaryCalls.Load() != 1 {
		t.Fatalf("authoritative negative response triggered failover: %v, %v", reply, err)
	}
}
