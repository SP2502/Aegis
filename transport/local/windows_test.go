//go:build windows

package local

import (
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"aegis/transport/server"
	"context"
	"encoding/json"
	winio "github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"os"
	"testing"
	"time"
)

type nativeEcho struct{}

func (nativeEcho) Handle(_ context.Context, p auth.Principal, r protocol.Request) protocol.Response {
	permission := auth.Read
	if r.Operation == "mutation" {
		permission = auth.Administrative
	}
	if e := auth.Authorize(p, permission); e != nil {
		return protocol.Failure(r.RequestID, e.Code, e.Message)
	}
	return protocol.Response{ProtocolVersion: 1, RequestID: r.RequestID, Success: true, Result: map[string]any{"authenticated": p.Authenticated, "elevated": p.Elevated, "administrator": p.Administrator, "service_identity": p.Service}}
}
func TestNativePipeIdentityACLAndHijacking(t *testing.T) {
	l, e := Listen(DevelopmentPipe)
	if e != nil {
		t.Fatal(e)
	}
	if duplicate, e := Listen(DevelopmentPipe); e == nil {
		duplicate.Close()
		l.Close()
		t.Fatal("second server hijacked existing name")
	}
	s := server.New(l, nativeEcho{}, Authenticate)
	s.Start(context.Background())
	defer s.Stop(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, e := Dial(ctx, DevelopmentPipe, uint32(os.Getpid()))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	for i, op := range []string{"read", "mutation"} {
		q := protocol.Request{ProtocolVersion: 1, RequestID: string(rune('a' + i)), Operation: op, Payload: json.RawMessage(`{}`)}
		if e = protocol.WriteFrame(c, q); e != nil {
			t.Fatal(e)
		}
		b, e := protocol.ReadFrame(c)
		if e != nil {
			t.Fatal(e)
		}
		var r protocol.Response
		if e = protocol.Decode(b, &r); e != nil {
			t.Fatal(e)
		}
		token := windows.GetCurrentProcessToken()
		groups, groupErr := token.GetTokenGroups()
		if groupErr != nil {
			t.Fatal(groupErr)
		}
		admin := false
		service := false
		user, tokenErr := token.GetTokenUser()
		if tokenErr != nil {
			t.Fatal(tokenErr)
		}
		sid := user.User.Sid.String()
		if sid == "S-1-5-18" || sid == "S-1-5-19" || sid == "S-1-5-20" {
			service = true
		}
		interactive := false
		for _, g := range groups.AllGroups() {
			if g.Attributes&windows.SE_GROUP_ENABLED == 0 || g.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY != 0 {
				continue
			}
			switch g.Sid.String() {
			case "S-1-5-32-544":
				admin = true
			case "S-1-5-6":
				service = true
			case "S-1-5-4":
				interactive = true
			}
		}
		allowed := interactive || service || admin && token.IsElevated()
		if op == "mutation" {
			allowed = admin && token.IsElevated() && !service
		}
		if r.Success != allowed {
			t.Fatal("native token authorization mismatch", r)
		}
	}
	// Default anonymous SQOS must not authorize a request, even if the pipe DACL admits the handle.
	anonymous, e := winio.DialPipeAccess(ctx, DevelopmentPipe, ClientAccess)
	if e != nil {
		t.Fatal(e)
	}
	defer anonymous.Close()
	protocol.WriteFrame(anonymous, protocol.Request{ProtocolVersion: 1, RequestID: "anonymous", Operation: "read", Payload: json.RawMessage(`{}`)})
	b, e := protocol.ReadFrame(anonymous)
	if e != nil {
		return
	}
	var r protocol.Response
	protocol.Decode(b, &r)
	if r.Success {
		t.Fatal("anonymous token accepted")
	}
}
