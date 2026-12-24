package bootstrap

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/runtime"
	"github.com/yellowdking/easytier-hub/internal/share"
)

type Summary struct {
	Configured  bool
	Record      *config.InstanceRecord
	JoinToken   string
	JoinCommand string
}

// ApplyFromEnv reads declarative ET_* environment variables (used in Docker Compose)
// and generates/updates the target instance config before the supervisor starts instances.
// When neither ET_ROLE nor ET_TOKEN is set, it is a no-op so mounted *.toml files run as-is.
func ApplyFromEnv(ctx context.Context, a *app.App) (*Summary, error) {
	role := strings.ToLower(strings.TrimSpace(os.Getenv("ET_ROLE")))
	token := strings.TrimSpace(os.Getenv("ET_TOKEN"))
	if role == "" && token != "" {
		role = string(config.RoleClient)
	}
	if role == "" {
		return &Summary{Configured: false}, nil
	}

	instanceName := strings.TrimSpace(os.Getenv("ET_INSTANCE_NAME"))
	if instanceName == "" && token != "" {
		if payload, err := share.Decode(token); err == nil && payload.InstanceName != "" {
			instanceName = payload.InstanceName
		}
	}
	if instanceName == "" {
		instanceName = "default"
	}
	existing, _ := a.Store.Load(instanceName)

	switch config.Role(role) {
	case config.RoleServer:
		return applyServerEnv(ctx, a, instanceName, existing)
	case config.RoleClient:
		return applyClientEnv(a, instanceName, token, existing)
	default:
		return nil, fmt.Errorf("无效的 ET_ROLE: %q（须为 server 或 client）", role)
	}
}

func applyServerEnv(ctx context.Context, a *app.App, instanceName string, existing *config.InstanceRecord) (*Summary, error) {
	secret := strings.TrimSpace(os.Getenv("ET_SECRET"))
	if secret == "" && existing != nil && existing.Config != nil {
		secret = existing.Config.NetworkIdentity.NetworkSecret
	}

	port, err := envInt("ET_PORT", config.DefaultListenPort)
	if err != nil {
		return nil, fmt.Errorf("ET_PORT: %w", err)
	}
	wgPort, err := envInt("ET_WG_PORT", 0)
	if err != nil {
		return nil, fmt.Errorf("ET_WG_PORT: %w", err)
	}
	foreignLimit, err := envUint64("ET_FOREIGN_LIMIT_MBS", 0)
	if err != nil {
		return nil, fmt.Errorf("ET_FOREIGN_LIMIT_MBS: %w", err)
	}

	publicAddr := strings.TrimSpace(os.Getenv("ET_PUBLIC_ADDR"))
	if publicAddr == "" {
		publicAddr = runtime.DetectPublicIP(ctx)
	}

	in := app.ServerInput{
		InstanceName:    instanceName,
		Hostname:        strings.TrimSpace(os.Getenv("ET_HOSTNAME")),
		NetworkName:     strings.TrimSpace(os.Getenv("ET_NETWORK")),
		NetworkSecret:   secret,
		Protection:      config.ProtectionMode(strings.ToLower(envOr("ET_PROTECTION", string(config.ProtectionPrivate)))),
		Whitelist:       strings.TrimSpace(os.Getenv("ET_WHITELIST")),
		RelayAllPeerRPC: envBool("ET_RELAY_ALL_RPC"),
		ForeignLimitMBs: foreignLimit,
		ListenPort:      port,
		ExtraListeners:  strings.TrimSpace(os.Getenv("ET_EXTRA_LISTENERS")),
		MappedListeners: strings.TrimSpace(os.Getenv("ET_MAPPED_LISTENERS")),
		PublicAddr:      publicAddr,
		IPMode:          app.IPMode(strings.ToLower(strings.TrimSpace(os.Getenv("ET_IP_MODE")))),
		DHCPSubnet:      strings.TrimSpace(os.Getenv("ET_DHCP_SUBNET")),
		StaticIPv4:      strings.TrimSpace(os.Getenv("ET_IPV4")),
		ProxyCIDRs:      strings.TrimSpace(os.Getenv("ET_PROXY")),
		EnableExitNode:  envBool("ET_ENABLE_EXIT_NODE"),
		Socks5Proxy:             strings.TrimSpace(os.Getenv("ET_SOCKS5")),
		PortForwards:            strings.TrimSpace(os.Getenv("ET_PORT_FORWARD")),
		AcceptDNS:               envBool("ET_ACCEPT_DNS"),
		LatencyFirst:            envBool("ET_LATENCY_FIRST"),
		EnableUDPBroadcastRelay: envBool("ET_UDP_BROADCAST"),
		GameOptimize:            envBool("ET_GAME_OPTIMIZE"),
		NoTun:                   envBool("ET_NO_TUN"),
		UseSmoltcp:              envBool("ET_USE_SMOLTCP"),
		WireGuardPort:           wgPort,
	}
	if in.StaticIPv4 != "" && in.IPMode == "" {
		in.IPMode = app.IPModeStatic
	}

	cfg, meta, err := a.BuildServerConfig(in)
	if err != nil {
		return nil, err
	}
	if err := applyWGEnvOverrides(cfg, existing, strings.TrimSpace(os.Getenv("ET_WG_CLIENTS")), strings.TrimSpace(os.Getenv("ET_WG_PRIVATE_KEY"))); err != nil {
		return nil, err
	}
	if err := a.Store.Save(cfg, meta); err != nil {
		return nil, err
	}

	rec := &config.InstanceRecord{Config: cfg, Meta: meta}
	tok, _ := app.BuildJoinToken(rec)
	cmd := ""
	if tok != "" {
		cmd = "easytier-hub join " + tok
	}
	return &Summary{
		Configured:  true,
		Record:      rec,
		JoinToken:   tok,
		JoinCommand: cmd,
	}, nil
}

