//go:build windows

package local

import (
	"aegis/transport/auth"
	"context"
	"fmt"
	winio "github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"net"
	"runtime"
	"sync"
	"unsafe"
)

// Data/read-control/synchronize only. Excludes FILE_CREATE_PIPE_INSTANCE (0x4).
const ClientAccess = uint32(0x00120083)

var impersonate = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

type pipeConn struct {
	net.Conn
	gate sync.Mutex
}

func (c *pipeConn) Close() error { c.gate.Lock(); defer c.gate.Unlock(); return c.Conn.Close() }

type pipeListener struct{ net.Listener }

func (l pipeListener) Accept() (net.Conn, error) {
	c, e := l.Listener.Accept()
	if e != nil {
		return nil, e
	}
	return &pipeConn{Conn: c}, nil
}
func PipeSDDL(owner string) string {
	return "O:" + owner + "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;" + owner + ")(A;;0x00120083;;;IU)"
}
func Listen(endpoint string) (net.Listener, error) {
	if endpoint != ServicePipe && endpoint != DevelopmentPipe {
		return nil, fmt.Errorf("unsupported local pipe name")
	}
	t := windows.GetCurrentProcessToken()
	u, e := t.GetTokenUser()
	if e != nil {
		return nil, e
	}
	l, e := winio.ListenPipe(endpoint, &winio.PipeConfig{SecurityDescriptor: PipeSDDL(u.User.Sid.String()), InputBufferSize: 4096, OutputBufferSize: 4096})
	if e != nil {
		return nil, e
	}
	return pipeListener{l}, nil
}
func Authenticate(ctx context.Context, c net.Conn) (p auth.Principal, err error) {
	if e := ctx.Err(); e != nil {
		return p, e
	}
	conn, ok := c.(*pipeConn)
	if !ok {
		return p, fmt.Errorf("untrusted pipe connection")
	}
	conn.gate.Lock()
	defer conn.gate.Unlock()
	runtime.LockOSThread()
	restoreOK := true
	defer func() {
		if restoreOK {
			runtime.UnlockOSThread()
		}
	}()
	handle, ok := conn.Conn.(interface{ Fd() uintptr })
	if !ok {
		return p, fmt.Errorf("pipe handle unavailable")
	}
	success, _, e := impersonate.Call(handle.Fd())
	if success == 0 {
		return p, e
	}
	defer func() {
		if e := windows.RevertToSelf(); e != nil {
			restoreOK = false
			p = auth.Principal{}
			err = auth.ErrFatal
		}
	}()
	var token windows.Token
	if e = windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &token); e != nil {
		return p, e
	}
	defer token.Close()
	u, e := token.GetTokenUser()
	if e != nil {
		return p, e
	}
	groups, e := token.GetTokenGroups()
	if e != nil {
		return p, e
	}
	p.Authenticated = true
	p.ID = u.User.Sid.String()
	p.Elevated = token.IsElevated()
	for _, g := range groups.AllGroups() {
		if g.Attributes&windows.SE_GROUP_ENABLED == 0 || g.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY != 0 {
			continue
		}
		switch g.Sid.String() {
		case "S-1-5-32-544":
			p.Administrator = true
		case "S-1-5-4":
			p.Interactive = true
		case "S-1-5-6":
			p.Service = true
		}
	}
	if p.ID == "S-1-5-18" || p.ID == "S-1-5-19" || p.ID == "S-1-5-20" {
		p.Service = true
	}
	return p, nil
}
func Dial(ctx context.Context, endpoint string, expectedPID uint32) (net.Conn, error) {
	if endpoint != ServicePipe && endpoint != DevelopmentPipe {
		return nil, fmt.Errorf("unsupported local pipe")
	}
	if endpoint == DevelopmentPipe && expectedPID == 0 {
		return nil, fmt.Errorf("development pipe requires trusted --server-pid")
	}
	c, e := winio.DialPipeAccessImpLevel(ctx, endpoint, ClientAccess, winio.PipeImpLevelIdentification)
	if e != nil {
		return nil, e
	}
	fd, ok := c.(interface{ Fd() uintptr })
	if !ok {
		c.Close()
		return nil, fmt.Errorf("pipe handle unavailable")
	}
	var pid uint32
	if e = windows.GetNamedPipeServerProcessId(windows.Handle(fd.Fd()), &pid); e != nil {
		c.Close()
		return nil, e
	}
	if endpoint == ServicePipe {
		expectedPID, e = ServicePID()
		if e != nil {
			c.Close()
			return nil, e
		}
	}
	if pid == 0 || pid != expectedPID {
		c.Close()
		return nil, fmt.Errorf("pipe server identity mismatch")
	}
	return c, nil
}

// Only query rights: standard users do not need service-management privileges.
func queryStatus() (*windows.SERVICE_STATUS_PROCESS, error) {
	mgr, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return nil, e
	}
	defer windows.CloseServiceHandle(mgr)
	name, _ := windows.UTF16PtrFromString(ServiceName)
	service, e := windows.OpenService(mgr, name, windows.SERVICE_QUERY_STATUS)
	if e != nil {
		return nil, e
	}
	defer windows.CloseServiceHandle(service)
	var status windows.SERVICE_STATUS_PROCESS
	var needed uint32
	e = windows.QueryServiceStatusEx(service, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&status)), uint32(unsafe.Sizeof(status)), &needed)
	if e != nil {
		return nil, e
	}
	return &status, nil
}

func ServicePID() (uint32, error) {
	s, e := queryStatus()
	if e != nil {
		return 0, e
	}
	if s.CurrentState != windows.SERVICE_RUNNING || s.ProcessId == 0 {
		return 0, fmt.Errorf("service is not running")
	}
	return s.ProcessId, nil
}
func ServiceStatus() (map[string]any, error) {
	s, e := queryStatus()
	if e != nil {
		if e == windows.ERROR_SERVICE_DOES_NOT_EXIST {
			return map[string]any{"installed": false, "service": "NOT_INSTALLED"}, nil
		}
		return nil, e
	}
	states := map[uint32]string{windows.SERVICE_STOPPED: "STOPPED", windows.SERVICE_START_PENDING: "START_PENDING", windows.SERVICE_RUNNING: "RUNNING", windows.SERVICE_STOP_PENDING: "STOP_PENDING"}
	return map[string]any{"installed": true, "service": states[s.CurrentState], "process_id": s.ProcessId, "win32_exit_code": s.Win32ExitCode, "service_specific_exit_code": s.ServiceSpecificExitCode}, nil
}
