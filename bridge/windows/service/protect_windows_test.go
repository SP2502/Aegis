//go:build windows

package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// rights collects what a DACL grants to one well-known identity.
func rights(t *testing.T, sddl, sid string) uint32 {
	t.Helper()
	sd, e := windows.SecurityDescriptorFromString(sddl)
	if e != nil {
		t.Fatal(sddl, e)
	}
	acl, _, e := sd.DACL()
	if e != nil {
		t.Fatal(e)
	}
	var mask uint32
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if e = windows.GetAce(acl, i, &ace); e != nil {
			t.Fatal(e)
		}
		if (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String() == sid {
			mask |= uint32(ace.Mask)
		}
	}
	return mask
}

func TestLockedAccessRemovesEveryWayToTurnItOff(t *testing.T) {
	const admins, owner = "S-1-5-32-544", "S-1-3-4"
	change := uint32(windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_ALL | windows.GENERIC_WRITE)
	files := change | windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_ATTRIBUTES | windows.FILE_WRITE_EA | 0x40
	for name, c := range map[string]struct {
		sddl   string
		denied uint32
	}{
		"service":  {serviceLocked, change | windows.SERVICE_STOP | windows.SERVICE_PAUSE_CONTINUE | windows.SERVICE_CHANGE_CONFIG},
		"programs": {programLocked, files},
		"data":     {dataLocked, files},
		"registry": {registryLocked, change | windows.KEY_SET_VALUE | windows.KEY_CREATE_SUB_KEY},
	} {
		for _, sid := range []string{admins, owner} {
			if got := rights(t, c.sddl, sid) & c.denied; got != 0 {
				t.Errorf("%s: %s keeps %#x while locked", name, sid, got)
			}
		}
		// Without this entry, an owner could always rewrite the permissions.
		if rights(t, c.sddl, owner) == 0 {
			t.Errorf("%s: the owner's implicit rights are not limited", name)
		}
		if rights(t, c.sddl, "S-1-5-18") == 0 {
			t.Errorf("%s: the service lost its own access", name)
		}
	}
	if rights(t, serviceLocked, admins)&windows.SERVICE_START == 0 {
		t.Error("a stopped service could not be started again")
	}
}

func TestFolderProtectionReachesFilesAndIsUndone(t *testing.T) {
	user, e := windows.GetCurrentProcessToken().GetTokenUser()
	if e != nil {
		t.Fatal(e)
	}
	// The test's own account stands in for SYSTEM, so it can clean up.
	me := func(s string) string { return strings.ReplaceAll(s, ";;;SY)", ";;;"+user.User.Sid.String()+")") }
	dir := t.TempDir()
	file := filepath.Join(dir, "sub", "aegisd.exe")
	if e = os.MkdirAll(filepath.Dir(file), 0700); e == nil {
		e = os.WriteFile(file, []byte("x"), 0600)
	}
	if e != nil {
		t.Fatal(e)
	}
	o := &protectedObject{name: dir, kind: windows.SE_FILE_OBJECT, open: me(programOpen), locked: me(programLocked)}
	p := &protection{objects: []*protectedObject{o}, applied: map[*protectedObject]appliedDACL{}}
	const admins, write = "S-1-5-32-544", windows.FILE_WRITE_DATA | windows.DELETE
	check := func(locked bool) {
		t.Helper()
		if e := p.apply(locked); e != nil {
			t.Fatal(e)
		}
		for _, name := range []string{dir, filepath.Dir(file), file} {
			dacl, e := daclOf(name, windows.SE_FILE_OBJECT)
			if e != nil {
				t.Fatal(e)
			}
			if got := rights(t, dacl, admins)&write != 0; got == locked {
				t.Fatalf("locked=%v but administrators can change %s: %v", locked, name, got)
			}
		}
	}
	check(true)
	// Someone puts the permissions back; the next pass must notice.
	if e = o.set(false); e != nil {
		t.Fatal(e)
	}
	check(true)
	check(false)
	if e = ValidateProtected(file, false); e == nil {
		t.Log("temporary file unexpectedly has a trusted owner")
	}
}

func TestRetryWhileWaitsOnlyForTheExpectedError(t *testing.T) {
	calls := 0
	e := retryWhile(windows.ERROR_ACCESS_DENIED, 5*time.Second, func() error {
		if calls++; calls < 3 {
			return windows.ERROR_ACCESS_DENIED
		}
		return nil
	})
	if e != nil || calls != 3 {
		t.Fatal(e, calls)
	}
	other := errors.New("other")
	if e = retryWhile(windows.ERROR_ACCESS_DENIED, 5*time.Second, func() error { return other }); e != other {
		t.Fatal(e)
	}
}
