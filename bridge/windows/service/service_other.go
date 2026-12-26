//go:build !windows

package service

import "fmt"

func Command([]string) error {
	return fmt.Errorf("UNSUPPORTED: Windows SCM integration requires Windows")
}
