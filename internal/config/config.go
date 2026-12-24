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
	DefaultConfigDir    = "/etc/easytier-hub/instances"
	DefaultInstallDir   = "/opt/easytier/bin"
	DefaultRPCPortStart = 15888
	DefaultListenPort   = 11010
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
	DHCP            *bool                `toml:"dhcp,omitempty"`
	Listeners       []string             `toml:"listeners,omitempty"`
	NetworkIdentity NetworkIdentity      `toml:"network_identity"`
	Peers           []PeerConfig         `toml:"peer,omitempty"`
	ProxyNetworks   []ProxyNetworkConfig `toml:"proxy_network,omitempty"`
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
	CIDR string `toml:"cidr"`
}

type FlagsConfig struct {
	PrivateMode           *bool   `toml:"private_mode,omitempty"`
	RelayNetworkWhitelist *string `toml:"relay_network_whitelist,omitempty"`
	RelayAllPeerRPC       *bool   `toml:"relay_all_peer_rpc,omitempty"`
	ForeignRelayBpsLimit  *uint64 `toml:"foreign_relay_bps_limit,omitempty"`
	NoTun                 *bool   `toml:"no_tun,omitempty"`
	LatencyFirst          *bool   `toml:"latency_first,omitempty"`
	DisableP2P            *bool   `toml:"disable_p2p,omitempty"`
	EnableExitNode        *bool   `toml:"enable_exit_node,omitempty"`
	EnableEncryption      *bool   `toml:"enable_encryption,omitempty"`
}

type InstanceMeta struct {
	Name       string         `json:"name"`
	Role       Role           `json:"role"`
	Protection ProtectionMode `json:"protection,omitempty"`
	PublicAddr string         `json:"public_addr,omitempty"`
	ListenPort int            `json:"listen_port,omitempty"`
	RPCPortal  string         `json:"rpc_portal"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

var instanceNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$`)

func BoolPtr(v bool) *bool       { return &v }
func StrPtr(v string) *string    { return &v }
func Uint64Ptr(v uint64) *uint64 { return &v }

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

func ValidateInstanceName(name string) error {
	name = strings.TrimSpace(name)
	if !instanceNameRe.MatchString(name) {
		return errors.New("实例名须以字母或数字开头，仅支持字母、数字、-、_，最长 32 位")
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

func ValidateCIDRList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := splitTokens(raw)
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		prefix, err := netip.ParsePrefix(p)
		if err != nil || !prefix.Addr().Is4() {
			return nil, fmt.Errorf("无效的子网 CIDR: %s", p)
		}
		norm := prefix.Masked().String()
		if _, ok := seen[norm]; !ok {
			seen[norm] = struct{}{}
			out = append(out, norm)
		}
	}
	return out, nil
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
	"tcp": true,
	"udp": true,
	"wg":  true,
	"ws":  true,
	"wss": true,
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

// NormalizePeerURIs parses comma/space-separated peer entries.
// Bare host:port entries are expanded into tcp://host:port and udp://host:port.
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

func BuildServerListeners(port int) []string {
	return []string{
		fmt.Sprintf("tcp://0.0.0.0:%d", port),
		fmt.Sprintf("udp://0.0.0.0:%d", port),
	}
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
	for _, l := range cfg.Listeners {
		if err := ValidateListenerURI(l); err != nil {
			return err
		}
	}
	for _, p := range cfg.Peers {
		if err := ValidateListenerURI(p.URI); err != nil {
			return fmt.Errorf("无效的对端地址: %w", err)
		}
	}
	for _, pn := range cfg.ProxyNetworks {
		if _, err := ValidateCIDRList(pn.CIDR); err != nil {
			return err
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
	fields := strings.Fields(replacer.Replace(raw))
	return fields
}
