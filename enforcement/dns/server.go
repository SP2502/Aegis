// Package dns implements a loopback-only, bounded UDP/TCP policy resolver.
package dns

import (
	"aegis/core/policy"
	"aegis/internal/config"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	wire "github.com/miekg/dns"
	"io"
	random "math/rand/v2"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Evaluator interface {
	EvaluateQuery(string) (policy.Decision, error)
}
type Metrics struct {
	Received         uint64 `json:"received"`
	Blocked          uint64 `json:"blocked"`
	UpstreamFailures uint64 `json:"upstream_failures"`
	Dropped          uint64 `json:"dropped"`
}
type Server struct {
	pathProbeName, pathProbeValue        string
	cfg                                  config.DNS
	upstreams                            []string
	policy                               Evaluator
	mu                                   sync.Mutex
	running                              bool
	cancel                               context.CancelFunc
	udp                                  *net.UDPConn
	tcp                                  net.Listener
	done                                 chan struct{}
	targets                              targetCache
	safeMu                               sync.Mutex
	safeProbes                           map[string]Probe
	onlyPeer                             netip.Addr
	received, blocked, failures, dropped atomic.Uint64
	upstreamFailed                       atomic.Bool
}
type job struct {
	data []byte
	addr *net.UDPAddr
}

func New(c config.DNS, p Evaluator) (*Server, error) {
	return NewWithFallbacks(c, p, nil)
}

// NewWithFallbacks configures ordered numeric upstreams for this listener.
func NewWithFallbacks(c config.DNS, p Evaluator, fallbacks []string) (*Server, error) {
	v := config.Default()
	v.DNS = c
	if e := v.Validate(); e != nil {
		return nil, e
	}
	if c.Upstream == "" || p == nil {
		return nil, fmt.Errorf("explicit upstream and policy required")
	}
	upstreams := append([]string{c.Upstream}, fallbacks...)
	for _, upstream := range fallbacks {
		if err := ValidateUpstream(upstream); err != nil {
			return nil, err
		}
		if loops(c.Listen, upstream) {
			return nil, fmt.Errorf("resolver forwarding loop")
		}
	}
	var nonce [32]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return nil, e
	}
	return &Server{cfg: c, upstreams: upstreams, policy: p, pathProbeName: hex.EncodeToString(nonce[:16]) + ".aegis.invalid.", pathProbeValue: hex.EncodeToString(nonce[16:])}, nil
}

// NewTunnel configures a listener on this PC's own address inside a VPN tunnel.
// Only this PC may use it: a query from any other address is ignored.
func NewTunnel(c config.DNS, p Evaluator, local netip.Addr, upstreams []string) (*Server, error) {
	shared := netip.MustParsePrefix("100.64.0.0/10") // carrier-grade range, common in VPNs
	if !local.Is4() || !local.IsPrivate() && !shared.Contains(local) && local.String() != "127.0.0.1" || len(upstreams) == 0 {
		return nil, fmt.Errorf("private IPv4 tunnel address and upstream required")
	}
	for _, upstream := range upstreams {
		a, err := netip.ParseAddrPort(upstream)
		if err != nil || a.Addr().IsLoopback() || a.Addr().Unmap() == local {
			return nil, fmt.Errorf("resolver forwarding loop")
		}
	}
	c.Listen, c.Upstream = "127.0.0.1:53", upstreams[0]
	s, err := NewWithFallbacks(c, p, upstreams[1:])
	if err != nil {
		return nil, err
	}
	s.cfg.Listen = netip.AddrPortFrom(local, 53).String()
	s.onlyPeer = local
	return s, nil
}

func (s *Server) admits(address net.Addr) bool {
	if !s.onlyPeer.IsValid() {
		return true
	}
	a, err := netip.ParseAddrPort(address.String())
	return err == nil && a.Addr().Unmap() == s.onlyPeer
}
func (s *Server) Address() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.udp == nil {
		return ""
	}
	return s.udp.LocalAddr().String()
}
func (s *Server) Running() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.running }
func (s *Server) Metrics() Metrics {
	return Metrics{s.received.Load(), s.blocked.Load(), s.failures.Load(), s.dropped.Load()}
}
func (s *Server) Start(ctx context.Context) error {
	return s.start(ctx, s.cfg.Listen, net.ListenConfig{})
}

// StartExclusive reserves both protocols for a system attachment before the
// network manager applies DNS settings.
func (s *Server) StartExclusive(ctx context.Context) error {
	return s.start(ctx, s.cfg.Listen, net.ListenConfig{Control: exclusiveAddress})
}

