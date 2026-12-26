package dns

import (
	"aegis/core/safesearch"
	"context"
	"fmt"
	wire "github.com/miekg/dns"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// Only reviewed target/family/transport/EDNS/RD combinations are admitted, so
// the cache holds at most sixteen entries for each provider target.
// No ordinary queried names enter this cache. Work is performed by the existing
// request worker, not a background goroutine. Policy is rechecked on every hit.
type targetKey struct {
	name        string
	typ         uint16
	tcp, do, rd bool
}
type targetEntry struct {
	msg         *wire.Msg
	at, expires time.Time
}
type targetFlight struct {
	done  chan struct{}
	entry targetEntry
	err   error
}
type targetCache struct {
	mu                   sync.Mutex
	entries              map[targetKey]targetEntry
	flights              map[targetKey]*targetFlight
	hits, misses, joined atomic.Uint64
}
type TargetCacheStatus struct {
	Entries           int    `json:"entries"`
	InFlight          int    `json:"in_flight"`
	MaxEntries        int    `json:"max_entries"`
	RetainedWireBytes int    `json:"retained_wire_bytes"`
	Hits              uint64 `json:"hits"`
	Misses            uint64 `json:"misses"`
	Coalesced         uint64 `json:"coalesced"`
}

func (c *targetCache) reset() { c.mu.Lock(); defer c.mu.Unlock(); c.entries = nil; c.flights = nil }

var reviewedTargets = func() map[string]bool {
	out := map[string]bool{}
	for _, p := range safesearch.Providers() {
		out[wire.Fqdn(p.Target)] = true
	}
	return out
}()

func validTargetKey(k targetKey) bool {
	return reviewedTargets[k.name] && (k.typ == wire.TypeA || k.typ == wire.TypeAAAA)
}
func (c *targetCache) lookup(ctx context.Context, k targetKey, load func() (*wire.Msg, error)) (targetEntry, bool, error) {
	if !validTargetKey(k) {
		return targetEntry{}, false, fmt.Errorf("unreviewed target")
	}
	if err := ctx.Err(); err != nil {
		return targetEntry{}, false, err
	}
	now := time.Now()
	c.mu.Lock()
	if v, ok := c.entries[k]; ok && now.Before(v.expires) {
		c.hits.Add(1)
		c.mu.Unlock()
		return ageEntry(v, now), true, nil
	}
	delete(c.entries, k)
	if f := c.flights[k]; f != nil {
		c.joined.Add(1)
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return targetEntry{}, false, ctx.Err()
		case <-f.done:
		}
		if f.err != nil {
			return targetEntry{}, false, f.err
		}
		return ageEntry(f.entry, time.Now()), false, nil
	}
	if c.flights == nil {
		c.flights = make(map[targetKey]*targetFlight)
	}
	f := &targetFlight{done: make(chan struct{})}
	c.flights[k] = f
	c.misses.Add(1)
	c.mu.Unlock()
	msg, err := load()
	at := time.Now()
	entry := targetEntry{msg: msg, at: at}
	if err == nil && msg != nil {
		ttl := uint32(60)
		for _, section := range [][]wire.RR{msg.Answer, msg.Ns} {
			for _, rr := range section {
				if rr.Header().Ttl < ttl {
					ttl = rr.Header().Ttl
				}
			}
		}
		entry.expires = at.Add(time.Duration(ttl) * time.Second)
	} else if err == nil {
		err = fmt.Errorf("empty target response")
	}
	c.mu.Lock()
	// Reset/restart must not let an older flight publish into a new generation.
	if c.flights[k] == f {
		delete(c.flights, k)
		if err == nil && entry.expires.After(at) {
			if c.entries == nil {
				c.entries = make(map[targetKey]targetEntry)
			}
			c.entries[k] = entry
		}
	}
	f.entry = entry
	f.err = err
	close(f.done)
	c.mu.Unlock()
	if err != nil {
		return targetEntry{}, false, err
	}
	return ageEntry(entry, at), false, nil
}
func ageEntry(v targetEntry, now time.Time) targetEntry {
	out := v
	out.msg = v.msg.Copy()
	age := uint32(math.Ceil(now.Sub(v.at).Seconds()))
	for _, section := range [][]wire.RR{out.msg.Answer, out.msg.Ns} {
		for _, rr := range section {
			ttl := rr.Header().Ttl
			if age >= ttl {
				rr.Header().Ttl = 0
			} else {
				rr.Header().Ttl = ttl - age
			}
		}
	}
	return out
}
func (c *targetCache) status() TargetCacheStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	out := TargetCacheStatus{MaxEntries: 16 * len(reviewedTargets), Hits: c.hits.Load(), Misses: c.misses.Load(), Coalesced: c.joined.Load(), InFlight: len(c.flights)}
	for k, v := range c.entries {
		if !now.Before(v.expires) {
			delete(c.entries, k)
			continue
		}
		out.Entries++
		b, _ := v.msg.Pack()
		out.RetainedWireBytes += len(b)
	}
	return out
}
func (s *Server) TargetCacheStatus() TargetCacheStatus { return s.targets.status() }

