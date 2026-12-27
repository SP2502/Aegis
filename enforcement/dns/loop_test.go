package dns

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestFallbackCannotPointBackAtTheListener(t *testing.T) {
	if !loops("127.0.0.1:53", "127.0.0.1:53") || !loops("127.0.0.1:53", "[::1]:53") || loops("127.0.0.1:53", "192.0.2.1:53") {
		t.Fatal("forwarding loop check")
	}
}

func TestListenerRetriesPassingErrorsOnly(t *testing.T) {
	failed := 0
	if !passing(context.Background(), errors.New("reset"), &failed) {
		t.Fatal("a passing error must be retried")
	}
	if passing(context.Background(), net.ErrClosed, &failed) {
		t.Fatal("a closed socket is final")
	}
	failed = 20
	if passing(context.Background(), errors.New("reset"), &failed) {
		t.Fatal("an error that keeps coming back is final")
	}
}
