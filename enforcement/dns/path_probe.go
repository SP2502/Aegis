package dns

import (
	"context"
	"time"

	wire "github.com/miekg/dns"
)

// VerifyLocal checks the fixed per-listener challenge directly over loopback.
// It gives no evidence about Windows adapter routing or upstream DNS.
func (s *Server) VerifyLocal(ctx context.Context) (udp, tcp bool) {
	addr := s.Address()
	if addr == "" || !s.Running() {
		return false, false
	}
	name, value := s.PathProbe()
	verify := func(network string) bool {
		q := new(wire.Msg)
		q.SetQuestion(name, wire.TypeTXT)
		reply, _, err := (&wire.Client{Net: network, Timeout: time.Second}).ExchangeContext(ctx, q, addr)
		if err != nil || reply == nil || reply.Truncated || reply.Rcode != wire.RcodeSuccess || len(reply.Answer) != 1 {
			return false
		}
		txt, ok := reply.Answer[0].(*wire.TXT)
		return ok && txt.Hdr.Name == name && txt.Hdr.Class == wire.ClassINET &&
			txt.Hdr.Ttl == 0 && len(txt.Txt) == 1 && txt.Txt[0] == value
	}
	return verify("udp"), verify("tcp")
}

// PathProbe returns a per-listener challenge, not a general query or an IPC
// secret. Only a zero-TTL TXT answer to this exact reserved name is synthesized.
// Each listener gets independent random values, so another listener/upstream
// cannot accidentally satisfy a production Windows path probe.
func (s *Server) PathProbe() (name, value string) {
	return s.pathProbeName, s.pathProbeValue
}
