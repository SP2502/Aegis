package dns

import (
	"aegis/core/policy"
	"aegis/core/safesearch"
	"context"
	wire "github.com/miekg/dns"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func safeConfig() safesearch.Config {
	return safesearch.Config{Enabled: true, Providers: []string{"google", "bing"}}
}
func safeEngine(t testing.TB, e *policy.Engine, version uint64, on bool, rules []policy.Rule) {
	t.Helper()
	c := safeConfig()
	c.Enabled = on
	s, err := policy.Compile(rules, policy.Options{Version: version, ExplicitEnabled: true, CustomEnabled: true, SafeSearch: c})
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Reload(s); err != nil {
		t.Fatal(err)
	}
}

// All upstream activity is local. Modes exercise malicious/malformed target answers.
func safeUpstream(t testing.TB) (string, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", tcp.Addr().String())
	if err != nil {
		tcp.Close()
		t.Fatal(err)
	}
	mode, original := new(atomic.Int32), new(atomic.Int32)
	handler := wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
		r := new(wire.Msg)
		r.SetReply(q)
		r.AuthenticatedData = true
		r.RecursionAvailable = true
		h := q.Question[0]
		hdr := wire.RR_Header{Name: h.Name, Rrtype: h.Qtype, Class: wire.ClassINET, Ttl: 300}
		if h.Name == "www.google.com." || h.Name == "www.bing.com." || h.Name == "edgeservices.bing.com." {
			original.Add(1)
		}
		isTarget := h.Name == "forcesafesearch.google.com." || h.Name == "strict.bing.com."
		if h.Name == "alias.example." {
			r.Answer = []wire.RR{&wire.CNAME{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 60}, Target: "www.google.com."}}
			w.WriteMsg(r)
			return
		}
		if isTarget {
			switch mode.Load() {
			case 1, 11:
				if h.Qtype == wire.TypeAAAA || mode.Load() == 11 {
					r.Ns = []wire.RR{&wire.SOA{Hdr: wire.RR_Header{Name: "com.", Rrtype: wire.TypeSOA, Class: wire.ClassINET, Ttl: 60}, Ns: "ns.example.", Mbox: "hostmaster.example.", Serial: 1, Minttl: 60}}
					w.WriteMsg(r)
					return
				}
			case 2:
				r.Rcode = wire.RcodeServerFailure
				w.WriteMsg(r)
				return
			case 3:
				hdr.Name = "unrelated.example."
			case 4:
				r.Answer = []wire.RR{&wire.CNAME{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 60}, Target: "blocked.example."}}
				w.WriteMsg(r)
				return
			case 5:
				r.Answer = []wire.RR{&wire.CNAME{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 60}, Target: h.Name}}
				w.WriteMsg(r)
				return
			case 6:
				c := &wire.CNAME{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 60}, Target: "cdn.example."}
				r.Answer = []wire.RR{c, wire.Copy(c)}
				w.WriteMsg(r)
				return
			case 7:
				w.WriteMsg(r)
				return
			case 9:
				if _, ok := w.RemoteAddr().(*net.UDPAddr); ok {
					r.Truncated = true
				} else {
					r.Rcode = wire.RcodeServerFailure
				}
				w.WriteMsg(r)
				return
			case 15:
				if _, ok := w.RemoteAddr().(*net.UDPAddr); ok {
					r.Truncated = true
					w.WriteMsg(r)
					return
				}
			case 12:
				return
			case 13:
				r.Answer = append(r.Answer, &wire.CNAME{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 60}, Target: "cdn.example."})
			case 10:
				c := &wire.CNAME{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 500}, Target: "cdn.example."}
				r.Answer = append(r.Answer, c)
				hdr.Name = "cdn.example."
			}
		}
		switch h.Qtype {
		case wire.TypeA:
			ip := "192.0.2.44"
			if isTarget && mode.Load() == 8 {
				ip = "127.0.0.1"
			}
			r.Answer = append(r.Answer, &wire.A{Hdr: hdr, A: net.ParseIP(ip)})
		case wire.TypeAAAA:
			r.Answer = append(r.Answer, &wire.AAAA{Hdr: hdr, AAAA: net.ParseIP("2001:db8::44")})
		case wire.TypeTXT:
			r.Answer = append(r.Answer, &wire.TXT{Hdr: hdr, Txt: []string{"unchanged"}})
		}
		r.Extra = []wire.RR{&wire.A{Hdr: wire.RR_Header{Name: "unrelated.example.", Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 300}, A: net.ParseIP("192.0.2.9")}}
		w.WriteMsg(r)
	})
	ready1, ready2 := make(chan struct{}), make(chan struct{})
	u := &wire.Server{PacketConn: udp, Handler: handler, NotifyStartedFunc: func() { close(ready1) }}
	v := &wire.Server{Listener: tcp, Handler: handler, NotifyStartedFunc: func() { close(ready2) }}
	go u.ActivateAndServe()
	go v.ActivateAndServe()
	<-ready1
	<-ready2
	t.Cleanup(func() { u.Shutdown(); v.Shutdown() })
	return tcp.Addr().String(), mode, original
}
func TestSafeSearchMappingRealUDPAndTCP(t *testing.T) {
	up, mode, original := safeUpstream(t)
	s, e := resolver(t, up)
	safeEngine(t, e, 2, true, nil)
	for _, transport := range []string{"udp", "tcp"} {
		for _, host := range []string{"WWW.GOOGLE.COM.", "www.bing.com", "edgeservices.bing.com"} {
			for _, typ := range []uint16{wire.TypeA, wire.TypeAAAA} {
				r := query(t, s.Address(), transport, host, typ)
				if r.Rcode != 0 || r.AuthenticatedData || len(r.Answer) != 2 || len(r.Extra) != 0 || len(r.Ns) != 0 {
					t.Fatal(r)
				}
				c, ok := r.Answer[0].(*wire.CNAME)
				if !ok || !strings.EqualFold(c.Hdr.Name, wire.Fqdn(host)) || c.Hdr.Ttl > 60 {
					t.Fatal(r)
				}
				if r.Answer[1].Header().Rrtype != typ || r.Answer[1].Header().Name != c.Target || r.Answer[1].Header().Ttl > 60 {
					t.Fatal(r)
				}
			}
		}
	}
	status := s.SafeSearchStatus(safeConfig(), true, 2)
	if !status.DNSMappingVerified || status.EnforcementState != "PARTIALLY_ENFORCED" || status.BrowserVerified || status.SystemWideEnforced || len(status.Probes) != 12 {
		t.Fatal(status)
	}
	if original.Load() != 0 {
		t.Fatal("original provider query forwarded")
	}
	for _, typ := range []uint16{wire.TypeCNAME, wire.TypeHTTPS, wire.TypeSVCB, wire.TypeTXT, wire.TypeANY} {
		r := query(t, s.Address(), "udp", "www.google.com", typ)
		if len(r.Answer) != 1 || r.Answer[0].Header().Rrtype != wire.TypeCNAME || r.Rcode != 0 {
			t.Fatal(r)
		}
	}
	r := query(t, s.Address(), "udp", "other.bing.com", wire.TypeTXT)
	if len(r.Answer) != 1 || r.Answer[0].Header().Rrtype != wire.TypeTXT {
		t.Fatal(r)
	}
	mode.Store(10)
	s.targets.invalidate()
	r = query(t, s.Address(), "tcp", "www.google.com", wire.TypeA)
	if r.Rcode != 0 || len(r.Answer) != 3 || r.Answer[2].Header().Name != "cdn.example." {
		t.Fatal(r)
	}
	mode.Store(1)
	s.targets.invalidate()
	status = s.VerifySafeSearch(context.Background(), safeConfig(), true, 2)
	if !status.DNSMappingVerified {
		t.Fatal(status)
	}
	for _, p := range status.Probes {
		if p.RecordType == "AAAA" && !p.NoAddress {
			t.Fatal(p)
		}
	}
	r = query(t, s.Address(), "tcp", "alias.example", wire.TypeA)
	if r.Rcode != wire.RcodeRefused {
		t.Fatal("alias bypass", r)
	}
}
func TestSafeSearchTargetFailuresAndExpiry(t *testing.T) {
	up, mode, _ := safeUpstream(t)
	s, e := resolver(t, up)
	safeEngine(t, e, 2, true, []policy.Rule{{ID: "target-block", Domain: "blocked.example", Scope: policy.Exact, Category: "custom", Action: policy.Block, Source: "user", Enabled: true, Revision: 1}})
	for _, n := range []int32{2, 3, 4, 5, 6, 7, 8, 9, 12, 13} {
		mode.Store(n)
		r := query(t, s.Address(), "udp", "www.google.com", wire.TypeA)
		if r.Rcode != wire.RcodeServerFailure {
			t.Fatal(n, r)
		}
	}
	if status := s.SafeSearchStatus(safeConfig(), true, 2); status.EnforcementState != "DEGRADED" || status.DNSMappingVerified {
		t.Fatal(status)
	}
	mode.Store(11)
	noAddresses := s.VerifySafeSearch(context.Background(), safeConfig(), true, 2)
	if noAddresses.DNSMappingVerified || noAddresses.ReasonCode != "TARGET_NO_ADDRESS" {
		t.Fatal(noAddresses)
	}
	mode.Store(0)
	status := s.VerifySafeSearch(context.Background(), safeConfig(), true, 2)
	if !status.DNSMappingVerified {
		t.Fatal(status)
	}
	if s.SafeSearchStatus(safeConfig(), true, 3).DNSMappingVerified {
		t.Fatal("old version reused")
	}
	s.safeMu.Lock()
	for k, p := range s.safeProbes {
		p.ValidUntil = time.Now().Add(-time.Second)
		s.safeProbes[k] = p
	}
	s.safeMu.Unlock()
	if s.SafeSearchStatus(safeConfig(), true, 2).DNSMappingVerified {
		t.Fatal("expired verification reused")
	}
	if status := s.SafeSearchStatus(safeConfig(), false, 2); status.EnforcementState != "DISABLED" || status.DNSMappingVerified {
		t.Fatal(status)
	}
	// A cancelled verification cannot retain previous success.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	status = s.VerifySafeSearch(ctx, safeConfig(), true, 2)
	if status.DNSMappingVerified {
		t.Fatal(status)
	}
	if err := s.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.SafeSearchStatus(safeConfig(), true, 2).DNSMappingVerified {
		t.Fatal("stopped listener protected")
	}
	if err := s.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.SafeSearchStatus(safeConfig(), true, 2).DNSMappingVerified {
		t.Fatal("restart reused probes")
	}
}
func TestSafeSearchReloadDuringTraffic(t *testing.T) {
	s, e := resolver(t, upstream(t))
	safeEngine(t, e, 2, true, nil)
	var wg sync.WaitGroup
	for n := 0; n < 2; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				r := query(t, s.Address(), "tcp", "www.google.com", wire.TypeA)
				if r.Rcode != 0 || len(r.Answer) < 1 || len(r.Answer) > 2 {
					t.Error(r)
				}
			}
		}()
	}
	for i := 0; i < 30; i++ {
		safeEngine(t, e, uint64(i+3), i%2 == 0, nil)
	}
	wg.Wait()
	safeEngine(t, e, 100, false, nil)
	r := query(t, s.Address(), "tcp", "www.google.com", wire.TypeA)
	if len(r.Answer) != 1 || r.Answer[0].Header().Rrtype != wire.TypeA {
		t.Fatal(r)
	}
}
func BenchmarkSafeSearchDNS(b *testing.B) {
	s, e := resolver(b, upstream(b))
	safeEngine(b, e, 2, true, nil)
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	packet, _ := q.Pack()
	b.ReportAllocs()
	for b.Loop() {
		if len(s.process(context.Background(), packet, false)) == 0 {
			b.Fatal("no reply")
		}
	}
}

func TestRegionalHostUsesTheStrictTargetAndLeavesNoTrace(t *testing.T) {
	up, _, _ := safeUpstream(t)
	s, e := resolver(t, up)
	safeEngine(t, e, 2, true, nil)
	r := query(t, s.Address(), "udp", "www.google.co.in", wire.TypeA)
	if r.Rcode != wire.RcodeSuccess || len(r.Answer) < 2 {
		t.Fatal(r)
	}
	if alias, ok := r.Answer[0].(*wire.CNAME); !ok || alias.Target != "forcesafesearch.google.com." {
		t.Fatal(r.Answer[0])
	}
	s.safeMu.Lock()
	defer s.safeMu.Unlock()
	if len(s.safeProbes) != 0 {
		t.Fatal("a regional visit was recorded")
	}
}
