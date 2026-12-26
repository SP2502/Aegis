package dns

import (
	"aegis/core/domain"
	"aegis/core/policy"
	"aegis/core/safesearch"
	"context"
	"fmt"
	wire "github.com/miekg/dns"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"
)

// Probe contains only fixed provider hostnames; it never records browsing queries.
// Each server has at most 3 hosts * 2 families * 2 transports = 12 entries.
type Probe struct {
	PolicyInvalidated bool      `json:"policy_invalidated"`
	FailureReason     string    `json:"failure_reason,omitempty"`
	TargetCheckedAt   time.Time `json:"target_checked_at,omitempty"`
	FromCache         bool      `json:"from_cache"`
	Hostname          string    `json:"hostname"`
	ProviderID        string    `json:"provider_id"`
	RecordType        string    `json:"record_type"`
	Transport         string    `json:"transport"`
	PolicyVersion     uint64    `json:"policy_version"`
	Verified          bool      `json:"verified"`
	NoAddress         bool      `json:"no_address"`
	CheckedAt         time.Time `json:"checked_at"`
	ValidUntil        time.Time `json:"valid_until"`
}
type SafeSearchStatus struct {
	PolicyConflicts     []string          `json:"policy_conflicts"`
	TargetCache         TargetCacheStatus `json:"target_cache"`
	DNSSECCompatibility string            `json:"dnssec_compatibility"`
	PolicyEnabled       bool              `json:"policy_enabled"`
	ParentEnabled       bool              `json:"parent_enabled"`
	PolicyVersion       uint64            `json:"policy_version"`
	EnforcementState    string            `json:"enforcement_state"`
	ReasonCode          string            `json:"reason_code"`
	Endpoint            string            `json:"endpoint"`
	AdapterAvailable    bool              `json:"adapter_available"`
	DNSMappingVerified  bool              `json:"dns_mapping_verified"`
	BrowserVerified     bool              `json:"browser_verified"`
	SystemWideEnforced  bool              `json:"system_wide_enforced"`
	Probes              []Probe           `json:"probes"`
}

func validMapping(name string, d policy.Decision) bool {
	for _, p := range safesearch.Providers() {
		if p.ID() == d.ProviderID && p.Target == d.RedirectTarget && p.Matches(name) {
			return true
		}
	}
	return false
}
func mappingReply(q *wire.Msg, target string) *wire.Msg {
	r := new(wire.Msg)
	r.SetReply(q)
	r.RecursionAvailable = true
	r.AuthenticatedData = false
	r.Answer = []wire.RR{&wire.CNAME{Hdr: wire.RR_Header{Name: q.Question[0].Name, Rrtype: wire.TypeCNAME, Class: wire.ClassINET, Ttl: 60}, Target: wire.Fqdn(target)}}
	return r
}

