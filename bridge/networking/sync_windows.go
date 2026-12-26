//go:build windows

package networking

// Windows rename/write-through/power-loss behavior requires native qualification.
func syncDirectory(string) error { return nil }
