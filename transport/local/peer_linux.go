//go:build linux

package local

import (
	"golang.org/x/sys/unix"
	"net"
)

func peer(c net.Conn) (uint32, uint32, error) {
	raw, e := c.(*net.UnixConn).SyscallConn()
	if e != nil {
		return 0, 0, e
	}
	var cred *unix.Ucred
	var inner error
	e = raw.Control(func(fd uintptr) { cred, inner = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) })
	if e != nil {
		return 0, 0, e
	}
	if inner != nil {
		return 0, 0, inner
	}
	return cred.Uid, uint32(cred.Pid), nil
}
