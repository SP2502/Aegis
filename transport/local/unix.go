//go:build !windows

package local

import (
	"aegis/transport/auth"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
)

func Listen(endpoint string) (net.Listener, error) {
	if !filepath.IsAbs(endpoint) {
		return nil, fmt.Errorf("absolute socket path required")
	}
	dir := filepath.Dir(endpoint)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("private socket directory required")
	}
	if _, e = os.Lstat(endpoint); e == nil {
		return nil, fmt.Errorf("socket path already exists; inspect stale socket")
	}
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: endpoint, Net: "unix"})
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(endpoint, 0600); e != nil {
		l.Close()
		return nil, e
	}
	return l, nil
}
func Dial(ctx context.Context, endpoint string, expectedPID uint32) (net.Conn, error) {
	if !filepath.IsAbs(endpoint) {
		return nil, fmt.Errorf("absolute socket required")
	}
	c, e := (&net.Dialer{}).DialContext(ctx, "unix", endpoint)
	if e != nil {
		return nil, e
	}
	uid, pid, e := peer(c)
	if e != nil || uid != uint32(os.Geteuid()) || expectedPID != 0 && pid != expectedPID {
		c.Close()
		return nil, fmt.Errorf("server identity not verified")
	}
	return c, nil
}
func Authenticate(ctx context.Context, c net.Conn) (auth.Principal, error) {
	if e := ctx.Err(); e != nil {
		return auth.Principal{}, e
	}
	uid, _, e := peer(c)
	if e != nil {
		return auth.Principal{}, e
	}
	if uid != uint32(os.Geteuid()) {
		return auth.Principal{}, fmt.Errorf("unauthorized peer")
	}
	return auth.Principal{Authenticated: true, ID: fmt.Sprintf("uid:%d", uid), Interactive: true, Administrator: uid == 0, Elevated: uid == 0}, nil
}
