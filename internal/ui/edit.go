package ui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/runtime"
)

func RunEditMenu(a *app.App, instanceName string) error {
	var (
		rec *config.InstanceRecord
		err error
	)
	if instanceName != "" {
		rec, err = a.Store.Load(instanceName)
	} else {
		rec, err = pickInstance(a, "选择要修改的实例")
	}
	if err != nil {
		return err
	}
	if rec == nil {
		fmt.Println(warnStyle.Render("暂无已配置实例"))
		waitEnter()
		return nil
	}

	for {
		rec, err = a.Store.Load(rec.Meta.Name)
		if err != nil {
			return err
		}
		printEditSummary(rec)

		opts := []huh.Option[string]{
			huh.NewOption("基础与虚拟 IP — 节点名、网络名、密钥、IP 模式", "basic"),
		}
		if rec.Meta.Role == config.RoleServer {
			opts = append(opts, huh.NewOption("保护与监听 — 私有保护、监听端口、额外协议与公网地址", "server_net"))
		} else {
			opts = append(opts, huh.NewOption("服务端地址 — 修改连接的服务端 Peer 列表", "client_peers"))
		}
		opts = append(opts,
			huh.NewOption("局域网子网代理 — 暴露内网网段或配置网段映射", "proxy"),
			huh.NewOption("出口节点与 SOCKS5 — 流量出口与本地代理", "gateway"),
			huh.NewOption("端口转发 — 将本机端口转发到虚拟网内服务", "port_forward"),
			huh.NewOption("WireGuard 入口 — 管理手机/WG 客户端接入", "wg"),
			huh.NewOption("高级网络选项 — 魔法 DNS、延迟优先、KCP/QUIC、MTU、压缩", "advanced"),
			huh.NewOption("返回", "back"),
		)

		var section string
		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title(fmt.Sprintf("修改实例 %s（%s）", rec.Meta.Name, roleLabel(rec.Meta.Role))).
					Options(opts...).
					Value(&section),
			),
		)
		if err := form.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return nil
			}
			return err
		}

		switch section {
		case "basic":
			err = editBasic(a, rec)
		case "server_net":
			err = editServerNet(a, rec)
		case "client_peers":
			err = editClientPeers(a, rec)
		case "proxy":
			err = editProxyNetworks(a, rec)
		case "gateway":
			err = editGateway(a, rec)
		case "port_forward":
			err = editPortForwards(a, rec)
		case "wg":
			err = RunWireGuardMenu(a, rec.Meta.Name)
		case "advanced":
			err = editAdvancedFlags(a, rec)
		case "back":
			return nil
		}

		if err != nil && !errors.Is(err, huh.ErrUserAborted) {
			fmt.Println(errStyle.Render("修改失败: " + err.Error()))
			waitEnter()
		}
	}
}

func printEditSummary(rec *config.InstanceRecord) {
	fmt.Println()
	fmt.Printf("%s  %s (%s)\n", titleStyle.Render("当前配置"), rec.Meta.Name, roleLabel(rec.Meta.Role))
	fmt.Printf("  网络: %s | 节点: %s | 虚拟 IP: %s\n", rec.Config.NetworkIdentity.NetworkName, rec.Config.Hostname, describeIPMode(rec.Config))
	if rec.Meta.Role == config.RoleServer {
		fmt.Printf("  保护: %s | 监听: %s\n", protectionLabel(rec.Meta.Protection), strings.Join(rec.Config.Listeners, ", "))
	} else {
		uris := make([]string, 0, len(rec.Config.Peers))
		for _, p := range rec.Config.Peers {
			uris = append(uris, p.URI)
		}
		fmt.Printf("  服务端: %s\n", strings.Join(uris, ", "))
	}
	if len(rec.Config.ProxyNetworks) > 0 {
		fmt.Printf("  子网代理: %s\n", config.FormatProxyNetworks(rec.Config.ProxyNetworks))
	}
	if rec.Config.VpnPortalConfig != nil {
		fmt.Printf("  WireGuard: %s (%d 客户端)\n", rec.Config.VpnPortalConfig.WireguardListen, len(rec.Config.VpnPortalConfig.Clients))
	}
	if rec.Config.Socks5Proxy != "" {
		fmt.Printf("  SOCKS5: %s\n", rec.Config.Socks5Proxy)
	}
	if len(rec.Config.PortForwards) > 0 {
		fmt.Printf("  端口转发: %s\n", config.FormatPortForwards(rec.Config.PortForwards))
	}
	fmt.Println()
}

