package app

import (
	"aegis/internal/config"
	"context"
	"testing"
	"time"
)

func TestSafeSearchVerificationCoalescesAndStoppedHealth(t *testing.T) {
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:9"
	c.SafeSearch.Enabled = true
	c.SafeSearch.Providers = []string{"google"}
	h, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Stop(context.Background())
	if r := h.SafeSearchStatus(); r.ReasonCode != "DNS_NOT_RUNNING" || r.DNSMappingVerified {
		t.Fatal(r)
	}
	h.safeVerifyMu.Lock()
	r := h.VerifySafeSearch(context.Background())
	h.safeVerifyMu.Unlock()
	if !r.VerificationInProgress || r.DNSMappingVerified {
		t.Fatal(r)
	}
}

func TestSafeSearchVerificationCooldown(t *testing.T) {
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:9"
	c.SafeSearch.Enabled = true
	c.SafeSearch.Providers = []string{"google"}
	h, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Stop(context.Background())
	h.VerifySafeSearch(context.Background())
	r := h.VerifySafeSearch(context.Background())
	if !r.VerificationThrottled || r.RetryAfterMS <= 0 || r.RetryAfterMS > 30000 || r.DNSMappingVerified {
		t.Fatal(r)
	}
	h.mu.Lock()
	h.safeLastVerification = h.safeLastVerification.Add(-31 * time.Second)
	h.mu.Unlock()
	if r = h.VerifySafeSearch(context.Background()); r.VerificationThrottled {
		t.Fatal(r)
	}
}
