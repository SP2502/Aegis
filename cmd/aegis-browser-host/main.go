// aegis-browser-host is a read-only Chromium Native Messaging bridge.
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"

	"aegis/transport/client"
	"aegis/transport/local"
	"aegis/transport/protocol"
)

type caller interface {
	Call(context.Context, string, any) (protocol.Response, error)
}

type reply struct {
	OK       bool   `json:"ok"`
	Snapshot any    `json:"snapshot,omitempty"`
	Error    string `json:"error,omitempty"`
}

func respond(ctx context.Context, in io.Reader, service caller) reply {
	var size uint32
	if err := binary.Read(in, binary.LittleEndian, &size); err != nil || size == 0 || size > 256 {
		return reply{Error: "INVALID_REQUEST"}
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(in, payload); err != nil {
		return reply{Error: "INVALID_REQUEST"}
	}
	var request struct {
		Type string `json:"type"`
	}
	if protocol.Decode(payload, &request) != nil || request.Type != "getBlockSnapshot" {
		return reply{Error: "INVALID_REQUEST"}
	}
	result, err := service.Call(ctx, "browser.getBlockSnapshot", struct{}{})
	if err != nil || !result.Success {
		return reply{Error: "DESKTOP_SNAPSHOT_UNAVAILABLE"}
	}
	return reply{OK: true, Snapshot: result.Result}
}

func main() {
	result := respond(context.Background(), os.Stdin, client.Client{Endpoint: local.ServicePipe})
	message, err := json.Marshal(result)
	if err != nil || len(message) > protocol.MaxFrame {
		os.Exit(1)
	}
	if err := binary.Write(os.Stdout, binary.LittleEndian, uint32(len(message))); err != nil {
		os.Exit(1)
	}
	if _, err := os.Stdout.Write(message); err != nil {
		os.Exit(1)
	}
}
