//go:build windows

package updater

import "golang.org/x/sys/windows"

// Write-through metadata publication reduces interruption windows; native power-loss
// qualification remains required and no filesystem durability guarantee is assumed.
func replaceFile(from, to string) error {
	a, e := windows.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	b, e := windows.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	return windows.MoveFileEx(a, b, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
