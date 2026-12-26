//go:build !windows

package dns

import (
	"errors"
	"syscall"
)

func exclusiveAddress(_, _ string, _ syscall.RawConn) error {
	return errors.New("exclusive system DNS attachment is only available on Windows")
}
