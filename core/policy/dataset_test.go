package policy_test

import (
	"aegis-intelligence/pkg/dataset"
	cloud "aegis-intelligence/pkg/domain"
	"aegis/core/domain"
	"aegis/core/policy"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
)

type source struct {
	reader atomic.Pointer[dataset.Reader]
}

func (s *source) LookupNormalized(v string) (uint16, uint64) {
	return s.reader.Load().LookupNormalized(v), 1
}
func TestCloudCompatibilityGolden(t *testing.T) {
	b, e := os.ReadFile("../../third_party/aegis-intelligence/fixtures/domain_vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var vv []struct {
		Input, Value, Kind string
		Error              bool
	}
	json.Unmarshal(b, &vv)
	for _, v := range vv {
		a, e := domain.Normalize(v.Input)
		b, f := cloud.Normalize(v.Input)
		if (e != nil) != v.Error || (f != nil) != v.Error || a.Value != b.Value || string(a.Kind) != string(b.Kind) {
			t.Fatal(v, a, b, e, f)
		}
	}
	raw, e := os.ReadFile("../../third_party/aegis-intelligence/fixtures/format1.bin")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = dataset.Open(raw); e != nil {
		t.Fatal(e)
	}
}
func TestCompactDatasetPrecedenceAndSwap(t *testing.T) {
	raw, e := dataset.Compile([]dataset.Entry{{Domain: "example.test", Exact: 3, Subdomains: 4}})
	if e != nil {
		t.Fatal(e)
	}
	r, _ := dataset.Open(raw)
	src := &source{}
	src.reader.Store(r)
	rules := []policy.Rule{{ID: "allow", Domain: "example.test", Scope: policy.Subdomains, Category: "custom", Action: policy.Allow, Source: "user", Enabled: true, Revision: 1}}
	s, _ := policy.Compile(rules, policy.Options{Version: 1, CustomEnabled: true, EnabledCategoryMask: 1})
	engine := policy.New(s)
	engine.SetCategorySource(src)
	for _, tc := range []struct {
		domain string
		mask   uint16
		action policy.Action
	}{{"example.test", 7, policy.Block}, {"sub.example.test", 4, policy.Allow}, {"nested.sub.example.test", 4, policy.Allow}, {"notexample.test", 0, policy.Allow}, {"example.test.attacker.test", 0, policy.Allow}} {
		d, e := engine.Evaluate(tc.domain)
		if e != nil || d.MatchedCategoryMask != tc.mask || d.Action != tc.action {
			t.Fatal(tc, d, e)
		}
	}
	rules = append(rules, policy.Rule{ID: "block", Domain: "example.test", Scope: policy.Exact, Category: "custom", Action: policy.Block, Source: "user", Enabled: true, Revision: 1})
	s, _ = policy.Compile(rules, policy.Options{Version: 2, CustomEnabled: true, EnabledCategoryMask: 4})
	engine.Reload(s)
	d, _ := engine.Evaluate("example.test")
	if d.MatchedRuleID != "block" {
		t.Fatal(d)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				d, e := engine.Evaluate("sub.example.test")
				if e != nil || d.Action != policy.Block {
					t.Error(d, e)
					return
				}
			}
		}()
	}
	for i := 0; i < 100; i++ {
		newRaw, _ := dataset.Compile([]dataset.Entry{{Domain: "example.test", Exact: 3, Subdomains: 4}})
		newReader, _ := dataset.Open(newRaw)
		src.reader.Store(newReader)
	}
	wg.Wait()
}
func BenchmarkCompactDataset(b *testing.B) {
	for _, n := range []int{10000, 100000, 1000000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			entries := make([]dataset.Entry, n)
			for i := range entries {
				entries[i] = dataset.Entry{Domain: fmt.Sprintf("d%07d.example", i), Exact: 1, Subdomains: 4}
			}
			raw, e := dataset.Compile(entries)
			if e != nil {
				b.Fatal(e)
			}
			r, e := dataset.Open(raw)
			if e != nil {
				b.Fatal(e)
			}
			entries = nil

			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				r.LookupNormalized("d0000500.example")
			}
			b.ReportMetric(float64(r.Bytes()), "reader-bytes")
		})
	}
}
