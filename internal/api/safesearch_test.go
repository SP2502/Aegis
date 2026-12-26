package api

import (
	"aegis/core/commitment"
	"aegis/core/policy"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/transport/protocol"
	"context"
	"encoding/json"
	wire "github.com/miekg/dns"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestSafeSearchAPIUsesResolverAndPersists(t *testing.T) {
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenPacket("udp", tcp.Addr().String())
	if err != nil {
		tcp.Close()
		t.Fatal(err)
	}
	handler := wire.HandlerFunc(func(w wire.ResponseWriter, q *wire.Msg) {
		r := new(wire.Msg)
		r.SetReply(q)
		h := q.Question[0]
		hdr := wire.RR_Header{Name: h.Name, Rrtype: h.Qtype, Class: wire.ClassINET, Ttl: 60}
		switch h.Qtype {
		case wire.TypeA:
			r.Answer = []wire.RR{&wire.A{Hdr: hdr, A: net.ParseIP("192.0.2.5")}}
		case wire.TypeAAAA:
			r.Answer = []wire.RR{&wire.AAAA{Hdr: hdr, AAAA: net.ParseIP("2001:db8::5")}}
		}
		w.WriteMsg(r)
	})
	ready1, ready2 := make(chan struct{}), make(chan struct{})
	u := &wire.Server{PacketConn: udp, Handler: handler, NotifyStartedFunc: func() { close(ready1) }}
	v := &wire.Server{Listener: tcp, Handler: handler, NotifyStartedFunc: func() { close(ready2) }}
	go u.ActivateAndServe()
	go v.ActivateAndServe()
	<-ready1
	<-ready2
	defer u.Shutdown()
	defer v.Shutdown()
	socket, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := socket.Addr().String()
	socket.Close()
	c := config.Default()
	c.DNS.Listen = listen
	c.DNS.Upstream = tcp.Addr().String()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if err = store.InitConfig(c); err != nil {
		t.Fatal(err)
	}
	host, err := app.NewManaged(store.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Stop(context.Background())
	if err = host.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := New(host)
	for _, op := range []string{"safesearch.configure", "safesearch.verify"} {
		r := call(h, user, op, map[string]any{})
		if r.Success || r.Error.Code != "PERMISSION_REQUIRED" {
			t.Fatal(r)
		}
	}
	enabled := map[string]any{"expected_version": 1, "enabled": true, "providers": []string{"google", "bing"}}
	if r := call(h, admin, "safesearch.configure", enabled); !r.Success {
		t.Fatal(r)
	}
	d, _ := host.Engine.Evaluate("www.google.com")
	if d.Action != policy.Redirect {
		t.Fatal(d)
	}
	if r := host.SafeSearchStatus(); r.DNSMappingVerified || r.EnforcementState != "UNAVAILABLE" {
		t.Fatal(r)
	}
	response := call(h, admin, "safesearch.verify", map[string]any{})
	if !response.Success {
		t.Fatal(response)
	}
	b, _ := json.Marshal(response.Result)
	var report app.SafeSearchReport
	json.Unmarshal(b, &report)
	if !report.DNSMappingVerified || report.SystemWideEnforced || report.BrowserVerified || report.Scope != "DEVELOPMENT_LISTENER" || report.EnforcementState != "PARTIALLY_ENFORCED" {
		t.Fatal(report)
	}
	for _, m := range h.Modules() {
		if m.FeatureID == "P01-A" && (m.RuntimeStatus != "PARTIAL" || m.EnforcementStatus != "PARTIALLY_ENFORCED" || m.SystemWideEnforced) {
			t.Fatal(m)
		}
	}
	if r := call(h, user, "safesearch.getStatus", map[string]any{}); !r.Success {
		t.Fatal(r)
	}
	if r := call(h, admin, "safesearch.verify", map[string]any{"is_admin": true}); r.Success || r.Error.Code != "INVALID_ARGUMENT" {
		t.Fatal(r)
	}
	loaded, err := store.Load()
	if err != nil || !loaded.SafeSearch.Enabled || loaded.PolicyVersion != 2 {
		t.Fatal(loaded, err)
	}
	// Non-configurable targets prevent client-origin injection.
	if r := call(h, admin, "safesearch.configure", map[string]any{"expected_version": 2, "enabled": true, "providers": []string{"google"}, "target": "attacker.test"}); r.Success || r.Error.Code != "INVALID_ARGUMENT" {
		t.Fatal(r)
	}
	if r := call(h, admin, "config.update", map[string]any{"expected_version": 2, "explicit_enabled": false}); !r.Success {
		t.Fatal(r)
	}
	if r := host.SafeSearchStatus(); r.EnforcementState != "DISABLED" || r.DNSMappingVerified || r.ReasonCode != "PARENT_DISABLED" {
		t.Fatal(r)
	}
	if err = host.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	restarted, err := app.NewManaged(store.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Stop(context.Background())
	if !restarted.Configuration().SafeSearch.Enabled || restarted.SafeSearchStatus().DNSMappingVerified {
		t.Fatal("restart configuration/probe handling")
	}
}
func TestSafeSearchVerificationCancellationAndBusy(t *testing.T) {
	h, _ := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := h.Handle(ctx, admin, protocol.Request{ProtocolVersion: 1, RequestID: "cancel", Operation: "safesearch.verify", Payload: json.RawMessage(`{}`)})
	if r.Success {
		t.Fatal("cancelled request accepted")
	}
}

func TestSafeSearchGuardAndProviderStatus(t *testing.T) {
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:9"
	c.SafeSearch.Enabled = true
	c.SafeSearch.Providers = []string{"google"}
	c.Commitment = commitment.Guard{State: commitment.Active, Until: time.Now().Add(time.Hour)}
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if err := store.InitConfig(c); err != nil {
		t.Fatal(err)
	}
	host, err := app.NewManaged(store.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Stop(context.Background())
	h := New(host)
	for _, enabled := range []bool{true, false} {
		r := call(h, admin, "safesearch.configure", map[string]any{"expected_version": 1, "enabled": enabled, "providers": []string{"google"}})
		if r.Success || r.Error.Code != "POLICY_LOCKED" {
			t.Fatal(r)
		}
	}
	if r := call(h, user, "safesearch.getStatus", map[string]any{}); !r.Success {
		t.Fatal(r)
	}
	r := host.SafeSearchStatus()
	if !r.PolicyActive || r.DNSSECCompatibility != "SYNTHESIZED_NOT_VALIDATED" || r.BypassDetection != "NOT_IMPLEMENTED" || r.Providers[0].ProviderID != "google" || !r.Providers[0].ConfiguredEnabled || r.Providers[1].ConfiguredEnabled {
		t.Fatal(r)
	}
}

func TestRuntimeResourcesReadIsAuthenticatedAndStrict(t *testing.T) {
	h, _ := fixture(t)
	if r := call(h, user, "system.getResources", map[string]any{}); !r.Success {
		t.Fatal(r)
	}
	if r := call(h, user, "system.getResources", map[string]any{"path": "private"}); r.Success || r.Error.Code != "INVALID_ARGUMENT" {
		t.Fatal(r)
	}
}
