package app

import (
	"aegis/bridge/networking"
	"aegis/enforcement/dns"
	"context"
	"errors"
	"net/netip"
)

// The tunnel listener reuses the same Engine, so a VPN changes no decision.

func (p *production) PrepareTunnel(ctx context.Context, local string, upstreams []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tunnel != nil {
		return errors.New("tunnel listener already running")
	}
	address, err := netip.ParseAddr(local)
	if err != nil {
		return err
	}
	p.host.mu.Lock()
	run := p.host.runContext
	p.host.mu.Unlock()
	if run == nil || run.Err() != nil {
		return errors.New("host not running")
	}
	s, err := dns.NewTunnel(p.host.Configuration().DNS, p.host.Engine, address, upstreams)
	if err != nil {
		return err
	}
	if err = s.StartExclusive(run); err != nil {
		return err
	}
	p.tunnel = s
	return nil
}

func (p *production) tunnelServer() (*dns.Server, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tunnel == nil || !p.tunnel.Running() {
		return nil, errors.New("tunnel listener stopped")
	}
	return p.tunnel, nil
}

func (p *production) TunnelRunning() bool {
	_, err := p.tunnelServer()
	return err == nil
}

func (p *production) VerifyTunnel(ctx context.Context) error {
	s, err := p.tunnelServer()
	if err != nil {
		return err
	}
	for _, network := range []string{"udp", "tcp"} {
		if !listenerAnswers(ctx, network, s.Address()) {
			return errors.New("tunnel DNS verification failed")
		}
	}
	return nil
}

func (p *production) VerifyTunnelSystem(ctx context.Context) error {
	s, err := p.tunnelServer()
	if err != nil {
		return err
	}
	name, value := s.PathProbe()
	return networking.Native{}.VerifySystem(ctx, name, value)
}

func (p *production) StopTunnel(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tunnel == nil {
		return nil
	}
	if err := p.tunnel.Stop(ctx); err != nil {
		return err
	}
	p.tunnel = nil
	return nil
}