// upstreamAttempts: a lost packet or a slow first answer must not make a
// website fail to open. Each attempt has its own TimeoutMS.
const upstreamAttempts = 2

func (s *Server) exchange(ctx context.Context, q *wire.Msg, tcp bool) (*wire.Msg, error) {
	var reply *wire.Msg
	var err error
	for range upstreamAttempts {
		if reply, err = s.exchangeOnce(ctx, q, tcp); err == nil || ctx.Err() != nil {
			break
		}
	}
	return reply, err
}

func (s *Server) exchangeOnce(ctx context.Context, q *wire.Msg, tcp bool) (*wire.Msg, error) {
	if len(s.upstreams) <= 1 {
		return s.exchangeWith(ctx, q, tcp, s.cfg.Upstream)
	}
	run, stop := context.WithTimeout(ctx, time.Duration(s.cfg.TimeoutMS)*time.Millisecond)
	defer stop()
	deadline, _ := run.Deadline()
	var reply *wire.Msg
	var err error
	for i, upstream := range s.upstreams {
		attempt, cancel := context.WithTimeout(run, time.Until(deadline)/time.Duration(len(s.upstreams)-i))
		reply, err = s.exchangeWith(attempt, q, tcp, upstream)
		cancel()
		if err == nil && reply.Rcode != wire.RcodeServerFailure {
			return reply, nil
		}
		if run.Err() != nil {
			break
		}
	}
	return reply, err
}

func (s *Server) exchangeWith(ctx context.Context, q *wire.Msg, tcp bool, upstream string) (*wire.Msg, error) {
	client := &wire.Client{Net: "udp", Timeout: time.Duration(s.cfg.TimeoutMS) * time.Millisecond, UDPSize: 4096}
	if tcp {
		client.Net = "tcp"
	}
	r, _, err := client.ExchangeContext(ctx, q, upstream)
	if err == nil && r != nil && r.Truncated && client.Net == "udp" {
		client.Net = "tcp"
		r, _, err = client.ExchangeContext(ctx, q, upstream)
	}
	if err != nil || r == nil || !r.Response || r.Id != q.Id || r.Opcode != q.Opcode || len(r.Question) != 1 || r.Question[0] != q.Question[0] {
		return nil, fmt.Errorf("invalid upstream response")
	}
	return r, nil
}

// Active verification invalidates stored targets, but preserves in-flight work.
func (c *targetCache) invalidate() { c.mu.Lock(); c.entries = nil; c.mu.Unlock() }

// Synthesized responses acknowledge EDNS without returning client options or ECS.
func packResponse(q, r *wire.Msg, tcp bool) ([]byte, error) {
	size := 512
	if opt := q.IsEdns0(); opt != nil {
		size = int(opt.UDPSize())
		if size < 512 {
			size = 512
		}
		if size > 4096 {
			size = 4096
		}
		r.Extra = nil
		r.SetEdns0(uint16(size), opt.Do())
	}
	r.AuthenticatedData = false
	if !tcp {
		r.Truncate(size)
	}
	return r.Pack()
}
