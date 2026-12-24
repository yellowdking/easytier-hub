package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/skip2/go-qrcode"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/installer"
	"github.com/yellowdking/easytier-hub/internal/runner"
	"github.com/yellowdking/easytier-hub/internal/runtime"
	"github.com/yellowdking/easytier-hub/internal/share"
)

type IPMode string

const (
	IPModeDHCP   IPMode = "dhcp"
	IPModeStatic IPMode = "static"
	IPModeNoTun  IPMode = "no_tun"
)

type App struct {
	Store  *config.Store
	Runner runner.Runner
	BinDir string
}

func New(configDir, binDir string) *App {
	return NewWithBackend(configDir, binDir, runner.BackendAuto)
}

func NewWithBackend(configDir, binDir, backend string) *App {
	if configDir == "" {
		configDir = config.DefaultConfigDir
	}
	if binDir == "" {
		binDir = config.DefaultInstallDir
	}
	return &App{
		Store:  config.NewStore(configDir),
		Runner: runner.NewAuto(binDir, configDir, backend),
		BinDir: binDir,
	}
}

func NewWithRunner(store *config.Store, r runner.Runner, binDir string) *App {
	return &App{
		Store:  store,
		Runner: r,
		BinDir: binDir,
	}
}

type ServerInput struct {
	InstanceName    string
	Hostname        string
	NetworkName     string
	NetworkSecret   string
	Protection      config.ProtectionMode
	Whitelist       string
	RelayAllPeerRPC bool
	ForeignLimitMBs uint64
	ListenPort      int
	ExtraListeners  string
	MappedListeners string
	PublicAddr      string
	IPMode          IPMode
	DHCPSubnet      string
	StaticIPv4      string
	ProxyCIDRs      string
	EnableExitNode  bool
	Socks5Proxy             string
	PortForwards            string
	AcceptDNS               bool
	LatencyFirst            bool
	EnableUDPBroadcastRelay bool
	GameOptimize            bool
	NoTun                   bool
	UseSmoltcp              bool
	WireGuardPort           int
	WireGuardDefaultClient  string
	Mirror                  string
}

type ClientInput struct {
	InstanceName            string
	Hostname                string
	Token                   string
	NetworkName             string
	NetworkSecret           string
	PeersRaw                string
	IPMode                  IPMode
	DHCPSubnet              string
	StaticIPv4              string
	ProxyCIDRs              string
	ExitNodes               string
	EnableExitNode          bool
	Socks5Proxy             string
	PortForwards            string
	AcceptDNS               bool
	LatencyFirst            bool
	DisableP2P              bool
	EnableUDPBroadcastRelay bool
	GameOptimize            bool
	NoTun                   bool
	UseSmoltcp              bool
	WireGuardPort           int
	WireGuardDefaultClient  string
	Mirror                  string
}

type ApplyResult struct {
	Record      *config.InstanceRecord
	JoinToken   string
	JoinCommand string
}

func DefaultHostname() string {
	h, err := os.Hostname()
	if err != nil || strings.TrimSpace(h) == "" {
		return "easytier-node"
	}
	return strings.TrimSpace(h)
}

func (a *App) SavedMirror() string {
	st, err := a.Store.LoadSettings()
	if err != nil || st == nil {
		return ""
	}
	return st.Mirror
}

func (a *App) SetMirror(raw string) (string, error) {
	norm, err := config.NormalizeMirror(raw)
	if err != nil {
		return "", err
	}
	st, err := a.Store.LoadSettings()
	if err != nil || st == nil {
		st = &config.Settings{}
	}
	st.Mirror = norm
	if err := a.Store.SaveSettings(st); err != nil {
		return "", err
	}
	return norm, nil
}