func applyClientEnv(a *app.App, instanceName, token string, existing *config.InstanceRecord) (*Summary, error) {
	wgPort, err := envInt("ET_WG_PORT", 0)
	if err != nil {
		return nil, fmt.Errorf("ET_WG_PORT: %w", err)
	}

	in := app.ClientInput{
		InstanceName:   instanceName,
		Hostname:       strings.TrimSpace(os.Getenv("ET_HOSTNAME")),
		Token:          token,
		NetworkName:    strings.TrimSpace(os.Getenv("ET_NETWORK")),
		NetworkSecret:  strings.TrimSpace(os.Getenv("ET_SECRET")),
		PeersRaw:       strings.TrimSpace(os.Getenv("ET_PEERS")),
		IPMode:         app.IPMode(strings.ToLower(strings.TrimSpace(os.Getenv("ET_IP_MODE")))),
		DHCPSubnet:     strings.TrimSpace(os.Getenv("ET_DHCP_SUBNET")),
		StaticIPv4:     strings.TrimSpace(os.Getenv("ET_IPV4")),
		ProxyCIDRs:     strings.TrimSpace(os.Getenv("ET_PROXY")),
		ExitNodes:      strings.TrimSpace(os.Getenv("ET_EXIT_NODES")),
		EnableExitNode: envBool("ET_ENABLE_EXIT_NODE"),
		Socks5Proxy:    strings.TrimSpace(os.Getenv("ET_SOCKS5")),
		PortForwards:   strings.TrimSpace(os.Getenv("ET_PORT_FORWARD")),
		AcceptDNS:               envBool("ET_ACCEPT_DNS"),
		LatencyFirst:            envBool("ET_LATENCY_FIRST"),
		DisableP2P:              envBool("ET_DISABLE_P2P"),
		EnableUDPBroadcastRelay: envBool("ET_UDP_BROADCAST"),
		GameOptimize:            envBool("ET_GAME_OPTIMIZE"),
		NoTun:                   envBool("ET_NO_TUN"),
		UseSmoltcp:              envBool("ET_USE_SMOLTCP"),
		WireGuardPort:           wgPort,
	}
	if in.StaticIPv4 != "" && in.IPMode == "" {
		in.IPMode = app.IPModeStatic
	}

	cfg, meta, err := a.BuildClientConfig(in)
	if err != nil {
		return nil, err
	}
	if err := applyWGEnvOverrides(cfg, existing, strings.TrimSpace(os.Getenv("ET_WG_CLIENTS")), strings.TrimSpace(os.Getenv("ET_WG_PRIVATE_KEY"))); err != nil {
		return nil, err
	}
	if err := a.Store.Save(cfg, meta); err != nil {
		return nil, err
	}
	return &Summary{
		Configured: true,
		Record:     &config.InstanceRecord{Config: cfg, Meta: meta},
	}, nil
}

// applyWGEnvOverrides preserves an existing persisted WireGuard private key across container restarts
// and parses ET_WG_CLIENTS in "name=ip/cidr,name2=ip2/cidr" format.
func applyWGEnvOverrides(cfg *config.EasyTierConfig, existing *config.InstanceRecord, clientsRaw, explicitKey string) error {
	if cfg.VpnPortalConfig == nil {
		return nil
	}
	if explicitKey != "" {
		cfg.VpnPortalConfig.WireguardPrivateKey = explicitKey
	} else if existing != nil && existing.Config != nil && existing.Config.VpnPortalConfig != nil &&
		strings.TrimSpace(existing.Config.VpnPortalConfig.WireguardPrivateKey) != "" {
		cfg.VpnPortalConfig.WireguardPrivateKey = existing.Config.VpnPortalConfig.WireguardPrivateKey
	}

	if clientsRaw != "" {
		clients, err := ParseWGClientsEnv(clientsRaw)
		if err != nil {
			return err
		}
		cfg.VpnPortalConfig.Clients = clients
	} else if existing != nil && existing.Config != nil && existing.Config.VpnPortalConfig != nil {
		cfg.VpnPortalConfig.Clients = existing.Config.VpnPortalConfig.Clients
	}
	return config.ValidateVpnPortal(cfg.VpnPortalConfig)
}

// ParseWGClientsEnv parses "phone=10.126.126.200/24,ipad=10.126.126.201/24".
func ParseWGClientsEnv(raw string) ([]config.VpnPortalClientConfig, error) {
	replacer := strings.NewReplacer(",", " ", ";", " ", "\n", " ", "\t", " ")
	tokens := strings.Fields(replacer.Replace(raw))
	out := make([]config.VpnPortalClientConfig, 0, len(tokens))
	for _, tok := range tokens {
		parts := strings.SplitN(tok, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("ET_WG_CLIENTS 格式错误 %q（示例: phone=10.126.126.200/24）", tok)
		}
		name := strings.TrimSpace(parts[0])
		if err := config.ValidateWGClientName(name); err != nil {
			return nil, err
		}
		ip, err := config.ValidateIPv4CIDRHost(strings.TrimSpace(parts[1]))
		if err != nil {
			return nil, err
		}
		out = append(out, config.VpnPortalClientConfig{
			Name:      name,
			VirtualIP: ip,
		})
	}
	return out, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func envInt(key string, fallback int) (int, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("无效整数 %q", v)
	}
	return n, nil
}

func envUint64(key string, fallback uint64) (uint64, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("无效正整数 %q", v)
	}
	return n, nil
}
