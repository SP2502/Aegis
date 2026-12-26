package dns

import (
	"aegis/core/policy"
	"aegis/internal/config"
	"context"
	wire "github.com/miekg/dns"
	"net"
	"sync"
	"testing"
	"time"
)

func upstream(t testing.TB) string {
	t.Helper()
	tcp, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	udp, e := net.ListenPacket("udp", tcp.Addr().String())
	if e != nil {
		tcp.Close()
		t.Fatal(e)
	}
	handler := wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
		r := new(wire.Msg)
		r.SetReply(q)
		r.RecursionAvailable = true
		h := q.Question[0]
		switch h.Name {
		case "timeout.example.":
			return
		case "truncate.example.":
			if _, ok := w.RemoteAddr().(*net.UDPAddr); ok {
				r.Truncated = true
				w.WriteMsg(r)
				return
			}
		case "wrong.example.":
			r.Question[0].Name = "different.example."
		case "alias.example.":
			r.Answer = append(r.Answer, &wire.CNAME{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 60}, Target: "blocked.example."})
		}
		if len(r.Answer) == 0 {
			switch h.Qtype {
			case wire.TypeA:
				r.Answer = append(r.Answer, &wire.A{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.44")})
			case wire.TypeAAAA:
				r.Answer = append(r.Answer, &wire.AAAA{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeAAAA, Class: wire.ClassINET, Ttl: 60}, AAAA: net.ParseIP("2001:db8::44")})
			case wire.TypeSRV:
				r.Answer = append(r.Answer, &wire.SRV{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeSRV, Class: wire.ClassINET, Ttl: 60}, Port: 443, Target: "service.example."})
			case wire.TypeTXT:
				r.Answer = append(r.Answer, &wire.TXT{Hdr: wire.RR_Header{Name: h.Name, Rrtype: wire.TypeTXT, Class: wire.ClassINET, Ttl: 60}, Txt: []string{"local-test"}})
			}
		}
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
	return udp.LocalAddr().String()
}
func resolver(t testing.TB, up string) (*Server, *policy.Engine) {
	t.Helper()
	p, e := policy.Compile([]policy.Rule{{ID: "blocked", Domain: "blocked.example", Scope: policy.Subdomains, Category: "custom", Action: policy.Block, Source: "user", Enabled: true, Revision: 1}}, policy.Options{Version: 1, CustomEnabled: true})
	if e != nil {
		t.Fatal(e)
	}
	engine := policy.New(p)
	socket, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := socket.Addr().String()
	socket.Close()
	c := config.Default().DNS
	c.Listen = addr
	c.Upstream = up
	// Allow scheduling/loopback overhead in loaded CI; timeout behavior remains tested.
	c.TimeoutMS = 500
	c.Workers = 4
	c.Queue = 128
	s, e := New(c, engine)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if e := s.Stop(ctx); e != nil {
			t.Error(e)
		}
	})
	return s, engine
}
func query(t testing.TB, addr, network, host string, kind uint16) *wire.Msg {
	t.Helper()
	q := new(wire.Msg)
	q.SetQuestion(wire.Fqdn(host), kind)
	c := &wire.Client{Net: network, Timeout: 2 * time.Second}
	r, _, e := c.Exchange(q, addr)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestEndToEndUDPAndTCP(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	for _, network := range []string{"udp", "tcp"} {
		for _, kind := range []uint16{wire.TypeA, wire.TypeAAAA, wire.TypeTXT} {
			r := query(t, s.Address(), network, "allowed.example", kind)
			if r.Rcode != wire.RcodeSuccess || len(r.Answer) != 1 || r.Answer[0].Header().Rrtype != kind {
				t.Fatal(r)
			}
			r = query(t, s.Address(), network, "sub.blocked.example", kind)
			if r.Rcode != wire.RcodeNameError || len(r.Answer) != 0 {
				t.Fatal(r)
			}
		}
	}
	if r := query(t, s.Address(), "udp", "notblocked.example", wire.TypeA); r.Rcode != 0 {
		t.Fatal(r)
	}
	if r := query(t, s.Address(), "udp", "alias.example", wire.TypeA); r.Rcode != wire.RcodeNameError {
		t.Fatal("CNAME bypass", r)
	}
	if r := query(t, s.Address(), "udp", "truncate.example", wire.TypeA); r.Truncated || len(r.Answer) != 1 {
		t.Fatal("TCP fallback", r)
	}
	if s.Metrics().Blocked < 7 {
		t.Fatal(s.Metrics())
	}
}
func TestTimeoutUpstreamAndMalformed(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	r := query(t, s.Address(), "udp", "timeout.example", wire.TypeA)
	if r.Rcode != wire.RcodeServerFailure {
		t.Fatal(r)
	}
	r = query(t, s.Address(), "udp", "wrong.example", wire.TypeA)
	if r.Rcode != wire.RcodeServerFailure {
		t.Fatal("unvalidated response", r)
	}
	c, e := net.Dial("udp", s.Address())
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	c.Write([]byte{0x12, 0x34, 0, 0})
	b := make([]byte, 512)
	n, e := c.Read(b)
	if e != nil {
		t.Fatal(e)
	}
	m := new(wire.Msg)
	if e = m.Unpack(b[:n]); e != nil || m.Rcode != wire.RcodeFormatError || m.Id != 0x1234 {
		t.Fatal(m, e)
	}
}
func TestConcurrencyReloadAndRestart(t *testing.T) {
	s, p := resolver(t, upstream(t))
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				q := new(wire.Msg)
				q.SetQuestion("allowed.example.", wire.TypeAAAA)
				_, _, e := (&wire.Client{Timeout: time.Second}).Exchange(q, s.Address())
				if e != nil {
					errs <- e
					return
				}
			}
		}()
	}
	for i := 0; i < 100; i++ {
		snap, e := policy.Compile(nil, policy.Options{Version: uint64(i + 2)})
		if e != nil {
			t.Fatal(e)
		}
		p.Reload(snap)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if e := s.Stop(ctx); e != nil {
			t.Fatal(e)
		}
		cancel()
		if e := s.Start(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
}
func TestShutdownUnderLoad(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	conn, e := net.Dial("tcp", s.Address())
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close() // idle connection must not delay shutdown
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := new(wire.Msg)
			q.SetQuestion("timeout.example.", wire.TypeA)
			(&wire.Client{Timeout: time.Second}).Exchange(q, s.Address())
		}()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e = s.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	wg.Wait()
}
func TestRefusedAndLoop(t *testing.T) {
	c := config.Default().DNS
	c.Upstream = "127.0.0.1:5353"
	p, _ := policy.Compile(nil, policy.Options{Version: 1})
	if _, e := New(c, policy.New(p)); e == nil {
		t.Fatal("self upstream accepted")
	}
	s, _ := resolver(t, upstream(t))
	if e := s.Stop(context.Background()); e != nil {
		t.Fatal(e)
	}
	s.cfg.BlockResponse = "REFUSED"
	if e := s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	r := query(t, s.Address(), "udp", "blocked.example", wire.TypeA)
	if r.Rcode != wire.RcodeRefused {
		t.Fatal(r)
	}
}
func BenchmarkBlockedDNS(b *testing.B) {
	s, _ := resolver(b, upstream(b))
	q := new(wire.Msg)
	q.SetQuestion("blocked.example.", wire.TypeA)
	packet, _ := q.Pack()
	b.ReportAllocs()
	for b.Loop() {
		s.process(context.Background(), packet, false)
	}
}
func BenchmarkAllowedDNS(b *testing.B) {
	s, _ := resolver(b, upstream(b))
	q := new(wire.Msg)
	q.SetQuestion("allowed.example.", wire.TypeA)
	packet, _ := q.Pack()
	b.ReportAllocs()
	for b.Loop() {
		s.process(context.Background(), packet, false)
	}
}
func FuzzDNSPacket(f *testing.F) {
	p, _ := policy.Compile(nil, policy.Options{Version: 1})
	c := config.Default().DNS
	c.Upstream = "127.0.0.1:9"
	c.TimeoutMS = 10
	s, _ := New(c, policy.New(p))
	f.Add([]byte{1, 2, 0, 0})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 4096 {
			t.Skip()
		}
		s.process(context.Background(), b, false)
	})
}

func TestServiceNamesAndRoot(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	r := query(t, s.Address(), "udp", "_service._tcp.allowed.example", wire.TypeSRV)
	if r.Rcode != 0 || len(r.Answer) != 1 {
		t.Fatal(r)
	}
	r = query(t, s.Address(), "tcp", "_service._tcp.blocked.example", wire.TypeSRV)
	if r.Rcode != wire.RcodeNameError {
		t.Fatal("service-name policy bypass", r)
	}
	r = query(t, s.Address(), "udp", ".", wire.TypeNS)
	if r.Rcode != 0 {
		t.Fatal("root query rejected", r)
	}
}
func TestFailureMetricsRecover(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	query(t, s.Address(), "udp", "timeout.example", wire.TypeA)
	if !s.UpstreamFailed() || s.Metrics().UpstreamFailures != 1 {
		t.Fatal(s.Metrics())
	}
	query(t, s.Address(), "udp", "allowed.example", wire.TypeA)
	if s.UpstreamFailed() {
		t.Fatal("upstream health did not recover")
	}
}
func TestListenerFailureCancels(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	s.mu.Lock()
	s.udp.Close()
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e := s.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	if s.Running() {
		t.Fatal("failed listener reported running")
	}
}
