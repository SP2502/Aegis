package safesearch

import "testing"

func TestPolicyIsNotEnforcement(t *testing.T) {
	if s := GetStatus(Config{}); s.State != "DISABLED" {
		t.Fatal(s)
	}
	c := Config{true, []string{"google", "bing"}}
	if e := Validate(c); e != nil {
		t.Fatal(e)
	}
	if s := GetStatus(c); s.State != "UNAVAILABLE" || !s.PolicyEnabled {
		t.Fatal(s)
	}
	for _, v := range []Config{{true, nil}, {false, []string{"unknown"}}, {false, []string{"google", "google"}}} {
		if Validate(v) == nil {
			t.Fatal(v)
		}
	}
}
func TestProviderMatching(t *testing.T) {
	pp := Providers()
	if !pp[0].Matches("WWW.GOOGLE.COM.") || pp[0].Matches("www.google.com.attacker.net") || pp[0].Matches("notgoogle.com") {
		t.Fatal("provider boundary")
	}
	if !pp[1].Matches("edgeservices.bing.com") || pp[1].Matches("other.bing.com") {
		t.Fatal("Bing host boundary")
	}
	if pp[0].Strategy() != "DNS_CNAME" || len(pp[0].SupportedPlatforms()) != 3 {
		t.Fatal("adapter metadata")
	}
}

func TestEveryProviderIsReviewedAndDistinct(t *testing.T) {
	all := []string{}
	hosts := map[string]string{}
	for _, p := range Providers() {
		all = append(all, p.ID())
		if p.Target == "" || p.Documentation == "" || len(p.Hosts) == 0 {
			t.Fatal("incomplete provider", p)
		}
		for _, h := range append(append([]string{p.Target}, p.Hosts...), p.Regional...) {
			if other, ok := hosts[h]; ok {
				t.Fatalf("%s belongs to %s and %s", h, other, p.ID())
			}
			hosts[h] = p.ID()
		}
	}
	m, err := Mappings(Config{true, all}, true)
	if err != nil {
		t.Fatal(err)
	}
	for host, target := range map[string]string{
		"duckduckgo.com": "safe.duckduckgo.com", "search.brave.com": "forcesafe.search.brave.com",
		"www.ecosia.org": "strict-safe-search.ecosia.org", "www.youtube.com": "restrict.youtube.com",
		"www.google.co.in": "forcesafesearch.google.com",
	} {
		if m[host].Target != target {
			t.Fatal(host, m[host].Target)
		}
	}
	// Google warns that mapping these breaks YouTube.
	for _, host := range []string{"youtube.com", "youtu.be", "s.ytimg.com", "googleapis.com"} {
		if _, ok := m[host]; ok {
			t.Fatal("must stay unmapped", host)
		}
	}
	if err := Validate(Config{true, SearchEngines()}); err != nil {
		t.Fatal(err)
	}
}
