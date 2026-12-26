//go:build !windows

package networking

import "context"

type Native struct{}

func (Native) Discover(context.Context) ([]Adapter, error) { return nil, failure("UNSUPPORTED") }
func (Native) Apply(context.Context, Adapter) error        { return failure("UNSUPPORTED") }
func (Native) Privileged() bool                            { return false }

func (Native) VerifySystem(context.Context, string, string) error { return failure("UNSUPPORTED") }
