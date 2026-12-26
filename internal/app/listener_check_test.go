package app

import (
	"context"
	wire "github.com/miekg/dns"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestListenerCheckToleratesRouterQuirksButNotFailure(t *testing.T) {
	for name, tt := range map[string]struct {
		codes []int
		want  bool
	}{
		"answers":              {[]int{wire.RcodeSuccess}, true},
		"router refuses root":  {[]int{wire.RcodeRefused}, true},
		"one lost upstream":    {[]int{wire.RcodeServerFailure, wire.RcodeSuccess}, true},
		"upstream unreachable": {[]int{wire.RcodeServerFailure}, false},
	} {
		t.Run(name, func(t *testing.T) {
			conn, err := net.ListenPacket("udp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			started := make(chan struct{})
			s := &wire.Server{PacketConn: conn, NotifyStartedFunc: func() { close(started) }, Handler: wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
				n := int(calls.Add(1)) - 1
				r := new(wire.Msg)
				r.SetRcode(q, tt.codes[min(n, len(tt.codes)-1)])
				w.WriteMsg(r)
			})}
			go s.ActivateAndServe()
			<-started
			defer s.Shutdown()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if got := listenerAnswers(ctx, "udp", conn.LocalAddr().String()); got != tt.want {
				t.Fatalf("got %v after %d tries", got, calls.Load())
			}
			if !tt.want && calls.Load() != 3 {
				t.Fatalf("gave up after %d tries", calls.Load())
			}
		})
	}
}
