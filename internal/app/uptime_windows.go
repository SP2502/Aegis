//go:build windows

package app

import (
	"sync"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// uptime includes sleep, and is unaffected by the Windows clock.
func uptime() time.Duration { return windows.DurationSinceBoot() }

// bootID is the counter Windows increments at every start; 0 means unknown.
var bootID = sync.OnceValue(func() uint32 {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management\PrefetchParameters`, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer k.Close()
	id, _, err := k.GetIntegerValue("BootId")
	if err != nil {
		return 0
	}
	return uint32(id)
})
