//go:build windows

package config

import (
	"golang.org/x/sys/windows"
	"io"
	"os"
	"path/filepath"
)

func lockFile(r *os.Root, n string) (io.Closer, error) {
	name, e := windows.UTF16PtrFromString(filepath.Join(r.Name(), n))
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return nil, ErrBusy
	}
	var info windows.ByHandleFileInformation
	if e = windows.GetFileInformationByHandle(h, &info); e != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(h)
		return nil, ErrBusy
	}
	return os.NewFile(uintptr(h), n), nil
}

// Native service startup validates protected ACLs; Unix mode bits are meaningless on Windows.
func unsafeDirectoryMode(os.FileInfo) bool { return false }
