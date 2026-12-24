package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultConfigDir     = "/etc/easytier-hub/instances"
	DefaultInstallDir    = "/opt/easytier/bin"
	DefaultRPCPortStart  = 15888
	DefaultListenPort    = 11010
	DefaultWireGuardPort = 51820
)

type Role string

const (
	RoleServer Role = "server"
	RoleClient Role = "client"
)

type ProtectionMode string

const (
	ProtectionPrivate   ProtectionMode = "private"
	ProtectionWhitelist ProtectionMode = "whitelist"
)

type EasyTierConfig struct {
	InstanceName    string               `toml:"instance_name"`
	Hostname        string               `toml:"hostname,omitempty"`
	IPv4            string               `toml:"ipv4,omitempty"`
	DHCP            any                  `toml:"dhcp,omitempty"` // bool or CIDR string
	Listeners       []string             `toml:"listeners"`
	MappedListeners []string             `toml:"mapped_listeners,omitempty"`
	ExitNodes       []string             `toml:"exit_nodes,omitempty"`
	Socks5Proxy     string               `toml:"socks5_proxy,omitempty"`
	NetworkIdentity NetworkIdentity      `toml:"network_identity"`
	Peers           []PeerConfig         `toml:"peer,omitempty"`
	ProxyNetworks   []ProxyNetworkConfig `toml:"proxy_network,omitempty"`
	PortForwards    []PortForwardConfig  `toml:"port_forward,omitempty"`
	VpnPortalConfig *VpnPortalConfig     `toml:"vpn_portal_config,omitempty"`
	Flags           FlagsConfig          `toml:"flags"`
}

type NetworkIdentity struct {
	NetworkName   string `toml:"network_name"`
	NetworkSecret string `toml:"network_secret"`
}

type PeerConfig struct {
	URI string `toml:"uri"`
}

type ProxyNetworkConfig struct {
	CIDR       string `toml:"cidr"`
	MappedCIDR string `toml:"mapped_cidr,omitempty"`
}

type PortForwardConfig struct {
	Proto    string `toml:"proto"`
	BindAddr string `toml:"bind_addr"`
	DstAddr  string `toml:"dst_addr"`
	Comment  string `toml:"comment,omitempty"`
}

type VpnPortalConfig struct {
	Enabled             *bool                   `toml:"enabled,omitempty"`
	WireguardListen     string                  `toml:"wireguard_listen"`
	WireguardPrivateKey string                  `toml:"wireguard_private_key,omitempty"`
	Clients             []VpnPortalClientConfig `toml:"clients,omitempty"`
}

type VpnPortalClientConfig struct {
	Name      string   `toml:"name"`
	VirtualIP string   `toml:"virtual_ip"`
	Groups    []string `toml:"groups,omitempty"`
}

type FlagsConfig struct {
	PrivateMode           *bool   `toml:"private_mode,omitempty"`
	RelayNetworkWhitelist *string `toml:"relay_network_whitelist,omitempty"`
	RelayAllPeerRPC       *bool   `toml:"relay_all_peer_rpc,omitempty"`
	ForeignRelayBpsLimit  *uint64 `toml:"foreign_relay_bps_limit,omitempty"`
	NoTun                   *bool   `toml:"no_tun,omitempty"`
	UseSmoltcp              *bool   `toml:"use_smoltcp,omitempty"`
	LatencyFirst          *bool   `toml:"latency_first,omitempty"`
	DisableP2P            *bool   `toml:"disable_p2p,omitempty"`
	EnableExitNode        *bool   `toml:"enable_exit_node,omitempty"`
	EnableEncryption      *bool   `toml:"enable_encryption,omitempty"`
	AcceptDNS               *bool   `toml:"accept_dns,omitempty"`
	EnableKCPProxy          *bool   `toml:"enable_kcp_proxy,omitempty"`
	EnableQUICProxy         *bool   `toml:"enable_quic_proxy,omitempty"`
	EnableUDPBroadcastRelay *bool   `toml:"enable_udp_broadcast_relay,omitempty"`
	DataCompressAlgo        *string `toml:"data_compress_algo,omitempty"`
	MTU                     *uint32 `toml:"mtu,omitempty"`
}

