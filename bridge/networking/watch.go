package networking

import (
	"context"
	"time"
)

type changeSource interface {
	Changes(context.Context) (<-chan struct{}, error)
}

// Monitor reacts to native interface notifications. It never auto-attaches a new
// adapter. A changed environment is verified and owned settings are restored.
func (m *Manager) Monitor(ctx context.Context) {
	p, ok := m.platform.(changeSource)
	if !ok {
		return
	}
	ch, e := p.Changes(ctx)
	if e != nil {
		return
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-ch:
				if !ok {
					return
				}
				s := m.Status()
				if !s.SystemDNSConfigured {
					continue
				}
				if !m.verifyAfterInterfaceChange(ctx, s.TransactionID) && ctx.Err() == nil {
					repair, done := context.WithTimeout(context.Background(), 90*time.Second)
					m.RecoverActive(repair, s.TransactionID)
					done()
				}
			}
		}
	}()
}

func (m *Manager) verifyAfterInterfaceChange(ctx context.Context, transactionID string) bool {
	// Windows may report an interface change before its routes and DNS
	// settings have settled. Confirm a failure before restoring DNS.
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil || m.Status().TransactionID != transactionID {
			return false
		}
		check, cancel := context.WithTimeout(ctx, 60*time.Second)
		err := m.verifyTransaction(check, transactionID)
		cancel()
		if err == nil {
			return true
		}
		if attempt == 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(time.Second):
			}
		}
	}
	return false
}