// ResolveMirror returns the active download mirror in priority order:
// explicit arg > EASYTIER_HUB_MIRROR env > saved settings > direct GitHub.
func (a *App) ResolveMirror(explicit string) string {
	if v := strings.TrimSpace(explicit); v != "" {
		return strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("EASYTIER_HUB_MIRROR")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return a.SavedMirror()
}

func (a *App) EnsureCoreInstalled(ctx context.Context, mirror string, progress func(string)) error {
	if installer.IsInstalled(a.BinDir) {
		return nil
	}
	_, err := installer.Install(ctx, installer.Options{
		Version: "latest",
		Mirror:  a.ResolveMirror(mirror),
		BinDir:  a.BinDir,
	}, progress)
	return err
}

func (a *App) BuildServerConfig(in ServerInput) (*config.EasyTierConfig, *config.InstanceMeta, error) {
	instanceName := strings.TrimSpace(in.InstanceName)
	if instanceName == "" {
		instanceName = "default"
	}
	if err := config.ValidateInstanceName(instanceName); err != nil {
		return nil, nil, err
	}
	hostname := strings.TrimSpace(in.Hostname)
	if hostname == "" {
		hostname = DefaultHostname()
	}
	netName := strings.TrimSpace(in.NetworkName)
	if err := config.ValidateNetworkName(netName); err != nil {
		return nil, nil, err
	}
	secret := strings.TrimSpace(in.NetworkSecret)
	if secret == "" {
		gen, err := config.GenerateSecret(24)
		if err != nil {
			return nil, nil, err
		}
		secret = gen
	}
	if err := config.ValidateSecret(secret, true); err != nil {
		return nil, nil, err
	}
	port := in.ListenPort
	if port == 0 {
		port = config.DefaultListenPort
	}
	if err := config.ValidatePort(port); err != nil {
		return nil, nil, err
	}

	protection := in.Protection
	if protection == "" {
		protection = config.ProtectionPrivate
	}

	flags := config.FlagsConfig{
		EnableEncryption: config.BoolPtr(true),
	}
	switch protection {
	case config.ProtectionPrivate:
		flags.PrivateMode = config.BoolPtr(true)
		flags.RelayNetworkWhitelist = config.StrPtr("")
		flags.RelayAllPeerRPC = config.BoolPtr(false)
	case config.ProtectionWhitelist:
		wl, err := config.ValidateWhitelist(in.Whitelist)
		if err != nil {
			return nil, nil, err
		}
		flags.PrivateMode = config.BoolPtr(false)
		flags.RelayNetworkWhitelist = config.StrPtr(wl)
		flags.RelayAllPeerRPC = config.BoolPtr(in.RelayAllPeerRPC)
		if in.ForeignLimitMBs > 0 {
			bps := in.ForeignLimitMBs * 1024 * 1024
			flags.ForeignRelayBpsLimit = config.Uint64Ptr(bps)
		}
	default:
		return nil, nil, fmt.Errorf("不支持的保护模式: %s", protection)
	}
	if in.EnableExitNode {
		flags.EnableExitNode = config.BoolPtr(true)
	}
	if in.AcceptDNS {
		flags.AcceptDNS = config.BoolPtr(true)
	}
	if in.GameOptimize || in.LatencyFirst {
		flags.LatencyFirst = config.BoolPtr(true)
	}
	if in.GameOptimize || in.EnableUDPBroadcastRelay {
		flags.EnableUDPBroadcastRelay = config.BoolPtr(true)
	}

	extraListeners, err := splitListenerList(in.ExtraListeners)
	if err != nil {
		return nil, nil, err
	}
	mappedListeners, err := splitListenerList(in.MappedListeners)
	if err != nil {
		return nil, nil, err
	}

	cfg := &config.EasyTierConfig{
		InstanceName:    instanceName,
		Hostname:        hostname,
		Listeners:       config.BuildServerListeners(port, extraListeners...),
		MappedListeners: mappedListeners,
		NetworkIdentity: config.NetworkIdentity{
			NetworkName:   netName,
			NetworkSecret: secret,
		},
		Flags: flags,
	}

	dhcpSubnet := strings.TrimSpace(in.DHCPSubnet)
	if (in.IPMode == "" || in.IPMode == IPModeDHCP) && dhcpSubnet == "" {
		dhcpSubnet = a.Store.AllocateServerDHCPSubnet(instanceName)
	}
	if err := applyIPMode(cfg, in.IPMode, dhcpSubnet, in.StaticIPv4, true); err != nil {
		return nil, nil, err
	}
	if in.NoTun {
		cfg.Flags.NoTun = config.BoolPtr(true)
	}
	if in.UseSmoltcp {
		cfg.Flags.UseSmoltcp = config.BoolPtr(true)
	}
	if err := applyExtensions(cfg, in.ProxyCIDRs, "", in.Socks5Proxy, in.PortForwards, in.WireGuardPort); err != nil {
		return nil, nil, err
	}
	if cfg.VpnPortalConfig != nil && strings.TrimSpace(in.WireGuardDefaultClient) != "" {
		if err := appendDefaultWGClient(cfg, strings.TrimSpace(in.WireGuardDefaultClient)); err != nil {
			return nil, nil, err
		}
	}

	rpcPort, err := a.Store.AllocateRPCPort(instanceName)
	if err != nil {
		return nil, nil, err
	}
	meta := &config.InstanceMeta{
		Name:       instanceName,
		Role:       config.RoleServer,
		Backend:    a.Runner.BackendName(),
		Protection: protection,
		PublicAddr: strings.TrimSpace(in.PublicAddr),
		ListenPort: port,
		RPCPortal:  fmt.Sprintf("127.0.0.1:%d", rpcPort),
	}
	if err := config.ValidateInstance(cfg, meta); err != nil {
		return nil, nil, err
	}
	return cfg, meta, nil
}

func (a *App) BuildClientConfig(in ClientInput) (*config.EasyTierConfig, *config.InstanceMeta, error) {
	hostname := strings.TrimSpace(in.Hostname)
	if hostname == "" {
		hostname = DefaultHostname()
	}

	netName := strings.TrimSpace(in.NetworkName)
	secret := strings.TrimSpace(in.NetworkSecret)
	tokenInstanceName := ""
	var peerURIs []string

	if strings.TrimSpace(in.Token) != "" {
		payload, err := share.Decode(in.Token)
		if err != nil {
			return nil, nil, err
		}
		tokenInstanceName = strings.TrimSpace(payload.InstanceName)
		netName = payload.NetworkName
		secret = payload.NetworkSecret
		peerURIs = payload.Peers
	} else {
		var err error
		peerURIs, err = config.NormalizePeerURIs(in.PeersRaw)
		if err != nil {
			return nil, nil, err
		}
	}

	instanceName := strings.TrimSpace(in.InstanceName)
	if instanceName == "" {
		if tokenInstanceName != "" {
			instanceName = tokenInstanceName
		} else {
			instanceName = "default"
		}
	}
	if err := config.ValidateInstanceName(instanceName); err != nil {
		return nil, nil, err
	}

	if err := config.ValidateNetworkName(netName); err != nil {
		return nil, nil, err
	}
	if err := config.ValidateSecret(secret, false); err != nil {
		return nil, nil, err
	}

	peers := make([]config.PeerConfig, 0, len(peerURIs))
	for _, u := range peerURIs {
		peers = append(peers, config.PeerConfig{URI: u})
	}

	flags := config.FlagsConfig{
		EnableEncryption: config.BoolPtr(true),
	}
	if in.GameOptimize || in.LatencyFirst {
		flags.LatencyFirst = config.BoolPtr(true)
	}
	if in.DisableP2P {
		flags.DisableP2P = config.BoolPtr(true)
	}
	if in.EnableExitNode {
		flags.EnableExitNode = config.BoolPtr(true)
	}
	if in.AcceptDNS {
		flags.AcceptDNS = config.BoolPtr(true)
	}
	if in.GameOptimize || in.EnableUDPBroadcastRelay {
		flags.EnableUDPBroadcastRelay = config.BoolPtr(true)
	}

	cfg := &config.EasyTierConfig{
		InstanceName: instanceName,
		Hostname:     hostname,
		Listeners:    []string{},
		NetworkIdentity: config.NetworkIdentity{
			NetworkName:   netName,
			NetworkSecret: secret,
		},
		Peers: peers,
		Flags: flags,
	}

	if err := applyIPMode(cfg, in.IPMode, in.DHCPSubnet, in.StaticIPv4, false); err != nil {
		return nil, nil, err
	}
	if in.NoTun {
		cfg.Flags.NoTun = config.BoolPtr(true)
	}
	if in.UseSmoltcp {
		cfg.Flags.UseSmoltcp = config.BoolPtr(true)
	}
	if err := applyExtensions(cfg, in.ProxyCIDRs, in.ExitNodes, in.Socks5Proxy, in.PortForwards, in.WireGuardPort); err != nil {
		return nil, nil, err
	}

	rpcPort, err := a.Store.AllocateRPCPort(instanceName)
	if err != nil {
		return nil, nil, err
	}
	meta := &config.InstanceMeta{
		Name:      instanceName,
		Role:      config.RoleClient,
		Backend:   a.Runner.BackendName(),
		RPCPortal: fmt.Sprintf("127.0.0.1:%d", rpcPort),
	}
	if err := config.ValidateInstance(cfg, meta); err != nil {
		return nil, nil, err
	}
	return cfg, meta, nil
}

func (a *App) ApplyServer(ctx context.Context, in ServerInput, progress func(string)) (*ApplyResult, error) {
	if err := runner.CheckRoot(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.PublicAddr) == "" {
		in.PublicAddr = runtime.DetectPublicIP(ctx)
	}
	cfg, meta, err := a.BuildServerConfig(in)
	if err != nil {
		return nil, err
	}
	if err := a.EnsureCoreInstalled(ctx, in.Mirror, progress); err != nil {
		return nil, err
	}
	if err := a.SaveAndRestartWithRollback(cfg, meta, progress); err != nil {
		return nil, err
	}
	rec := &config.InstanceRecord{Config: cfg, Meta: meta}
	tok, _ := BuildJoinToken(rec)
	cmd := ""
	if tok != "" {
		cmd = "easytier-hub join " + tok
	}
	return &ApplyResult{
		Record:      rec,
		JoinToken:   tok,
		JoinCommand: cmd,
	}, nil
}

func (a *App) ApplyClient(ctx context.Context, in ClientInput, progress func(string)) (*ApplyResult, error) {
	if err := runner.CheckRoot(); err != nil {
		return nil, err
	}
	cfg, meta, err := a.BuildClientConfig(in)
	if err != nil {
		return nil, err
	}
	if err := a.EnsureCoreInstalled(ctx, in.Mirror, progress); err != nil {
		return nil, err
	}
	if err := a.SaveAndRestartWithRollback(cfg, meta, progress); err != nil {
		return nil, err
	}
	return &ApplyResult{
		Record: &config.InstanceRecord{Config: cfg, Meta: meta},
	}, nil
}

// UpdateInstance persists modified config/meta and restarts the service with automatic rollback on failure.
func (a *App) UpdateInstance(rec *config.InstanceRecord, progress func(string)) error {
	if err := runner.CheckRoot(); err != nil {
		return err
	}
	if rec == nil || rec.Config == nil || rec.Meta == nil {
		return errors.New("无效的实例配置")
	}
	return a.SaveAndRestartWithRollback(rec.Config, rec.Meta, progress)
}

func (a *App) SaveAndRestartWithRollback(cfg *config.EasyTierConfig, meta *config.InstanceMeta, progress func(string)) error {
	snap := a.Store.Snapshot(cfg.InstanceName)
	if err := a.Store.Save(cfg, meta); err != nil {
		return err
	}
	if progress != nil {
		progress(fmt.Sprintf("应用配置并启动 easytier-hub@%s ...", cfg.InstanceName))
	}
	if err := a.Runner.EnableAndRestart(cfg.InstanceName); err != nil {
		_ = a.Store.Restore(cfg.InstanceName, snap)
		// Best-effort restore running service if it previously existed.
		if snap != nil {
			_ = a.Runner.Restart(cfg.InstanceName)
		}
		return err
	}
	return nil
}

func (a *App) EnableWireGuard(instance string, port int, progress func(string)) error {
	return a.EnableWireGuardWithClient(instance, port, "", "", progress)
}

func (a *App) EnableWireGuardWithClient(instance string, port int, clientName, virtualIP string, progress func(string)) error {
	if err := config.ValidatePort(port); err != nil {
		return err
	}
	rec, err := a.Store.Load(instance)
	if err != nil {
		return err
	}
	if rec.Config.VpnPortalConfig == nil {
		rec.Config.VpnPortalConfig = &config.VpnPortalConfig{}
	}
	if strings.TrimSpace(rec.Config.VpnPortalConfig.WireguardPrivateKey) == "" {
		key, err := config.GenerateWireGuardPrivateKey()
		if err != nil {
			return err
		}
		rec.Config.VpnPortalConfig.WireguardPrivateKey = key
	}
	rec.Config.VpnPortalConfig.Enabled = config.BoolPtr(true)
	rec.Config.VpnPortalConfig.WireguardListen = fmt.Sprintf("0.0.0.0:%d", port)

	clientName = strings.TrimSpace(clientName)
	if clientName != "" {
		if err := config.ValidateWGClientName(clientName); err != nil {
			return err
		}
		exists := false
		for _, c := range rec.Config.VpnPortalConfig.Clients {
			if c.Name == clientName {
				exists = true
				break
			}
		}
		if !exists {
			if strings.TrimSpace(virtualIP) == "" {
				virtualIP = SuggestNextWGClientIP(rec.Config)
			}
			normIP, err := config.ValidateIPv4CIDRHost(virtualIP)
			if err != nil {
				return err
			}
			rec.Config.VpnPortalConfig.Clients = append(rec.Config.VpnPortalConfig.Clients, config.VpnPortalClientConfig{
				Name:      clientName,
				VirtualIP: normIP,
			})
		}
	}
	return a.UpdateInstance(rec, progress)
}

func (a *App) ChangeWireGuardPort(instance string, port int, progress func(string)) error {
	if err := config.ValidatePort(port); err != nil {
		return err
	}
	rec, err := a.Store.Load(instance)
	if err != nil {
		return err
	}
	if rec.Config.VpnPortalConfig == nil {
		return errors.New("该实例尚未开启 WireGuard 入口")
	}
	rec.Config.VpnPortalConfig.WireguardListen = fmt.Sprintf("0.0.0.0:%d", port)
	return a.UpdateInstance(rec, progress)
}

func SuggestNextWGClientIP(cfg *config.EasyTierConfig) string {
	prefix := "10.126.126"
	if sub, ok := config.VirtualSubnet(cfg); ok {
		octets := sub.Addr().As4()
		prefix = fmt.Sprintf("%d.%d.%d", octets[0], octets[1], octets[2])
	}
	used := make(map[string]bool)
	if cfg != nil && cfg.VpnPortalConfig != nil {
		for _, c := range cfg.VpnPortalConfig.Clients {
			used[strings.SplitN(c.VirtualIP, "/", 2)[0]] = true
		}
	}
	if cfg != nil && strings.TrimSpace(cfg.IPv4) != "" {
		used[strings.SplitN(strings.TrimSpace(cfg.IPv4), "/", 2)[0]] = true
	}
	for last := 200; last <= 250; last++ {
		cand := fmt.Sprintf("%s.%d", prefix, last)
		if !used[cand] {
			return cand + "/24"
		}
	}
	return prefix + ".250/24"
}

func appendDefaultWGClient(cfg *config.EasyTierConfig, name string) error {
	if err := config.ValidateWGClientName(name); err != nil {
		return err
	}
	cfg.VpnPortalConfig.Clients = append(cfg.VpnPortalConfig.Clients, config.VpnPortalClientConfig{
		Name:      name,
		VirtualIP: SuggestNextWGClientIP(cfg),
	})
	return nil
}

func (a *App) DisableWireGuard(instance string, progress func(string)) error {
	rec, err := a.Store.Load(instance)
	if err != nil {
		return err
	}
	rec.Config.VpnPortalConfig = nil
	return a.UpdateInstance(rec, progress)
}

func (a *App) AddWireGuardClient(instance, clientName, virtualIP string, progress func(string)) error {
	if err := config.ValidateWGClientName(clientName); err != nil {
		return err
	}
	normIP, err := config.ValidateIPv4CIDRHost(virtualIP)
	if err != nil {
		return err
	}
	rec, err := a.Store.Load(instance)
	if err != nil {
		return err
	}
	if rec.Config.VpnPortalConfig == nil {
		key, err := config.GenerateWireGuardPrivateKey()
		if err != nil {
			return err
		}
		rec.Config.VpnPortalConfig = &config.VpnPortalConfig{
			Enabled:             config.BoolPtr(true),
			WireguardListen:     fmt.Sprintf("0.0.0.0:%d", config.DefaultWireGuardPort),
			WireguardPrivateKey: key,
		}
	} else {
		if strings.TrimSpace(rec.Config.VpnPortalConfig.WireguardPrivateKey) == "" {
			key, err := config.GenerateWireGuardPrivateKey()
			if err != nil {
				return err
			}
			rec.Config.VpnPortalConfig.WireguardPrivateKey = key
		}
		rec.Config.VpnPortalConfig.Enabled = config.BoolPtr(true)
	}
	for _, c := range rec.Config.VpnPortalConfig.Clients {
		if c.Name == clientName {
			return fmt.Errorf("WireGuard 客户端 %s 已存在", clientName)
		}
	}
	rec.Config.VpnPortalConfig.Clients = append(rec.Config.VpnPortalConfig.Clients, config.VpnPortalClientConfig{
		Name:      clientName,
		VirtualIP: normIP,
	})
	return a.UpdateInstance(rec, progress)
}

func (a *App) RemoveWireGuardClient(instance, clientName string, progress func(string)) error {
	rec, err := a.Store.Load(instance)
	if err != nil {
		return err
	}
	if rec.Config.VpnPortalConfig == nil {
		return errors.New("该实例未开启 WireGuard 入口")
	}
	filtered := make([]config.VpnPortalClientConfig, 0, len(rec.Config.VpnPortalConfig.Clients))
	found := false
	for _, c := range rec.Config.VpnPortalConfig.Clients {
		if c.Name == clientName {
			found = true
			continue
		}
		filtered = append(filtered, c)
	}
	if !found {
		return fmt.Errorf("未找到 WireGuard 客户端: %s", clientName)
	}
	rec.Config.VpnPortalConfig.Clients = filtered
	return a.UpdateInstance(rec, progress)
}

type WGExportResult struct {
	ClientName  string
	Config      string
	MergedCIDRs []string
}

func (a *App) ExportWireGuardConfig(instance, clientName string, extraCIDRs []string) (*WGExportResult, error) {
	rec, err := a.Store.Load(instance)
	if err != nil {
		return nil, err
	}
	if rec.Config.VpnPortalConfig == nil {
		return nil, errors.New("该实例未开启 WireGuard 入口")
	}
	if len(rec.Config.VpnPortalConfig.Clients) == 0 {
		return nil, fmt.Errorf("实例 %s 还没有 WireGuard 客户端，请先添加客户端再导出配置（如 easytier-hub wg add-client %s --client-name phone --ip %s）",
			rec.Meta.Name, rec.Meta.Name, SuggestNextWGClientIP(rec.Config))
	}
	clientName = strings.TrimSpace(clientName)
	if clientName == "" {
		if len(rec.Config.VpnPortalConfig.Clients) == 1 {
			clientName = rec.Config.VpnPortalConfig.Clients[0].Name
		} else {
			names := make([]string, 0, len(rec.Config.VpnPortalConfig.Clients))
			for _, c := range rec.Config.VpnPortalConfig.Clients {
				names = append(names, c.Name)
			}
			return nil, fmt.Errorf("存在多个 WireGuard 客户端（%s），请通过 --client-name 指定要导出的客户端", strings.Join(names, ", "))
		}
	}
	if !a.Runner.IsActive(rec.Meta.Name) {
		return nil, errors.New("实例未运行，请先启动后再导出 WireGuard 配置")
	}

	mergedExtras := collectExtraAllowedCIDRs(rec, runtime.RouteProxyCIDRs(a.BinDir, rec.Meta.RPCPortal), extraCIDRs)

	parsed, _, err := runtime.VPNPortalJSONInfo(a.BinDir, rec.Meta.RPCPortal)
	if err != nil {
		return nil, err
	}
	var conf string
	if parsed != nil {
		for _, c := range parsed.Clients {
			if c.Name == clientName && strings.TrimSpace(c.ClientConfig) != "" {
				conf = strings.TrimSpace(c.ClientConfig)
				break
			}
		}
	}
	if conf == "" {
		return nil, fmt.Errorf("未在运行中的 WireGuard 入口找到客户端 %q 的配置，请确认服务已重启生效", clientName)
	}
	conf = rewriteWGEndpoint(conf, rec.Meta.PublicAddr)
	conf = mergeWGAllowedIPs(conf, mergedExtras)
	return &WGExportResult{
		ClientName:  clientName,
		Config:      conf,
		MergedCIDRs: mergedExtras,
	}, nil
}

// RenderQRCode renders compact terminal QR code text using Unicode half-blocks.
func RenderQRCode(content string) (string, error) {
	q, err := qrcode.New(content, qrcode.Low)
	if err != nil {
		return "", fmt.Errorf("生成二维码失败: %w", err)
	}
	return q.ToSmallString(false), nil
}

func collectExtraAllowedCIDRs(rec *config.InstanceRecord, meshCIDRs, extraCIDRs []string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(cidr string) {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			return
		}
		if _, ok := seen[cidr]; !ok {
			seen[cidr] = struct{}{}
			out = append(out, cidr)
		}
	}
	if rec != nil && rec.Config != nil {
		for _, pn := range rec.Config.ProxyNetworks {
			if pn.MappedCIDR != "" {
				add(pn.MappedCIDR)
			} else {
				add(pn.CIDR)
			}
		}
	}
	for _, c := range meshCIDRs {
		add(c)
	}
	for _, c := range extraCIDRs {
		add(c)
	}
	return out
}

