package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const DefaultEasyTierDHCPSubnet = "10.126.126.0/24"

// VirtualSubnet returns the IPv4 prefix an instance will attach to its local TUN interface.
// Returns (prefix, true) when a deterministic subnet is known, or (zero, false) for no_tun.
func VirtualSubnet(cfg *EasyTierConfig) (netip.Prefix, bool) {
	if cfg == nil || (cfg.Flags.NoTun != nil && *cfg.Flags.NoTun) {
		return netip.Prefix{}, false
	}
	if strings.TrimSpace(cfg.IPv4) != "" {
		raw := strings.TrimSpace(cfg.IPv4)
		if !strings.Contains(raw, "/") {
			raw += "/24"
		}
		if p, err := netip.ParsePrefix(raw); err == nil && p.Addr().Is4() {
			return p.Masked(), true
		}
	}
	switch v := cfg.DHCP.(type) {
	case string:
		if p, err := netip.ParsePrefix(strings.TrimSpace(v)); err == nil && p.Addr().Is4() {
			return p.Masked(), true
		}
	case bool:
		if v {
			return netip.MustParsePrefix(DefaultEasyTierDHCPSubnet), true
		}
	}
	return netip.Prefix{}, false
}

// AllocateServerDHCPSubnet returns "" (meaning use default dhcp=true -> 10.126.126.0/24)
// if no other local instance occupies 10.126.126.0/24; otherwise returns the first free
// 10.126.<x>.0/24 subnet (e.g. 10.126.127.0/24) to avoid Linux kernel TUN route collisions.
func (s *Store) AllocateServerDHCPSubnet(instanceName string) string {
	used := s.usedSubnets(instanceName)
	defaultPrefix := netip.MustParsePrefix(DefaultEasyTierDHCPSubnet)
	if !prefixOverlapsAny(defaultPrefix, used) {
		return ""
	}
	for third := 127; third <= 254; third++ {
		cand := netip.MustParsePrefix(fmt.Sprintf("10.126.%d.0/24", third))
		if !prefixOverlapsAny(cand, used) {
			return cand.String()
		}
	}
	for second := 127; second <= 200; second++ {
		for third := 0; third <= 254; third++ {
			cand := netip.MustParsePrefix(fmt.Sprintf("10.%d.%d.0/24", second, third))
			if !prefixOverlapsAny(cand, used) {
				return cand.String()
			}
		}
	}
	return ""
}

// AllocateServerListenPort suggests a free listen port starting at DefaultListenPort (11010).
func (s *Store) AllocateServerListenPort(instanceName string) int {
	usedPorts := make(map[int]bool)
	records, _ := s.List()
	for _, r := range records {
		if r.Meta.Name == instanceName {
			continue
		}
		if r.Meta.ListenPort > 0 {
			usedPorts[r.Meta.ListenPort] = true
		}
		for _, uri := range r.Config.Listeners {
			if _, port, ok := parseURISchemePort(uri); ok {
				usedPorts[port] = true
			}
		}
	}
	for p := DefaultListenPort; p < DefaultListenPort+1000; p++ {
		if !usedPorts[p] {
			return p
		}
	}
	return DefaultListenPort
}

// CheckHostConflicts validates that cfg does not collide with another local instance on
// listening ports, WireGuard UDP port, SOCKS5/port-forward bind ports, or local TUN subnets.
func (s *Store) CheckHostConflicts(cfg *EasyTierConfig, meta *InstanceMeta) error {
	records, err := s.List()
	if err != nil {
		return nil
	}

	mySub, hasMySub := VirtualSubnet(cfg)
	// A client using default dhcp=true inherits the remote server's advertised subnet,
	// so only treat its subnet as fixed when it is a server, static IP, or explicit DHCP CIDR.
	isDynamicClientDHCP := meta != nil && meta.Role == RoleClient && cfg.IPv4 == "" && isBoolTrue(cfg.DHCP)

	for _, other := range records {
		if other.Meta.Name == cfg.InstanceName {
			continue
		}
		if err := checkEndpointConflicts(cfg, other); err != nil {
			return err
		}
		if hasMySub && !isDynamicClientDHCP {
			otherDynamicClient := other.Meta.Role == RoleClient && other.Config.IPv4 == "" && isBoolTrue(other.Config.DHCP)
			if !otherDynamicClient {
				if otherSub, ok := VirtualSubnet(other.Config); ok && mySub.Overlaps(otherSub) {
					return fmt.Errorf(
						"虚拟网段 %s 与本机已有实例 %q (%s) 冲突，请更换网段、改为仅中继或删除不再使用的实例",
						mySub.String(), other.Meta.Name, otherSub.String(),
					)
				}
			}
		}
	}
	return nil
}

