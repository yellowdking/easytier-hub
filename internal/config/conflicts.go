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

type boundPort struct {
	proto string // "tcp" or "udp"
	port  int
	label string
}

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
		for _, bp := range collectBoundPorts(r.Config) {
			usedPorts[bp.port] = true
		}
	}
	for p := DefaultListenPort; p < DefaultListenPort+1000; p++ {
		if !usedPorts[p] {
			return p
		}
	}
	return DefaultListenPort
}

// AllocateWireGuardPort suggests a free UDP port starting at DefaultWireGuardPort (51820).
func (s *Store) AllocateWireGuardPort(instanceName string) int {
	usedUDP := make(map[int]bool)
	records, _ := s.List()
	for _, r := range records {
		for _, bp := range collectBoundPorts(r.Config) {
			if bp.proto != "udp" {
				continue
			}
			// Allow reusing this instance's own existing WireGuard port
			if r.Meta.Name == instanceName && strings.HasPrefix(bp.label, "WireGuard ") {
				continue
			}
			usedUDP[bp.port] = true
		}
	}
	for p := DefaultWireGuardPort; p < DefaultWireGuardPort+1000; p++ {
		if !usedUDP[p] {
			return p
		}
	}
	return DefaultWireGuardPort
}

// CheckHostConflicts validates that cfg has no self port conflicts and does not collide with
// another local instance on TCP/UDP listening ports, WireGuard UDP port, SOCKS5, port forwards, or TUN subnets.
func (s *Store) CheckHostConflicts(cfg *EasyTierConfig, meta *InstanceMeta) error {
	myPorts := collectBoundPorts(cfg)
	if err := checkSelfPortConflicts(myPorts); err != nil {
		return err
	}

	records, err := s.List()
	if err != nil {
		return nil
	}

	mySub, hasMySub := VirtualSubnet(cfg)
	isDynamicClientDHCP := meta != nil && meta.Role == RoleClient && cfg.IPv4 == "" && isBoolTrue(cfg.DHCP)

	for _, other := range records {
		if other.Meta.Name == cfg.InstanceName {
			continue
		}
		if err := checkCrossPortConflicts(myPorts, other); err != nil {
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

func collectBoundPorts(cfg *EasyTierConfig) []boundPort {
	if cfg == nil {
		return nil
	}
	var out []boundPort
	for _, l := range cfg.Listeners {
		if scheme, port, ok := parseURISchemePort(l); ok {
			out = append(out, boundPort{
				proto: schemeTransport(scheme),
				port:  port,
				label: "监听地址 " + l,
			})
		}
	}
	if cfg.VpnPortalConfig != nil {
		if _, portStr, err := net.SplitHostPort(strings.TrimSpace(cfg.VpnPortalConfig.WireguardListen)); err == nil {
			if p, err := strconv.Atoi(portStr); err == nil {
				out = append(out, boundPort{
					proto: "udp",
					port:  p,
					label: "WireGuard 端口 " + cfg.VpnPortalConfig.WireguardListen,
				})
			}
		}
	}
	if cfg.Socks5Proxy != "" {
		if _, port, ok := parseURISchemePort(cfg.Socks5Proxy); ok {
			out = append(out, boundPort{
				proto: "tcp",
				port:  port,
				label: "SOCKS5 " + cfg.Socks5Proxy,
			})
		}
	}
	for _, pf := range cfg.PortForwards {
		if _, portStr, err := net.SplitHostPort(strings.TrimSpace(pf.BindAddr)); err == nil {
			if p, err := strconv.Atoi(portStr); err == nil {
				proto := strings.ToLower(pf.Proto)
				if proto != "udp" {
					proto = "tcp"
				}
				out = append(out, boundPort{
					proto: proto,
					port:  p,
					label: fmt.Sprintf("端口转发 %s:%s", proto, pf.BindAddr),
				})
			}
		}
	}
	return out
}

func checkSelfPortConflicts(ports []boundPort) error {
	seen := make(map[string]string, len(ports))
	for _, bp := range ports {
		key := fmt.Sprintf("%s:%d", bp.proto, bp.port)
		if prev, dup := seen[key]; dup {
			return fmt.Errorf("同一实例内端口冲突：%s 与 %s 占用了相同的 %s/%d 端口", bp.label, prev, strings.ToUpper(bp.proto), bp.port)
		}
		seen[key] = bp.label
	}
	return nil
}

func checkCrossPortConflicts(myPorts []boundPort, other *InstanceRecord) error {
	otherPorts := collectBoundPorts(other.Config)
	otherMap := make(map[string]string, len(otherPorts))
	for _, bp := range otherPorts {
		key := fmt.Sprintf("%s:%d", bp.proto, bp.port)
		otherMap[key] = bp.label
	}
	for _, bp := range myPorts {
		key := fmt.Sprintf("%s:%d", bp.proto, bp.port)
		if otherLabel, dup := otherMap[key]; dup {
			return fmt.Errorf("%s 与本机已有实例 %q 的 %s 冲突（%s/%d），请更换端口", bp.label, other.Meta.Name, otherLabel, strings.ToUpper(bp.proto), bp.port)
		}
	}
	return nil
}

func schemeTransport(scheme string) string {
	switch strings.ToLower(scheme) {
	case "udp", "wg", "quic":
		return "udp"
	default:
		return "tcp"
	}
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
