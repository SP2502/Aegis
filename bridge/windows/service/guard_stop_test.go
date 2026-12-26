//go:build windows

package service

import (
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

func TestLockedServiceIgnoresStop(t *testing.T) {
	requests := make(chan svc.ChangeRequest)
	status := make(chan svc.Status, 8)
	poll := make(chan time.Time)
	allowed := make(chan bool, 8)
	result := make(chan bool)
	locked := func() bool { return <-allowed }

	allowed <- false
	go func() { result <- serve(requests, status, nil, locked, poll) }()
	if s := <-status; s.Accepts != svc.AcceptShutdown {
		t.Fatal(s.Accepts)
	}
	allowed <- false
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	<-status
	allowed <- true
	poll <- time.Now()
	if s := <-status; s.Accepts != svc.AcceptShutdown|svc.AcceptStop {
		t.Fatal(s.Accepts)
	}
	allowed <- true
	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	if !<-result {
		t.Fatal("permitted stop was not honored")
	}
}

func TestRequestStopWaitsForServiceToAcceptStop(t *testing.T) {
	calls := 0
	err := requestStop(func() error {
		calls++
		if calls < 3 {
			return windows.ERROR_INVALID_SERVICE_CONTROL
		}
		return nil
	}, time.Second*5)
	if err != nil || calls != 3 {
		t.Fatal(err, calls)
	}
	if err = requestStop(func() error { return windows.ERROR_ACCESS_DENIED }, time.Second); err != windows.ERROR_ACCESS_DENIED {
		t.Fatal(err)
	}
}
