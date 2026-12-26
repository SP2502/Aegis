package dns

import (
	"context"
	"testing"

	wire "github.com/miekg/dns"

	"aegis/core/policy"
	"aegis/internal/config"
)

func TestBrowserCanaryIsNXDOMAIN(t *testing.T) {
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:9"
	snapshot, err := c.Compile()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(c.DNS, policy.New(snapshot))
	if err != nil {
		t.Fatal(err)
	}
	q := new(wire.Msg)
	q.SetQuestion("Use-Application-DNS.net.", wire.TypeA)
	raw, err := q.Pack()
	if err != nil {
		t.Fatal(err)
	}
	r := new(wire.Msg)
	if err = r.Unpack(s.process(context.Background(), raw, false)); err != nil || r.Rcode != wire.RcodeNameError {
		t.Fatal(r.Rcode, err)
	}
}
