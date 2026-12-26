// Package protocol defines the client-neutral v1 control wire contract.
package protocol

import (
	"aegis/internal/jsonutil"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

const Version = 1
const MaxFrame = 1 << 20

var ErrOversized = fmt.Errorf("frame exceeds maximum size")

type Request struct {
	ProtocolVersion int             `json:"protocol_version"`
	RequestID       string          `json:"request_id"`
	Operation       string          `json:"operation"`
	Payload         json.RawMessage `json:"payload"`
}
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Committed bool   `json:"committed,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

type Response struct {
	ProtocolVersion int    `json:"protocol_version"`
	RequestID       string `json:"request_id"`
	Success         bool   `json:"success"`
	Result          any    `json:"result"`
	Error           *Error `json:"error"`
}

func Failure(id, code, message string) Response {
	return Response{ProtocolVersion: Version, RequestID: id, Error: &Error{Code: code, Message: message}}
}
func ReadFrame(r io.Reader) ([]byte, error) {
	var prefix [4]byte
	if _, e := io.ReadFull(r, prefix[:]); e != nil {
		return nil, e
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n == 0 || n > MaxFrame {
		return nil, ErrOversized
	}
	b := make([]byte, int(n))
	_, e := io.ReadFull(r, b)
	return b, e
}
func WriteFrame(w io.Writer, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(b) > MaxFrame {
		return ErrOversized
	}
	var p [4]byte
	binary.BigEndian.PutUint32(p[:], uint32(len(b)))
	for _, part := range [][]byte{p[:], b} {
		for len(part) > 0 {
			n, e := w.Write(part)
			if e != nil {
				return e
			}
			if n == 0 {
				return io.ErrShortWrite
			}
			part = part[n:]
		}
	}
	return nil
}
func Decode(b []byte, out any) error {
	if len(b) > MaxFrame {
		return ErrOversized
	}
	if !utf8.Valid(b) {
		return fmt.Errorf("UTF-8 required")
	}
	b = bytes.TrimSpace(b)
	if len(b) < 2 || b[0] != '{' {
		return fmt.Errorf("JSON object required")
	}
	if e := jsonutil.Validate(b); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	d.UseNumber()
	return d.Decode(out)
}
func Parse(b []byte) (Request, *Error) {
	var r Request
	if e := Decode(b, &r); e != nil {
		return r, &Error{Code: "INVALID_ARGUMENT", Message: "Malformed request"}
	}
	if len(r.RequestID) == 0 || len(r.RequestID) > 128 || len(r.Operation) == 0 || len(r.Operation) > 80 {
		return r, &Error{Code: "INVALID_ARGUMENT", Message: "Invalid request metadata"}
	}
	for _, c := range r.RequestID {
		if c < 33 || c > 126 {
			return r, &Error{Code: "INVALID_ARGUMENT", Message: "Invalid request ID"}
		}
	}
	if r.ProtocolVersion != Version {
		return r, &Error{Code: "PROTOCOL_VERSION_MISMATCH", Message: "Protocol version 1 required"}
	}
	var payload map[string]json.RawMessage
	if e := Decode(r.Payload, &payload); e != nil {
		return r, &Error{Code: "INVALID_ARGUMENT", Message: "Object payload required"}
	}
	return r, nil
}
