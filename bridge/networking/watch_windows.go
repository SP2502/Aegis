//go:build windows

package networking

import (
	"context"
	"golang.org/x/sys/windows"
	"sync"
	"sync/atomic"
	"unsafe"
)

// One permanent native callback avoids allocating unfreeable NewCallback entries
// on repeated host lifecycles. The small map exists solely for the Win32 ABI.
var notificationMu sync.Mutex
var notificationID atomic.Uint64
var notifications = map[uintptr]chan struct{}{}
var interfaceCallback = windows.NewCallback(func(id, row, kind uintptr) uintptr {
	notificationMu.Lock()
	if ch := notifications[id]; ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	notificationMu.Unlock()
	return 0
})

func (Native) Changes(ctx context.Context) (<-chan struct{}, error) {
	id := uintptr(notificationID.Add(1))
	ch := make(chan struct{}, 1)
	notificationMu.Lock()
	if len(notifications) >= 1 {
		notificationMu.Unlock()
		return nil, failure("NETWORK_CONFLICT")
	}
	notifications[id] = ch
	notificationMu.Unlock()
	var handle windows.Handle
	// Context is an opaque integer, never a pointer to movable Go memory.
	proc := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("NotifyIpInterfaceChange")
	code, _, _ := proc.Call(uintptr(windows.AF_UNSPEC), interfaceCallback, id, 0, uintptr(unsafe.Pointer(&handle)))
	var e error
	if code != 0 {
		e = windows.Errno(code)
	}
	if e != nil {
		notificationMu.Lock()
		delete(notifications, id)
		notificationMu.Unlock()
		return nil, e
	}
	go func() {
		<-ctx.Done()
		windows.CancelMibChangeNotify2(handle)
		notificationMu.Lock()
		delete(notifications, id)
		close(ch)
		notificationMu.Unlock()
	}()
	return ch, nil
}
