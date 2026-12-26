//go:build !windows

package networking

import "os"

func replaceFile(from, to string) error { return os.Rename(from, to) }
