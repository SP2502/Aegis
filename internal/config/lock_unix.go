//go:build !windows

package config

import (
	"golang.org/x/sys/unix"
	"io"
	"os"
)

func lockFile(r *os.Root, n string) (io.Closer, error) {
	if st, e := r.Lstat(n); e == nil && !st.Mode().IsRegular() {
		return nil, ErrBusy
	} else if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	f, e := r.OpenFile(n, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		f.Close()
		return nil, ErrBusy
	}
	return f, nil
}

func unsafeDirectoryMode(st os.FileInfo) bool { return st.Mode().Perm()&0022 != 0 }
