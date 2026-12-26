//go:build !windows

package server_test

import (
	"aegis/core/policy"
	"aegis/internal/api"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/transport/auth"
	"aegis/transport/client"
	"aegis/transport/local"
	"aegis/transport/protocol"
	"aegis/transport/server"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	wire "github.com/miekg/dns"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

func fixtureNative(t testing.TB, native bool) (*server.Server, *app.Host, client.Client) {
	t.Helper()
	// t.TempDir is too long for a Unix socket path on macOS.
	dir, err := os.MkdirTemp("", "aegis")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "ipc", "control.sock")
	path := filepath.Join(dir, "config.json")
	freeListener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	listen := freeListener.Addr().String()
	freeListener.Close()
	c := config.Default()
	c.DNS.Listen = listen
	c.DNS.Upstream = "127.0.0.1:9"
	s := config.NewStore(path)
	if e = s.InitConfig(c); e != nil {
		t.Fatal(e)
	}
	h, e := app.NewManaged(path, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = h.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	var l net.Listener
	authenticate := local.Authenticate
	var dial client.DialFunc
	if native {
		l, e = local.Listen(socket)
		if e != nil {
			h.Stop(context.Background())
			if errors.Is(e, syscall.EPERM) || errors.Is(e, syscall.EACCES) {
				t.Skip("Native Unix sockets unavailable in this environment")
			}
			t.Fatal(e)
		}
	} else {
		mem := newMemoryListener()
		l = mem
		dial = mem.dial
		authenticate = func(context.Context, net.Conn) (auth.Principal, error) {
			return auth.Principal{Authenticated: true, ID: "simulated-admin", Interactive: true, Administrator: true, Elevated: true}, nil
		}
	}
	handler := api.New(h)
	handler.SetState("RUNNING")
	ipc := server.New(l, handler, authenticate)
	ipc.Start(context.Background())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if e := ipc.Stop(ctx); e != nil {
			t.Error(e)
		}
		h.Stop(ctx)
	})
	return ipc, h, client.Client{Endpoint: socket, DialForTest: dial}
}
func TestFramedIPCAndActualDNSPolicy(t *testing.T) {
	_, h, c := fixtureNative(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, e := c.Call(ctx, "system.getInfo", map[string]any{}); e != nil {
		t.Fatal(e)
	}
	_, e := c.Call(ctx, "rules.add", map[string]any{"domain": "ipc.example", "expected_version": 1})
	if e != nil {
		t.Fatal(e)
	}
	d, _ := h.Engine.Evaluate("sub.ipc.example")
	if d.Action != policy.Block {
		t.Fatal("parallel fake policy", d)
	}
	q := new(wire.Msg)
	q.SetQuestion("sub.ipc.example.", wire.TypeAAAA)
	dns, _, e := (&wire.Client{Timeout: time.Second}).Exchange(q, h.DNS.Address())
	if e != nil || dns.Rcode != wire.RcodeNameError {
		t.Fatal(dns, e)
	}
	if _, e = c.Call(ctx, "rules.list", map[string]any{}); e != nil {
		t.Fatal(e)
	}
}
func TestConcurrentClientsAndDisconnect(t *testing.T) {
	s, _, c := fixtureNative(t, false)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				_, e := c.Call(ctx, "system.getHealth", map[string]any{})
				cancel()
				if e != nil {
					t.Error(e)
					return
				}
			}
		}()
	}
	wg.Wait()
	idle, e := dialClient(c)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e = s.Stop(ctx); e != nil {
		t.Fatal(e)
	}
	idle.SetDeadline(time.Now().Add(time.Second))
	var b [1]byte
	if _, e = idle.Read(b[:]); e == nil {
		t.Fatal("idle client not closed")
	}
	idle.Close()
	if _, e = c.Call(ctx, "system.getHealth", map[string]any{}); e == nil {
		t.Fatal("disconnection hidden")
	}
}
func raw(t testing.TB, control client.Client, frame []byte) protocol.Response {
	t.Helper()
	c, e := dialClient(control)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	c.Write(frame)
	b, e := protocol.ReadFrame(c)
	if e != nil {
		t.Fatal(e)
	}
	var r protocol.Response
	if e = protocol.Decode(b, &r); e != nil {
		t.Fatal(e)
	}
	return r
}
func TestMalformedOversizedAndVersion(t *testing.T) {
	_, _, c := fixtureNative(t, false)
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], protocol.MaxFrame+1)
	r := raw(t, c, header[:])
	if r.Error == nil || r.Error.Code != "MESSAGE_TOO_LARGE" {
		t.Fatal(r)
	}
	for _, v := range []string{`{broken`, `{"protocol_version":2,"request_id":"a","operation":"system.getHealth","payload":{}}`, `{"protocol_version":1,"request_id":"a","operation":"unknown","payload":{}}`} {
		binary.BigEndian.PutUint32(header[:], uint32(len(v)))
		r = raw(t, c, append(header[:], v...))
		if r.Success || r.Error == nil {
			t.Fatal(r)
		}
	}
}
func TestDuplicateIDAndBoundedSessions(t *testing.T) {
	_, _, c := fixtureNative(t, false)
	conn, e := dialClient(c)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))
	q := protocol.Request{ProtocolVersion: 1, RequestID: "duplicate", Operation: "system.getHealth", Payload: json.RawMessage(`{}`)}
	for i := 0; i < 2; i++ {
		protocol.WriteFrame(conn, q)
		b, e := protocol.ReadFrame(conn)
		if e != nil {
			t.Fatal(e)
		}
		var r protocol.Response
		protocol.Decode(b, &r)
		if i == 0 && !r.Success || i == 1 && (r.Success || r.Error.Code != "DUPLICATE_REQUEST") {
			t.Fatal(r)
		}
	}
	clients := []net.Conn{}
	defer func() {
		for _, c := range clients {
			c.Close()
		}
	}()
	for i := 0; i < 25; i++ {
		v, e := dialClient(c)
		if e == nil {
			clients = append(clients, v)
		}
	}
	alive := 0
	for i, v := range clients {
		v.SetDeadline(time.Now().Add(200 * time.Millisecond))
		protocol.WriteFrame(v, protocol.Request{ProtocolVersion: 1, RequestID: fmt.Sprint(i), Operation: "system.getHealth", Payload: json.RawMessage(`{}`)})
		if _, e = protocol.ReadFrame(v); e == nil {
			alive++
		}
	}
	if alive > 16 {
		t.Fatal("unbounded clients", alive)
	}
}
func BenchmarkInProcessIPCRead(b *testing.B) {
	_, _, c := fixtureNative(b, false)
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if _, e := c.Call(ctx, "system.getHealth", map[string]any{}); e != nil {
			b.Fatal(e)
		}
	}
}

