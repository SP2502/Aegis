//go:build windows

package service

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

func ConfigPath() (string, error) {
	p, e := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	return filepath.Join(p, "AEGIS", "config.json"), e
}
func trustedSID(s string, serviceData bool) bool {
	if s == "S-1-5-18" || s == "S-1-5-32-544" {
		return true
	}
	if serviceData {
		sid, _, _, e := windows.LookupSID("", `NT SERVICE\AEGIS`)
		if e == nil && s == sid.String() {
			return true
		}
	}
	sid, _, _, e := windows.LookupSID("", "NT SERVICE\\TrustedInstaller")
	return e == nil && s == sid.String()
}

// Conservative allow-ACE inspection: unrecognized ACEs or untrusted writers fail closed.
func ValidateProtected(path string, serviceData bool) error {
	st, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("reparse/symlink path refused")
	}
	name, e := windows.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	attrs, e := windows.GetFileAttributes(name)
	if e != nil || attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("reparse path refused")
	}
	sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if e != nil {
		return e
	}
	owner, _, e := sd.Owner()
	if e != nil || owner == nil || !trustedSID(owner.String(), serviceData) {
		return fmt.Errorf("trusted owner required")
	}
	acl, _, e := sd.DACL()
	if e != nil || acl == nil {
		return fmt.Errorf("protected DACL required")
	}
	return checkWriters(acl, serviceData)
}

// checkWriters refuses untrusted write access. An inherit-only entry does not
// apply to the object itself, but in the data folder every new file receives it.
func checkWriters(acl *windows.ACL, serviceData bool) error {
	const writes = uint32(0x40000000 | 0x10000000 | 0x40000 | 0x80000 | 0x10000 | 2 | 4 | 16 | 64 | 256)
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if e := windows.GetAce(acl, i, &ace); e != nil {
			return e
		}
		if ace.Header.AceFlags&8 != 0 && !serviceData {
			continue
		}
		if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return fmt.Errorf("unsupported ACL entry")
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if uint32(ace.Mask)&writes != 0 && !trustedSID(sid.String(), serviceData) {
			return fmt.Errorf("untrusted write access refused")
		}
	}
	return nil
}
func ValidateExecutable(path string) error {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\"\r\n\x00") {
		return fmt.Errorf("absolute safe executable path required")
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("regular executable required")
	}
	base, e := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if e != nil {
		return e
	}
	rel, e := filepath.Rel(base, path)
	if e != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "..\\") {
		return fmt.Errorf("service executable must be in protected Program Files")
	}
	for p := path; ; p = filepath.Dir(p) {
		if e = ValidateProtected(p, false); e != nil {
			return e
		}
		if strings.EqualFold(p, base) {
			break
		}
	}
	return nil
}
func ValidateConfig(path string) error {
	expected, e := ConfigPath()
	if e != nil || !strings.EqualFold(filepath.Clean(path), expected) {
		return fmt.Errorf("service requires canonical ProgramData config")
	}
	if e = ValidateProtected(filepath.Dir(path), true); e != nil {
		return e
	}
	return ValidateProtected(path, true)
}
func ProvisionDirectory(path string) error {
	dir := filepath.Dir(path)
	if _, e := os.Lstat(dir); e == nil {
		return ValidateProtected(dir, true)
	} else if !os.IsNotExist(e) {
		return e
	}
	sid, _, _, e := windows.LookupSID("", `NT SERVICE\AEGIS`)
	if e != nil {
		return e
	}
	sd, e := windows.SecurityDescriptorFromString("O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + sid.String() + ")")
	if e != nil {
		return e
	}
	name, e := windows.UTF16PtrFromString(dir)
	if e != nil {
		return e
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if e = windows.CreateDirectory(name, &sa); e != nil {
		return e
	}
	return ValidateProtected(dir, true)
}

// A missing configuration must not prevent journal recovery. Its protected
// canonical parent is still required; existing files retain the full ACL check.
func validateStartupConfig(path string) error {
	expected, e := ConfigPath()
	if e != nil || !strings.EqualFold(filepath.Clean(path), expected) {
		return fmt.Errorf("service requires canonical ProgramData config")
	}
	if e = ValidateProtected(filepath.Dir(path), true); e != nil {
		return e
	}
	if _, e = os.Lstat(path); os.IsNotExist(e) {
		return nil
	} else if e != nil {
		return e
	}
	return ValidateProtected(path, true)
}