// Accept only one bounded CNAME chain and addresses of its terminal owner.
// No additional records, original host hints, RRSIGs or authority data are copied.
func (s *Server) mapAddresses(q, up *wire.Msg, target string) (*wire.Msg, bool, error) {
	if up.Rcode != wire.RcodeSuccess || up.Truncated || len(up.Answer) > 64 {
		return nil, false, fmt.Errorf("target unavailable")
	}
	r := mappingReply(q, target)
	name := wire.Fqdn(target)
	seen := map[string]bool{}
	for depth := 0; depth < 8; depth++ {
		canonical := strings.ToLower(name)
		if seen[canonical] {
			return nil, false, fmt.Errorf("target cycle")
		}
		seen[canonical] = true
		next, err := s.policy.EvaluateQuery(name)
		if err != nil || next.Action == policy.Block || next.Action == policy.Redirect {
			return nil, false, fmt.Errorf("target policy conflict")
		}
		var alias *wire.CNAME
		hasOtherData := false
		addresses := []wire.RR{}
		for _, rr := range up.Answer {
			if !strings.EqualFold(rr.Header().Name, name) {
				continue
			}
			if rr.Header().Class != wire.ClassINET {
				return nil, false, fmt.Errorf("invalid target class")
			}
			switch v := rr.(type) {
			case *wire.CNAME:
				if alias != nil {
					return nil, false, fmt.Errorf("ambiguous target")
				}
				h, err := domain.Normalize(v.Target)
				if err != nil || h.Kind != domain.Name {
					return nil, false, fmt.Errorf("invalid target name")
				}
				alias = v
			case *wire.A:
				hasOtherData = true
				if q.Question[0].Qtype == wire.TypeA {
					a, ok := netip.AddrFromSlice(v.A)
					if !ok || !a.Unmap().Is4() || !a.IsGlobalUnicast() || a.IsPrivate() {
						return nil, false, fmt.Errorf("invalid target address")
					}
					addresses = append(addresses, wire.Copy(rr))
				}
			case *wire.AAAA:
				hasOtherData = true
				if q.Question[0].Qtype == wire.TypeAAAA {
					a, ok := netip.AddrFromSlice(v.AAAA)
					if !ok || !a.Is6() || a.Is4In6() || !a.IsGlobalUnicast() || a.IsPrivate() {
						return nil, false, fmt.Errorf("invalid target address")
					}
					addresses = append(addresses, wire.Copy(rr))
				}
			default:
				if rr.Header().Rrtype != wire.TypeRRSIG && rr.Header().Rrtype != wire.TypeNSEC {
					hasOtherData = true
				}
			}
		}
		if alias != nil {
			if hasOtherData {
				return nil, false, fmt.Errorf("alias address conflict")
			}
			c := wire.Copy(alias)
			if c.Header().Ttl > 60 {
				c.Header().Ttl = 60
			}
			r.Answer = append(r.Answer, c)
			name = alias.Target
			continue
		}
		// Unknown positive records are not interpreted as a valid empty response.
		if len(addresses) == 0 && len(up.Answer) > 0 && len(r.Answer) == 1 {
			return nil, false, fmt.Errorf("unrelated target response")
		}
		if len(addresses) == 0 {
			negative := false
			var authority *wire.SOA
			for _, rr := range up.Ns {
				if soa, ok := rr.(*wire.SOA); ok && soa.Hdr.Class == wire.ClassINET {
					zone := strings.ToLower(wire.Fqdn(soa.Hdr.Name))
					if zone == "." || canonical == zone || strings.HasSuffix(canonical, "."+zone) {
						negative = true
						copy := wire.Copy(soa).(*wire.SOA)
						if copy.Hdr.Ttl > copy.Minttl {
							copy.Hdr.Ttl = copy.Minttl
						}
						if copy.Hdr.Ttl > 60 {
							copy.Hdr.Ttl = 60
						}
						authority = copy
					}
				}
			}
			// Home routers often drop the SOA from an empty answer. For IPv6 alone
			// that is safe to pass on: the client keeps using the strict target's
			// IPv4 address, whose absence still needs proof.
			bare := q.Question[0].Qtype == wire.TypeAAAA && len(up.Ns) == 0
			if !negative && !bare {
				return nil, false, fmt.Errorf("unproven address absence")
			}
			if authority != nil {
				r.Ns = []wire.RR{authority}
			}
		}
		ttl := uint32(60)
		for _, rr := range addresses {
			if rr.Header().Ttl < ttl {
				ttl = rr.Header().Ttl
			}
		}
		for _, rr := range addresses {
			rr.Header().Ttl = ttl
			r.Answer = append(r.Answer, rr)
		}
		return r, len(addresses) > 0, nil
	}
	return nil, false, fmt.Errorf("target chain too long")
}
func probeKey(host, typ, transport string) string { return host + "/" + typ + "/" + transport }

type targetObservation struct {
	at     time.Time
	cached bool
}