func editBasic(a *app.App, rec *config.InstanceRecord) error {
	hostname := rec.Config.Hostname
	netName := rec.Config.NetworkIdentity.NetworkName
	secret := rec.Config.NetworkIdentity.NetworkSecret
	ipMode := detectIPMode(rec.Config)
	staticIP := rec.Config.IPv4
	dhcpSubnet := ""
	if s, ok := rec.Config.DHCP.(string); ok {
		dhcpSubnet = s
	}

	ipOpts := []huh.Option[string]{
		huh.NewOption("自动分配 — 由网络自动分配虚拟 IP", string(app.IPModeDHCP)),
		huh.NewOption("手动指定 — 固定本机虚拟 IP 地址", string(app.IPModeStatic)),
	}
	if rec.Meta.Role == config.RoleServer {
		ipOpts = append(ipOpts, huh.NewOption("仅中继 — 不创建虚拟网卡，仅转发流量", string(app.IPModeNoTun)))
	}

	isServer := rec.Meta.Role == config.RoleServer
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("节点名称").Value(&hostname),
			huh.NewInput().Title("网络名称").Value(&netName).Validate(config.ValidateNetworkName),
			huh.NewInput().Title("网络密钥").Value(&secret).Validate(func(s string) error {
				return config.ValidateSecret(s, isServer)
			}),
			huh.NewSelect[string]().Title("虚拟 IP 模式").Options(ipOpts...).Value(&ipMode),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}

	switch app.IPMode(ipMode) {
	case app.IPModeStatic:
		if staticIP == "" {
			staticIP = "10.144.144.1/24"
		}
		if err := huh.NewForm(huh.NewGroup(
			huh.NewInput().Title("指定虚拟 IP").Placeholder("10.144.144.1/24").Value(&staticIP).Validate(validateRequiredIPv4),
		)).Run(); err != nil {
			return err
		}
		rec.Config.IPv4 = strings.TrimSpace(staticIP)
		rec.Config.DHCP = false
		rec.Config.Flags.NoTun = nil
	case app.IPModeDHCP:
		if err := huh.NewForm(huh.NewGroup(
			huh.NewInput().Title("DHCP 初始网段").Placeholder("留空自动分配（多实例自动错开网段）").Value(&dhcpSubnet),
		)).Run(); err != nil {
			return err
		}
		rec.Config.IPv4 = ""
		rec.Config.Flags.NoTun = nil
		if strings.TrimSpace(dhcpSubnet) != "" {
			rec.Config.DHCP = strings.TrimSpace(dhcpSubnet)
		} else if rec.Meta.Role == config.RoleServer {
			if allocated := a.Store.AllocateServerDHCPSubnet(rec.Meta.Name); allocated != "" {
				rec.Config.DHCP = allocated
			} else {
				rec.Config.DHCP = true
			}
		} else {
			rec.Config.DHCP = true
		}
	case app.IPModeNoTun:
		rec.Config.IPv4 = ""
		rec.Config.DHCP = false
		rec.Config.Flags.NoTun = config.BoolPtr(true)
	}

	rec.Config.Hostname = strings.TrimSpace(hostname)
	rec.Config.NetworkIdentity.NetworkName = strings.TrimSpace(netName)
	rec.Config.NetworkIdentity.NetworkSecret = strings.TrimSpace(secret)

	if err := a.UpdateInstance(rec, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("基础配置已保存并生效"))
	return nil
}

