package dns

import (
	"syscall"

	"golang.org/x/sys/windows"
)

func exclusiveAddress(_, _ string, raw syscall.RawConn) error {
	// Winsock defines SO_EXCLUSIVEADDRUSE as the complement of SO_REUSEADDR.
	const exclusiveAddrUse = ^windows.SO_REUSEADDR
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, exclusiveAddrUse, 1)
	}); err != nil {
		return err
	}
	return sockErr
}
