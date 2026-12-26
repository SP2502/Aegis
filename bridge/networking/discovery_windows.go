//go:build windows

package networking

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const hardwareInterfaceFlag = 1 << 0

var errNativeDiscoveryBounds = errors.New("native adapter discovery exceeded bounds")

// windowsManaged also counts any name resolution rule, including a VPN's.
func windowsManaged() bool { return organizationManaged() || nameRulesPresent() }

func organizationManaged() bool {
	var name *uint16
	var status uint32
	if err := windows.NetGetJoinInformation(nil, &name, &status); err != nil {
		return true
	}
	if name != nil {
		defer windows.NetApiBufferFree((*byte)(unsafe.Pointer(name)))
	}
	if status == windows.NetSetupDomainName {
		return true
	}

	const dnsPolicyPath = `SOFTWARE\Policies\Microsoft\Windows NT\DNSClient`
	for _, path := range []string{
		dnsPolicyPath,
		`SYSTEM\CurrentControlSet\Control\CloudDomainJoin\JoinInfo`,
		`SOFTWARE\Microsoft\PolicyManager\current\device\ADMX_DnsClient`,
	} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ)
		if err == nil {
			if path == dnsPolicyPath {
				// An empty policy container does not configure DNS.
				info, statErr := key.Stat()
				key.Close()
				if statErr != nil || info.ValueCount > 0 || info.SubKeyCount > 0 {
					return true
				}
				continue
			}
			key.Close()
			return true
		}
		if !errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
			return true
		}
	}
	return false
}

func nameRulesPresent() bool {
	for _, path := range []string{
		`SOFTWARE\Policies\Microsoft\Windows NT\DNSClient\DnsPolicyConfig`,
		`SYSTEM\CurrentControlSet\Services\Dnscache\Parameters\DnsPolicyConfig`,
	} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.READ)
		if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
			continue
		}
		if err != nil {
			return true
		}
		info, statErr := key.Stat()
		key.Close()
		if statErr != nil || info.SubKeyCount > 0 {
			return true
		}
	}
	return false
}

func hardwareInterfaces() (map[uint32]bool, error) {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfEntryNormalWithoutStatistics, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	if table == nil || table.NumEntries > 4096 {
		return nil, errNativeDiscoveryBounds
	}
	if table.NumEntries == 0 {
		return map[uint32]bool{}, nil
	}
	rows := unsafe.Slice(&table.Table[0], int(table.NumEntries))
	hardware := make(map[uint32]bool, len(rows))
	for _, row := range rows {
		hardware[row.InterfaceIndex] = row.InterfaceAndOperStatusFlags&hardwareInterfaceFlag != 0
	}
	return hardware, nil
}

func adapterAddresses() (*windows.IpAdapterAddresses, []byte, error) {
	flags := uint32(windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_INCLUDE_GATEWAYS)
	var size uint32
	for attempt := 0; attempt < 3; attempt++ {
		if size == 0 {
			err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, nil, &size)
			if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
				return nil, nil, err
			}
		}
		if size < uint32(unsafe.Sizeof(windows.IpAdapterAddresses{})) || size > 4<<20 {
			return nil, nil, errNativeDiscoveryBounds
		}
		buffer := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		return first, buffer, nil
	}
	return nil, nil, errNativeDiscoveryBounds
}