type InstanceMeta struct {
	Name       string         `json:"name"`
	Role       Role           `json:"role"`
	Backend    string         `json:"backend,omitempty"` // "systemd" (default) or "docker"
	Protection ProtectionMode `json:"protection,omitempty"`
	PublicAddr string         `json:"public_addr,omitempty"`
	ListenPort int            `json:"listen_port,omitempty"`
	RPCPortal  string         `json:"rpc_portal"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

var (
	instanceNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$`)
	wgClientNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,31}$`)
)

func BoolPtr(v bool) *bool       { return &v }
func StrPtr(v string) *string    { return &v }
func Uint64Ptr(v uint64) *uint64 { return &v }
func Uint32Ptr(v uint32) *uint32 { return &v }

func GenerateSecret(length int) (string, error) {
	if length < 12 {
		length = 24
	}
	raw := make([]byte, length)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate secret: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	return encoded[:length], nil
}

// GenerateWireGuardPrivateKey generates a standard base64-encoded 32-byte Curve25519 private key.
func GenerateWireGuardPrivateKey() (string, error) {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", fmt.Errorf("generate wireguard key: %w", err)
	}
	// RFC 7748 X25519 clamping
	key[0] &= 248
	key[31] &= 127
	key[31] |= 64
	return base64.StdEncoding.EncodeToString(key[:]), nil
}

func ValidateInstanceName(name string) error {
	name = strings.TrimSpace(name)
	if !instanceNameRe.MatchString(name) {
		return errors.New("实例名须以字母或数字开头，仅支持字母、数字、-、_，最长 32 位")
	}
	return nil
}

func ValidateWGClientName(name string) error {
	name = strings.TrimSpace(name)
	if !wgClientNameRe.MatchString(name) {
		return errors.New("客户端名须以字母或数字开头，仅支持字母、数字、.、-、_，最长 32 位")
	}
	return nil
}

func ValidateNetworkName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("网络名称不能为空")
	}
	if strings.ContainsAny(name, " \t\r\n") {
		return errors.New("网络名称不能包含空白字符")
	}
	return nil
}

func ValidateSecret(secret string, isServer bool) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("网络密钥不能为空")
	}
	if strings.ContainsAny(secret, "\r\n") {
		return errors.New("网络密钥不能包含换行符")
	}
	if isServer && len(secret) < 8 {
		return errors.New("服务端网络密钥长度不能少于 8 位")
	}
	return nil
}

func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("端口 %d 超出有效范围 (1-65535)", port)
	}
	return nil
}

func ValidateIPv4(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.Contains(raw, "/") {
		p, err := netip.ParsePrefix(raw)
		if err != nil || !p.Addr().Is4() {
			return fmt.Errorf("无效的 IPv4 地址: %s", raw)
		}
		return nil
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil || !addr.Is4() {
		return fmt.Errorf("无效的 IPv4 地址: %s", raw)
	}
	return nil
}

func ValidateIPv4CIDRHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("虚拟 IP 不能为空")
	}
	if !strings.Contains(raw, "/") {
		addr, err := netip.ParseAddr(raw)
		if err != nil || !addr.Is4() {
			return "", fmt.Errorf("无效的 IPv4 地址: %s", raw)
		}
		return addr.String() + "/24", nil
	}
	p, err := netip.ParsePrefix(raw)
	if err != nil || !p.Addr().Is4() {
		return "", fmt.Errorf("无效的 IPv4 CIDR 地址: %s", raw)
	}
	if p.Bits() < 8 || p.Bits() > 30 {
		return "", fmt.Errorf("前缀长度须在 /8 到 /30 之间: %s", raw)
	}
	return p.String(), nil
}

// ParseProxyNetworks parses comma/space-separated CIDR rules.
// Each item can be "192.168.1.0/24" or mapped "192.168.1.0/24->10.200.1.0/24".
func ParseProxyNetworks(raw string) ([]ProxyNetworkConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := splitTokens(raw)
	out := make([]ProxyNetworkConfig, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		var srcStr, dstStr string
		if strings.Contains(p, "->") {
			segs := strings.SplitN(p, "->", 2)
			srcStr = strings.TrimSpace(segs[0])
			dstStr = strings.TrimSpace(segs[1])
		} else {
			srcStr = p
		}
		srcPrefix, err := netip.ParsePrefix(srcStr)
		if err != nil || !srcPrefix.Addr().Is4() {
			return nil, fmt.Errorf("无效的子网 CIDR: %s", srcStr)
		}
		entry := ProxyNetworkConfig{CIDR: srcPrefix.Masked().String()}
		if dstStr != "" {
			dstPrefix, err := netip.ParsePrefix(dstStr)
			if err != nil || !dstPrefix.Addr().Is4() {
				return nil, fmt.Errorf("无效的映射子网 CIDR: %s", dstStr)
			}
			if srcPrefix.Bits() != dstPrefix.Bits() {
				return nil, fmt.Errorf("源网段与映射网段掩码长度必须一致: %s", p)
			}
			entry.MappedCIDR = dstPrefix.Masked().String()
		}
		if _, ok := seen[entry.CIDR]; !ok {
			seen[entry.CIDR] = struct{}{}
			out = append(out, entry)
		}
	}
	return out, nil
}

func FormatProxyNetworks(list []ProxyNetworkConfig) string {
	if len(list) == 0 {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, item := range list {
		if item.MappedCIDR != "" {
			parts = append(parts, item.CIDR+"->"+item.MappedCIDR)
		} else {
			parts = append(parts, item.CIDR)
		}
	}
	return strings.Join(parts, ", ")
}

func ValidateExitNodes(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	tokens := splitTokens(raw)
	out := make([]string, 0, len(tokens))
	seen := make(map[string]struct{}, len(tokens))
	for _, tok := range tokens {
		addr, err := netip.ParseAddr(tok)
		if err != nil || !addr.Is4() {
			return nil, fmt.Errorf("无效的出口节点 IPv4: %s", tok)
		}
		s := addr.String()
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out, nil
}

func NormalizeSocks5Proxy(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	// Accept port-only (e.g. "1080") -> "socks5://127.0.0.1:1080"
	if port, err := strconv.Atoi(raw); err == nil {
		if err := ValidatePort(port); err != nil {
			return "", err
		}
		return fmt.Sprintf("socks5://127.0.0.1:%d", port), nil
	}
	if !strings.Contains(raw, "://") {
		raw = "socks5://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || strings.ToLower(u.Scheme) != "socks5" || u.Host == "" {
		return "", fmt.Errorf("无效的 SOCKS5 地址: %s（示例: 127.0.0.1:1080 或 1080）", raw)
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		return "", fmt.Errorf("SOCKS5 地址缺少端口: %s", raw)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || ValidatePort(port) != nil {
		return "", fmt.Errorf("SOCKS5 端口无效: %s", portStr)
	}
	return "socks5://" + u.Host, nil
}

// ParsePortForwardRule parses "proto:bind_addr->dst_addr" or "proto://bind_addr/dst_addr".
// Example: "tcp:0.0.0.0:8080->10.126.126.2:80" or "tcp://0.0.0.0:8080/10.126.126.2:80".
func ParsePortForwardRule(raw string) (PortForwardConfig, error) {
	raw = strings.TrimSpace(raw)
	var proto, bindAddr, dstAddr string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return PortForwardConfig{}, fmt.Errorf("无效的端口转发规则: %s", raw)
		}
		proto = strings.ToLower(u.Scheme)
		bindAddr = u.Host
		dstAddr = strings.TrimPrefix(u.Path, "/")
	} else if strings.Contains(raw, "->") {
		segs := strings.SplitN(raw, "->", 2)
		left := strings.TrimSpace(segs[0])
		dstAddr = strings.TrimSpace(segs[1])
		lower := strings.ToLower(left)
		switch {
		case strings.HasPrefix(lower, "tcp:"):
			proto = "tcp"
			bindAddr = strings.TrimSpace(left[4:])
		case strings.HasPrefix(lower, "udp:"):
			proto = "udp"
			bindAddr = strings.TrimSpace(left[4:])
		default:
			proto = "tcp"
			bindAddr = left
		}
	} else {
		return PortForwardConfig{}, fmt.Errorf("端口转发格式应为 tcp:本地IP:端口->目标IP:端口，当前: %s", raw)
	}

	if proto != "tcp" && proto != "udp" {
		return PortForwardConfig{}, fmt.Errorf("端口转发协议仅支持 tcp 或 udp: %s", proto)
	}
	if _, err := netip.ParseAddrPort(bindAddr); err != nil {
		return PortForwardConfig{}, fmt.Errorf("无效的本地监听地址 %q（需 IP:端口，如 0.0.0.0:8080）", bindAddr)
	}
	if _, err := netip.ParseAddrPort(dstAddr); err != nil {
		return PortForwardConfig{}, fmt.Errorf("无效的目标地址 %q（需 IP:端口，如 10.126.126.2:80）", dstAddr)
	}
	return PortForwardConfig{
		Proto:    proto,
		BindAddr: bindAddr,
		DstAddr:  dstAddr,
	}, nil
}

func ParsePortForwardList(raw string) ([]PortForwardConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	tokens := splitTokens(raw)
	out := make([]PortForwardConfig, 0, len(tokens))
	for _, tok := range tokens {
		pf, err := ParsePortForwardRule(tok)
		if err != nil {
			return nil, err
		}
		out = append(out, pf)
	}
	return out, nil
}

func FormatPortForwards(list []PortForwardConfig) string {
	if len(list) == 0 {
		return ""
	}
	parts := make([]string, 0, len(list))
	for _, pf := range list {
		parts = append(parts, fmt.Sprintf("%s:%s->%s", pf.Proto, pf.BindAddr, pf.DstAddr))
	}
	return strings.Join(parts, ", ")
}

func ValidateWhitelist(raw string) (string, error) {
	tokens := splitTokens(raw)
	if len(tokens) == 0 {
		return "", errors.New("白名单模式下必须至少填写一个网络名称")
	}
	clean := make([]string, 0, len(tokens))
	seen := make(map[string]struct{}, len(tokens))
	for _, tok := range tokens {
		if tok == "*" || tok == "**" {
			return "", errors.New("为防止节点被外部滥用，白名单禁止使用全局通配符 *")
		}
		if _, ok := seen[tok]; !ok {
			seen[tok] = struct{}{}
			clean = append(clean, tok)
		}
	}
	return strings.Join(clean, " "), nil
}

var allowedPeerSchemes = map[string]bool{
	"tcp":     true,
	"udp":     true,
	"wg":      true,
	"ws":      true,
	"wss":     true,
	"quic":    true,
	"faketcp": true,
}

func ValidateListenerURI(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("无效的监听地址: %s", raw)
	}
	if !allowedPeerSchemes[strings.ToLower(u.Scheme)] {
		return fmt.Errorf("不支持的协议: %s", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("监听地址缺少主机与端口: %s", raw)
	}
	_, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		return fmt.Errorf("监听地址格式错误: %s", raw)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || ValidatePort(port) != nil {
		return fmt.Errorf("监听端口无效: %s", portStr)
	}
	return nil
}

func NormalizePeerURIs(raw string) ([]string, error) {
	tokens := splitTokens(raw)
	if len(tokens) == 0 {
		return nil, errors.New("请至少填写一个服务端地址")
	}
	out := make([]string, 0, len(tokens)*2)
	seen := make(map[string]struct{})
	add := func(uri string) {
		if _, ok := seen[uri]; !ok {
			seen[uri] = struct{}{}
			out = append(out, uri)
		}
	}
	for _, tok := range tokens {
		if strings.Contains(tok, "://") {
			if err := ValidateListenerURI(tok); err != nil {
				return nil, fmt.Errorf("无效的服务端地址 %q: %w", tok, err)
			}
			add(tok)
			continue
		}
		host, portStr, err := net.SplitHostPort(tok)
		if err != nil || host == "" {
			return nil, fmt.Errorf("服务端地址 %q 须为 协议://主机:端口 或 主机:端口", tok)
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || ValidatePort(port) != nil {
			return nil, fmt.Errorf("服务端端口无效: %s", portStr)
		}
		hostPort := net.JoinHostPort(host, strconv.Itoa(port))
		add("tcp://" + hostPort)
		add("udp://" + hostPort)
	}
	return out, nil
}

func BuildServerListeners(port int, extra ...string) []string {
	out := []string{
		fmt.Sprintf("tcp://0.0.0.0:%d", port),
		fmt.Sprintf("udp://0.0.0.0:%d", port),
	}
	seen := map[string]bool{out[0]: true, out[1]: true}
	for _, e := range extra {
		e = strings.TrimSpace(e)
		if e != "" && !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out
}

func BuildServerPublicPeers(publicAddr string, port int) []string {
	publicAddr = strings.TrimSpace(publicAddr)
	if publicAddr == "" {
		return nil
	}
	hostPort := net.JoinHostPort(publicAddr, strconv.Itoa(port))
	return []string{
		"tcp://" + hostPort,
		"udp://" + hostPort,
	}
}

func ValidateVpnPortal(vp *VpnPortalConfig) error {
	if vp == nil {
		return nil
	}
	if _, err := netip.ParseAddrPort(strings.TrimSpace(vp.WireguardListen)); err != nil {
		return fmt.Errorf("无效的 WireGuard 监听地址 %q（示例: 0.0.0.0:51820）", vp.WireguardListen)
	}
	rawKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(vp.WireguardPrivateKey))
	if err != nil || len(rawKey) != 32 {
		return errors.New("WireGuard 私钥无效（须为 32 字节 Base64 编码）")
	}
	names := make(map[string]bool)
	ips := make(map[string]bool)
	for _, c := range vp.Clients {
		if err := ValidateWGClientName(c.Name); err != nil {
			return err
		}
		if names[c.Name] {
			return fmt.Errorf("WireGuard 客户端名称重复: %s", c.Name)
		}
		names[c.Name] = true
		normIP, err := ValidateIPv4CIDRHost(c.VirtualIP)
		if err != nil {
			return fmt.Errorf("WireGuard 客户端 %s 虚拟 IP 无效: %w", c.Name, err)
		}
		ipOnly := strings.SplitN(normIP, "/", 2)[0]
		if ips[ipOnly] {
			return fmt.Errorf("WireGuard 客户端虚拟 IP 重复: %s", ipOnly)
		}
		ips[ipOnly] = true
	}
	return nil
}

func ValidateInstance(cfg *EasyTierConfig, meta *InstanceMeta) error {
	if err := ValidateInstanceName(cfg.InstanceName); err != nil {
		return err
	}
	if err := ValidateNetworkName(cfg.NetworkIdentity.NetworkName); err != nil {
		return err
	}
	isServer := meta != nil && meta.Role == RoleServer
	if err := ValidateSecret(cfg.NetworkIdentity.NetworkSecret, isServer); err != nil {
		return err
	}
	if err := ValidateIPv4(cfg.IPv4); err != nil {
		return err
	}
	if cfg.DHCP != nil {
		switch v := cfg.DHCP.(type) {
		case bool:
		case string:
			p, err := netip.ParsePrefix(v)
			if err != nil || !p.Addr().Is4() || p.Bits() >= 31 {
				return fmt.Errorf("无效的 DHCP 网段: %s", v)
			}
		default:
			return fmt.Errorf("不支持的 dhcp 字段类型: %T", cfg.DHCP)
		}
	}
	for _, l := range cfg.Listeners {
		if err := ValidateListenerURI(l); err != nil {
			return err
		}
	}
	for _, ml := range cfg.MappedListeners {
		if err := ValidateListenerURI(ml); err != nil {
			return fmt.Errorf("无效的公网映射监听地址: %w", err)
		}
	}
	for _, p := range cfg.Peers {
		if err := ValidateListenerURI(p.URI); err != nil {
			return fmt.Errorf("无效的对端地址: %w", err)
		}
	}
	for _, pn := range cfg.ProxyNetworks {
		if _, err := ParseProxyNetworks(FormatProxyNetworks([]ProxyNetworkConfig{pn})); err != nil {
			return err
		}
	}
	if cfg.Socks5Proxy != "" {
		if _, err := NormalizeSocks5Proxy(cfg.Socks5Proxy); err != nil {
			return err
		}
	}
	for _, ip := range cfg.ExitNodes {
		if addr, err := netip.ParseAddr(ip); err != nil || !addr.Is4() {
			return fmt.Errorf("无效的出口节点 IPv4: %s", ip)
		}
	}
	for _, pf := range cfg.PortForwards {
		if _, err := ParsePortForwardRule(fmt.Sprintf("%s:%s->%s", pf.Proto, pf.BindAddr, pf.DstAddr)); err != nil {
			return err
		}
	}
	if err := ValidateVpnPortal(cfg.VpnPortalConfig); err != nil {
		return err
	}
	if cfg.Flags.MTU != nil && (*cfg.Flags.MTU < 576 || *cfg.Flags.MTU > 9000) {
		return fmt.Errorf("MTU 超出有效范围 (576-9000): %d", *cfg.Flags.MTU)
	}
	if cfg.Flags.DataCompressAlgo != nil {
		switch *cfg.Flags.DataCompressAlgo {
		case "None", "Zstd":
		default:
			return fmt.Errorf("不支持的压缩算法: %s（支持 None 或 Zstd）", *cfg.Flags.DataCompressAlgo)
		}
	}
	if isServer {
		if len(cfg.Listeners) == 0 {
			return errors.New("服务端必须至少配置一个监听地址")
		}
		if err := validateServerProtection(cfg, meta); err != nil {
			return err
		}
	} else {
		if len(cfg.Peers) == 0 {
			return errors.New("客户端必须至少配置一个服务端地址")
		}
	}
	return nil
}

func validateServerProtection(cfg *EasyTierConfig, meta *InstanceMeta) error {
	privateMode := cfg.Flags.PrivateMode != nil && *cfg.Flags.PrivateMode
	if cfg.Flags.RelayNetworkWhitelist == nil {
		return errors.New("服务端必须显式配置中继网络白名单")
	}
	whitelist := strings.TrimSpace(*cfg.Flags.RelayNetworkWhitelist)
	if whitelist == "*" {
		return errors.New("服务端禁止使用全局通配符 * 作为中继白名单")
	}
	if !privateMode {
		if _, err := ValidateWhitelist(whitelist); err != nil {
			return err
		}
	}
	if meta.RPCPortal == "" || (!strings.HasPrefix(meta.RPCPortal, "127.0.0.1:") && !strings.HasPrefix(meta.RPCPortal, "[::1]:")) {
		return errors.New("管理端口必须仅监听本地回环地址")
	}
	return nil
}

func splitTokens(raw string) []string {
	replacer := strings.NewReplacer(",", " ", ";", " ", "\n", " ", "\t", " ")
	return strings.Fields(replacer.Replace(raw))
}
