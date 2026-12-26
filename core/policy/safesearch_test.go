package policy

import (
	"aegis/core/safesearch"
	"sync"
	"testing"
)

type safeCategories uint16

func (s safeCategories) LookupNormalized(string) (uint16, uint64) { return uint16(s), 42 }
func TestSafeSearchPrecedenceAndIsolation(t *testing.T) {
	o := Options{Version: 1, ExplicitEnabled: true, CustomEnabled: true, SafeSearch: safesearch.Config{Enabled: true, Providers: []string{"google", "bing"}}}
	allow := Rule{ID: "allow", Domain: "www.google.com", Scope: Exact, Category: "custom", Action: Allow, Source: "user", Enabled: true, Revision: 1}
	s, err := Compile([]Rule{allow}, o)
	if err != nil {
		t.Fatal(err)
	}
	e := New(s)
	// Compiler must not retain caller-owned provider configuration.
	o.SafeSearch.Providers[0] = "bing"
	for _, host := range []string{"WWW.GOOGLE.COM.", "www.google.co.in", "www.google.co.uk", "www.bing.com", "edgeservices.bing.com"} {
		d, err := e.EvaluateQuery(host)
		if err != nil || d.Action != Redirect || d.FeatureID != "P01-A" || d.RedirectTarget == "" || d.MatchedRuleID != "" {
			t.Fatal(host, d, err)
		}
	}
	for _, host := range []string{"google.com", "sub.www.google.com", "www.google.com.attacker.net", "other.bing.com", "google.co.in", "www.google.example", "html.duckduckgo.com", "strict.bing.com", "forcesafesearch.google.com"} {
		d, err := e.Evaluate(host)
		if err != nil || d.Action != Allow {
			t.Fatal(host, d, err)
		}
	}
	o.SafeSearch.Providers = []string{"google", "bing"}
	allow.Action = Block
	s, _ = Compile([]Rule{allow}, o)
	e.Reload(s)
	d, _ := e.Evaluate("www.google.com")
	if d.Action != Block || d.RedirectTarget != "" {
		t.Fatal(d)
	}
	allow.Action = Allow
	o.EnabledCategoryMask = CategoryAdult
	s, _ = Compile([]Rule{allow}, o)
	e.Reload(s)
	e.SetCategorySource(safeCategories(CategoryAdult))
	d, _ = e.Evaluate("www.google.com")
	if d.Action != Block || d.ReasonCode != "CATEGORY_MATCH" || d.DatasetVersion != 42 || d.RedirectTarget != "" {
		t.Fatal(d)
	}
	o.EnabledCategoryMask = 0
	s, _ = Compile([]Rule{allow}, o)
	e.Reload(s)
	d, _ = e.Evaluate("www.google.com")
	if d.Action != Redirect {
		t.Fatal("disabled adult category disabled SafeSearch", d)
	}
	o.ExplicitEnabled = false
	s, _ = Compile([]Rule{allow}, o)
	e.Reload(s)
	d, _ = e.Evaluate("www.google.com")
	if d.Action != Allow {
		t.Fatal(d)
	}
	o.ExplicitEnabled = true
	o.SafeSearch.Enabled = false
	s, _ = Compile(nil, o)
	e.Reload(s)
	d, _ = e.Evaluate("www.google.com")
	if d.Action != Allow {
		t.Fatal(d)
	}
	o.EnabledCategoryMask = CategoryAdult
	s, _ = Compile(nil, o)
	e.Reload(s)
	d, _ = e.Evaluate("www.google.com")
	if d.Action != Block {
		t.Fatal("disabled SafeSearch disabled adult category", d)
	}
	o.SafeSearch.Providers = []string{"unknown"}
	if _, err := Compile(nil, o); err == nil {
		t.Fatal("invalid provider accepted")
	}
}
func TestSafeSearchConcurrentReload(t *testing.T) {
	on, _ := Compile(nil, Options{Version: 1, ExplicitEnabled: true, SafeSearch: safesearch.Config{Enabled: true, Providers: []string{"google"}}})
	off, _ := Compile(nil, Options{Version: 2})
	e := New(on)
	var wg sync.WaitGroup
	for n := 0; n < 4; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				d, err := e.Evaluate("www.google.com")
				if err != nil || d.Action != Redirect && d.Action != Allow {
					t.Error(d, err)
				}
			}
		}()
	}
	for i := 0; i < 1000; i++ {
		e.Reload(off)
		e.Reload(on)
	}
	wg.Wait()
}
func BenchmarkSafeSearchDecision(b *testing.B) {
	s, _ := Compile(nil, Options{Version: 1, ExplicitEnabled: true, SafeSearch: safesearch.Config{Enabled: true, Providers: []string{"google", "bing"}}})
	e := New(s)
	b.ReportAllocs()
	for b.Loop() {
		e.Evaluate("www.google.com")
	}
}