func registryDNS(id, family string) (mode string, configured []string, profile bool, ok bool) {
	prefix := "Tcpip"
	if family == "IPv6" {
		prefix = "Tcpip6"
	}
	path := `SYSTEM\CurrentControlSet\Services\` + prefix + `\Parameters\Interfaces\` + id
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return "AUTOMATIC", nil, false, false
	}
	defer key.Close()
	static, _, staticErr := key.GetStringValue("NameServer")
	profileValue, _, profileErr := key.GetStringValue("ProfileNameServer")
	if (staticErr != nil && !errors.Is(staticErr, syscall.ERROR_FILE_NOT_FOUND)) ||
		(profileErr != nil && !errors.Is(profileErr, syscall.ERROR_FILE_NOT_FOUND)) {
		return "AUTOMATIC", nil, false, false
	}
	if strings.TrimSpace(static) == "" {
		return "AUTOMATIC", nil, strings.TrimSpace(profileValue) != "", true
	}
	configured, ok = parseConfiguredServers(static, family)
	return "STATIC", configured, strings.TrimSpace(profileValue) != "", ok
}

func parseConfiguredServers(value, family string) ([]string, bool) {
	configured := []string{}
	for _, server := range strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	}) {
		address, err := netip.ParseAddr(server)
		if err != nil || address.Is4() != (family == "IPv4") {
			return nil, false
		}
		configured = append(configured, address.String())
	}
	if len(configured) == 0 {
		return nil, false
	}
	return configured, true
}

func adapterFamilySupported(managed, hardware bool, ifType uint32, registryOK, profile bool, mode string, configured, effective []string) bool {
	if managed || !hardware || (ifType != windows.IF_TYPE_ETHERNET_CSMACD && ifType != windows.IF_TYPE_IEEE80211) || !registryOK || profile {
		return false
	}
	return mode != "STATIC" || slices.Equal(configured, effective)
}

func familyEnabled(flags uint32, family string) bool {
	const ipv4Enabled, ipv6Enabled = 0x80, 0x100 // IP_ADAPTER_IPV4_ENABLED, IP_ADAPTER_IPV6_ENABLED
	if family == "IPv6" {
		return flags&ipv6Enabled != 0
	}
	return flags&ipv4Enabled != 0
}

func dnsServers(adapter *windows.IpAdapterAddresses, ipv4 bool) []string {
	servers := make([]string, 0, 2)
	for current := adapter.FirstDnsServerAddress; current != nil; current = current.Next {
		ip := current.Address.IP()
		if ip == nil || (ip.To4() != nil) != ipv4 {
			continue
		}
		if ipv4 {
			ip = ip.To4()
		}
		servers = append(servers, net.IP(ip).String())
	}
	return servers
}

func localWiFiDirect(adapter *windows.IpAdapterAddresses, hardware bool) bool {
	if hardware || adapter.FirstGatewayAddress != nil ||
		!strings.HasPrefix(windows.UTF16PtrToString(adapter.Description), "Microsoft Wi-Fi Direct Virtual Adapter") {
		return false
	}
	for address := adapter.FirstUnicastAddress; address != nil; address = address.Next {
		ip := address.Address.IP()
		if !ip.IsLinkLocalUnicast() {
			return false
		}
	}
	return true
}

// localOnlyVirtual is an internal switch, such as the ones Hyper-V, WSL and
// Docker create: it has no way out of this PC.
func localOnlyVirtual(adapter *windows.IpAdapterAddresses, hardware bool) bool {
	return !hardware && adapter.FirstGatewayAddress == nil && adapter.IfType == windows.IF_TYPE_ETHERNET_CSMACD
}

// placeholderDNSOnly: Windows lists fec0 addresses where no DNS server is set.
func placeholderDNSOnly(families []Adapter) bool {
	for _, family := range families {
		if family.Mode != "AUTOMATIC" {
			return false
		}
		for _, server := range family.Servers {
			switch server {
			case "fec0:0:0:ffff::1", "fec0:0:0:ffff::2", "fec0:0:0:ffff::3":
				if family.Family == "IPv6" {
					continue
				}
			}
			return false
		}
	}
	return true
}

func discoverWindows(ctx context.Context) ([]Adapter, error) {
	hardware, err := hardwareInterfaces()
	if err != nil {
		return nil, err
	}
	first, buffer, err := adapterAddresses()
	if err != nil {
		return nil, err
	}
	_ = buffer // Keep the API-owned linked list alive through traversal.
	managed := windowsManaged()
	adapters := make([]Adapter, 0, 8)
	for current := first; current != nil; current = current.Next {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// A disconnected physical adapter keeps its DNS settings. It takes no
		// part in filtering, but must stay visible so they can be restored.
		up := current.OperStatus == windows.IfOperStatusUp
		if current.IfIndex == 0 || current.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK ||
			!up && !hardware[current.IfIndex] {
			continue
		}
		id := windows.BytePtrToString(current.AdapterName)
		start := len(adapters)
		noDNSOverride := true
		for _, family := range []string{"IPv4", "IPv6"} {
			servers := dnsServers(current, family == "IPv4")
			mode, configured, profile, registryOK := registryDNS(id, family)
			if !up {
				servers = configured // Windows reports no servers in use while down.
				if servers == nil {
					servers = []string{}
				}
			}
			noDNSOverride = noDNSOverride && registryOK && !profile
			supported := adapterFamilySupported(managed, hardware[current.IfIndex], current.IfType, registryOK, profile, mode, configured, servers)
			reason := ""
			if !supported {
				reason = "MANAGED_VIRTUAL_OR_UNVERIFIED_DNS_SOURCE"
			}
			adapters = append(adapters, Adapter{
				ID: id, Index: current.IfIndex, Family: family, Servers: servers,
				Mode: mode, Active: up, Supported: supported, Reason: reason,
				modeUnknown: !registryOK, profileDNS: profile,
				claimable: !managed && registryOK && (profile || mode != "STATIC" || slices.Equal(configured, servers)),
			})
		}
		families := adapters[start:]
		for i := range families {
			// Windows keeps DNS settings for a disabled family but never uses
			// them, so they could not be verified after a write.
			if !familyEnabled(current.Flags, families[i].Family) && len(families[i].Servers) == 0 {
				families[i].dnsInert = true
				families[i].Reason = "FAMILY_DISABLED"
			}
		}
		if !managed && noDNSOverride && placeholderDNSOnly(families) {
			reason := ""
			if localWiFiDirect(current, hardware[current.IfIndex]) {
				reason = "WIFI_DIRECT_LOCAL_ONLY"
			} else if localOnlyVirtual(current, hardware[current.IfIndex]) {
				reason = "VIRTUAL_LOCAL_ONLY"
			}
			for i := range families {
				if reason != "" {
					families[i].dnsInert = true
					families[i].Reason = reason
				}
			}
		}
	}
	runtime.KeepAlive(buffer)
	return adapters, nil
}
