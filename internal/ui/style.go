package ui

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/installer"
	"github.com/yellowdking/easytier-hub/internal/runtime"
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	okStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	warnStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	errStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
)

func printHeader(a *app.App) {
	fmt.Println()
	fmt.Println(titleStyle.Render("EasyTier Hub"))
	coreStatus := "未安装"
	if ver, err := installer.InstalledVersion(a.BinDir); err == nil && ver != "" {
		coreStatus = strings.TrimPrefix(ver, "easytier-core ")
	}
	records, _ := a.Store.List()
	active := 0
	for _, r := range records {
		if a.Runner.IsActive(r.Meta.Name) {
			active++
		}
	}
	fmt.Println(dimStyle.Render(fmt.Sprintf("核心: %s | 实例: %d/%d 运行中", coreStatus, active, len(records))))
	fmt.Println()
}

func PrintServerResult(res *app.ApplyResult) {
	fmt.Println()
	fmt.Println(okStyle.Render(fmt.Sprintf("服务端 %s 已启动（节点: %s）", res.Record.Meta.Name, res.Record.Config.Hostname)))
	fmt.Printf("访问权限: %s\n", protectionLabel(res.Record.Meta.Protection))
	fmt.Printf("监听地址: %s\n", strings.Join(res.Record.Config.Listeners, ", "))
	if s, ok := res.Record.Config.DHCP.(string); ok && s != "" {
		fmt.Printf("虚拟网段: %s（已自动错开本机已有网段）\n", s)
	}
	if res.Record.Config.Flags.EnableUDPBroadcastRelay != nil && *res.Record.Config.Flags.EnableUDPBroadcastRelay {
		fmt.Println("联机优化: 已开启（延迟优先 + 局域网广播转发）")
	}
	if res.Record.Config.VpnPortalConfig != nil {
		fmt.Printf("WireGuard: %s\n", res.Record.Config.VpnPortalConfig.WireguardListen)
	}
	PrintServerAccessInfo(res.Record)
}

func PrintServerAccessInfo(rec *config.InstanceRecord) {
	if rec == nil || rec.Meta == nil || rec.Meta.Role != config.RoleServer {
		return
	}
	port := rec.Meta.ListenPort
	if port == 0 {
		port = config.DefaultListenPort
	}
	peers := config.BuildServerPublicPeers(rec.Meta.PublicAddr, port)
	tok, _ := app.BuildJoinToken(rec)

	fmt.Println()
	if tok != "" {
		fmt.Println(titleStyle.Render("Linux 节点一键加入（家服 / 其他服务器）:"))
		fmt.Println("  easytier-hub join " + tok)
		fmt.Println()
	}
	fmt.Println(titleStyle.Render("手机 / 电脑 EasyTier App 接入参数（直连 / 朋友联机）:"))
	fmt.Printf("  网络名称: %s\n", rec.Config.NetworkIdentity.NetworkName)
	fmt.Printf("  网络密钥: %s\n", rec.Config.NetworkIdentity.NetworkSecret)
	if len(peers) > 0 {
		fmt.Printf("  服务器地址: %s\n", strings.Join(peers, "  或  "))
	} else {
		fmt.Printf("  监听端口: %d（请填本机公网 IP:%d）\n", port, port)
	}
}

func PrintInstanceStatus(a *app.App, rec *config.InstanceRecord) {
	state := a.Runner.State(rec.Meta.Name)
	stateText := errStyle.Render(state)
	if state == "active" {
		stateText = okStyle.Render("运行中")
	}
	fmt.Printf("\n实例: %s | 角色: %s | 状态: %s\n", rec.Meta.Name, roleLabel(rec.Meta.Role), stateText)
	fmt.Printf("网络: %s", rec.Config.NetworkIdentity.NetworkName)
	if rec.Meta.Role == config.RoleServer {
		fmt.Printf(" | 保护: %s | 监听: %s", protectionLabel(rec.Meta.Protection), strings.Join(rec.Config.Listeners, ", "))
	}
	if rec.Config.VpnPortalConfig != nil {
		fmt.Printf(" | WireGuard: %s (%d 客户端)", rec.Config.VpnPortalConfig.WireguardListen, len(rec.Config.VpnPortalConfig.Clients))
	}
	if rec.Config.Socks5Proxy != "" {
		fmt.Printf(" | SOCKS5: %s", rec.Config.Socks5Proxy)
	}
	fmt.Println()
	if state != "active" {
		return
	}
	if peers, err := runtime.PeerTable(a.BinDir, rec.Meta.RPCPortal); err == nil && peers != "" {
		fmt.Println("\n节点:")
		fmt.Println(peers)
	} else if err != nil {
		fmt.Println(warnStyle.Render("查询节点失败: " + err.Error()))
	}
	if routes, err := runtime.RouteTable(a.BinDir, rec.Meta.RPCPortal); err == nil && routes != "" {
		fmt.Println("\n路由:")
		fmt.Println(routes)
	}
}

func pickInstance(a *app.App, title string) (*config.InstanceRecord, error) {
	records, err := a.Store.List()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}
	if len(records) == 1 {
		return records[0], nil
	}
	opts := make([]huh.Option[string], 0, len(records))
	for _, r := range records {
		state := "已停止"
		if a.Runner.IsActive(r.Meta.Name) {
			state = "运行中"
		}
		label := fmt.Sprintf("%s（%s · %s · %s）", r.Meta.Name, roleLabel(r.Meta.Role), r.Config.NetworkIdentity.NetworkName, state)
		opts = append(opts, huh.NewOption(label, r.Meta.Name))
	}
	var chosen string
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(title).
				Options(opts...).
				Value(&chosen),
		),
	)
	if err := form.Run(); err != nil {
		return nil, err
	}
	return a.Store.Load(chosen)
}

func roleLabel(r config.Role) string {
	if r == config.RoleServer {
		return "服务端"
	}
	return "客户端"
}

func protectionLabel(p config.ProtectionMode) string {
	if p == config.ProtectionWhitelist {
		return "多网络共用（白名单）"
	}
	return "私有独享（仅本网络）"
}

func printProgress(msg string) {
	fmt.Println(dimStyle.Render("-> " + msg))
}

func waitEnter() {
	fmt.Print(dimStyle.Render("\n按回车继续..."))
	_, _ = bufio.NewReader(os.Stdin).ReadBytes('\n')
}
