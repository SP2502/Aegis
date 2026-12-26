package capabilities

import "time"

type State string

const (
	Disabled     State = "DISABLED"
	Initializing State = "INITIALIZING"
	Active       State = "ACTIVE"
	Partial      State = "PARTIAL"
	Degraded     State = "DEGRADED"
	Unavailable  State = "UNAVAILABLE"
	Error        State = "ERROR"
)

type ModuleStatus struct {
	FeatureID         string     `json:"feature_id"`
	ConfiguredEnabled bool       `json:"configured_enabled"`
	RuntimeStatus     State      `json:"runtime_status"`
	EnforcementStatus string     `json:"enforcement_status"`
	PlatformSupport   string     `json:"platform_support"`
	LastVerifiedAt    *time.Time `json:"last_verified_at,omitempty"`
	ReasonCode        string     `json:"reason_code"`
}
type Health struct {
	State          State  `json:"state"`
	SystemAttached bool   `json:"system_attached"`
	ReasonCode     string `json:"reason_code"`
}
