package dns

import (
	"context"
	wire "github.com/miekg/dns"
	"net"
	"testing"
	"time"
)

func TestSafeSearchEDNSAndMalformedOPT(t *testing.T) {
	s, e := resolver(t, upstream(t))
	safeEngine(t, e, 2, true, nil)
	for _, typ := range []uint16{wire.TypeA, wire.TypeAAAA, wire.TypeHTTPS} {
		q := new(wire.Msg)
		q.SetQuestion("www.google.com.", typ)
		q.SetEdns0(1232, true)
		q.AuthenticatedData = true
		q.IsEdns0().Option = []wire.EDNS0{&wire.EDNS0_SUBNET{Code: wire.EDNS0SUBNET, Family: 1, SourceNetmask: 24, Address: net.ParseIP("192.0.2.1")}}
		r, _, err := (&wire.Client{UDPSize: 4096, Timeout: time.Second}).Exchange(q, s.Address())
		if err != nil || r.Id != q.Id || r.Rcode != 0 || r.AuthenticatedData || r.IsEdns0() == nil || !r.IsEdns0().Do() || len(r.IsEdns0().Option) != 0 {
			t.Fatal(r, err)
		}
	}
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	q.SetEdns0(1232, false)
	q.IsEdns0().Hdr.Name = "bad.example."
	p, _ := q.Pack()
	r := new(wire.Msg)
	r.Unpack(s.process(context.Background(), p, false))
	if r.Rcode != wire.RcodeFormatError {
		t.Fatal(r)
	}
	q.IsEdns0().Hdr.Name = "."
	q.IsEdns0().SetVersion(1)
	p, _ = q.Pack()
	r.Unpack(s.process(context.Background(), p, false))
	if r.Rcode != wire.RcodeBadVers || r.IsEdns0() == nil {
		t.Fatal(r)
	}
	q.Extra = append(q.Extra, wire.Copy(q.IsEdns0()))
	p, _ = q.Pack()
	r.Unpack(s.process(context.Background(), p, false))
	if r.Rcode != wire.RcodeFormatError {
		t.Fatal(r)
	}
}
func TestSafeSearchCrossFamilyAliasConflictAndNegativeTTL(t *testing.T) {
	s, e := resolver(t, upstream(t))
	safeEngine(t, e, 2, true, nil)
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	up := new(wire.Msg)
	up.SetReply(q)
	hdr := wire.RR_Header{Name: "forcesafesearch.google.com.", Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 30}
	up.Answer = []wire.RR{&wire.CNAME{Hdr: hdr, Target: "cdn.example."}, &wire.AAAA{Hdr: wire.RR_Header{Name: hdr.Name, Rrtype: wire.TypeAAAA, Class: wire.ClassINET, Ttl: 20}, AAAA: net.ParseIP("2001:db8::1")}}
	if _, _, err := s.mapAddresses(q, up, "forcesafesearch.google.com"); err == nil {
		t.Fatal("CNAME and opposite-family data accepted")
	}
	up.Answer = nil
	up.Ns = []wire.RR{&wire.SOA{Hdr: wire.RR_Header{Name: "google.com.", Rrtype: wire.TypeSOA, Class: wire.ClassINET, Ttl: 100}, Ns: "ns.example.", Mbox: "hostmaster.example.", Minttl: 7}}
	r, has, err := s.mapAddresses(q, up, "forcesafesearch.google.com")
	if err != nil || has || len(r.Ns) != 1 || r.Ns[0].Header().Ttl != 7 {
		t.Fatal(r, has, err)
	}
	up.Answer = []wire.RR{&wire.A{Hdr: wire.RR_Header{Name: hdr.Name, Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 3}, A: net.ParseIP("192.0.2.1")}, &wire.A{Hdr: wire.RR_Header{Name: hdr.Name, Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 25}, A: net.ParseIP("192.0.2.2")}}
	r, has, err = s.mapAddresses(q, up, "forcesafesearch.google.com")
	if err != nil || !has || r.Answer[1].Header().Ttl != 3 || r.Answer[2].Header().Ttl != 3 {
		t.Fatal(r, has, err)
	}
}
func TestSafeSearchShutdownDuringTargetTimeout(t *testing.T) {
	up, mode, _ := safeUpstream(t)
	mode.Store(12)
	s, e := resolver(t, up)
	safeEngine(t, e, 2, true, nil)
	// A UDP client receives no EOF when the server closes. Own its socket so
	// teardown does not race a client timeout against the service-stop deadline.
	client := &wire.Client{Timeout: time.Second}
	conn, err := client.Dial(s.Address())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		q := new(wire.Msg)
		q.SetQuestion("www.google.com.", wire.TypeA)
		client.ExchangeWithConn(q, conn)
	}()
	deadline := time.NewTimer(time.Second)
	ticker := time.NewTicker(time.Millisecond)