func dialClient(c client.Client) (net.Conn, error) {
	if c.DialForTest != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		return c.DialForTest(ctx, c.Endpoint, 0)
	}
	return net.Dial("unix", c.Endpoint)
}

type memoryListener struct {
	incoming chan net.Conn
	closed   chan struct{}
	once     sync.Once
}

func newMemoryListener() *memoryListener {
	return &memoryListener{incoming: make(chan net.Conn), closed: make(chan struct{})}
}
func (l *memoryListener) dial(ctx context.Context, _ string, _ uint32) (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.incoming <- server:
		return client, nil
	case <-ctx.Done():
		client.Close()
		server.Close()
		return nil, ctx.Err()
	case <-l.closed:
		client.Close()
		server.Close()
		return nil, net.ErrClosed
	}
}
func (l *memoryListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.incoming:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *memoryListener) Close() error   { l.once.Do(func() { close(l.closed) }); return nil }
func (l *memoryListener) Addr() net.Addr { return memoryAddr{} }

type memoryAddr struct{}

func (memoryAddr) Network() string { return "in-process-test" }
func (memoryAddr) String() string  { return "in-process-test" }
func TestNativeUnixSocketAuthentication(t *testing.T) {
	_, _, c := fixtureNative(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, e := c.Call(ctx, "system.getHealth", map[string]any{}); e != nil {
		t.Fatal(e)
	}
	r, e := c.Call(ctx, "rules.add", map[string]any{"expected_version": 1, "domain": "native.example"})
	if os.Geteuid() != 0 {
		if e == nil || r.Error.Code != "PERMISSION_REQUIRED" {
			t.Fatal("native nonroot mutation authorized")
		}
	} else if e != nil {
		t.Fatal(e)
	}
}
func TestRapidReconnectBackpressure(t *testing.T) {
	_, _, c := fixtureNative(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i := 0; i < 500; i++ {
		if _, e := c.Call(ctx, "system.getHealth", map[string]any{}); e != nil {
			t.Fatalf("reconnect %d: %v", i, e)
		}
	}
}

func TestFramedSafeSearchMutationAndUnavailableTargets(t *testing.T) {
	_, h, c := fixtureNative(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := c.Call(ctx, "safesearch.configure", map[string]any{"expected_version": 1, "enabled": true, "providers": []string{"google", "bing"}}); err != nil {
		t.Fatal(err)
	}
	d, err := h.Engine.Evaluate("www.bing.com")
	if err != nil || d.Action != policy.Redirect {
		t.Fatal(d, err)
	}
	r, err := c.Call(ctx, "safesearch.verify", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(r.Result)
	var report app.SafeSearchReport
	if err = json.Unmarshal(b, &report); err != nil {
		t.Fatal(err)
	}
	if report.DNSMappingVerified || report.SystemWideEnforced || report.BrowserVerified || report.EnforcementState != "DEGRADED" {
		t.Fatal(report)
	}
	if _, err := c.Call(ctx, "safesearch.getStatus", map[string]any{}); err != nil {
		t.Fatal(err)
	}
}
