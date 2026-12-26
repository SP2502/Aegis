// Package auth receives trusted identities from OS transports, never from JSON.
package auth

import (
	"aegis/transport/protocol"
	"errors"
)

var ErrFatal = errors.New("failed to restore server identity")

type Principal struct {
	Authenticated bool
	ID            string
	Interactive   bool
	Administrator bool
	Elevated      bool
	Service       bool
}
type Permission int

const (
	Read Permission = iota
	Administrative
)

func Authorize(p Principal, permission Permission) *protocol.Error {
	if !p.Authenticated || p.ID == "" || !(p.Interactive || p.Service || p.Administrator && p.Elevated) {
		return &protocol.Error{Code: "UNAUTHORIZED", Message: "Authenticated local identity required"}
	}
	if permission == Administrative && (!p.Administrator || !p.Elevated || p.Service) {
		return &protocol.Error{Code: "PERMISSION_REQUIRED", Message: "Elevated administrator identity required"}
	}
	return nil
}
