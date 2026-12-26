package contracts

import (
	"context"
	"errors"
)

var ErrUnsupported = errors.New("FEATURE_UNSUPPORTED")

type Attachment struct {
	Attached   bool
	Verified   bool
	ReasonCode string
}
type NetworkBridge interface {
	PrepareProtection(context.Context) error
	ActivateProtection(context.Context) error
	VerifyProtection(context.Context) (Attachment, error)
	DeactivateProtection(context.Context) error
	RestorePreviousConfiguration(context.Context) error
}

// Unavailable is intentionally incapable of changing system networking.
type Unavailable struct{}

func (Unavailable) PrepareProtection(context.Context) error  { return ErrUnsupported }
func (Unavailable) ActivateProtection(context.Context) error { return ErrUnsupported }
func (Unavailable) VerifyProtection(context.Context) (Attachment, error) {
	return Attachment{ReasonCode: "BRIDGE_NOT_IMPLEMENTED"}, ErrUnsupported
}
func (Unavailable) DeactivateProtection(context.Context) error         { return ErrUnsupported }
func (Unavailable) RestorePreviousConfiguration(context.Context) error { return ErrUnsupported }
