package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/installer"
	"github.com/yellowdking/easytier-hub/internal/runtime"
	"github.com/yellowdking/easytier-hub/internal/service"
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
	Svc    *service.Manager
	BinDir string
}

func New(configDir, binDir string) *App {
	if configDir == "" {
		configDir = config.DefaultConfigDir
	}
	if binDir == "" {
		binDir = config.DefaultInstallDir
	}
	return &App{
		Store:  config.NewStore(configDir),
		Svc:    service.NewManager(binDir, configDir),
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
	PublicAddr      string
	IPMode          IPMode
	StaticIPv4      string
	ProxyCIDRs      string
	Mirror          string
}

type ClientInput struct {
	InstanceName  string
	Hostname      string
	Token         string
	NetworkName   string
	NetworkSecret string
	PeersRaw      string
	IPMode        IPMode
	StaticIPv4    string
	ProxyCIDRs    string
	LatencyFirst  bool
	DisableP2P    bool
	Mirror        string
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

func (a *App) EnsureCoreInstalled(ctx context.Context, mirror string, progress func(string)) error {
	if installer.IsInstalled(a.BinDir) {
		return nil
	}
	_, err := installer.Install(ctx, installer.Options{
		Version: "latest",
		Mirror:  mirror,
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

	cfg := &config.EasyTierConfig{
		InstanceName: instanceName,
		Hostname:     hostname,
		Listeners:    config.BuildServerListeners(port),
		NetworkIdentity: config.NetworkIdentity{
			NetworkName:   netName,
			NetworkSecret: secret,
		},
		Flags: flags,
	}

	switch in.IPMode {
	case "", IPModeDHCP:
		cfg.DHCP = config.BoolPtr(true)
	case IPModeStatic:
		if strings.TrimSpace(in.StaticIPv4) == "" {
			return nil, nil, errors.New("手动指定模式必须填写虚拟 IP")
		}
		if err := config.ValidateIPv4(in.StaticIPv4); err != nil {
			return nil, nil, err
		}
		cfg.IPv4 = strings.TrimSpace(in.StaticIPv4)
		cfg.DHCP = config.BoolPtr(false)
	case IPModeNoTun:
		cfg.DHCP = config.BoolPtr(false)
		cfg.Flags.NoTun = config.BoolPtr(true)
	default:
		return nil, nil, fmt.Errorf("不支持的虚拟 IP 模式: %s", in.IPMode)
	}

	cidrs, err := config.ValidateCIDRList(in.ProxyCIDRs)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range cidrs {
		cfg.ProxyNetworks = append(cfg.ProxyNetworks, config.ProxyNetworkConfig{CIDR: c})
	}

	rpcPort, err := a.Store.AllocateRPCPort(instanceName)
	if err != nil {
		return nil, nil, err
	}
	meta := &config.InstanceMeta{
		Name:       instanceName,
		Role:       config.RoleServer,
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
	secret := strings.TrimSpace(in.NetworkSecret)
	var peerURIs []string

	if strings.TrimSpace(in.Token) != "" {
		payload, err := share.Decode(in.Token)
		if err != nil {
			return nil, nil, err
		}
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
	if in.LatencyFirst {
		flags.LatencyFirst = config.BoolPtr(true)
	}
	if in.DisableP2P {
		flags.DisableP2P = config.BoolPtr(true)
	}

	cfg := &config.EasyTierConfig{
		InstanceName: instanceName,
		Hostname:     hostname,
		NetworkIdentity: config.NetworkIdentity{
			NetworkName:   netName,
			NetworkSecret: secret,
		},
		Peers: peers,
		Flags: flags,
	}

	switch in.IPMode {
	case "", IPModeDHCP:
		cfg.DHCP = config.BoolPtr(true)
	case IPModeStatic:
		if strings.TrimSpace(in.StaticIPv4) == "" {
			return nil, nil, errors.New("手动指定模式必须填写虚拟 IP")
		}
		if err := config.ValidateIPv4(in.StaticIPv4); err != nil {
			return nil, nil, err
		}
		cfg.IPv4 = strings.TrimSpace(in.StaticIPv4)
		cfg.DHCP = config.BoolPtr(false)
	default:
		return nil, nil, fmt.Errorf("不支持的虚拟 IP 模式: %s", in.IPMode)
	}

	cidrs, err := config.ValidateCIDRList(in.ProxyCIDRs)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range cidrs {
		cfg.ProxyNetworks = append(cfg.ProxyNetworks, config.ProxyNetworkConfig{CIDR: c})
	}

	rpcPort, err := a.Store.AllocateRPCPort(instanceName)
	if err != nil {
		return nil, nil, err
	}
	meta := &config.InstanceMeta{
		Name:      instanceName,
		Role:      config.RoleClient,
		RPCPortal: fmt.Sprintf("127.0.0.1:%d", rpcPort),
	}
	if err := config.ValidateInstance(cfg, meta); err != nil {
		return nil, nil, err
	}
	return cfg, meta, nil
}

func (a *App) ApplyServer(ctx context.Context, in ServerInput, progress func(string)) (*ApplyResult, error) {
	if err := service.CheckRoot(); err != nil {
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
	if err := a.saveAndStartWithRollback(cfg, meta, progress); err != nil {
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
	if err := service.CheckRoot(); err != nil {
		return nil, err
	}
	cfg, meta, err := a.BuildClientConfig(in)
	if err != nil {
		return nil, err
	}
	if err := a.EnsureCoreInstalled(ctx, in.Mirror, progress); err != nil {
		return nil, err
	}
	if err := a.saveAndStartWithRollback(cfg, meta, progress); err != nil {
		return nil, err
	}
	return &ApplyResult{
		Record: &config.InstanceRecord{Config: cfg, Meta: meta},
	}, nil
}

func (a *App) saveAndStartWithRollback(cfg *config.EasyTierConfig, meta *config.InstanceMeta, progress func(string)) error {
	snap := a.Store.Snapshot(cfg.InstanceName)
	if err := a.Store.Save(cfg, meta); err != nil {
		return err
	}
	if progress != nil {
		progress(fmt.Sprintf("启动服务 easytier-hub@%s ...", cfg.InstanceName))
	}
	if err := a.Svc.EnableAndRestart(cfg.InstanceName); err != nil {
		_ = a.Store.Restore(cfg.InstanceName, snap)
		return err
	}
	return nil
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
		NetworkName:   rec.Config.NetworkIdentity.NetworkName,
		NetworkSecret: rec.Config.NetworkIdentity.NetworkSecret,
		Peers:         config.BuildServerPublicPeers(rec.Meta.PublicAddr, port),
	})
}

func (a *App) RemoveInstance(name string) error {
	if err := service.CheckRoot(); err != nil {
		return err
	}
	if err := config.ValidateInstanceName(name); err != nil {
		return err
	}
	_ = a.Svc.DisableAndStop(name)
	return a.Store.Delete(name)
}

func (a *App) Uninstall(purge bool) error {
	if err := service.CheckRoot(); err != nil {
		return err
	}
	records, _ := a.Store.List()
	for _, r := range records {
		_ = a.Svc.DisableAndStop(r.Meta.Name)
		if purge {
			_ = a.Store.Delete(r.Meta.Name)
		}
	}
	if err := a.Svc.RemoveUnit(); err != nil {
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
