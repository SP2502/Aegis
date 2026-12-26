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

func TestLostAnswerIsAskedForAgain(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var lose atomic.Int32
	lose.Store(1)
	ready := make(chan struct{})
	upstream := &wire.Server{PacketConn: listener, NotifyStartedFunc: func() { close(ready) },
		Handler: wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
			if calls.Add(1) <= lose.Load() {
				return
			}
			r := new(wire.Msg)
			w.WriteMsg(r.SetReply(q))
		})}
	go upstream.ActivateAndServe()
	<-ready
	t.Cleanup(func() { upstream.Shutdown() })
	cfg := config.Default()
	cfg.DNS.Upstream, cfg.DNS.TimeoutMS = listener.LocalAddr().String(), 200
	snapshot, err := cfg.Compile()
	if err != nil {
		t.Fatal(err)
	}
	server, err := New(cfg.DNS, policy.New(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	ask := func() *wire.Msg {
		request, reply := new(wire.Msg), new(wire.Msg)
		request.SetQuestion("diagnostic.example.", wire.TypeA)
		raw, _ := request.Pack()
		if err := reply.Unpack(server.process(context.Background(), raw, false)); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	if reply := ask(); reply.Rcode != wire.RcodeSuccess || calls.Load() != 2 {
		t.Fatalf("one lost answer failed the lookup: %d after %d calls", reply.Rcode, calls.Load())
	}
	calls.Store(0)
	lose.Store(100)
	if reply := ask(); reply.Rcode != wire.RcodeServerFailure || calls.Load() != upstreamAttempts {
		t.Fatalf("retries were not bounded: %d after %d calls", reply.Rcode, calls.Load())
	}
}
