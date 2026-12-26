package modules

import (
	"aegis/core/capabilities"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type ProtectionModule interface {
	ID() string
	Start(context.Context) error
	Stop(context.Context) error
	Status(context.Context) capabilities.ModuleStatus
}

// Manager serializes lifecycle calls. Modules must honor cancellation and make Stop idempotent.
type Manager struct {
	mu       sync.Mutex
	modules  []ProtectionModule
	started  []ProtectionModule
	running  bool
	stopping bool
	cancel   context.CancelFunc
}

func New(mm ...ProtectionModule) (*Manager, error) {
	ids := map[string]bool{}
	for _, m := range mm {
		if m == nil || m.ID() == "" || ids[m.ID()] {
			return nil, fmt.Errorf("invalid or duplicate module")
		}
		ids[m.ID()] = true
	}
	return &Manager{modules: append([]ProtectionModule(nil), mm...)}, nil
}
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopping {
		return fmt.Errorf("module shutdown pending")
	}
	if m.running {
		return nil
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	run, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	for _, v := range m.modules {
		if err := v.Start(run); err != nil {
			cancel()
			cleanup, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			var rollback error
			candidates := append(m.started, v)
			var failed []ProtectionModule
			for i := len(candidates) - 1; i >= 0; i-- {
				if e := candidates[i].Stop(cleanup); e != nil {
					rollback = errors.Join(rollback, e)
					failed = append([]ProtectionModule{candidates[i]}, failed...)
				}
			}
			done()
			m.started = failed
			m.running = len(failed) > 0
			m.stopping = m.running
			return errors.Join(err, rollback)
		}
		m.started = append(m.started, v)
	}
	m.running = true
	return nil
}
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
	var err error
	var failed []ProtectionModule
	for i := len(m.started) - 1; i >= 0; i-- {
		if e := m.started[i].Stop(ctx); e != nil {
			err = errors.Join(err, e)
			failed = append([]ProtectionModule{m.started[i]}, failed...)
		}
	}
	m.started = failed
	m.running = len(failed) > 0
	m.stopping = m.running
	return err
}
func (m *Manager) Statuses(ctx context.Context) []capabilities.ModuleStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]capabilities.ModuleStatus, 0, len(m.modules))
	for _, v := range m.modules {
		out = append(out, v.Status(ctx))
	}
	return out
}
