package client

import (
	"aegis/transport/local"
	"aegis/transport/protocol"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
)

type DialFunc func(context.Context, string, uint32) (net.Conn, error)
type Client struct {
	Endpoint    string
	ExpectedPID uint32
	DialForTest DialFunc
}

func (c Client) Call(ctx context.Context, operation string, payload any) (protocol.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, protocol.ClientTimeout(operation))
	defer cancel()
	var nonce [16]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return protocol.Response{}, e
	}
	b, e := json.Marshal(payload)
	if e != nil {
		return protocol.Response{}, e
	}
	req := protocol.Request{ProtocolVersion: 1, RequestID: hex.EncodeToString(nonce[:]), Operation: operation, Payload: b}
	dial := local.Dial
	if c.DialForTest != nil {
		dial = c.DialForTest
	}
	conn, e := dial(ctx, c.Endpoint, c.ExpectedPID)
	if e != nil {
		r := protocol.Failure(req.RequestID, "SERVICE_UNAVAILABLE", "Authenticated control service unavailable")
		return r, r.Error
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	if e = protocol.WriteFrame(conn, req); e != nil {
		r := protocol.Failure(req.RequestID, "DISCONNECTED", "Service connection closed")
		return r, r.Error
	}
	frame, e := protocol.ReadFrame(conn)
	if e != nil {
		r := protocol.Failure(req.RequestID, "DISCONNECTED", "Service connection closed")
		return r, r.Error
	}
	var r protocol.Response
	if e = protocol.Decode(frame, &r); e != nil {
		return r, e
	}
	if r.ProtocolVersion != 1 || r.RequestID != req.RequestID {
		return r, fmt.Errorf("invalid response metadata")
	}
	if !r.Success {
		if r.Error == nil {
			return r, fmt.Errorf("missing response error")
		}
		return r, r.Error
	}
	if r.Error != nil {
		return r, fmt.Errorf("contradictory response")
	}
	return r, nil
}
