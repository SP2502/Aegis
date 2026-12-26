//go:build windows

package networking

import (
	"context"
	"errors"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	localRulesPath  = `SYSTEM\CurrentControlSet\Services\Dnscache\Parameters\DnsPolicyConfig`
	policyRulesPath = `SOFTWARE\Policies\Microsoft\Windows NT\DNSClient\DnsPolicyConfig`
	rulesValue      = "GenericDNSServers"
)

// Only Proton VPN's rule has been reviewed. Its published source writes this
// comment and name, and removes the rule by them.
func recognizedVPN(comment, displayName string) bool {
	return comment == "Force all DNS requests via Proton VPN" || displayName == "Proton VPN"
}

func missing(err error) bool { return errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) }

const ownRuleComment = "Aegis filtering behind a VPN"

type dnsRule struct {
	id, servers string
	own         bool
}

// readVPNRule returns the single catch-all rule of Aegis or a recognized VPN.
// foreign reports any other rule: that is somebody else's policy, which Aegis
// must not work around.
func readVPNRule(root registry.Key, path string) (found *dnsRule, foreign bool, err error) {
	parent, err := registry.OpenKey(root, path, registry.READ)
	if missing(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer parent.Close()
	names, _ := parent.ReadSubKeyNames(2) // An end-of-list error means fewer.
	if len(names) == 0 {
		return nil, false, nil
	}
	if len(names) != 1 || !ruleIDPattern.MatchString(names[0]) {
		return nil, true, nil
	}
	rule, err := registry.OpenKey(parent, names[0], registry.QUERY_VALUE)
	if missing(err) {
		return nil, false, nil // The VPN disconnected in between.
	}
	if err != nil {
		return nil, false, err
	}
	defer rule.Close()
	comment, _, _ := rule.GetStringValue("Comment")
	display, _, _ := rule.GetStringValue("DisplayName")
	domains, _, _ := rule.GetStringsValue("Name")
	options, _, _ := rule.GetIntegerValue("ConfigOptions")
	servers, _, err := rule.GetStringValue(rulesValue)
	if comment == ownRuleComment {
		return &dnsRule{names[0], servers, true}, false, nil // Even if incomplete.
	}
	if err != nil || !recognizedVPN(comment, display) || !slices.Equal(domains, []string{"."}) || options != 8 {
		return nil, true, nil
	}
	return &dnsRule{names[0], servers, false}, false, nil
}

func addRule(root registry.Key, path, ruleID, servers string) error {
	if !ruleIDPattern.MatchString(ruleID) {
		return failure("NETWORK_CONFLICT")
	}
	key, existed, err := registry.CreateKey(root, path+`\`+ruleID, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if existed {
		return failure("NETWORK_CONFLICT")
	}
	// The comment goes first, so that an interrupted write is still ours.
	return errors.Join(
		key.SetStringValue("Comment", ownRuleComment),
		key.SetStringValue("DisplayName", "Aegis"),
		key.SetStringValue("IPSECCARestriction", ""),
		key.SetStringsValue("Name", []string{"."}),
		key.SetStringValue(rulesValue, servers),
		key.SetDWordValue("ConfigOptions", 8),
		key.SetDWordValue("Version", 2),
	)
}

func deleteOwnRule(root registry.Key, path, ruleID string) error {
	if !ruleIDPattern.MatchString(ruleID) {
		return failure("NETWORK_CONFLICT")
	}
	key, err := registry.OpenKey(root, path+`\`+ruleID, registry.QUERY_VALUE)
	if missing(err) {
		return nil
	}
	if err != nil {
		return err
	}
	comment, _, err := key.GetStringValue("Comment")
	key.Close()
	if err != nil && !missing(err) {
		return err
	}
	if err == nil && comment != ownRuleComment {
		return nil // Someone took it over; it is no longer ours.
	}
	if err = registry.DeleteKey(root, path+`\`+ruleID); missing(err) {
		return nil
	}
	return err
}

func (n Native) AddTunnelRule(_ context.Context, ruleID, servers string) error {
	if !n.Privileged() {
		return failure("PERMISSION_REQUIRED")
	}
	err := addRule(registry.LOCAL_MACHINE, localRulesPath, ruleID, servers)
	n.RefreshDNS()
	return err
}

func (n Native) DeleteTunnelRule(_ context.Context, ruleID string) error {
	if !n.Privileged() {
		return failure("PERMISSION_REQUIRED")
	}
	err := deleteOwnRule(registry.LOCAL_MACHINE, localRulesPath, ruleID)
	n.RefreshDNS()
	return err
}

// carriesInternet reports whether ordinary traffic leaves through the interface.
// Two addresses cover VPNs that split the default route into halves.
func carriesInternet(index uint32) bool {
	for _, address := range [][4]byte{{1, 0, 0, 1}, {198, 41, 0, 4}} {
		var best uint32
		if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: address}, &best) != nil || best != index {
			return false
		}
	}
	return true
}

func (Native) FindTunnel(ctx context.Context) (*Tunnel, error) {
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, policyRulesPath, registry.READ); err == nil {
		info, e := key.Stat()
		key.Close()
		if e != nil || info.SubKeyCount > 0 {
			return nil, nil // Group Policy decides here.
		}
	}
	rule, foreign, err := readVPNRule(registry.LOCAL_MACHINE, localRulesPath)
	if err != nil || foreign {
		return nil, err
	}
	out := &Tunnel{}
	var servers []netip.Addr
	if rule != nil {
		out.RuleID, out.Servers, out.Own = rule.id, rule.servers, rule.own
		if !rule.own {
			var ok bool
			if servers, ok = parseRuleServers(rule.servers); !ok {
				return nil, nil
			}
		}
	}
	general := rule == nil || rule.own
	if general && organizationManaged() {
		return nil, nil
	}
	hardware, err := hardwareInterfaces()
	if err != nil {
		return nil, err
	}
	first, buffer, err := adapterAddresses()
	if err != nil {
		return nil, err
	}
	defer runtime.KeepAlive(buffer)
	for current := first; current != nil; current = current.Next {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if current.OperStatus != windows.IfOperStatusUp || hardware[current.IfIndex] || current.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		own := dnsServers(current, true)
		if general && (len(own) == 0 || !carriesInternet(current.IfIndex)) {
			continue
		}
		for address := current.FirstUnicastAddress; address != nil; address = address.Next {
			ip := address.Address.IP().To4()
			if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
				continue
			}
			// Proton's tunnel uses the rule's server, or already is it.
			if !general && !slices.ContainsFunc(servers, func(server netip.Addr) bool {
				return server.String() == ip.String() || slices.Contains(own, server.String())
			}) {
				continue
			}
			if out.Local != "" && out.Local != ip.String() {
				return nil, nil // Two candidates: do not guess.
			}
			out.Local = ip.String()
			if general {
				out.DNS = strings.Join(own, ";")
			}
		}
	}
	if out.Local == "" && general {
		if rule != nil {
			return out, nil // Our rule, but the VPN is gone.
		}
		return nil, nil
	}
	return out, nil
}

func swapRuleServers(root registry.Key, path, ruleID, from, to string) (bool, error) {
	if !ruleIDPattern.MatchString(ruleID) {
		return false, failure("NETWORK_CONFLICT")
	}
	key, err := registry.OpenKey(root, path+`\`+ruleID, registry.QUERY_VALUE|registry.SET_VALUE)
	if missing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	current, _, err := key.GetStringValue(rulesValue)
	if missing(err) || err == nil && current != from {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = key.SetStringValue(rulesValue, to); err != nil {
		if errors.Is(err, windows.ERROR_KEY_DELETED) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (n Native) SwapTunnelServers(_ context.Context, ruleID, from, to string) (bool, error) {
	if !n.Privileged() {
		return false, failure("PERMISSION_REQUIRED")
	}
	changed, err := swapRuleServers(registry.LOCAL_MACHINE, localRulesPath, ruleID, from, to)
	if changed {
		n.RefreshDNS()
	}
	return changed, err
}

// RefreshDNS asks the DNS Client service to reread its rules and forget cached
// answers. Failures are harmless: the path is proven separately.
func (Native) RefreshDNS() {
	if manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT); err == nil {
		name, _ := windows.UTF16PtrFromString("Dnscache")
		if service, err := windows.OpenService(manager, name, windows.SERVICE_PAUSE_CONTINUE); err == nil {
			var status windows.SERVICE_STATUS
			windows.ControlService(service, windows.SERVICE_CONTROL_PARAMCHANGE, &status)
			windows.CloseServiceHandle(service)
		}
		windows.CloseServiceHandle(manager)
	}
	if flushResolverCache.Find() == nil {
		flushResolverCache.Call()
	}
}
