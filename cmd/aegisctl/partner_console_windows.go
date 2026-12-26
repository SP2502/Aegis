//go:build windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"

	"golang.org/x/sys/windows"
)

func readPartnerConsole(confirm bool) (string, error) {
	handle := windows.Handle(os.Stdin.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return "", fmt.Errorf("partner approval needs a console or private stdin pipe")
	}
	if err := windows.SetConsoleMode(handle, (mode|windows.ENABLE_LINE_INPUT|windows.ENABLE_PROCESSED_INPUT)&^windows.ENABLE_ECHO_INPUT); err != nil {
		return "", fmt.Errorf("could not disable console echo")
	}
	defer windows.SetConsoleMode(handle, mode)
	interrupted := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(interrupted, os.Interrupt)
	defer func() {
		signal.Stop(interrupted)
		close(done)
	}()
	go func() {
		select {
		case <-interrupted:
			windows.SetConsoleMode(handle, mode)
			os.Exit(130)
		case <-done:
		}
	}()

	reader := bufio.NewReaderSize(os.Stdin, 256)
	read := func(prompt string) (string, error) {
		fmt.Fprint(os.Stderr, prompt)
		line, err := reader.ReadSlice('\n')
		fmt.Fprintln(os.Stderr)
		defer clear(line)
		if err != nil {
			return "", fmt.Errorf("could not read the partner passphrase")
		}
		return validatePartnerInput(line)
	}
	secret, err := read("Partner passphrase: ")
	if err != nil || !confirm {
		return secret, err
	}
	repeated, err := read("Confirm partner passphrase: ")
	if err != nil {
		return "", err
	}
	if secret != repeated {
		return "", fmt.Errorf("partner passphrases do not match")
	}
	return secret, nil
}
