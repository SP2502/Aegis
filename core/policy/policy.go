// Package policy provides deterministic decisions over immutable snapshots.
package policy

import (
	"aegis/core/domain"
	"aegis/core/safesearch"
	"fmt"
	"strings"
	"sync/atomic"
)

type Action string

const (
	Allow       Action = "ALLOW"
	Block       Action = "BLOCK"
	Redirect    Action = "REDIRECT"
	Unsupported Action = "UNSUPPORTED"
)

type Scope string

const (
	Exact      Scope = "EXACT"
	Subdomains Scope = "SUBDOMAINS"
)

type Rule struct {
	ID        string `json:"id"`
	Domain    string `json:"domain"`
	Scope     Scope  `json:"match_scope"`
	Category  string `json:"category"`
	Action    Action `json:"action"`
	Source    string `json:"source"`
	Enabled   bool   `json:"enabled"`
	Revision  uint64 `json:"revision"`
	Notes     string `json:"notes,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

func (r Rule) Validate() error {
	if len(r.Notes) > 512 {
		return fmt.Errorf("rule notes exceed maximum length of 512 characters")
	}
	h, e := domain.Normalize(r.Domain)
	if e != nil {
		return e
	}
	if h.Kind != domain.Name {
		return fmt.Errorf("IP literals require a future IP policy")
	}
	if r.ID == "" || len(r.ID) > 128 || r.Revision == 0 {
		return fmt.Errorf("invalid rule ID or revision")
	}
	if r.Scope != Exact && r.Scope != Subdomains {
		return fmt.Errorf("invalid match scope")
	}
	if r.Action != Allow && r.Action != Block {
		return fmt.Errorf("invalid rule action")
	}
	if r.Source != "user" && r.Source != "example" {
		return fmt.Errorf("unsupported rule source")
	}
	if r.Category != "custom" && r.Category != "explicit" {
		return fmt.Errorf("unsupported category")
	}
	if r.Action == Allow && r.Category != "custom" {
		return fmt.Errorf("allows must be custom rules")
	}
	return nil
}

type Decision struct {
	RedirectTarget         string `json:"redirect_target,omitempty"`
	ProviderID             string `json:"provider_id,omitempty"`
	Action                 Action `json:"action"`
	FeatureID              string `json:"feature_id"`
	ReasonCode             string `json:"reason_code"`
	MatchedRuleID          string `json:"matched_rule_id,omitempty"`
	PolicyVersion          uint64 `json:"policy_version"`
	EnforcementRequirement string `json:"enforcement_requirement"`
	MatchedCategoryMask    uint16 `json:"matched_category_mask"`
	ActiveCategoryMask     uint16 `json:"active_category_mask"`
	DatasetVersion         uint64 `json:"dataset_version,omitempty"`
	MatchedRuleSource      string `json:"matched_rule_source,omitempty"`
}
type Options struct {
	SafeSearch          safesearch.Config
	Version             uint64
	ExplicitEnabled     bool
	CustomEnabled       bool
	EnabledCategoryMask uint16
}
type Snapshot struct {
	safe    map[string]safesearch.Descriptor
	options Options
	exact   map[string]Rule
	suffix  map[string]Rule
}

func Compile(rules []Rule, o Options) (*Snapshot, error) {
	if o.EnabledCategoryMask&^KnownCategoryMask != 0 || o.Version == 0 || len(rules) > 100000 {
		return nil, fmt.Errorf("invalid policy version or too many rules")
	}
	mappings, err := safesearch.Mappings(o.SafeSearch, o.ExplicitEnabled)
	if err != nil {
		return nil, err
	}
	o.SafeSearch.Providers = append([]string(nil), o.SafeSearch.Providers...)
	s := &Snapshot{options: o, exact: make(map[string]Rule), suffix: make(map[string]Rule), safe: mappings}
	ids := map[string]bool{}
	for _, r := range rules {
		if err := r.Validate(); err != nil {
			return nil, fmt.Errorf("rule %s: %w", r.ID, err)
		}
		if ids[r.ID] {
			return nil, fmt.Errorf("duplicate rule ID")
		}
		ids[r.ID] = true
		h, _ := domain.Normalize(r.Domain)
		r.Domain = h.Value
		if !r.Enabled || r.Category == "explicit" && !o.ExplicitEnabled || r.Category == "custom" && !o.CustomEnabled {
			continue
		}
		if r.Scope == Exact {
			if prior, ok := s.exact[r.Domain]; !ok || outranks(r, prior) {
				s.exact[r.Domain] = r
			}
		} else {
			if prior, ok := s.suffix[r.Domain]; !ok || outranks(r, prior) {
				s.suffix[r.Domain] = r
			}
		}
	}
	return s, nil
}

func rank(r Rule) int {
	if r.Action == Allow {
		return 1
	}
	if r.Category == "custom" {
		return 3
	}
	return 2
}
func outranks(a, b Rule) bool { return rank(a) > rank(b) || rank(a) == rank(b) && a.ID < b.ID }

// Explicit blocks outrank category blocks, which outrank allows. ID breaks ties.
// No system exceptions or managed policies are invented for the MVP.
func (s *Snapshot) Evaluate(input string) (Decision, error) {
	h, err := domain.Normalize(input)
	if err != nil {
		return Decision{}, err
	}
	return s.safeDecision(s.evaluateHost(h), h), nil
}
func (s *Snapshot) EvaluateQuery(input string) (Decision, error) {
	h, e := domain.NormalizeDNS(input)
	if e != nil {
		return Decision{}, e
	}
	return s.safeDecision(s.evaluateHost(h), h), nil
}
func (s *Snapshot) evaluateHost(h domain.Host) Decision {
	d := Decision{Action: Allow, ReasonCode: "DEFAULT_ALLOW", PolicyVersion: s.options.Version, EnforcementRequirement: "NONE"}
	if h.Kind == domain.IP {
		d.ReasonCode = "IP_POLICY_UNAVAILABLE"
		return d
	}
	var best Rule
	found := false
	consider := func(r Rule, ok bool) {
		if ok && (!found || outranks(r, best)) {
			best = r
			found = true
		}
	}
	r, ok := s.exact[h.Value]
	consider(r, ok)
	for v := h.Value; ; {
		r, ok := s.suffix[v]
		consider(r, ok)
		i := strings.IndexByte(v, '.')
		if i < 0 {
			break
		}
		v = v[i+1:]
	}
	if found {
		d.Action = best.Action
		d.MatchedRuleID = best.ID
		d.MatchedRuleSource = best.Source
		d.FeatureID = "P02"
		if best.Category == "explicit" {
			d.FeatureID = "P01"
		}
		d.ReasonCode = "RULE_MATCH"
		if d.Action == Block {
			d.EnforcementRequirement = "DNS_QUERY_PATH"
		}
	}
	return d
}

// Blocks win over SafeSearch; user allows do not disable a selected provider mapping.
func (s *Snapshot) safeDecision(d Decision, h domain.Host) Decision {
	if d.Action != Block && h.Kind == domain.Name {
		if p, ok := s.safe[h.Value]; ok {
			d.Action = Redirect
			d.FeatureID = "P01-A"
			d.ReasonCode = "SAFESEARCH_DNS_MAPPING"
			d.MatchedRuleID = ""
			d.MatchedRuleSource = "provider_adapter"
			d.EnforcementRequirement = "DNS_QUERY_PATH"
			d.RedirectTarget = p.Target
			d.ProviderID = p.ID()
		}
	}
	return d
}

type categoryHolder struct{ source CategorySource }
type Engine struct {
	snapshot   atomic.Pointer[Snapshot]
	categories atomic.Pointer[categoryHolder]
}

func (e *Engine) SetCategorySource(s CategorySource) {
	if s == nil {
		e.categories.Store(nil)
	} else {
		e.categories.Store(&categoryHolder{s})
	}
}
func (e *Engine) evaluate(s *Snapshot, h domain.Host) Decision {
	d := s.evaluateHost(h)
	d.ActiveCategoryMask = s.options.EnabledCategoryMask
	if source := e.categories.Load(); source != nil && h.Kind == domain.Name {
		mask, version := source.source.LookupNormalized(h.Value)
		d.MatchedCategoryMask = mask
		d.DatasetVersion = version
		if mask&s.options.EnabledCategoryMask != 0 && d.Action != Block {
			d.Action = Block
			d.FeatureID = "P01"
			d.ReasonCode = "CATEGORY_MATCH"
			d.MatchedRuleID = ""
			d.MatchedRuleSource = "signed_dataset"
			d.EnforcementRequirement = "DNS_QUERY_PATH"
		}
	}
	return s.safeDecision(d, h)
}

func New(s *Snapshot) *Engine { e := &Engine{}; e.snapshot.Store(s); return e }
func (e *Engine) Reload(s *Snapshot) error {
	if s == nil {
		return fmt.Errorf("nil policy")
	}
	e.snapshot.Store(s)
	return nil
}
func (e *Engine) Evaluate(h string) (Decision, error) {
	s := e.snapshot.Load()
	if s == nil {
		return Decision{}, fmt.Errorf("policy unavailable")
	}
	host, err := domain.Normalize(h)
	if err != nil {
		return Decision{}, err
	}
	return e.evaluate(s, host), nil
}

func (e *Engine) EvaluateQuery(input string) (Decision, error) {
	s := e.snapshot.Load()
	if s == nil {
		return Decision{}, fmt.Errorf("policy unavailable")
	}
	host, err := domain.NormalizeDNS(input)
	if err != nil {
		return Decision{}, err
	}
	return e.evaluate(s, host), nil
}