func mergeWGAllowedIPs(conf string, extraCIDRs []string) string {
	if len(extraCIDRs) == 0 {
		return conf
	}
	lines := strings.Split(conf, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "AllowedIPs") {
			continue
		}
		eq := strings.Index(trimmed, "=")
		if eq < 0 {
			continue
		}
		existing := strings.Split(trimmed[eq+1:], ",")
		seen := make(map[string]struct{})
		var merged []string
		for _, item := range existing {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if _, ok := seen[item]; !ok {
				seen[item] = struct{}{}
				merged = append(merged, item)
			}
		}
		for _, extra := range extraCIDRs {
			if _, ok := seen[extra]; !ok {
				seen[extra] = struct{}{}
				merged = append(merged, extra)
			}
		}
		lines[i] = "AllowedIPs = " + strings.Join(merged, ", ")
	}
	return strings.Join(lines, "\n")
}

// rewriteWGEndpoint replaces wildcard "Endpoint = 0.0.0.0:<port> ..." with the server's public address when known.
func rewriteWGEndpoint(conf, publicAddr string) string {
	publicAddr = strings.TrimSpace(publicAddr)
	if publicAddr == "" {
		return conf
	}
	lines := strings.Split(conf, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "Endpoint = 0.0.0.0:") && !strings.HasPrefix(trimmed, "Endpoint = [::]:") {
			continue
		}
		if idx := strings.Index(trimmed, "#"); idx >= 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		if colon := strings.LastIndex(trimmed, ":"); colon >= 0 {
			port := trimmed[colon+1:]
			lines[i] = fmt.Sprintf("Endpoint = %s:%s", publicAddr, port)
		}
	}
	return strings.Join(lines, "\n")
}

