// Package events provides a bounded in-memory operational event ring. It contains no domains.
package events

import (
	"sync"
	"time"
)

type Event struct {
	Type       string    `json:"type,omitempty"`
	At         time.Time `json:"at"`
	FeatureID  string    `json:"feature_id"`
	ReasonCode string    `json:"reason_code"`
}
type Ring struct {
	mu       sync.Mutex
	items    []Event
	capacity int
}

func New(n int) *Ring {
	if n < 1 || n > 1024 {
		n = 128
	}
	return &Ring{capacity: n}
}
func (r *Ring) Add(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.items) == r.capacity {
		copy(r.items, r.items[1:])
		r.items = r.items[:len(r.items)-1]
	}
	r.items = append(r.items, e)
}
func (r *Ring) Recent() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.items...)
}
func (r *Ring) Clear() { r.mu.Lock(); defer r.mu.Unlock(); r.items = nil }
