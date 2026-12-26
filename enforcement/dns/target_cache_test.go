package dns

import (
	"aegis/core/policy"
	"context"
	"errors"
	wire "github.com/miekg/dns"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func cachedTarget(ttl uint32) *wire.Msg {
	q := new(wire.Msg)
	q.SetQuestion("forcesafesearch.google.com.", wire.TypeA)
	r := new(wire.Msg)
	r.SetReply(q)
	r.Answer = []wire.RR{&wire.A{Hdr: wire.RR_Header{Name: "forcesafesearch.google.com.", Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: ttl}, A: net.ParseIP("192.0.2.5")}}
	return r
}
func TestTargetCacheSingleFlightCancellationTTLAndIsolation(t *testing.T) {
	var c targetCache
	key := targetKey{name: "forcesafesearch.google.com.", typ: wire.TypeA}
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	load := func() (*wire.Msg, error) {
		if calls.Add(1) == 1 {
			close(entered)
		}
		<-release
		return cachedTarget(60), nil
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, _, err := c.lookup(context.Background(), key, load); err != nil {
			t.Error(err)
		}
	}()
	<-entered
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := c.lookup(cancelled, key, load); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, _, err := c.lookup(context.Background(), key, load)
			if err != nil {
				t.Error(err)
				return
			}
			v.msg.Answer[0].Header().Ttl = 999
		}()
	}
	deadline := time.NewTimer(time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer deadline.Stop()
	defer ticker.Stop()
wait:
	for {
		select {
		case <-deadline.C:
			t.Fatal("followers not admitted")
		case <-ticker.C:
			if c.joined.Load() == 6 {
				break wait
			}
		}
	}
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal("duplicate target work", calls.Load())
	}
	v, hit, err := c.lookup(context.Background(), key, load)
	if err != nil || !hit || v.msg.Answer[0].Header().Ttl > 60 {
		t.Fatal(v, hit, err)
	}
	c.mu.Lock()
	old := c.entries[key]
	old.expires = time.Now().Add(-time.Second)
	c.entries[key] = old
	c.mu.Unlock()
	_, hit, err = c.lookup(context.Background(), key, func() (*wire.Msg, error) { calls.Add(1); return cachedTarget(60), nil })
	if err != nil || hit || calls.Load() != 2 {
		t.Fatal(hit, err, calls.Load())
	}
	c.invalidate()
	for i := 0; i < 2; i++ {
		if _, _, err := c.lookup(context.Background(), key, func() (*wire.Msg, error) { return nil, errors.New("failure") }); err == nil {
			t.Fatal("failure cached as success")
		}
	}
	for i := 0; i < 2; i++ {
		_, hit, err := c.lookup(context.Background(), key, func() (*wire.Msg, error) { return cachedTarget(0), nil })
		if err != nil || hit {
			t.Fatal("zero TTL cached", hit, err)
		}
	}
	if c.status().Entries != 0 {
		t.Fatal(c.status())
	}
	if _, _, err = c.lookup(context.Background(), targetKey{name: "attacker.test", typ: wire.TypeA}, load); err == nil {
		t.Fatal("arbitrary cache key accepted")
	}
}
func TestTargetCacheBoundsAndAging(t *testing.T) {
	var c targetCache
	for name := range reviewedTargets {
		for _, typ := range []uint16{wire.TypeA, wire.TypeAAAA} {
			for _, tcp := range []bool{false, true} {
				for _, do := range []bool{false, true} {
					for _, rd := range []bool{false, true} {
						_, _, err := c.lookup(context.Background(), targetKey{name, typ, tcp, do, rd}, func() (*wire.Msg, error) { return cachedTarget(600), nil })
						if err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	status := c.status()
	if status.Entries != status.MaxEntries || status.MaxEntries != 96 || status.InFlight != 0 || status.RetainedWireBytes <= 0 {
		t.Fatal(status)
	}
	v := ageEntry(targetEntry{msg: cachedTarget(5), at: time.Now().Add(-3 * time.Second)}, time.Now())
	if v.msg.Answer[0].Header().Ttl > 2 {
		t.Fatal(v.msg)
	}
	c.reset()
	if c.status().Entries != 0 {
		t.Fatal("restart retained cache")
	}
}
func TestTargetCachePolicyRechecked(t *testing.T) {
	s, e := resolver(t, upstream(t))
	safeEngine(t, e, 2, true, nil)
	if r := query(t, s.Address(), "udp", "www.google.com", wire.TypeA); r.Rcode != 0 {
		t.Fatal(r)
	}
	rule := policy.Rule{ID: "target", Domain: "forcesafesearch.google.com", Scope: policy.Exact, Category: "custom", Action: policy.Block, Source: "user", Enabled: true, Revision: 1}
	safeEngine(t, e, 3, true, []policy.Rule{rule})
	for _, typ := range []uint16{wire.TypeA, wire.TypeAAAA, wire.TypeHTTPS, wire.TypeTXT} {
		if r := query(t, s.Address(), "udp", "www.google.com", typ); r.Rcode != wire.RcodeNameError {
			t.Fatal("cached target bypassed block", r)
		}
	}
}
func BenchmarkSafeSearchCacheHit(b *testing.B) {
	s, e := resolver(b, upstream(b))
	safeEngine(b, e, 2, true, nil)
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	p, _ := q.Pack()
	s.process(context.Background(), p, false)
	b.ReportAllocs()
	for b.Loop() {
		s.process(context.Background(), p, false)
	}
}
func BenchmarkSafeSearchCacheMiss(b *testing.B) {
	s, e := resolver(b, upstream(b))
	safeEngine(b, e, 2, true, nil)
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	p, _ := q.Pack()
	b.ReportAllocs()
	for b.Loop() {
		s.targets.invalidate()
		s.process(context.Background(), p, false)
	}
}
func BenchmarkSafeSearchConcurrent(b *testing.B) {
	s, e := resolver(b, upstream(b))
	safeEngine(b, e, 2, true, nil)
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	p, _ := q.Pack()
	s.process(context.Background(), p, false)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			s.process(context.Background(), p, false)
		}
	})
}

type toggledCategories struct{ mask atomic.Uint32 }

func (s *toggledCategories) LookupNormalized(name string) (uint16, uint64) {
	if name == "www.google.com" {
		return uint16(s.mask.Load()), 2
	}
	return 0, 2
}
func TestDatasetChangeInvalidatesProviderEvidence(t *testing.T) {
	s, e := resolver(t, upstream(t))
	c := safeConfig()
	snapshot, err := policy.Compile(nil, policy.Options{Version: 2, ExplicitEnabled: true, SafeSearch: c, EnabledCategoryMask: policy.CategoryAdult})
	if err != nil {
		t.Fatal(err)
	}
	e.Reload(snapshot)
	source := new(toggledCategories)
	e.SetCategorySource(source)
	if status := s.VerifySafeSearch(context.Background(), c, true, 2); !status.DNSMappingVerified {
		t.Fatal(status)
	}
	before := s.SafeSearchStatus(c, true, 2).Probes[0].CheckedAt
	source.mask.Store(uint32(policy.CategoryAdult))
	if r := query(t, s.Address(), "udp", "www.google.com", wire.TypeA); r.Rcode != wire.RcodeNameError {
		t.Fatal(r)
	}
	status := s.SafeSearchStatus(c, true, 2)
	if status.DNSMappingVerified || status.ReasonCode != "POLICY_CONFLICT" {
		t.Fatal(status)
	}
	if status.Probes[0].CheckedAt != before || !status.Probes[0].PolicyInvalidated {
		t.Fatal("policy inspection fabricated DNS timestamp", status.Probes[0])
	}
}

func TestConcurrentDNSRequestsShareOneTargetExchange(t *testing.T) {
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", tcp.Addr().String())
	if err != nil {
		tcp.Close()
		t.Fatal(err)
	}
	var exchanges atomic.Int32
	handler := wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
		exchanges.Add(1)
		timer := time.NewTimer(25 * time.Millisecond)
		<-timer.C
		r := new(wire.Msg)
		r.SetReply(q)
		r.Answer = []wire.RR{&wire.A{Hdr: wire.RR_Header{Name: q.Question[0].Name, Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.6")}}
		w.WriteMsg(r)
	})
	ready1, ready2 := make(chan struct{}), make(chan struct{})
	u := &wire.Server{PacketConn: udp, Handler: handler, NotifyStartedFunc: func() { close(ready1) }}
	v := &wire.Server{Listener: tcp, Handler: handler, NotifyStartedFunc: func() { close(ready2) }}
	go u.ActivateAndServe()
	go v.ActivateAndServe()
	<-ready1
	<-ready2
	defer u.Shutdown()
	defer v.Shutdown()
	s, e := resolver(t, tcp.Addr().String())
	safeEngine(t, e, 2, true, nil)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := query(t, s.Address(), "udp", "www.google.com", wire.TypeA)
			if r.Rcode != 0 || len(r.Answer) != 2 {
				t.Error(r)
			}
		}()
	}
	wg.Wait()
	if exchanges.Load() != 1 || s.TargetCacheStatus().Coalesced == 0 {
		t.Fatal("duplicate cold target exchanges", exchanges.Load(), s.TargetCacheStatus())
	}
}