func checkEndpointConflicts(cfg *EasyTierConfig, other *InstanceRecord) error {
	otherListeners := make(map[string]bool)
	for _, l := range other.Config.Listeners {
		if key, ok := listenerKey(l); ok {
			otherListeners[key] = true
		}
	}
	for _, l := range cfg.Listeners {
		if key, ok := listenerKey(l); ok && otherListeners[key] {
			return fmt.Errorf("监听地址 %s 与本机已有实例 %q 冲突，请更换监听端口", l, other.Meta.Name)
		}
	}

	if cfg.VpnPortalConfig != nil && other.Config.VpnPortalConfig != nil {
		if samePort(cfg.VpnPortalConfig.WireguardListen, other.Config.VpnPortalConfig.WireguardListen) {
			return fmt.Errorf("WireGuard 监听端口 %s 与本机已有实例 %q 冲突", cfg.VpnPortalConfig.WireguardListen, other.Meta.Name)
		}
	}

	if cfg.Socks5Proxy != "" && other.Config.Socks5Proxy != "" {
		if sameURIPort(cfg.Socks5Proxy, other.Config.Socks5Proxy) {
			return fmt.Errorf("SOCKS5 监听地址 %s 与本机已有实例 %q 冲突", cfg.Socks5Proxy, other.Meta.Name)
		}
	}

	otherPFs := make(map[string]bool)
	for _, pf := range other.Config.PortForwards {
		otherPFs[strings.ToLower(pf.Proto)+":"+pf.BindAddr] = true
	}
	for _, pf := range cfg.PortForwards {
		key := strings.ToLower(pf.Proto) + ":" + pf.BindAddr
		if otherPFs[key] {
			return fmt.Errorf("端口转发监听 %s 与本机已有实例 %q 冲突", key, other.Meta.Name)
		}
	}
	return nil
}

func (s *Store) usedSubnets(excludeInstance string) []netip.Prefix {
	records, _ := s.List()
	var used []netip.Prefix
	for _, r := range records {
		if r.Meta.Name == excludeInstance {
			continue
		}
		if sub, ok := VirtualSubnet(r.Config); ok {
			used = append(used, sub)
		}
	}
	return used
}

func prefixOverlapsAny(cand netip.Prefix, list []netip.Prefix) bool {
	for _, p := range list {
		if cand.Overlaps(p) {
			return true
		}
	}
	return false
}

func isBoolTrue(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

func parseURISchemePort(raw string) (string, int, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", 0, false
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		return "", 0, false
	}
	p, err := strconv.Atoi(portStr)
	if err != nil {
		return "", 0, false
	}
	return strings.ToLower(u.Scheme), p, true
}

func listenerKey(raw string) (string, bool) {
	scheme, port, ok := parseURISchemePort(raw)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%s:%d", scheme, port), true
}

func samePort(a, b string) bool {
	_, pa, errA := net.SplitHostPort(strings.TrimSpace(a))
	_, pb, errB := net.SplitHostPort(strings.TrimSpace(b))
	return errA == nil && errB == nil && pa == pb
}

func sameURIPort(a, b string) bool {
	_, pa, okA := parseURISchemePort(a)
	_, pb, okB := parseURISchemePort(b)
	return okA && okB && pa == pb
}
