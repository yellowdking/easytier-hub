package runtime

import (
	"encoding/json"
	"net"
	"net/netip"
	"sort"
	"strings"
)

var ignoredIfacePrefixes = []string{
	"lo",
	"docker",
	"br-",
	"veth",
	"tun",
	"tap",
	"wg",
	"utun",
	"tailscale",
	"virbr",
	"cni",
	"flannel",
	"podman",
	"kube",
	"et_",
	"easytier",
}

// DetectLocalLANSubnets returns private IPv4 LAN subnets attached to physical/host interfaces,
// excluding loopback, Docker bridges, and VPN tunnel interfaces.
func DetectLocalLANSubnets() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualInterface(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil {
				continue
			}
			ones, bits := ipNet.Mask.Size()
			if bits != 32 || ones < 8 || ones > 30 {
				continue
			}
			addr, ok := netip.AddrFromSlice(ip4)
			if !ok || !addr.IsPrivate() {
				continue
			}
			prefix := netip.PrefixFrom(addr, ones).Masked().String()
			if _, dup := seen[prefix]; !dup {
				seen[prefix] = struct{}{}
				out = append(out, prefix)
			}
		}
	}
	sort.Strings(out)
	return out
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, p := range ignoredIfacePrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

type routeEntryJSON struct {
	ProxyCIDRs string `json:"proxy_cidrs"`
}

// ExtractRouteProxyCIDRs parses `easytier-cli -o json route` output and returns all advertised
// proxy CIDRs across the mesh (using the mapped CIDR when a "src->mapped" rule is present).
func ExtractRouteProxyCIDRs(raw []byte) []string {
	var entries []routeEntryJSON
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	replacer := strings.NewReplacer(",", " ", ";", " ", "\n", " ", "\t", " ")
	for _, e := range entries {
		for _, tok := range strings.Fields(replacer.Replace(e.ProxyCIDRs)) {
			cidrStr := tok
			if idx := strings.Index(tok, "->"); idx >= 0 {
				cidrStr = strings.TrimSpace(tok[idx+2:])
			}
			p, err := netip.ParsePrefix(cidrStr)
			if err != nil || !p.Addr().Is4() {
				continue
			}
			norm := p.Masked().String()
			if _, ok := seen[norm]; !ok {
				seen[norm] = struct{}{}
				out = append(out, norm)
			}
		}
	}
	sort.Strings(out)
	return out
}