func BuildJoinToken(rec *config.InstanceRecord) (string, error) {
	if rec == nil || rec.Meta == nil || rec.Meta.Role != config.RoleServer {
		return "", errors.New("仅服务端实例支持生成加入口令")
	}
	if strings.TrimSpace(rec.Meta.PublicAddr) == "" {
		return "", errors.New("服务端未配置公网地址，无法生成加入口令")
	}
	port := rec.Meta.ListenPort
	if port == 0 {
		port = config.DefaultListenPort
	}
	return share.Encode(share.JoinPayload{
		InstanceName:  rec.Meta.Name,
		NetworkName:   rec.Config.NetworkIdentity.NetworkName,
		NetworkSecret: rec.Config.NetworkIdentity.NetworkSecret,
		Peers:         config.BuildServerPublicPeers(rec.Meta.PublicAddr, port),
	})
}

func (a *App) RemoveInstance(name string) error {
	if err := runner.CheckRoot(); err != nil {
		return err
	}
	if err := config.ValidateInstanceName(name); err != nil {
		return err
	}
	_ = a.Runner.DisableAndStop(name)
	return a.Store.Delete(name)
}

func (a *App) Uninstall(purge bool) error {
	if err := runner.CheckRoot(); err != nil {
		return err
	}
	records, _ := a.Store.List()
	for _, r := range records {
		_ = a.Runner.DisableAndStop(r.Meta.Name)
		if purge {
			_ = a.Store.Delete(r.Meta.Name)
		}
	}
	if err := a.Runner.CleanupUnit(); err != nil {
		return err
	}
	if err := os.RemoveAll(a.BinDir); err != nil {
		return err
	}
	if purge {
		_ = os.RemoveAll("/etc/easytier-hub")
	}
	return nil
}

