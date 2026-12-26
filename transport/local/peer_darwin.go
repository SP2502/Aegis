//go:build darwin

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
	var cred *unix.Xucred
	var inner error
	e = raw.Control(func(fd uintptr) { cred, inner = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED) })
	if e != nil {
		return 0, 0, e
	}
	if inner != nil {
		return 0, 0, inner
	}
	return cred.Uid, 0, nil
}
