package networking

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathProbeInputValidation(t *testing.T) {
	name := strings.Repeat("a", 32) + ".aegis.invalid."
	value := strings.Repeat("b", 32)
	if !validPathProbe(name, value) {
		t.Fatal("valid challenge rejected")
	}
	for _, bad := range []string{"", "example.com.", "$(whoami)", strings.Repeat("z", 32) + ".aegis.invalid."} {
		if validPathProbe(bad, value) || validPathProbe(name, bad) {
			t.Fatal("unbounded/unexpected probe accepted")
		}
	}
}

func TestOversizedRecoveryJournalRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "transaction.json"), []byte(strings.Repeat(" ", (128<<10)+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir, &fakePlatform{}, nil); err == nil || err.Error() != "RECOVERY_STATE_CORRUPT" {
		t.Fatal("oversized recovery input accepted", err)
	}
}

// Intentionally implements only local resolver checks: it cannot prove a system path.
type localOnlyResolver struct{ Resolver }

func TestNoSystemProbeCannotClaimVerified(t *testing.T) {
	m, p, r := fixture(t)
	m.resolver = localOnlyResolver{r}
	j, err := m.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	original, _ := p.Discover(context.Background())
	if err = m.Activate(context.Background(), j.TransactionID, true); err == nil {
		t.Fatal("local-only evidence accepted as system proof")
	}
	if m.Status().Verified || m.Status().SystemDNSConfigured {
		t.Fatal(m.Status())
	}
	for i, a := range original {
		if !sameDNS(a, p.adapters[i]) {
			t.Fatal("failed verification did not restore DNS")
		}
	}
}

func TestSuccessfulReverificationClearsDegradedState(t *testing.T) {
	m, _, r := fixture(t)
	j, err := m.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Activate(context.Background(), j.TransactionID, true); err != nil {
		t.Fatal(err)
	}
	r.bad = true
	if m.Verify(context.Background()) == nil || m.Status().Verified {
		t.Fatal("failure hidden")
	}
	r.bad = false
	if err = m.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.Status().State != "PARTIAL" || !m.Status().Verified || m.Status().SystemWideEnforced {
		t.Fatal(m.Status())
	}
}

func TestChangedEnvironmentRejectedBeforeApply(t *testing.T) {
	for _, change := range []string{"new_adapter", "inactive", "unsupported", "duplicate"} {
		t.Run(change, func(t *testing.T) {
			m, p, _ := fixture(t)
			j, err := m.Prepare(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			switch change {
			case "new_adapter":
				extra := p.adapters[0]
				extra.ID, extra.Index = "new-adapter", 8
				p.adapters = append(p.adapters, extra)
			case "inactive":
				p.adapters[0].Active = false
			case "unsupported":
				p.adapters[0].Supported = false
			case "duplicate":
				p.adapters = append(p.adapters, p.adapters[0])
			}
			if m.Activate(context.Background(), j.TransactionID, true) == nil || p.calls != 0 {
				t.Fatal("changed environment applied DNS settings")
			}
		})
	}
}

func TestFailedRestorationReportsOwnedSettingsAndRecovery(t *testing.T) {
	m, p, _ := fixture(t)
	j, err := m.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Activate(context.Background(), j.TransactionID, true); err != nil {
		t.Fatal(err)
	}
	p.failApply = p.calls + 1
	if m.Recover(context.Background()) == nil {
		t.Fatal("restore failure hidden")
	}
	s := m.Status()
	if !s.RecoveryRequired || !s.SystemDNSConfigured || s.Verified || s.State != "DEGRADED" {
		t.Fatal("remaining loopback ownership hidden", s)
	}
	p.failApply = 0
	if err = m.Recover(context.Background()); err != nil || m.Status().RecoveryRequired || m.Status().SystemDNSConfigured {
		t.Fatal("retry failed", err, m.Status())
	}
}

func TestInactiveJournalRestartDoesNotReportRecoveryRequired(t *testing.T) {
	m, p, r := fixture(t)
	j, err := m.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Activate(context.Background(), j.TransactionID, true); err != nil {
		t.Fatal(err)
	}
	if err = m.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(m.dir, p, r)
	if err != nil {
		t.Fatal(err)
	}
	s := restarted.Status()
	if s.State != "DISABLED" || s.RecoveryRequired || s.SystemDNSConfigured || s.ReasonCode != "ORIGINAL_DNS_RESTORED" {
		t.Fatal(s)
	}
}
