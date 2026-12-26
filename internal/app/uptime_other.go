//go:build !windows

package app

import "time"

var processStart = time.Now()

func uptime() time.Duration { return time.Since(processStart) }
func bootID() uint32        { return 0 }
