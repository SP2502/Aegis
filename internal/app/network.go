package app

import (
	"aegis/bridge/networking"
	"aegis/enforcement/dns"
	"context"
	"errors"
	wire "github.com/miekg/dns"
	"slices"
	"sync"
	"time"
)

// Production listener lifecycle reuses exactly the same Engine and DNS implementation.
type production struct {
	host      *Host
	mu        sync.Mutex
	servers   []*dns.Server
	upstreams []string
	tunnel    *dns.Server
}

func (p *production) Prepare(ctx context.Context, upstreams []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.servers) > 0 {
		if slices.Equal(upstreams, p.upstreams) {
			return nil
		}
		return errors.New("upstream conflict")
	}
	c := p.host.Configuration().DNS
	if len(upstreams) == 0 {
		return errors.New("no upstream DNS servers")
	}
	c.Upstream = upstreams[0]
	p.host.mu.Lock()
	run := p.host.runContext
	p.host.mu.Unlock()
	if run == nil || run.Err() != nil {
		return errors.New("host not running")
	}
	for _, addr := range []string{"127.0.0.1:53", "[::1]:53"} {
		c.Listen = addr
		s, e := dns.NewWithFallbacks(c, p.host.Engine, upstreams[1:])
		if e == nil {
			e = s.StartExclusive(run)
		}
		if e != nil {
			for _, s := range p.servers {
				s.Stop(context.Background())
			}
			p.servers = nil
			return e
		}
		p.servers = append(p.servers, s)
	}
	p.upstreams = slices.Clone(upstreams)
	// Recover owned DNS if a production listener stops unexpectedly. Both watches
	// terminate with the host context; normal deactivation sets INACTIVE first.
	for _, s := range p.servers {
		done := s.Done()
		go func() {
			select {
			case <-run.Done():
				return
			case <-done:
			}
			if run.Err() != nil {
				return
			}
			p.mu.Lock()
			current := slices.Contains(p.servers, s)
			status := p.host.Network.Status()
			p.mu.Unlock()
			if !current || !status.SystemDNSConfigured {
				return
			}
			repair, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			p.host.Network.RecoverActive(repair, status.TransactionID)
		}()
	}
	return nil
}
func (p *production) Verify(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.servers) != 2 {
		return errors.New("listeners missing")
	}
	for _, s := range p.servers {
		if !s.Running() {
			return errors.New("listener stopped")
		}
		for _, network := range []string{"udp", "tcp"} {
			if !listenerAnswers(ctx, network, s.Address()) {
				return errors.New("DNS verification failed")
			}
		}
	}
	return nil
}

// listenerAnswers checks one transport through to the upstream. Some home
// routers refuse root queries over TCP while serving ordinary names, and any
// single datagram can be lost, so a refusal counts as an answer and a failure
// is confirmed twice. SERVFAIL means the upstream was not reached. This is only
// readiness: VerifySystem still has to prove the Windows path.
func listenerAnswers(ctx context.Context, network, address string) bool {
	for attempt := 0; attempt < 3 && ctx.Err() == nil; attempt++ {
		q := new(wire.Msg)
		q.SetQuestion(".", wire.TypeNS)
		r, _, e := (&wire.Client{Net: network, Timeout: 2 * time.Second}).ExchangeContext(ctx, q, address)
		if e == nil && r != nil && (r.Rcode == wire.RcodeSuccess || r.Rcode == wire.RcodeRefused) {
			return true
		}
	}
	return false
}
func (p *production) Stop(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var result error
	for _, s := range p.servers {
		result = errors.Join(result, s.Stop(ctx))
	}
	if result == nil {
		p.servers = nil
		p.upstreams = nil
	}
	return result
}
func (h *Host) NewNetwork(dir string) error {
	p := &production{host: h}
	m, e := networking.New(dir, networking.Native{}, p)
	if e != nil {
		return e
	}
	h.Network = m
	h.production = p
	return nil
}

// VerifySystem checks whether a production listener answers through the default
// Windows DNS client. This proves only the sampled path, not all adapters or browsers.
func (p *production) VerifySystem(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.servers) != 2 {
		return errors.New("listeners missing")
	}
	var result error
	for _, s := range p.servers {
		if !s.Running() {
			return errors.New("listener stopped")
		}
		name, value := s.PathProbe()
		if e := (networking.Native{}).VerifySystem(ctx, name, value); e == nil {
			return nil
		} else {
			result = errors.Join(result, e)
		}
	}
	return result
}