func editServerNet(a *app.App, rec *config.InstanceRecord) error {
	protection := string(rec.Meta.Protection)
	if protection == "" {
		protection = string(config.ProtectionPrivate)
	}
	whitelist := ""
	if rec.Config.Flags.RelayNetworkWhitelist != nil {
		whitelist = *rec.Config.Flags.RelayNetworkWhitelist
	}
	relayAll := rec.Config.Flags.RelayAllPeerRPC != nil && *rec.Config.Flags.RelayAllPeerRPC
	portStr := strconv.Itoa(rec.Meta.ListenPort)
	if rec.Meta.ListenPort == 0 {
		portStr = strconv.Itoa(config.DefaultListenPort)
	}
	publicAddr := rec.Meta.PublicAddr
	extraListeners := extractExtraListeners(rec.Config.Listeners, rec.Meta.ListenPort)
	mappedListeners := strings.Join(rec.Config.MappedListeners, ", ")

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("访问权限（谁可以连这台服务端）").
				Options(
					huh.NewOption("私有独享（推荐）— 自己或同组朋友凭网络名和密钥连入，外人全拒", string(config.ProtectionPrivate)),
					huh.NewOption("多网络共用（高级）— 同端口隔开多个互不连通的网做中转", string(config.ProtectionWhitelist)),
				).
				Value(&protection),
			huh.NewInput().Title("主监听端口（TCP+UDP）").Value(&portStr).Validate(validatePortInput),
			huh.NewInput().Title("额外监听地址").Placeholder("可选，如 ws://0.0.0.0:11011, wg://0.0.0.0:11012").Value(&extraListeners),
			huh.NewInput().Title("公网映射监听地址").Placeholder("可选，NAT 转发场景，如 tcp://公网IP:端口").Value(&mappedListeners),
			huh.NewInput().Title("对外公网 IP 或域名").Placeholder("用于生成客户端一键加入口令").Value(&publicAddr),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}

	if protection == string(config.ProtectionWhitelist) {
		if whitelist == "" {
			whitelist = rec.Config.NetworkIdentity.NetworkName
		}
		wlForm := huh.NewForm(huh.NewGroup(
			huh.NewInput().
				Title("允许中继的网络白名单").
				Placeholder("多个网络名用空格分隔，禁止填写 *").
				Value(&whitelist).
				Validate(func(s string) error {
					_, err := config.ValidateWhitelist(s)
					return err
				}),
			huh.NewConfirm().
				Title("允许陌生网络借本机打洞？（个人自用建议关闭）").
				Affirmative("开启").
				Negative("关闭").
				Value(&relayAll),
		))
		if err := wlForm.Run(); err != nil {
			return err
		}
		cleanWL, err := config.ValidateWhitelist(whitelist)
		if err != nil {
			return err
		}
		rec.Meta.Protection = config.ProtectionWhitelist
		rec.Config.Flags.PrivateMode = config.BoolPtr(false)
		rec.Config.Flags.RelayNetworkWhitelist = config.StrPtr(cleanWL)
		rec.Config.Flags.RelayAllPeerRPC = config.BoolPtr(relayAll)
	} else {
		rec.Meta.Protection = config.ProtectionPrivate
		rec.Config.Flags.PrivateMode = config.BoolPtr(true)
		rec.Config.Flags.RelayNetworkWhitelist = config.StrPtr("")
		rec.Config.Flags.RelayAllPeerRPC = config.BoolPtr(false)
	}

	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	extraList, err := parseURIList(extraListeners)
	if err != nil {
		return err
	}
	mappedList, err := parseURIList(mappedListeners)
	if err != nil {
		return err
	}
	oldPort := rec.Meta.ListenPort
	oldPub := rec.Meta.PublicAddr
	rec.Meta.ListenPort = port
	rec.Meta.PublicAddr = strings.TrimSpace(publicAddr)
	rec.Config.Listeners = config.BuildServerListeners(port, extraList...)
	rec.Config.MappedListeners = mappedList

	if err := a.UpdateInstance(rec, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("服务端保护与监听配置已更新"))
	if oldPort != port || oldPub != rec.Meta.PublicAddr {
		fmt.Println(warnStyle.Render("监听端口或公网地址已变更，请同步更新已有客户端配置:"))
		PrintServerAccessInfo(rec)
	}
	return nil
}

func editClientPeers(a *app.App, rec *config.InstanceRecord) error {
	existing := make([]string, 0, len(rec.Config.Peers))
	for _, p := range rec.Config.Peers {
		existing = append(existing, p.URI)
	}
	raw := strings.Join(existing, ", ")
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("服务端地址列表").
			Placeholder("逗号或空格分隔，如 1.2.3.4:11010 或 tcp://1.2.3.4:11010").
			Value(&raw).
			Validate(func(s string) error {
				_, err := config.NormalizePeerURIs(s)
				return err
			}),
	))
	if err := form.Run(); err != nil {
		return err
	}
	uris, err := config.NormalizePeerURIs(raw)
	if err != nil {
		return err
	}
	peers := make([]config.PeerConfig, 0, len(uris))
	for _, u := range uris {
		peers = append(peers, config.PeerConfig{URI: u})
	}
	rec.Config.Peers = peers
	if err := a.UpdateInstance(rec, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("服务端地址已更新"))
	return nil
}

