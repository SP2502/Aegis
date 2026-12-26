package classification

import (
	"context"
	"time"
)

type Request struct {
	FeatureID string
	Input     []byte
	Threshold float64
	MaxBytes  int
	Timeout   time.Duration
}
type Result struct {
	Confidence   float64
	ModelVersion string
	ReasonCode   string
}
type ModelStatus struct {
	Available  bool
	Version    string
	ReasonCode string
}
type Resources struct {
	MemoryBytes    uint64
	MaxConcurrency int
}

// Adapters must enforce limits, cancellation and deadlines before accessing a model.
// No model or browser content-acquisition mechanism ships in Phase 1.
type Classifier interface {
	Classify(context.Context, Request) (Result, error)
	ModelStatus() ModelStatus
	ModelVersion() string
	ResourceRequirements() Resources
	Shutdown(context.Context) error
}
