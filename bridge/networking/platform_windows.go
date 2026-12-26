//go:build windows

package networking

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"time"
	"unicode/utf16"
)

type Native struct{}

func (Native) Privileged() bool {
	token := windows.GetCurrentProcessToken()
	if !token.IsElevated() {
		return false
	}
	groups, e := token.GetTokenGroups()
	if e != nil {
		return false
	}
	for _, g := range groups.AllGroups() {
		if g.Sid.String() == "S-1-5-32-544" && g.Attributes&windows.SE_GROUP_ENABLED != 0 && g.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY == 0 {
			return true
		}
	}
	return false
}

// Constant scripts, a fixed System32 executable, JSON stdin and bounded output.
// No client string is evaluated as PowerShell or interpolated into script text.
const applyScript = `$ErrorActionPreference='Stop';$ProgressPreference='SilentlyContinue'
$p=[Console]::In.ReadToEnd() | ConvertFrom-Json
$a=@([Net.NetworkInformation.NetworkInterface]::GetAllNetworkInterfaces() | Where-Object { $_.Id -eq $p.id })
if($a.Count -ne 1){throw 'Adapter unavailable'}
$d=Get-DnsClientServerAddress -InterfaceIndex ([uint32]$p.index) -AddressFamily ([string]$p.family)
if(@($d).Count -ne 1 -or $d.InterfaceAlias -ne $a[0].Name){throw 'Adapter identity changed'}
if($p.mode -eq 'AUTOMATIC'){$d | Set-DnsClientServerAddress -ResetServerAddresses -Confirm:$false}
elseif($p.mode -eq 'STATIC'){$d | Set-DnsClientServerAddress -ServerAddresses ([string[]]$p.servers) -Confirm:$false}
else {throw 'Unsupported mode'}
Clear-DnsClientCache`

// capBuffer kills excessive diagnostic capture rather than returning private OS errors.
type capBuffer struct{ bytes.Buffer }

func (b *capBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 1<<20 {
		return 0, fmt.Errorf("output size exceeded")
	}
	return b.Buffer.Write(p)
}
func runNative(ctx context.Context, script string, payload []byte) ([]byte, error) {
	sys, e := windows.GetSystemDirectory()
	if e != nil {
		return nil, e
	}
	chars := utf16.Encode([]rune(script))
	raw := make([]byte, len(chars)*2)
	for i, c := range chars {
		binary.LittleEndian.PutUint16(raw[i*2:], c)
	}
	run, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(run, filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))
	cmd.Stdin = bytes.NewReader(payload)
	var output, errs capBuffer
	cmd.Stdout = &output
	cmd.Stderr = &errs
	if e = cmd.Run(); e != nil {
		if run.Err() != nil {
			return nil, run.Err()
		}
		return nil, failure("NETWORK_OPERATION_FAILED")
	}
	return output.Bytes(), nil
}
func (Native) Discover(ctx context.Context) ([]Adapter, error) {
	aa, e := discoverWindows(ctx)
	if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
		return nil, e
	}
	if e != nil || len(aa) > 64 {
		return nil, failure("NETWORK_CONFLICT")
	}
	for _, a := range aa {
		if e = validateAdapter(a); e != nil {
			return nil, e
		}
	}
	return aa, nil
}
func (n Native) Apply(ctx context.Context, a Adapter) error {
	if !n.Privileged() {
		return failure("PERMISSION_REQUIRED")
	}
	if e := validateAdapter(a); e != nil {
		return e
	}
	if applyDirect(ctx, a) == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	b, _ := json.Marshal(a)
	_, e := runNative(ctx, applyScript, b)
	return e
}

// Verify the default Windows DNS client path with a per-listener TXT challenge.
// No explicit -Server is supplied, and cached answers cannot survive nonce changes.
func (Native) VerifySystem(ctx context.Context, name, value string) error {
	if !validPathProbe(name, value) {
		return failure("ENFORCEMENT_FAILED")
	}
	// A just-written setting can take a moment to reach the DNS client.
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
			if flushResolverCache.Find() == nil {
				flushResolverCache.Call()
			}
		}
		if systemPathAnswers(ctx, name, value) {
			return nil
		}
	}
	return failure("SYSTEM_DNS_UNVERIFIED")
}
