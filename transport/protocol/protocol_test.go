package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"testing"
)

type shortWriter struct{ bytes.Buffer }

func (w *shortWriter) Write(b []byte) (int, error) {
	if len(b) > 3 {
		b = b[:3]
	}
	return w.Buffer.Write(b)
}
func TestFramesAndStrictJSON(t *testing.T) {
	r := Request{1, "one", "system.getHealth", json.RawMessage(`{}`)}
	w := new(shortWriter)
	if e := WriteFrame(w, r); e != nil {
		t.Fatal(e)
	}
	b, e := ReadFrame(&w.Buffer)
	if e != nil {
		t.Fatal(e)
	}
	got, pe := Parse(b)
	if pe != nil || got.RequestID != r.RequestID {
		t.Fatal(got, pe)
	}
	for _, bad := range []string{`{"protocol_version":1,"protocol_version":1}`, `{"Protocol_version":1}`, `{"protocol_version":1,"request_id":"a","operation":"x","payload":null}`, `{"protocol_version":1,"request_id":"a","operation":"x","payload":{},"is_admin":true}`} {
		if _, e := Parse([]byte(bad)); e == nil {
			t.Fatal(bad)
		}
	}
	r.ProtocolVersion = 2
	b, _ = json.Marshal(r)
	if _, e := Parse(b); e == nil || e.Code != "PROTOCOL_VERSION_MISMATCH" {
		t.Fatal(e)
	}
}
func TestOversizeAndTruncation(t *testing.T) {
	var p [4]byte
	binary.BigEndian.PutUint32(p[:], MaxFrame+1)
	if _, e := ReadFrame(bytes.NewReader(p[:])); e != ErrOversized {
		t.Fatal(e)
	}
	binary.BigEndian.PutUint32(p[:], 10)
	if _, e := ReadFrame(bytes.NewReader(p[:])); e != io.EOF {
		t.Fatal(e)
	}
}
func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"protocol_version":1,"request_id":"a","operation":"system.getHealth","payload":{}}`))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > MaxFrame {
			t.Skip()
		}
		Parse(b)
	})
}
