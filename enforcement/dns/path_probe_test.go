package dns

import (
	"aegis/core/policy"
	"aegis/internal/config"
	"context"
	"sync"
	"testing"
	"time"

	wire "github.com/miekg/dns"
)

func TestPathProbeIsolationAndProtocol(t *testing.T) {
	c := config.Default()
	c.DNS.Upstream = "192.0.2.53:53"
	snapshot, err := c.Compile()
	if err != nil {
		t.Fatal(err)
	}
	first, err := New(c.DNS, policy.New(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	second, err := New(c.DNS, policy.New(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	name, value := first.PathProbe()
	otherName, otherValue := second.PathProbe()
	if name == otherName || value == otherValue || len(value) != 32 {
		t.Fatal("independent listener challenges required")
	}
	for _, tcp := range []bool{false, true} {
		for _, kind := range []uint16{wire.TypeTXT, wire.TypeA, wire.TypeAAAA} {
			q := new(wire.Msg)
			q.SetQuestion(name, kind)
			q.SetEdns0(1232, true)
			data, _ := q.Pack()
			r := new(wire.Msg)
			if err := r.Unpack(first.process(context.Background(), data, tcp)); err != nil {
				t.Fatal(err)
			}
			if r.Id != q.Id || !r.Response || r.AuthenticatedData || r.Rcode != wire.RcodeSuccess || r.IsEdns0() == nil {
				t.Fatal("invalid probe response", r)
			}
			if kind == wire.TypeTXT {
				if len(r.Answer) != 1 {
					t.Fatal(r)
				}
				txt, ok := r.Answer[0].(*wire.TXT)
				if !ok || txt.Hdr.Ttl != 0 || len(txt.Txt) != 1 || txt.Txt[0] != value {
					t.Fatal("wrong challenge", r)
				}
			} else if len(r.Answer) != 0 {
				t.Fatal("probe fabricated address", r)
			}
		}
	}
}

func TestTCPTimeoutReturnsServfailRatherThanClosing(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	r := query(t, s.Address(), "tcp", "timeout.example", wire.TypeA)
	if r.Rcode != wire.RcodeServerFailure {
		t.Fatal("upstream timeout not reported", r)
	}
}

func TestTCPShortBurstUsesBoundedBackpressure(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	var wg sync.WaitGroup
	for worker := 0; worker < 2; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				q := new(wire.Msg)
				q.SetQuestion("blocked.example.", wire.TypeA)
				r, _, err := (&wire.Client{Net: "tcp", Timeout: 2 * time.Second}).Exchange(q, s.Address())
				if err != nil || r == nil || r.Rcode != wire.RcodeNameError {
					t.Errorf("burst response reset or lost: %v %v", r, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestPathProbeOverLocalUDPAndTCP(t *testing.T) {
	s, _ := resolver(t, upstream(t))
	name, value := s.PathProbe()
	for _, network := range []string{"udp", "tcp"} {
		r := query(t, s.Address(), network, name, wire.TypeTXT)
		if len(r.Answer) != 1 || r.AuthenticatedData {
			t.Fatal(r)
		}
		txt, ok := r.Answer[0].(*wire.TXT)
		if !ok || len(txt.Txt) != 1 || txt.Txt[0] != value || txt.Hdr.Ttl != 0 {
			t.Fatal("local path challenge failed", r)
		}
	}
}