waiting:
	for {
		select {
		case <-deadline.C:
			t.Fatal("resolution did not start")
		case <-ticker.C:
			if s.TargetCacheStatus().InFlight > 0 {
				break waiting
			}
		}
	}
	deadline.Stop()
	ticker.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("query leaked")
	}
}

func TestSafeSearchTargetTCPFallbackAndUDPTruncation(t *testing.T) {
	up, mode, _ := safeUpstream(t)
	mode.Store(15)
	s, e := resolver(t, up)
	safeEngine(t, e, 2, true, nil)
	if r := query(t, s.Address(), "udp", "www.google.com", wire.TypeA); r.Rcode != 0 || r.Truncated || len(r.Answer) != 2 {
		t.Fatal(r)
	}
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	r := mappingReply(q, "forcesafesearch.google.com")
	for i := 0; i < 40; i++ {
		r.Answer = append(r.Answer, &wire.A{Hdr: wire.RR_Header{Name: "forcesafesearch.google.com.", Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.1")})
	}
	bytes, err := packResponse(q, r, false)
	if err != nil || len(bytes) > 512 || !r.Truncated {
		t.Fatal(len(bytes), r, err)
	}
}
func FuzzSafeSearchTarget(f *testing.F) {
	up := new(wire.Msg)
	up.Answer = []wire.RR{&wire.A{Hdr: wire.RR_Header{Name: "forcesafesearch.google.com.", Rrtype: wire.TypeA, Class: wire.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.1")}}
	packet, _ := up.Pack()
	f.Add(packet)
	f.Add([]byte{0, 1, 2})
	s, e := resolver(f, upstream(f))
	safeEngine(f, e, 2, true, nil)
	q := new(wire.Msg)
	q.SetQuestion("www.google.com.", wire.TypeA)
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 4096 {
			return
		}
		up := new(wire.Msg)
		if up.Unpack(b) != nil {
			return
		}
		r, _, err := s.mapAddresses(q, up, "forcesafesearch.google.com")
		if err != nil {
			return
		}
		if len(r.Answer) == 0 || r.Answer[0].Header().Rrtype != wire.TypeCNAME || r.AuthenticatedData {
			t.Fatal("invalid synthesized response")
		}
		for _, rr := range r.Answer {
			if rr.Header().Ttl > 60 {
				t.Fatal("unbounded TTL")
			}
		}
	})
}

func TestBareEmptyAnswerIsAcceptedForIPv6Only(t *testing.T) {
	s, e := resolver(t, upstream(t))
	safeEngine(t, e, 2, true, nil)
	for typ, accepted := range map[uint16]bool{wire.TypeAAAA: true, wire.TypeA: false} {
		q := new(wire.Msg)
		q.SetQuestion("www.google.com.", typ)
		up := new(wire.Msg)
		up.SetReply(q)
		r, has, err := s.mapAddresses(q, up, "forcesafesearch.google.com")
		if (err == nil) != accepted || has {
			t.Fatal(wire.TypeToString[typ], r, has, err)
		}
		// Whatever else happens, the answer names only the strict target.
		if accepted && (len(r.Answer) != 1 || r.Answer[0].(*wire.CNAME).Target != "forcesafesearch.google.com.") {
			t.Fatal(r)
		}
	}
}
