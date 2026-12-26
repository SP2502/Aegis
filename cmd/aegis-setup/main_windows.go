//go:build windows && setup

// Command aegis-setup is the one-file download. It unpacks the release package
// into a folder only administrators can change, runs the installer and cleans up.
//
// To build it, copy the release zip here as payload.zip and run:
//
//	go build -tags setup -trimpath -ldflags "-H windowsgui -s -w" -o Aegis-Setup.exe
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

//go:embed payload.zip
var payload []byte

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--extract" {
		if err := unpack(os.Args[2]); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		title, _ := syscall.UTF16PtrFromString("Aegis setup")
		text, _ := syscall.UTF16PtrFromString("Aegis setup could not start.\n\n" + err.Error())
		user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
		os.Exit(1)
	}
}

func run() error {
	// Asked from Windows, not read from the environment, which a user can change.
	buffer := make([]uint16, syscall.MAX_PATH)
	n, _, err := kernel32.NewProc("GetSystemWindowsDirectoryW").Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if n == 0 {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Join(syscall.UTF16ToString(buffer), "Temp"), "aegis-setup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := unpack(dir); err != nil {
		return err
	}
	installer := exec.Command(filepath.Join(dir, "AegisInstaller.exe"))
	installer.Dir = dir
	if err := installer.Start(); err != nil {
		return err
	}
	_ = installer.Wait() // The installer reports its own failures.
	return nil
}

func unpack(dir string) error {
	archive, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	for _, file := range archive.File {
		name := filepath.FromSlash(file.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unsafe path in package: %s", file.Name)
		}
		target := filepath.Join(dir, name)
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := write(file, target); err != nil {
			return err
		}
	}
	return nil
}

func write(file *zip.File, target string) error {
	in, err := file.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}
