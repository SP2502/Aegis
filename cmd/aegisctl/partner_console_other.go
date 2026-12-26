//go:build !windows

package main

import "fmt"

func readPartnerConsole(bool) (string, error) {
	return "", fmt.Errorf("supply the partner passphrase on a private stdin pipe")
}
