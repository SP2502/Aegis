package dns

import (
	"aegis-intelligence/pkg/dataset"
	"aegis/core/policy"
	"context"
	wire "github.com/miekg/dns"
	"sync"
	"sync/atomic"
	"testing"
)

type categoryReader struct {
	active atomic.Pointer[dataset.Reader]
}

func (c *categoryReader) LookupNormalized(s string) (uint16, uint64) {
	return c.active.Load().LookupNormalized(s), 20261012060000
}
func TestDatasetUDP_TCP_CNAME_AndSwap(t *testing.T) {
	s, engine := resolver(t, upstream(t))
	snap, _ := policy.Compile(nil, policy.Options{Version: 2, EnabledCategoryMask: 1})
	engine.Reload(snap)
	raw, _ := dataset.Compile([]dataset.Entry{{Domain: "blocked.example", Exact: 1}})
	r, _ := dataset.Open(raw)
	source := &categoryReader{}
	source.active.Store(r)
	engine.SetCategorySource(source)
	query := func(network, domain string, qtype uint16, want int) {
		t.Helper()
		q := new(wire.Msg)
		q.SetQuestion(domain, qtype)
		answer, _, e := (&wire.Client{Net: network}).ExchangeContext(context.Background(), q, s.Address())
		if e != nil || answer == nil || answer.Rcode != want {
			t.Errorf("%s %s %v %v", network, domain, answer, e)
		}
	}
	for _, net := range []string{"udp", "tcp"} {
		for _, qt := range []uint16{wire.TypeA, wire.TypeAAAA} {
			query(net, "blocked.example.", qt, wire.RcodeNameError)
			query(net, "sub.blocked.example.", qt, wire.RcodeSuccess)
			query(net, "alias.example.", qt, wire.RcodeNameError)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				query("udp", "blocked.example.", wire.TypeA, wire.RcodeNameError)
			}
		}()
	}
	for i := 0; i < 30; i++ {
		newRaw, _ := dataset.Compile([]dataset.Entry{{Domain: "blocked.example", Exact: 1}})
		newReader, _ := dataset.Open(newRaw)
		source.active.Store(newReader)
	}
	wg.Wait()
	snap, _ = policy.Compile(nil, policy.Options{Version: 3})
	engine.Reload(snap)
	query("tcp", "blocked.example.", wire.TypeAAAA, wire.RcodeSuccess)
	engine.SetCategorySource(nil)
	query("udp", "blocked.example.", wire.TypeA, wire.RcodeSuccess)
}
