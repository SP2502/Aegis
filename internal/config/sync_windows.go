//go:build windows

package config

import "os"

// os.File.Sync flushes file contents; directory flush/ACL hardening requires the Windows bridge.
func syncDirectory(*os.Root) error { return nil }