func (s *Server) recordProbe(q *wire.Msg, d policy.Decision, tcp, valid, noAddress bool, source ...targetObservation) {
	if !validMapping(q.Question[0].Name, d) {
		return
	}
	h, _ := domain.Normalize(q.Question[0].Name)
	typ := wire.TypeToString[q.Question[0].Qtype]
	if typ != "A" && typ != "AAAA" {
		return
	}
	transport := "udp"
	if tcp {
		transport = "tcp"
	}
	now := time.Now().UTC()
	p := Probe{Hostname: h.Value, ProviderID: d.ProviderID, RecordType: typ, Transport: transport, PolicyVersion: d.PolicyVersion, Verified: valid, NoAddress: noAddress, CheckedAt: now, ValidUntil: now.Add(5 * time.Minute)}
	if !valid {
		p.FailureReason = "TARGET_RESOLUTION_FAILED"
	}
	if len(source) > 0 {
		p.TargetCheckedAt = source[0].at.UTC()
		p.FromCache = source[0].cached
	}
	// Evidence is kept only for the sampled hosts, so an ordinary visit to a
	// regional host leaves no trace.
	if !slices.ContainsFunc(safesearch.Providers(), func(v safesearch.Descriptor) bool { return slices.Contains(v.Hosts, h.Value) }) {
		return
	}
	s.safeMu.Lock()
	defer s.safeMu.Unlock()
	if s.safeProbes == nil {
		s.safeProbes = make(map[string]Probe, 12)
	}
	s.safeProbes[probeKey(h.Value, typ, transport)] = p
}
func (s *Server) SafeSearchStatus(c safesearch.Config, parent bool, version uint64) SafeSearchStatus {
	out := SafeSearchStatus{PolicyEnabled: c.Enabled, ParentEnabled: parent, PolicyVersion: version, EnforcementState: "UNAVAILABLE", ReasonCode: "DNS_MAPPING_NOT_VERIFIED", Endpoint: s.Address(), AdapterAvailable: true, Probes: []Probe{}, TargetCache: s.TargetCacheStatus(), DNSSECCompatibility: "SYNTHESIZED_NOT_VALIDATED", PolicyConflicts: []string{}}
	if !c.Enabled || !parent {
		out.EnforcementState = "DISABLED"
		out.ReasonCode = "POLICY_DISABLED"
		if c.Enabled {
			out.ReasonCode = "PARENT_DISABLED"
		}
		return out
	}
	if !s.Running() {
		out.ReasonCode = "DNS_NOT_RUNNING"
		return out
	}
	now := time.Now()
	mappings, _ := safesearch.Mappings(c, parent)
	verified := len(mappings) > 0
	conflict := false
	for host, p := range mappings {
		d, err := s.policy.EvaluateQuery(host)
		target, e := s.policy.EvaluateQuery(p.Target)
		if err != nil || e != nil || d.Action == policy.Block || target.Action == policy.Block {
			conflict = true
			out.PolicyConflicts = append(out.PolicyConflicts, host)
			s.invalidateProvider(host, version)
		}
	}
	sort.Strings(out.PolicyConflicts)
	s.safeMu.Lock()
	defer s.safeMu.Unlock()
	// Fixed order keeps API snapshots deterministic.
	for _, provider := range safesearch.Providers() {
		for _, host := range provider.Hosts {
			if _, ok := mappings[host]; !ok {
				continue
			}
			hostComplete, hostAddress := true, false
			for _, typ := range []string{"A", "AAAA"} {
				for _, transport := range []string{"udp", "tcp"} {
					p, ok := s.safeProbes[probeKey(host, typ, transport)]
					if !ok || p.PolicyVersion != version || now.Before(p.CheckedAt) || !now.Before(p.ValidUntil) {
						verified = false
						hostComplete = false
						continue
					}
					out.Probes = append(out.Probes, p)
					if p.Verified && !p.NoAddress {
						hostAddress = true
					}
					if !p.Verified {
						hostComplete = false
						verified = false
						out.EnforcementState = "DEGRADED"
						out.ReasonCode = p.FailureReason
						if p.PolicyInvalidated {
							out.ReasonCode = "POLICY_EVIDENCE_INVALIDATED"
						}
						if out.ReasonCode == "" {
							out.ReasonCode = "TARGET_RESOLUTION_FAILED"
						}
					}
				}
			}
			if hostComplete && !hostAddress {
				verified = false
				out.EnforcementState = "DEGRADED"
				out.ReasonCode = "TARGET_NO_ADDRESS"
			}
		}
	}
	if conflict {
		verified = false
		out.EnforcementState = "DEGRADED"
		out.ReasonCode = "POLICY_CONFLICT"
	}
	if verified {
		out.DNSMappingVerified = true
		out.EnforcementState = "PARTIALLY_ENFORCED"
		out.ReasonCode = "DNS_MAPPING_VERIFIED_BROWSER_UNVERIFIED"
	}
	return out
}

