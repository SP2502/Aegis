package policy

import (
	"fmt"
	"sync"
	"testing"
)

func rule(id, host, category string, action Action, scope Scope) Rule {
	return Rule{ID: id, Domain: host, Scope: scope, Category: category, Action: action, Source: "user", Enabled: true, Revision: 1}
}
func compile(t testing.TB, rr []Rule) *Snapshot {
	t.Helper()
	s, e := Compile(rr, Options{Version: 1, ExplicitEnabled: true, CustomEnabled: true})
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestMatchingAndPrecedence(t *testing.T) {
	s := compile(t, []Rule{rule("block", "example.com", "custom", Block, Subdomains), rule("allow", "sub.example.com", "custom", Allow, Exact), rule("category", "explicit.example", "explicit", Block, Subdomains), rule("allow-category", "explicit.example", "custom", Allow, Subdomains), rule("exact", "exact.example", "custom", Block, Exact)})
	for _, v := range []struct {
		host string
		want Action
	}{{"example.com", Block}, {"sub.example.com", Block}, {"notexample.com", Allow}, {"example.com.attacker.net", Allow}, {"explicit.example", Block}, {"exact.example", Block}, {"sub.exact.example", Allow}, {"192.0.2.1", Allow}} {
		d, e := s.Evaluate(v.host)
		if e != nil || d.Action != v.want {
			t.Errorf("%s %+v %v", v.host, d, e)
		}
	}
	disabled, e := Compile([]Rule{rule("category", "explicit.example", "explicit", Block, Subdomains)}, Options{Version: 2})
	if e != nil {
		t.Fatal(e)
	}
	d, _ := disabled.Evaluate("explicit.example")
	if d.Action != Allow {
		t.Fatal(d)
	}
}
func TestValidation(t *testing.T) {
	r := rule("x", "example.com", "custom", Block, Exact)
	for _, edit := range []func(*Rule){func(r *Rule) { r.Scope = "bad" }, func(r *Rule) { r.Domain = "1.2.3.4" }, func(r *Rule) { r.Revision = 0 }, func(r *Rule) { r.Source = "unknown" }, func(r *Rule) { r.Action = "REDIRECT" }} {
		bad := r
		edit(&bad)
		if bad.Validate() == nil {
			t.Fatal(bad)
		}
	}
	if _, e := Compile([]Rule{r, r}, Options{Version: 1}); e == nil {
		t.Fatal("duplicate")
	}
}
func TestReloadConcurrent(t *testing.T) {
	a := compile(t, []Rule{rule("x", "example.com", "custom", Block, Subdomains)})
	b := compile(t, nil)
	e := New(a)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				d, err := e.Evaluate("sub.example.com")
				if err != nil || d.Action != Block && d.Action != Allow {
					t.Error(d, err)
				}
			}
		}()
	}
	for i := 0; i < 1000; i++ {
		if i%2 == 0 {
			e.Reload(b)
		} else {
			e.Reload(a)
		}
	}
	wg.Wait()
	if e.Reload(nil) == nil {
		t.Fatal("nil reload")
	}
}
func BenchmarkExact(b *testing.B) {
	s := compile(b, []Rule{rule("x", "example.com", "custom", Block, Exact)})
	b.ReportAllocs()
	for b.Loop() {
		s.Evaluate("example.com")
	}
}
func BenchmarkSubdomain(b *testing.B) {
	s := compile(b, []Rule{rule("x", "example.com", "custom", Block, Subdomains)})
	b.ReportAllocs()
	for b.Loop() {
		s.Evaluate("deep.sub.example.com")
	}
}
func BenchmarkConcurrentPolicy(b *testing.B) {
	s := compile(b, []Rule{rule("x", "example.com", "custom", Block, Subdomains)})
	e := New(s)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			e.Evaluate("sub.example.com")
		}
	})
}
func BenchmarkLargeLoad(b *testing.B) {
	rr := make([]Rule, 10000)
	for i := range rr {
		rr[i] = rule(fmt.Sprint(i), fmt.Sprintf("d%d.example", i), "custom", Block, Subdomains)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		Compile(rr, Options{Version: 1, CustomEnabled: true})
	}
}
func BenchmarkPolicyReload(b *testing.B) {
	s := compile(b, nil)
	e := New(s)
	b.ReportAllocs()
	for b.Loop() {
		e.Reload(s)
	}
}
