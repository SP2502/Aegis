package api

import (
	"aegis-intelligence/pkg/dataset"
	"aegis/core/policy"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/internal/testdataset"
	"context"
	wire "github.com/miekg/dns"
	"net"
	"path/filepath"
	"testing"
)

func TestSignedDatasetThroughIPCAndDNS(t *testing.T) {
	key, trust := testdataset.Key(t)
	dir := t.TempDir()
	s := testdataset.Store(filepath.Join(dir, "intelligence"), trust)
	b, sig, gz := testdataset.Bundle(t, key, 20261012060000, []dataset.Entry{
		{Domain: "category.test", Exact: 3, Subdomains: 4},
		{Domain: browserPilotDomains[0], Exact: 1},
	})
	if e := s.Activate(b, sig, gz); e != nil {
		t.Fatal(e)
	}
	udp, e := net.ListenPacket("udp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	up := &wire.Server{PacketConn: udp, Handler: wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
		r := new(wire.Msg)
		r.SetReply(q)
		r.Answer = []wire.RR{&wire.A{Hdr: wire.RR_Header{Name: q.Question[0].Name, Rrtype: wire.TypeA, Class: wire.ClassINET}, A: net.ParseIP("192.0.2.1")}}
		w.WriteMsg(r)
	})}
	go up.ActivateAndServe()
	defer up.Shutdown()
	c := config.Default()
	c.Intelligence = trust
	c.DNS.Upstream = udp.LocalAddr().String()
	temp, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	c.DNS.Listen = temp.Addr().String()
	temp.Close()
	store := config.NewStore(filepath.Join(dir, "config.json"))
	if e = store.InitConfig(c); e != nil {
		t.Fatal(e)
	}
	host, e := app.NewManaged(store.Path, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer host.Stop(context.Background())
	// Deliberately avoid starting scheduler: this test never contacts the network.
	if e = host.DNS.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	h := New(host)
	initial := call(h, user, "browser.getBlockSnapshot", map[string]any{})
	if snapshot, ok := initial.Result.(browserSnapshot); !initial.Success || !ok ||
		snapshot.DatasetVersion != 20261012060000 || len(snapshot.Domains) != 1 || snapshot.Domains[0] != browserPilotDomains[0] {
		t.Fatalf("wrong browser snapshot: %#v", initial)
	}
	query := func(domain string, want int) {
		t.Helper()
		q := new(wire.Msg)
		q.SetQuestion(domain, wire.TypeA)
		r, _, e := (&wire.Client{}).Exchange(q, host.DNS.Address())
		if e != nil || r.Rcode != want {
			t.Fatalf("%s response %v %v", domain, r, e)
		}
	}
	query("category.test.", wire.RcodeNameError)
	query("sub.category.test.", wire.RcodeSuccess)
	if r := call(h, user, "protection.setCategoryEnabled", map[string]any{"expected_version": 1, "category": "malware", "enabled": true}); r.Success || r.Error.Code != "PERMISSION_REQUIRED" {
		t.Fatal(r)
	}
	if r := call(h, admin, "protection.setCategoryEnabled", map[string]any{"expected_version": 1, "category": "malware", "enabled": true}); !r.Success {
		t.Fatal(r)
	}
	query("sub.category.test.", wire.RcodeNameError)
	if r := call(h, admin, "rules.add", map[string]any{"expected_version": 2, "domain": "category.test", "action": "ALLOW"}); !r.Success {
		t.Fatal(r)
	}
	d, _ := host.Engine.Evaluate("category.test")
	if d.Action != policy.Block || d.ReasonCode != "CATEGORY_MATCH" {
		t.Fatal(d)
	}
	for _, cat := range []string{"adult", "malware"} {
		v := host.Configuration().PolicyVersion
		if r := call(h, admin, "protection.setCategoryEnabled", map[string]any{"expected_version": v, "category": cat, "enabled": false}); !r.Success {
			t.Fatal(r)
		}
	}
	query("category.test.", wire.RcodeSuccess)
	updated := call(h, user, "browser.getBlockSnapshot", map[string]any{})
	if snapshot, ok := updated.Result.(browserSnapshot); !updated.Success || !ok ||
		snapshot.PolicyVersion <= 1 || len(snapshot.Domains) != 0 {
		t.Fatalf("browser snapshot did not follow category changes: %#v", updated)
	}
	if r := call(h, admin, "intelligence.lookupDomain", map[string]any{"domain": "CATEGORY.TEST."}); !r.Success {
		t.Fatal(r)
	}
	if r := call(h, user, "intelligence.getStatus", map[string]any{}); !r.Success {
		t.Fatal(r)
	}
	host.Stop(context.Background())
	host2, e := app.NewManaged(store.Path, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer host2.Stop(context.Background())
	if !host2.Intelligence.Status().Available || host2.Configuration().CategorySettings().Mask() != 0 {
		t.Fatal("restart lost dataset or categories")
	}
}