func editProxyNetworks(a *app.App, rec *config.InstanceRecord) error {
	raw := config.FormatProxyNetworks(rec.Config.ProxyNetworks)
	placeholder := "留空关闭；如 192.168.1.0/24（网段冲突可用 192.168.1.0/24->10.200.1.0/24）"
	if detected := runtime.DetectLocalLANSubnets(); len(detected) > 0 {
		placeholder = fmt.Sprintf("留空关闭；检测到本机内网: %s", strings.Join(detected, ", "))
	}
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("局域网子网代理").
			Placeholder(placeholder).
			Value(&raw).
			Validate(func(s string) error {
				_, err := config.ParseProxyNetworks(s)
				return err
			}),
	))
	if err := form.Run(); err != nil {
		return err
	}
	proxies, err := config.ParseProxyNetworks(raw)
	if err != nil {
		return err
	}
	rec.Config.ProxyNetworks = proxies
	if err := a.UpdateInstance(rec, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("子网代理配置已更新"))
	return nil
}

func editGateway(a *app.App, rec *config.InstanceRecord) error {
	enableExit := rec.Config.Flags.EnableExitNode != nil && *rec.Config.Flags.EnableExitNode
	exitNodesRaw := strings.Join(rec.Config.ExitNodes, ", ")
	socks5Raw := rec.Config.Socks5Proxy

	form := huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("允许本机作为出口节点（让其他节点经本机访问外网）").
			Affirmative("开启").
			Negative("关闭").
			Value(&enableExit),
		huh.NewInput().
			Title("指定出口节点虚拟 IP").
			Placeholder("可选，让本机流量经指定节点上网，如 10.126.126.1").
			Value(&exitNodesRaw).
			Validate(func(s string) error {
				_, err := config.ValidateExitNodes(s)
				return err
			}),
		huh.NewInput().
			Title("SOCKS5 代理监听地址").
			Placeholder("留空关闭；填 1080 或 127.0.0.1:1080").
			Value(&socks5Raw).
			Validate(func(s string) error {
				_, err := config.NormalizeSocks5Proxy(s)
				return err
			}),
	))
	if err := form.Run(); err != nil {
		return err
	}

	if enableExit {
		rec.Config.Flags.EnableExitNode = config.BoolPtr(true)
	} else {
		rec.Config.Flags.EnableExitNode = nil
	}
	exits, err := config.ValidateExitNodes(exitNodesRaw)
	if err != nil {
		return err
	}
	s5, err := config.NormalizeSocks5Proxy(socks5Raw)
	if err != nil {
		return err
	}
	rec.Config.ExitNodes = exits
	rec.Config.Socks5Proxy = s5

	if err := a.UpdateInstance(rec, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("出口节点与 SOCKS5 配置已更新"))
	return nil
}

func editPortForwards(a *app.App, rec *config.InstanceRecord) error {
	raw := config.FormatPortForwards(rec.Config.PortForwards)
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("端口转发规则").
			Placeholder("留空关闭；示例: tcp:0.0.0.0:8080->10.126.126.2:80（多条逗号分隔）").
			Value(&raw).
			Validate(func(s string) error {
				_, err := config.ParsePortForwardList(s)
				return err
			}),
	))
	if err := form.Run(); err != nil {
		return err
	}
	pfs, err := config.ParsePortForwardList(raw)
	if err != nil {
		return err
	}
	rec.Config.PortForwards = pfs
	if err := a.UpdateInstance(rec, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("端口转发配置已更新"))
	return nil
}

