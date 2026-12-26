package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"

	"aegis/transport/protocol"
)

type snapshotService struct {
	called bool
	err    error
}

func (s *snapshotService) Call(_ context.Context, name string, _ any) (protocol.Response, error) {
	if name != "browser.getBlockSnapshot" {
		return protocol.Response{}, errors.New("unexpected operation")
	}
	s.called = true
	return protocol.Response{Success: s.err == nil}, s.err
}

func TestNativeHostAcceptsOnlySnapshotRequest(t *testing.T) {
	for _, payload := range []string{
		`{"type":"getBlockSnapshot"}`,
		`{"type":"network.recover"}`,
		`{"type":"getBlockSnapshot","url":"https://example.com"}`,
	} {
		var frame bytes.Buffer
		if err := binary.Write(&frame, binary.LittleEndian, uint32(len(payload))); err != nil {
			t.Fatal(err)
		}
		frame.WriteString(payload)
		service := &snapshotService{}
		got := respond(context.Background(), &frame, service)
		want := payload == `{"type":"getBlockSnapshot"}`
		if got.OK != want || service.called != want {
			t.Fatalf("unexpected outcome for %q: %+v", payload, got)
		}
	}
}