// VerifySafeSearch exercises this running listener over real UDP and TCP.
// Probes use only selected provider names, never user browsing data. A busy or
// stopped listener, policy mutation, blocked target or upstream failure fails closed.
func (s *Server) VerifySafeSearch(ctx context.Context, c safesearch.Config, parent bool, version uint64) SafeSearchStatus {
	mappings, err := safesearch.Mappings(c, parent)
	if err != nil || len(mappings) == 0 || !s.Running() {
		return s.SafeSearchStatus(c, parent, version)
	}
	s.targets.invalidate()
	run, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, provider := range safesearch.Providers() {
		for _, host := range provider.Hosts {
			if _, ok := mappings[host]; !ok {
				continue
			}
			for _, typ := range []uint16{wire.TypeA, wire.TypeAAAA} {
				for _, transport := range []string{"udp", "tcp"} {
					q := new(wire.Msg)
					q.SetQuestion(wire.Fqdn(host), typ)
					r, _, err := (&wire.Client{Net: transport, Timeout: time.Duration(s.cfg.TimeoutMS) * time.Millisecond}).ExchangeContext(run, q, s.Address())
					d, e := s.policy.EvaluateQuery(host)
					if e != nil || d.PolicyVersion != version || d.Action != policy.Redirect {
						continue
					}
					valid := err == nil && r != nil && r.Rcode == wire.RcodeSuccess && !r.Truncated && len(r.Answer) > 0
					if valid {
						alias, ok := r.Answer[0].(*wire.CNAME)
						valid = ok && strings.EqualFold(alias.Hdr.Name, wire.Fqdn(host)) && strings.EqualFold(alias.Target, wire.Fqdn(d.RedirectTarget))
					}
					// Server-side target validation supplies address absence. Client-side errors
					// (e.g. queue pressure) must invalidate prior success too.
					if !valid {
						s.recordProbe(q, d, transport == "tcp", false, false)
					}
				}
			}
		}
	}
	return s.SafeSearchStatus(c, parent, version)
}

// Category data can change without a config version bump. A blocked provider or
// target must immediately invalidate earlier DNS evidence for the original host.
func (s *Server) invalidateProvider(name string, version uint64) {
	s.safeMu.Lock()
	empty := len(s.safeProbes) == 0
	s.safeMu.Unlock()
	if empty {
		return
	}
	h, err := domain.Normalize(name)
	if err != nil {
		return
	}
	s.safeMu.Lock()
	defer s.safeMu.Unlock()
	for key, p := range s.safeProbes {
		if p.Hostname == h.Value && p.PolicyVersion == version {
			p.Verified = false
			p.FailureReason = "POLICY_CONFLICT"
			p.PolicyInvalidated = true
			// Preserve actual DNS timestamps; policy inspection is not a DNS probe.
			s.safeProbes[key] = p
		}
	}
}
