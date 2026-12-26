//go:build windows

package networking

import (
	"context"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// systemTXT asks the Windows DNS client itself, as an ordinary program would:
// adapter servers and name resolution rules apply, the hosts file does not. It
// needs no PowerShell, which can take longer to start than the whole deadline
// on a busy PC.
func systemTXT(ctx context.Context, name string) ([]string, error) {
	const noHostsFile, wireOnly = 0x40, 0x100
	type result struct {
		texts []string
		err   error
	}
	done := make(chan result, 1)
	go func() {
		var records *windows.DNSRecord
		err := windows.DnsQuery(name, windows.DNS_TYPE_TEXT, noHostsFile|wireOnly, nil, &records, nil)
		if records != nil {
			defer windows.DnsRecordListFree(records, 1)
		}
		var texts []string
		for r := records; err == nil && r != nil; r = r.Next {
			if r.Type != windows.DNS_TYPE_TEXT || r.Name == nil || !strings.EqualFold(strings.TrimSuffix(windows.UTF16PtrToString(r.Name), "."), strings.TrimSuffix(name, ".")) {
				continue
			}
			data := (*windows.DNSTXTData)(unsafe.Pointer(&r.Data[0]))
			if data.StringCount == 0 || data.StringCount > 16 {
				continue
			}
			var text strings.Builder
			for _, part := range unsafe.Slice(&data.StringArray[0], int(data.StringCount)) {
				text.WriteString(windows.UTF16PtrToString(part))
			}
			texts = append(texts, text.String())
		}
		done <- result{texts, err}
	}()
	select {
	case r := <-done:
		return r.texts, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func systemPathAnswers(ctx context.Context, name, value string) bool {
	run, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	texts, err := systemTXT(run, name)
	return err == nil && len(texts) == 1 && texts[0] == value
}
