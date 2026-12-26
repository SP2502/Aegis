package safesearch

import (
	"aegis/core/domain"
	"slices"
)

// Descriptor defines an exact-host DNS CNAME adapter using provider-controlled names.
type Descriptor struct {
	ProviderID string   `json:"provider_id"`
	Hosts      []string `json:"hostnames"`
	// Regional hosts share the target and policy of Hosts. Verification samples
	// only Hosts, so these are reported separately.
	Regional      []string `json:"regional_hostnames,omitempty"`
	Target        string   `json:"documented_target"`
	Documentation string   `json:"documentation"`
}

func (p Descriptor) ID() string          { return p.ProviderID }
func (p Descriptor) Hostnames() []string { return append([]string(nil), p.Hosts...) }
func (p Descriptor) Strategy() string    { return "DNS_CNAME" }
func (p Descriptor) ValidationStrategy() string {
	return "UDP/TCP A/AAAA mapping probe; separately verify the provider settings page in the browser"
}
func (p Descriptor) SupportedPlatforms() []string { return []string{"windows", "linux", "darwin"} }
func (p Descriptor) Limitations() []string {
	return []string{"Only clients using the AEGIS DNS endpoint are covered", "Encrypted DNS, VPNs, proxies, direct IPs and cached answers may bypass DNS mapping", "Exact listed hosts only; regional hosts are mapped but not probed one by one", "DNS verification does not verify browser settings or provider content filtering", "Non-address queries receive a CNAME without original-host service hints", "Synthesized CNAME answers are not DNSSEC validated and can conflict with downstream validation"}
}
func (p Descriptor) Matches(input string) bool {
	h, e := domain.Normalize(input)
	if e != nil || h.Kind != domain.Name {
		return false
	}
	return slices.Contains(p.Hosts, h.Value) || slices.Contains(p.Regional, h.Value)
}
func Providers() []Descriptor {
	return []Descriptor{
		{ProviderID: "google", Hosts: []string{"www.google.com"}, Regional: googleRegional, Target: "forcesafesearch.google.com", Documentation: "https://support.google.com/websearch/answer/186669?hl=en"},
		{ProviderID: "bing", Hosts: []string{"www.bing.com", "edgeservices.bing.com"}, Target: "strict.bing.com", Documentation: "https://support.microsoft.com/en-us/bing/blocking-explicit-content-with-safesearch"},
		{ProviderID: "duckduckgo", Hosts: []string{"duckduckgo.com"}, Target: "safe.duckduckgo.com", Documentation: "https://duckduckgo.com/duckduckgo-help-pages/features/safe-search"},
		{ProviderID: "brave", Hosts: []string{"search.brave.com"}, Target: "forcesafe.search.brave.com", Documentation: "https://search.brave.com/help/safesearch"},
		{ProviderID: "ecosia", Hosts: []string{"www.ecosia.org"}, Target: "strict-safe-search.ecosia.org", Documentation: "https://support.ecosia.org/article/562-how-to-enforce-safe-search-at-your-organization"},
		// Restricted Mode, strict level. Google asks for exactly these hosts.
		{ProviderID: "youtube", Hosts: []string{"www.youtube.com", "m.youtube.com", "youtubei.googleapis.com", "youtube.googleapis.com", "www.youtube-nocookie.com"}, Target: "restrict.youtube.com", Documentation: "https://knowledge.workspace.google.com/admin/youtube/control-youtube-content-available-to-users"},
	}
}

// SearchEngines are the providers turned on together by default. YouTube is a
// separate choice because Restricted Mode also hides comments and many videos.
func SearchEngines() []string {
	return []string{"google", "bing", "duckduckgo", "brave", "ecosia"}
}

// Known reports whether id names a reviewed provider.
func Known(id string) bool {
	return slices.ContainsFunc(Providers(), func(p Descriptor) bool { return p.ProviderID == id })
}