// StartIsolated listens on an OS-assigned loopback port for an independent test process.
func (s *Server) StartIsolated(ctx context.Context) error {
	err := s.start(ctx, "127.0.0.1:0", net.ListenConfig{})
	// Windows can assign consecutive UDP ports across a TCP reservation range.
	for attempt := 0; attempt < 8 && err != nil && ctx.Err() == nil; attempt++ {
		port := 49152 + random.IntN(16384)
		err = s.start(ctx, fmt.Sprintf("127.0.0.1:%d", port), net.ListenConfig{})
	}
	return err
}

func (s *Server) start(ctx context.Context, listen string, socket net.ListenConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	packet, e := socket.ListenPacket(ctx, "udp", listen)
	if e != nil {
		return e
	}
	udp := packet.(*net.UDPConn)
	tcp, e := socket.Listen(ctx, "tcp", udp.LocalAddr().String())
	if e != nil {
		udp.Close()
		return e
	}
	run, cancel := context.WithCancel(ctx)
	s.udp = udp
	s.tcp = tcp
	s.cancel = cancel
	s.done = make(chan struct{})
	s.running = true
	s.safeMu.Lock()
	s.safeProbes = nil
	s.targets.reset()
	s.safeMu.Unlock()
	jobs := make(chan job, s.cfg.Queue)
	// More TCP slots than UDP workers, so a few idle connections cannot use them all.
	slots := make(chan struct{}, 4*s.cfg.Workers)
	var wg sync.WaitGroup
	// TCP connections are bounded independently from the fixed UDP worker pool.
	var connsMu sync.Mutex
	conns := map[net.Conn]bool{}
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(jobs)
		buf := make([]byte, 4097)
		failed := 0
		for {
			n, addr, err := udp.ReadFromUDP(buf)
			if err != nil {
				if passing(run, err, &failed) {
					continue
				}
				cancel()
				return
			}
			failed = 0
			if n > 4096 || !s.admits(addr) {
				s.dropped.Add(1)
				continue
			}
			j := job{append([]byte(nil), buf[:n]...), addr}
			select {
			case jobs <- j:
			default:
				s.dropped.Add(1)
			}
		}
	}()
	for i := 0; i < s.cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if run.Err() != nil {
					return
				}
				out := s.process(run, j.data, false)
				if out != nil {
					udp.WriteToUDP(out, j.addr)
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		failed := 0
		for {
			// Bound accepted connections before Accept, applying backpressure
			// through the OS backlog instead of resetting valid short bursts
			// while recently closed clients await worker cleanup.
			select {
			case slots <- struct{}{}:
			case <-run.Done():
				return
			}
			c, err := tcp.Accept()
			if err != nil {
				<-slots
				if passing(run, err, &failed) {
					continue
				}
				cancel()
				return
			}
			failed = 0
			if !s.admits(c.RemoteAddr()) {
				c.Close()
				<-slots
				continue
			}
			connsMu.Lock()
			if run.Err() != nil {
				connsMu.Unlock()
				c.Close()
				<-slots
				return
			}
			conns[c] = true
			connsMu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { c.Close(); connsMu.Lock(); delete(conns, c); connsMu.Unlock(); <-slots }()
				s.serveTCP(run, c)
			}()
		}
	}()
	done := s.done
	go func() {
		<-run.Done()
		udp.Close()
		tcp.Close()
		connsMu.Lock()
		for c := range conns {
			c.Close()
		}
		connsMu.Unlock()
		wg.Wait()
		s.mu.Lock()
		s.running = false
		close(done)
		s.mu.Unlock()
	}()
	return nil
}
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *Server) serveTCP(ctx context.Context, c net.Conn) {
	var prefix [2]byte
	for {
		if ctx.Err() != nil {
			return
		}
		c.SetReadDeadline(time.Now().Add(time.Duration(s.cfg.TimeoutMS) * time.Millisecond))
		if _, e := io.ReadFull(c, prefix[:]); e != nil {
			return
		}
		n := int(binary.BigEndian.Uint16(prefix[:]))
		if n < 12 {
			return
		}
		b := make([]byte, n)
		if _, e := io.ReadFull(c, b); e != nil {
			return
		}
		out := s.process(ctx, b, true)
		if out == nil {
			return
		}
		// Upstream work has its own deadline. Give the reply its own bounded
		// write window, including when upstream timeout produces SERVFAIL.
		c.SetWriteDeadline(time.Now().Add(time.Duration(s.cfg.TimeoutMS) * time.Millisecond))
		binary.BigEndian.PutUint16(prefix[:], uint16(len(out)))
		if e := writeAll(c, prefix[:]); e != nil {
			return
		}
		if e := writeAll(c, out); e != nil {
			return
		}
	}
}
func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, e := w.Write(b)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func (s *Server) process(ctx context.Context, b []byte, tcp bool) []byte {
	s.received.Add(1)
	q := new(wire.Msg)
	if e := q.Unpack(b); e != nil {
		if len(b) < 2 {
			return nil
		}
		r := new(wire.Msg)
		r.Id = binary.BigEndian.Uint16(b)
		r.Response = true
		r.Rcode = wire.RcodeFormatError
		out, _ := r.Pack()
		return out
	}
	reply := func(code int) []byte {
		r := new(wire.Msg)
		r.SetRcode(q, code)
		r.AuthenticatedData = false
		r.RecursionAvailable = true
		out, _ := r.Pack()
		return out
	}
	if q.Response || q.Opcode != wire.OpcodeQuery || len(q.Question) != 1 || len(q.Answer) > 0 || len(q.Ns) > 0 {
		return reply(wire.RcodeFormatError)
	}
	if q.Question[0].Qclass != wire.ClassINET {
		return reply(wire.RcodeRefused)
	}
	// EDNS option data is intentionally not forwarded (notably ECS client subnet).
	optCount := 0
	for _, rr := range q.Extra {
		if _, ok := rr.(*wire.OPT); !ok {
			return reply(wire.RcodeRefused)
		}
		if rr.Header().Name != "." {
			return reply(wire.RcodeFormatError)
		}
		optCount++
		if optCount > 1 {
			return reply(wire.RcodeFormatError)
		}
	}
	if opt := q.IsEdns0(); opt != nil && opt.Version() != 0 {
		r := new(wire.Msg)
		r.SetRcode(q, wire.RcodeBadVers)
		r.SetEdns0(1232, false)
		out, _ := r.Pack()
		return out
	}
	// An unpredictable reserved .invalid name proves a sampled resolver path. It
	// never aliases a real domain and is not a policy exception for website traffic.
	if q.Question[0].Name == s.pathProbeName && s.pathProbeName != "" {
		r := new(wire.Msg)
		r.SetReply(q)
		r.AuthenticatedData = false
		r.RecursionAvailable = true
		if q.Question[0].Qtype == wire.TypeTXT {
			r.Answer = []wire.RR{&wire.TXT{Hdr: wire.RR_Header{Name: s.pathProbeName, Rrtype: wire.TypeTXT, Class: wire.ClassINET, Ttl: 0}, Txt: []string{s.pathProbeValue}}}
		}
		if opt := q.IsEdns0(); opt != nil {
			r.SetEdns0(1232, opt.Do())
		}
		out, _ := r.Pack()
		return out
	}
	// Mozilla's canary domain: NXDOMAIN tells Firefox not to switch itself to
	// DNS-over-HTTPS, which would bypass this resolver.
	if strings.EqualFold(q.Question[0].Name, "use-application-dns.net.") {
		return reply(wire.RcodeNameError)
	}
	d, e := s.policy.EvaluateQuery(q.Question[0].Name)
	if e != nil {
		return reply(wire.RcodeFormatError)
	}
	block := func() []byte {
		s.invalidateProvider(q.Question[0].Name, d.PolicyVersion)
		s.blocked.Add(1)
		code := wire.RcodeNameError
		if s.cfg.BlockResponse == "REFUSED" {
			code = wire.RcodeRefused
		}
		return reply(code)
	}
	if d.Action == policy.Block {
		return block()
	}
	if d.Action == policy.Redirect {
		if !validMapping(q.Question[0].Name, d) {
			return reply(wire.RcodeServerFailure)
		}
		targetDecision, err := s.policy.EvaluateQuery(d.RedirectTarget)
		if err != nil || targetDecision.Action == policy.Redirect {
			return reply(wire.RcodeServerFailure)
		}
		if targetDecision.Action == policy.Block {
			return block()
		}
		// Only address queries need target records. Other types return the mandatory
		// alias, never original-host HTTPS/SVCB hints or unrelated service metadata.
		if q.Question[0].Qtype != wire.TypeA && q.Question[0].Qtype != wire.TypeAAAA {
			r := mappingReply(q, d.RedirectTarget)
			out, err := packResponse(q, r, tcp)
			if err != nil {
				return reply(wire.RcodeServerFailure)
			}
			return out
		}
	}
	run, cancel := context.WithTimeout(ctx, upstreamAttempts*time.Duration(s.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	// Fresh upstream ID; no trust in client-selected IDs.
	upstream := q.Copy()
	upstream.Id = wire.Id()
	upstream.Extra = nil
	if d.Action == policy.Redirect {
		upstream.Question[0].Name = wire.Fqdn(d.RedirectTarget)
		upstream.AuthenticatedData = false
		upstream.CheckingDisabled = false
	}
	if opt := q.IsEdns0(); opt != nil {
		upstream.SetEdns0(1232, opt.Do())
	}
	var r *wire.Msg
	var err error
	var targetAt time.Time
	fromCache := false
	if d.Action == policy.Redirect {
		key := targetKey{upstream.Question[0].Name, upstream.Question[0].Qtype, tcp, q.IsEdns0() != nil && q.IsEdns0().Do(), q.RecursionDesired}
		entry, hit, e := s.targets.lookup(run, key, func() (*wire.Msg, error) {
			raw, e := s.exchange(run, upstream, tcp)
			if e != nil {
				return nil, e
			}
			mapped, _, e := s.mapAddresses(q, raw, d.RedirectTarget)
			if e != nil {
				return nil, e
			}
			// Keep only validated target data. The original-host alias is synthesized per request.
			mapped.Question = append([]wire.Question(nil), upstream.Question...)
			mapped.Answer = mapped.Answer[1:]
			return mapped, nil
		})
		err = e
		fromCache = hit
		if e == nil {
			r = entry.msg
			r.Id = upstream.Id
			targetAt = entry.at
		}
	} else {
		r, err = s.exchange(run, upstream, tcp)
	}
	if err != nil || r == nil || !r.Response || r.Id != upstream.Id || r.Opcode != q.Opcode || len(r.Question) != 1 || r.Question[0] != upstream.Question[0] {
		s.failures.Add(1)
		s.upstreamFailed.Store(true)
		if d.Action == policy.Redirect {
			s.recordProbe(q, d, tcp, false, false)
		}
		return reply(wire.RcodeServerFailure)
	}
	if r.Rcode == wire.RcodeServerFailure || r.Rcode == wire.RcodeRefused {
		s.failures.Add(1)
		s.upstreamFailed.Store(true)
	} else {
		s.upstreamFailed.Store(false)
	}
	mappedNoAddress := false
	if d.Action == policy.Redirect {
		mapped, hasAddress, err := s.mapAddresses(q, r, d.RedirectTarget)
		mappedNoAddress = !hasAddress
		if err != nil {
			s.recordProbe(q, d, tcp, false, mappedNoAddress)
			return reply(wire.RcodeServerFailure)
		}
		r = mapped
	}
	// Prevent a known allowed name from resolving through a blocked CNAME target.
	for _, rr := range r.Answer {
		if c, ok := rr.(*wire.CNAME); ok {
			next, e := s.policy.EvaluateQuery(c.Target)
			if e != nil {
				return reply(wire.RcodeServerFailure)
			}
			if next.Action == policy.Block {
				return block()
			}
			// An alternate alias must not carry an unfiltered provider address. Do not
			// rewrite the unrelated queried name; fail closed on this bypass path.
			if next.Action == policy.Redirect {
				return reply(wire.RcodeRefused)
			}
		}
	}
	r.Id = q.Id
	r.AuthenticatedData = false // This proxy is not a DNSSEC validator.
	out, e := packResponse(q, r, tcp)
	if e != nil {
		if d.Action == policy.Redirect {
			s.recordProbe(q, d, tcp, false, mappedNoAddress)
		}
		return reply(wire.RcodeServerFailure)
	}
	if d.Action == policy.Redirect {
		s.recordProbe(q, d, tcp, !r.Truncated, mappedNoAddress, targetObservation{targetAt, fromCache})
	}
	return out
}

// loops reports whether forwarding to upstream would come back to listen.
func loops(listen, upstream string) bool {
	l, e1 := netip.ParseAddrPort(listen)
	u, e2 := netip.ParseAddrPort(upstream)
	return e1 == nil && e2 == nil && u.Port() == l.Port() && (u.Addr().IsLoopback() || u.Addr().Unmap() == l.Addr().Unmap())
}

// passing decides whether a listener error is worth another try. A closed
// socket is final, and so is an error that keeps coming back.
func passing(ctx context.Context, err error, failed *int) bool {
	*failed++
	if ctx.Err() != nil || errors.Is(err, net.ErrClosed) || *failed > 20 {
		return false
	}
	time.Sleep(50 * time.Millisecond)
	return true
}

// ValidateUpstream exposes numeric-address validation to platform hosts.
func ValidateUpstream(address string) error {
	a, e := netip.ParseAddrPort(address)
	if e != nil || a.Port() == 0 || a.Addr().IsUnspecified() || a.Addr().IsMulticast() {
		return fmt.Errorf("invalid upstream")
	}
	return nil
}

func (s *Server) UpstreamFailed() bool { return s.upstreamFailed.Load() }

// Done closes when a started listener terminates; callers obtain it after Start.
func (s *Server) Done() <-chan struct{} { s.mu.Lock(); defer s.mu.Unlock(); return s.done }
