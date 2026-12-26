//go:build windows

package networking

import (
	"context"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// interfaceDNSSettings is DNS_INTERFACE_SETTINGS, version 1.
type interfaceDNSSettings struct {
	Version             uint32
	_                   [4]byte
	Flags               uint64
	Domain              *uint16
	NameServer          *uint16
	SearchList          *uint16
	RegistrationEnabled uint32
	RegisterAdapterName uint32
	EnableLLMNR         uint32
	QueryAdapterName    uint32
	ProfileNameServer   *uint16
}

const (
	dnsSettingIPv6       = 0x1
	dnsSettingNameServer = 0x2
)

var (
	iphlpapi                 = windows.NewLazySystemDLL("iphlpapi.dll")
	setInterfaceDNSSettings  = iphlpapi.NewProc("SetInterfaceDnsSettings")
	getInterfaceDNSSettings  = iphlpapi.NewProc("GetInterfaceDnsSettings")
	freeInterfaceDNSSettings = iphlpapi.NewProc("FreeInterfaceDnsSettings")
	flushResolverCache       = windows.NewLazySystemDLL("dnsapi.dll").NewProc("DnsFlushResolverCache")
)

// callDNSSettings passes the interface GUID by value: x64 passes a 16-byte
// structure by reference, ARM64 passes it in two registers.
func callDNSSettings(proc *windows.LazyProc, id windows.GUID, settings *interfaceDNSSettings) error {
	if err := proc.Find(); err != nil {
		return err
	}
	var code uintptr
	switch runtime.GOARCH {
	case "amd64":
		code, _, _ = proc.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(settings)))
	case "arm64":
		half := (*[2]uintptr)(unsafe.Pointer(&id))
		code, _, _ = proc.Call(half[0], half[1], uintptr(unsafe.Pointer(settings)))
	default:
		return windows.ERROR_NOT_SUPPORTED
	}
	if code != 0 {
		return syscall.Errno(code)
	}
	return nil
}

func familyFlag(family string) uint64 {
	if family == "IPv6" {
		return dnsSettingIPv6
	}
	return 0
}

// applyDirect writes one family's DNS source without starting PowerShell, whose
// DNS commands can take longer than the native timeout on a busy PC.
func applyDirect(ctx context.Context, a Adapter) error {
	// The GUID and index must still name the same interface.
	current, err := discoverWindows(ctx)
	if err != nil {
		return err
	}
	if found, ok := find(current, key(a)); !ok || found.Index != a.Index {
		return failure("NETWORK_CONFLICT")
	}
	id, err := windows.GUIDFromString(a.ID)
	if err != nil {
		return err
	}
	servers := "" // An empty list returns the interface to automatic DNS.
	if a.Mode == "STATIC" {
		servers = strings.Join(a.Servers, ",")
	}
	value, err := windows.UTF16PtrFromString(servers)
	if err != nil {
		return err
	}
	settings := interfaceDNSSettings{Version: 1, Flags: dnsSettingNameServer | familyFlag(a.Family), NameServer: value}
	err = callDNSSettings(setInterfaceDNSSettings, id, &settings)
	runtime.KeepAlive(value)
	if err != nil {
		return err
	}
	if flushResolverCache.Find() == nil {
		flushResolverCache.Call()
	}
	waitForDNS(ctx, a)
	return nil
}

// waitForDNS gives Windows a moment to publish the change. It reports nothing:
// the manager verifies the adapters itself.
func waitForDNS(ctx context.Context, want Adapter) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if current, err := discoverWindows(ctx); err == nil {
			if got, ok := find(current, key(want)); ok && dnsSettled(got, want) {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func dnsSettled(got, want Adapter) bool {
	if got.modeUnknown || got.Mode != want.Mode {
		return false
	}
	if want.Mode == "STATIC" {
		return slices.Equal(got.Servers, want.Servers)
	}
	return !slices.ContainsFunc(got.Servers, func(server string) bool {
		ip, err := netip.ParseAddr(server)
		return err == nil && ip.IsLoopback()
	})
}
