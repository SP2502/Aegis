//go:build windows

package service

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestInheritOnlyWritersAreRefusedInTheDataFolder(t *testing.T) {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICIIO;FA;;;BU)")
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if checkWriters(acl, true) == nil {
		t.Fatal("files created in the data folder would be writable by every user")
	}
	// Program Files carries such entries itself; they never apply to it.
	if err := checkWriters(acl, false); err != nil {
		t.Fatal(err)
	}
}
