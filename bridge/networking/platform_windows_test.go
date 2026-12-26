//go:build windows

package networking

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestNativeDiscoveryPreservesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (Native{}).Discover(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context cancellation", err)
	}
}

func TestPlaceholderDNSRequiresAutomaticDNS(t *testing.T) {
	families := []Adapter{
		{Family: "IPv4", Mode: "AUTOMATIC"},
		{Family: "IPv6", Mode: "AUTOMATIC", Servers: []string{"fec0:0:0:ffff::1", "fec0:0:0:ffff::2", "fec0:0:0:ffff::3"}},
	}
	if !placeholderDNSOnly(families) {
		t.Fatal("observed local-only Wi-Fi Direct defaults should be accepted")
	}
	families[0].Mode = "STATIC"
	families[0].Servers = []string{"127.0.0.1", "1.1.1.3"}
	if placeholderDNSOnly(families) {
		t.Fatal("the previous Wi-Fi Direct interface had a competing DNS path")
	}
	families[0].Mode = "AUTOMATIC"
	if placeholderDNSOnly(families) {
		t.Fatal("automatic DNS with actual resolver addresses can still compete")
	}
}

func TestParseConfiguredServers(t *testing.T) {
	tests := []struct {
		name, value, family string
		want                []string
		ok                  bool
	}{
		{"ipv4 separators", "1.1.1.1, 8.8.8.8;9.9.9.9", "IPv4", []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}, true},
		{"ipv6 canonical", "2001:0db8::1", "IPv6", []string{"2001:db8::1"}, true},
		{"mixed family rejected", "1.1.1.1,2001:db8::1", "IPv4", nil, false},
		{"invalid rejected", "not-an-address", "IPv4", nil, false},
		{"empty rejected", " , ; ", "IPv4", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseConfiguredServers(tt.value, tt.family)
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v,%v want %v,%v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestAdapterFamilySupportFailsClosed(t *testing.T) {
	base := func(managed, hardware, registryOK, profile bool, ifType uint32, mode string, configured, effective []string) bool {
		return adapterFamilySupported(managed, hardware, ifType, registryOK, profile, mode, configured, effective)
	}
	if !base(false, true, true, false, windows.IF_TYPE_IEEE80211, "AUTOMATIC", nil, []string{"1.1.1.1"}) {
		t.Fatal("ordinary physical automatic adapter rejected")
	}
	if !base(false, true, true, false, windows.IF_TYPE_ETHERNET_CSMACD, "STATIC", []string{"1.1.1.1"}, []string{"1.1.1.1"}) {
		t.Fatal("matching physical static adapter rejected")
	}
	for name, supported := range map[string]bool{
		"managed":          base(true, true, true, false, windows.IF_TYPE_IEEE80211, "AUTOMATIC", nil, nil),
		"virtual":          base(false, false, true, false, windows.IF_TYPE_IEEE80211, "AUTOMATIC", nil, nil),
		"unsupported type": base(false, true, true, false, windows.IF_TYPE_TUNNEL, "AUTOMATIC", nil, nil),
		"registry missing": base(false, true, false, false, windows.IF_TYPE_IEEE80211, "AUTOMATIC", nil, nil),
		"profile override": base(false, true, true, true, windows.IF_TYPE_IEEE80211, "AUTOMATIC", nil, nil),
		"static mismatch":  base(false, true, true, false, windows.IF_TYPE_IEEE80211, "STATIC", []string{"1.1.1.1"}, []string{"8.8.8.8"}),
	} {
		if supported {
			t.Fatal(name, "did not fail closed")
		}
	}
}

// Read-only native qualification. Tests here never modify the runner's DNS.
func TestNativeAdapterDiscoveryReadOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	aa, e := (Native{}).Discover(ctx)
	if e != nil {
		t.Fatal(e)
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	loopback := make(map[uint32]bool)
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 {
			loopback[uint32(iface.Index)] = true
		}
	}
	for _, a := range aa {
		t.Logf("interface %d %s: supported=%t reason=%s", a.Index, a.Family, a.Supported, a.Reason)
		if loopback[a.Index] {
			t.Fatalf("software loopback was returned as a DNS attachment candidate: %d", a.Index)
		}
		if e = validateAdapter(a); e != nil {
			t.Fatal(a, e)
		}
	}
	t.Logf("DNS attachment compatible: %t", CompatibleAdapters(aa))
}

func TestFamilyEnabledFollowsWindowsFlags(t *testing.T) {
	if !familyEnabled(0x80, "IPv4") || familyEnabled(0x80, "IPv6") ||
		!familyEnabled(0x180, "IPv6") || familyEnabled(0x100, "IPv4") {
		t.Fatal("address family flags misread")
	}
}

func TestDisabledIPv6DoesNotJoinAttachment(t *testing.T) {
	aa := []Adapter{
		{ID: "wifi", Index: 11, Family: "IPv4", Mode: "AUTOMATIC", Active: true, Supported: true, Servers: []string{"192.0.2.1"}},
		{ID: "wifi", Index: 11, Family: "IPv6", Mode: "AUTOMATIC", Active: true, Supported: true, dnsInert: true},
	}
	originals, _, err := attachmentCandidates(aa)
	if err != nil || len(originals) != 1 || originals[0].Family != "IPv4" {
		t.Fatalf("disabled IPv6 was selected for a DNS write: %+v, %v", originals, err)
	}
}

func TestDNSSettled(t *testing.T) {
	loopback := Adapter{Mode: "STATIC", Servers: []string{"127.0.0.1"}}
	automatic := Adapter{Mode: "AUTOMATIC"}
	if !dnsSettled(loopback, loopback) || dnsSettled(Adapter{Mode: "STATIC"}, loopback) ||
		dnsSettled(loopback, automatic) || dnsSettled(Adapter{Mode: "AUTOMATIC", Servers: []string{"127.0.0.1"}}, automatic) ||
		!dnsSettled(Adapter{Mode: "AUTOMATIC", Servers: []string{"192.0.2.1"}}, automatic) {
		t.Fatal("DNS change was not recognized correctly")
	}
}

// Reads real settings through the same structure and GUID passing as the write.
func TestNativeDNSSettingsLayoutReadOnly(t *testing.T) {
	aa, err := (Native{}).Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, a := range aa {
		id, err := windows.GUIDFromString(a.ID)
		if err != nil {
			t.Fatal(err)
		}
		settings := interfaceDNSSettings{Version: 1, Flags: familyFlag(a.Family)}
		if err := callDNSSettings(getInterfaceDNSSettings, id, &settings); err != nil {
			t.Logf("%d %s: %v", a.Index, a.Family, err)
			continue
		}
		var got []string
		if settings.NameServer != nil {
			got, _ = parseConfiguredServers(windows.UTF16PtrToString(settings.NameServer), a.Family)
		}
		freeInterfaceDNSSettings.Call(uintptr(unsafe.Pointer(&settings)))
		mode, configured, _, ok := registryDNS(a.ID, a.Family)
		if ok && (mode == "STATIC") != (len(got) > 0) || len(configured) > 0 && !reflect.DeepEqual(got, configured) {
			t.Fatalf("%d %s: native %v, registry %s %v", a.Index, a.Family, got, mode, configured)
		}
		checked++
	}
	if len(aa) > 0 && checked == 0 {
		t.Fatal("no adapter's DNS settings could be read")
	}
	t.Logf("checked %d", checked)
	missing := interfaceDNSSettings{Version: 1}
	if callDNSSettings(getInterfaceDNSSettings, windows.GUID{Data1: 1}, &missing) == nil {
		t.Fatal("an unknown interface was accepted")
	}
}

func TestNativeUnelevatedMutationDenied(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("run separately under a standard or filtered administrator token")
	}
	if (Native{}).Privileged() {
		t.Fatal("unelevated identity privileged")
	}
	e := (Native{}).Apply(context.Background(), Adapter{})
	if e == nil || e.Error() != "PERMISSION_REQUIRED" {
		t.Fatal(e)
	}
}

func TestLocalOnlyVirtualAdapter(t *testing.T) {
	internal := &windows.IpAdapterAddresses{IfType: windows.IF_TYPE_ETHERNET_CSMACD}
	if !localOnlyVirtual(internal, false) {
		t.Fatal("an internal virtual switch should not prevent filtering")
	}
	if localOnlyVirtual(internal, true) {
		t.Fatal("a physical adapter was skipped")
	}
	internal.FirstGatewayAddress = &windows.IpAdapterGatewayAddress{}
	if localOnlyVirtual(internal, false) {
		t.Fatal("a virtual adapter that reaches the internet was skipped")
	}
}
