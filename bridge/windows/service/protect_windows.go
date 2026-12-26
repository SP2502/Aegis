//go:build windows

package service

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

// While the voluntary commitment is locked, administrators keep read access to
// the service, its registration, its program files and its data, but cannot
// stop, disable, delete or edit them with ordinary tools. Everything returns to
// normal as soon as the person's own wait or partner approval has finished.
//
// This is deliberately not self-defense against Windows itself: there is no
// driver, hidden file or critical process, Safe Mode is untouched, and network
// adapters stay editable, so a broken service can never hold a PC hostage.
// Taking ownership of the files remains possible for repair.
const (
	serviceOpen   = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;LC;;;IU)"
	serviceLocked = "D:P(A;;GA;;;SY)(A;;CCLCSWRPLORC;;;BA)(A;;LC;;;IU)(A;;RC;;;OW)"

	programOpen   = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;AU)"
	programLocked = "D:P(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BA)(A;OICI;0x1200a9;;;AU)(A;OICI;RC;;;OW)"

	dataOpen   = "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	dataLocked = "D:P(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BA)(A;OICI;RC;;;OW)"

	registryLocked = "D:P(A;CI;KA;;;SY)(A;CI;KR;;;BA)(A;CI;KR;;;BU)(A;CI;RC;;;OW)"
	registryKey    = `MACHINE\SYSTEM\CurrentControlSet\Services\AEGIS`

	protectEvery = 10 * time.Second
)

type protectedObject struct {
	name         string
	kind         windows.SE_OBJECT_TYPE
	open, locked string // an empty open DACL inherits from the parent
}

// set applies the wanted DACL. Windows passes inheritable entries on to existing
// children.
func (o *protectedObject) set(locked bool) error {
	want := o.open
	if locked {
		want = o.locked
	}
	flags := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	if want == "" {
		want = "D:"
		flags = windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION
	}
	sd, e := windows.SecurityDescriptorFromString(want)
	if e != nil {
		return e
	}
	acl, _, e := sd.DACL()
	if e != nil {
		return e
	}
	return windows.SetNamedSecurityInfo(o.name, o.kind, flags, nil, nil, acl, nil)
}

func daclOf(name string, kind windows.SE_OBJECT_TYPE) (string, error) {
	sd, e := windows.GetNamedSecurityInfo(name, kind, windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return "", e
	}
	return sd.String(), nil
}

type protection struct {
	mu      sync.Mutex
	objects []*protectedObject
	service func(locked bool) error
	applied map[*protectedObject]appliedDACL
}

type appliedDACL struct {
	locked bool
	dacl   string
}

func (p *protection) apply(locked bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var result error
	if p.service != nil {
		result = p.service(locked)
	}
	for _, o := range p.objects {
		last, known := p.applied[o]
		if have, e := daclOf(o.name, o.kind); e == nil && known && last.locked == locked && last.dacl == have {
			continue
		}
		e := o.set(locked)
		if e == nil {
			var have string
			if have, e = daclOf(o.name, o.kind); e == nil {
				p.applied[o] = appliedDACL{locked, have}
			}
		}
		result = errors.Join(result, e)
	}
	return result
}

// startProtection follows the lock until the returned function is called. A
// permitted stop leaves everything open for the update or removal that follows;
// a shutdown while locked leaves it protected.
func startProtection(path string, stopAllowed func() bool, failed func(error)) func() {
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil || user.User.Sid.String() != "S-1-5-18" {
		return func() {} // The least-privilege account cannot change these.
	}
	exe, e := os.Executable()
	if e != nil {
		failed(e)
		return func() {}
	}
	p := &protection{service: protectService, applied: map[*protectedObject]appliedDACL{}, objects: []*protectedObject{
		{name: registryKey, kind: windows.SE_REGISTRY_KEY, locked: registryLocked},
		{name: filepath.Dir(exe), kind: windows.SE_FILE_OBJECT, open: programOpen, locked: programLocked},
		{name: filepath.Dir(path), kind: windows.SE_FILE_OBJECT, open: dataOpen, locked: dataLocked},
	}}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		var last, reported bool
		var next time.Time
		for {
			if locked := !stopAllowed(); locked != last || time.Now().After(next) {
				last, next = locked, time.Now().Add(protectEvery)
				if e := p.apply(locked); e != nil && !reported {
					reported = true
					failed(e)
				}
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		close(stop)
		<-stopped
		if stopAllowed() {
			p.apply(false)
		}
	}
}

func protectService(locked bool) error {
	m, e := mgr.Connect()
	if e != nil {
		return e
	}
	defer m.Disconnect()
	s, e := openService(m, windows.SERVICE_QUERY_CONFIG|windows.SERVICE_CHANGE_CONFIG|windows.SERVICE_START|windows.READ_CONTROL|windows.WRITE_DAC)
	if e != nil {
		return e
	}
	defer s.Close()
	want := serviceOpen
	if locked {
		want = serviceLocked
		c, e := s.Config()
		if e != nil {
			return e
		}
		if c.StartType != mgr.StartAutomatic {
			start := uint32(mgr.StartAutomatic)
			if e = windows.ChangeServiceConfig(s.Handle, windows.SERVICE_NO_CHANGE, start, windows.SERVICE_NO_CHANGE, nil, nil, nil, nil, nil, nil, nil); e != nil {
				return e
			}
		}
	}
	if e = s.SetRecoveryActions(recoveryActions, 86400); e != nil {
		return e
	}
	return setServiceSecurity(s.Handle, windows.DACL_SECURITY_INFORMATION, want)
}

func setServiceSecurity(h windows.Handle, parts windows.SECURITY_INFORMATION, sddl string) error {
	sd, e := windows.SecurityDescriptorFromString(sddl)
	if e != nil {
		return e
	}
	proc := windows.NewLazySystemDLL("advapi32.dll").NewProc("SetServiceObjectSecurity")
	if ok, _, callErr := proc.Call(uintptr(h), uintptr(parts), uintptr(unsafe.Pointer(sd))); ok == 0 {
		return callErr
	}
	return nil
}