func applyIPMode(cfg *config.EasyTierConfig, mode IPMode, dhcpSubnet, staticIP string, allowNoTun bool) error {
	switch mode {
	case "", IPModeDHCP:
		cfg.IPv4 = ""
		cfg.Flags.NoTun = nil
		subnet := strings.TrimSpace(dhcpSubnet)
		if subnet != "" {
			cfg.DHCP = subnet
		} else {
			cfg.DHCP = true
		}
	case IPModeStatic:
		if strings.TrimSpace(staticIP) == "" {
			return errors.New("手动指定模式必须填写虚拟 IP")
		}
		if err := config.ValidateIPv4(staticIP); err != nil {
			return err
		}
		cfg.IPv4 = strings.TrimSpace(staticIP)
		cfg.DHCP = false
		cfg.Flags.NoTun = nil
	case IPModeNoTun:
		if !allowNoTun {
			return errors.New("仅中继模式仅适用于服务端")
		}
		cfg.IPv4 = ""
		cfg.DHCP = false
		cfg.Flags.NoTun = config.BoolPtr(true)
	default:
		return fmt.Errorf("不支持的虚拟 IP 模式: %s", mode)
	}
	return nil
}

func applyExtensions(cfg *config.EasyTierConfig, proxyCIDRs, exitNodes, socks5, portForwards string, wgPort int) error {
	proxies, err := config.ParseProxyNetworks(proxyCIDRs)
	if err != nil {
		return err
	}
	cfg.ProxyNetworks = proxies

	exits, err := config.ValidateExitNodes(exitNodes)
	if err != nil {
		return err
	}
	cfg.ExitNodes = exits

	s5, err := config.NormalizeSocks5Proxy(socks5)
	if err != nil {
		return err
	}
	cfg.Socks5Proxy = s5

	pfs, err := config.ParsePortForwardList(portForwards)
	if err != nil {
		return err
	}
	cfg.PortForwards = pfs

	if wgPort > 0 {
		if err := config.ValidatePort(wgPort); err != nil {
			return err
		}
		key, err := config.GenerateWireGuardPrivateKey()
		if err != nil {
			return err
		}
		cfg.VpnPortalConfig = &config.VpnPortalConfig{
			Enabled:             config.BoolPtr(true),
			WireguardListen:     "0.0.0.0:" + strconv.Itoa(wgPort),
			WireguardPrivateKey: key,
		}
	}
	return nil
}

func splitListenerList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	replacer := strings.NewReplacer(",", " ", ";", " ", "\n", " ", "\t", " ")
	tokens := strings.Fields(replacer.Replace(raw))
	for _, tok := range tokens {
		if err := config.ValidateListenerURI(tok); err != nil {
			return nil, err
		}
	}
	return tokens, nil
}