func editAdvancedFlags(a *app.App, rec *config.InstanceRecord) error {
	f := rec.Config.Flags
	acceptDNS := f.AcceptDNS != nil && *f.AcceptDNS
	latencyFirst := f.LatencyFirst != nil && *f.LatencyFirst
	udpBroadcast := f.EnableUDPBroadcastRelay != nil && *f.EnableUDPBroadcastRelay
	disableP2P := f.DisableP2P != nil && *f.DisableP2P
	kcpProxy := f.EnableKCPProxy != nil && *f.EnableKCPProxy
	quicProxy := f.EnableQUICProxy != nil && *f.EnableQUICProxy
	compress := "None"
	if f.DataCompressAlgo != nil && *f.DataCompressAlgo != "" {
		compress = *f.DataCompressAlgo
	}
	mtuStr := ""
	if f.MTU != nil {
		mtuStr = strconv.FormatUint(uint64(*f.MTU), 10)
	}

	form := huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("魔法 DNS — 允许直接用节点名互相访问").
			Affirmative("开启").Negative("关闭").Value(&acceptDNS),
		huh.NewConfirm().
			Title("延迟优先 — 优先选择延迟更低的中继/路径（游戏联机推荐）").
			Affirmative("开启").Negative("关闭").Value(&latencyFirst),
		huh.NewConfirm().
			Title("UDP 广播转发 — 方便局域网联机游戏自动发现房间").
			Affirmative("开启").Negative("关闭").Value(&udpBroadcast),
		huh.NewConfirm().
			Title("禁用 P2P — 强制所有流量经服务端中继").
			Affirmative("开启").Negative("关闭").Value(&disableP2P),
		huh.NewConfirm().
			Title("KCP 代理 — 弱网/丢包环境优化 TCP 传输").
			Affirmative("开启").Negative("关闭").Value(&kcpProxy),
		huh.NewConfirm().
			Title("QUIC 代理 — 使用 QUIC 承载 TCP 连接").
			Affirmative("开启").Negative("关闭").Value(&quicProxy),
		huh.NewSelect[string]().
			Title("数据压缩").
			Options(
				huh.NewOption("关闭（默认，CPU 占用最低）", "None"),
				huh.NewOption("Zstd（节省带宽）", "Zstd"),
			).
			Value(&compress),
		huh.NewInput().
			Title("自定义 MTU").
			Placeholder("留空使用默认 1380（范围 576-9000）").
			Value(&mtuStr).
			Validate(func(s string) error {
				s = strings.TrimSpace(s)
				if s == "" {
					return nil
				}
				v, err := strconv.Atoi(s)
				if err != nil || v < 576 || v > 9000 {
					return errors.New("MTU 须为 576-9000 的整数")
				}
				return nil
			}),
	))
	if err := form.Run(); err != nil {
		return err
	}

	rec.Config.Flags.AcceptDNS = optionalTrue(acceptDNS)
	rec.Config.Flags.LatencyFirst = optionalTrue(latencyFirst)
	rec.Config.Flags.EnableUDPBroadcastRelay = optionalTrue(udpBroadcast)
	rec.Config.Flags.DisableP2P = optionalTrue(disableP2P)
	rec.Config.Flags.EnableKCPProxy = optionalTrue(kcpProxy)
	rec.Config.Flags.EnableQUICProxy = optionalTrue(quicProxy)
	if compress == "Zstd" {
		rec.Config.Flags.DataCompressAlgo = config.StrPtr("Zstd")
	} else {
		rec.Config.Flags.DataCompressAlgo = nil
	}
	if strings.TrimSpace(mtuStr) != "" {
		v, _ := strconv.ParseUint(strings.TrimSpace(mtuStr), 10, 32)
		rec.Config.Flags.MTU = config.Uint32Ptr(uint32(v))
	} else {
		rec.Config.Flags.MTU = nil
	}

	if err := a.UpdateInstance(rec, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("高级网络选项已更新"))
	return nil
}

func optionalTrue(v bool) *bool {
	if v {
		return config.BoolPtr(true)
	}
	return nil
}

func detectIPMode(cfg *config.EasyTierConfig) string {
	if cfg.Flags.NoTun != nil && *cfg.Flags.NoTun {
		return string(app.IPModeNoTun)
	}
	if cfg.IPv4 != "" {
		return string(app.IPModeStatic)
	}
	return string(app.IPModeDHCP)
}

func describeIPMode(cfg *config.EasyTierConfig) string {
	if cfg.Flags.NoTun != nil && *cfg.Flags.NoTun {
		return "仅中继"
	}
	if cfg.IPv4 != "" {
		return cfg.IPv4 + "（手动）"
	}
	if s, ok := cfg.DHCP.(string); ok && s != "" {
		return "自动分配 (" + s + ")"
	}
	return "自动分配"
}

func extractExtraListeners(listeners []string, mainPort int) string {
	if mainPort == 0 {
		mainPort = config.DefaultListenPort
	}
	mainTCP := fmt.Sprintf("tcp://0.0.0.0:%d", mainPort)
	mainUDP := fmt.Sprintf("udp://0.0.0.0:%d", mainPort)
	var extra []string
	for _, l := range listeners {
		if l == mainTCP || l == mainUDP {
			continue
		}
		extra = append(extra, l)
	}
	return strings.Join(extra, ", ")
}

func parseURIList(raw string) ([]string, error) {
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
