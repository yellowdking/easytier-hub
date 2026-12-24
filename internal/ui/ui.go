package ui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/installer"
	"github.com/yellowdking/easytier-hub/internal/runtime"
	"github.com/yellowdking/easytier-hub/internal/share"
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	okStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	warnStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	errStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
)

func RunMainMenu(ctx context.Context, a *app.App) error {
	for {
		printHeader(a)
		var action string
		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("选择操作").
					Options(
						huh.NewOption("配置服务端", "server"),
						huh.NewOption("配置客户端", "client"),
						huh.NewOption("查看状态", "status"),
						huh.NewOption("管理实例", "manage"),
						huh.NewOption("安装 / 升级核心", "install"),
						huh.NewOption("卸载", "uninstall"),
						huh.NewOption("退出", "exit"),
					).
					Value(&action),
			),
		)
		if err := form.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return nil
			}
			return err
		}

		var err error
		switch action {
		case "server":
			err = RunServerWizard(ctx, a)
		case "client":
			err = RunClientWizard(ctx, a)
		case "status":
			err = RunStatusView(a)
		case "manage":
			err = RunManageView(a)
		case "install":
			err = RunInstallWizard(ctx, a)
		case "uninstall":
			err = RunUninstallWizard(a)
		case "exit":
			return nil
		}

		if err != nil && !errors.Is(err, huh.ErrUserAborted) {
			fmt.Println(errStyle.Render("错误: " + err.Error()))
		}
		waitEnter()
	}
}

func RunServerWizard(ctx context.Context, a *app.App) error {
	instanceName := "default"
	hostname := app.DefaultHostname()
	networkName := ""
	networkSecret := ""
	protection := string(config.ProtectionPrivate)
	whitelist := ""
	relayAllRPC := false
	portStr := strconv.Itoa(config.DefaultListenPort)
	publicAddr := runtime.DetectPublicIP(ctx)
	ipMode := string(app.IPModeDHCP)
	staticIP := "10.144.144.1/24"
	proxyCIDRs := ""

	baseForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("实例名称").
				Placeholder("default").
				Value(&instanceName).
				Validate(config.ValidateInstanceName),
			huh.NewInput().
				Title("节点名称").
				Placeholder(hostname).
				Value(&hostname),
			huh.NewInput().
				Title("网络名称").
				Placeholder("my-network").
				Value(&networkName).
				Validate(config.ValidateNetworkName),
			huh.NewInput().
				Title("网络密钥").
				Placeholder("留空自动生成").
				Value(&networkSecret).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return nil
					}
					return config.ValidateSecret(s, true)
				}),
			huh.NewSelect[string]().
				Title("访问保护").
				Options(
					huh.NewOption("仅本网络", string(config.ProtectionPrivate)),
					huh.NewOption("网络白名单", string(config.ProtectionWhitelist)),
				).
				Value(&protection),
		),
	)
	if err := baseForm.Run(); err != nil {
		return err
	}

	if protection == string(config.ProtectionWhitelist) {
		whitelist = networkName
		wlForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("允许中继的网络白名单").
					Placeholder("多个网络名用空格分隔").
					Value(&whitelist).
					Validate(func(s string) error {
						_, err := config.ValidateWhitelist(s)
						return err
					}),
				huh.NewConfirm().
					Title("协助白名单外节点打洞").
					Affirmative("开启").
					Negative("关闭").
					Value(&relayAllRPC),
			),
		)
		if err := wlForm.Run(); err != nil {
			return err
		}
	}

	netForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("监听端口").
				Placeholder("11010").
				Value(&portStr).
				Validate(func(s string) error {
					p, err := strconv.Atoi(strings.TrimSpace(s))
					if err != nil {
						return errors.New("请输入有效端口号")
					}
					return config.ValidatePort(p)
				}),
			huh.NewInput().
				Title("对外公网 IP 或域名").
				Placeholder("用于生成客户端加入口令").
				Value(&publicAddr),
			huh.NewSelect[string]().
				Title("虚拟 IP").
				Options(
					huh.NewOption("自动分配", string(app.IPModeDHCP)),
					huh.NewOption("手动指定", string(app.IPModeStatic)),
					huh.NewOption("仅中继", string(app.IPModeNoTun)),
				).
				Value(&ipMode),
			huh.NewInput().
				Title("局域网子网代理").
				Placeholder("可选，如 192.168.1.0/24").
				Value(&proxyCIDRs).
				Validate(func(s string) error {
					_, err := config.ValidateCIDRList(s)
					return err
				}),
		),
	)
	if err := netForm.Run(); err != nil {
		return err
	}

	if ipMode == string(app.IPModeStatic) {
		ipForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("指定虚拟 IP").
					Placeholder("10.144.144.1/24").
					Value(&staticIP).
					Validate(func(s string) error {
						if strings.TrimSpace(s) == "" {
							return errors.New("不能为空")
						}
						return config.ValidateIPv4(s)
					}),
			),
		)
		if err := ipForm.Run(); err != nil {
			return err
		}
	}

	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	res, err := a.ApplyServer(ctx, app.ServerInput{
		InstanceName:    instanceName,
		Hostname:        hostname,
		NetworkName:     networkName,
		NetworkSecret:   networkSecret,
		Protection:      config.ProtectionMode(protection),
		Whitelist:       whitelist,
		RelayAllPeerRPC: relayAllRPC,
		ListenPort:      port,
		PublicAddr:      publicAddr,
		IPMode:          app.IPMode(ipMode),
		StaticIPv4:      staticIP,
		ProxyCIDRs:      proxyCIDRs,
	}, printProgress)
	if err != nil {
		return err
	}

	PrintServerResult(res)
	return nil
}

func RunClientWizard(ctx context.Context, a *app.App) error {
	mode := "token"
	modeForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("连接方式").
				Options(
					huh.NewOption("使用加入口令", "token"),
					huh.NewOption("手动输入", "manual"),
				).
				Value(&mode),
		),
	)
	if err := modeForm.Run(); err != nil {
		return err
	}

	in := app.ClientInput{
		InstanceName: "default",
		Hostname:     app.DefaultHostname(),
		IPMode:       app.IPModeDHCP,
	}

	if mode == "token" {
		tokForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("加入口令").
					Placeholder("ethub://v1....").
					Value(&in.Token).
					Validate(func(s string) error {
						_, err := share.Decode(s)
						return err
					}),
			),
		)
		if err := tokForm.Run(); err != nil {
			return err
		}
	} else {
		manualForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("服务端地址").
					Placeholder("IP:端口 或 tcp://IP:端口").
					Value(&in.PeersRaw).
					Validate(func(s string) error {
						_, err := config.NormalizePeerURIs(s)
						return err
					}),
				huh.NewInput().
					Title("网络名称").
					Placeholder("my-network").
					Value(&in.NetworkName).
					Validate(config.ValidateNetworkName),
				huh.NewInput().
					Title("网络密钥").
					Placeholder("输入服务端密钥").
					Value(&in.NetworkSecret).
					Validate(func(s string) error {
						return config.ValidateSecret(s, false)
					}),
			),
		)
		if err := manualForm.Run(); err != nil {
			return err
		}
	}

	ipMode := string(app.IPModeDHCP)
	staticIP := "10.144.144.2/24"
	optForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("实例名称").
				Placeholder("default").
				Value(&in.InstanceName).
				Validate(config.ValidateInstanceName),
			huh.NewInput().
				Title("节点名称").
				Placeholder(in.Hostname).
				Value(&in.Hostname),
			huh.NewSelect[string]().
				Title("虚拟 IP").
				Options(
					huh.NewOption("自动分配", string(app.IPModeDHCP)),
					huh.NewOption("手动指定", string(app.IPModeStatic)),
				).
				Value(&ipMode),
			huh.NewInput().
				Title("局域网子网代理").
				Placeholder("可选，如 192.168.10.0/24").
				Value(&in.ProxyCIDRs).
				Validate(func(s string) error {
					_, err := config.ValidateCIDRList(s)
					return err
				}),
		),
	)
	if err := optForm.Run(); err != nil {
		return err
	}
	in.IPMode = app.IPMode(ipMode)
	if in.IPMode == app.IPModeStatic {
		ipForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("指定虚拟 IP").
					Placeholder("10.144.144.2/24").
					Value(&staticIP).
					Validate(func(s string) error {
						if strings.TrimSpace(s) == "" {
							return errors.New("不能为空")
						}
						return config.ValidateIPv4(s)
					}),
			),
		)
		if err := ipForm.Run(); err != nil {
			return err
		}
		in.StaticIPv4 = staticIP
	}

	res, err := a.ApplyClient(ctx, in, printProgress)
	if err != nil {
		return err
	}
	fmt.Println(okStyle.Render(fmt.Sprintf("客户端 %s 已启动", res.Record.Meta.Name)))
	return nil
}

func RunStatusView(a *app.App) error {
	rec, err := pickInstance(a)
	if err != nil {
		return err
	}
	if rec == nil {
		fmt.Println(warnStyle.Render("暂无已配置实例"))
		return nil
	}
	PrintInstanceStatus(a, rec)
	return nil
}

func RunManageView(a *app.App) error {
	rec, err := pickInstance(a)
	if err != nil {
		return err
	}
	if rec == nil {
		fmt.Println(warnStyle.Render("暂无已配置实例"))
		return nil
	}

	options := []huh.Option[string]{
		huh.NewOption("重启", "restart"),
		huh.NewOption("停止", "stop"),
		huh.NewOption("启动", "start"),
		huh.NewOption("查看日志", "logs"),
	}
	if rec.Meta.Role == config.RoleServer {
		options = append(options, huh.NewOption("查看加入命令", "token"))
	}
	options = append(options,
		huh.NewOption("删除实例", "delete"),
		huh.NewOption("返回", "back"),
	)

	var act string
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title(fmt.Sprintf("管理实例: %s (%s)", rec.Meta.Name, roleLabel(rec.Meta.Role))).
				Options(options...).
				Value(&act),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}

	switch act {
	case "restart":
		if err := a.Svc.Restart(rec.Meta.Name); err != nil {
			return err
		}
		fmt.Println(okStyle.Render("已重启"))
	case "stop":
		if err := a.Svc.Stop(rec.Meta.Name); err != nil {
			return err
		}
		fmt.Println(okStyle.Render("已停止"))
	case "start":
		if err := a.Svc.Start(rec.Meta.Name); err != nil {
			return err
		}
		fmt.Println(okStyle.Render("已启动"))
	case "logs":
		logs, err := a.Svc.Logs(rec.Meta.Name, 40)
		if err != nil && logs == "" {
			return err
		}
		fmt.Println(logs)
	case "token":
		tok, err := app.BuildJoinToken(rec)
		if err != nil {
			return err
		}
		fmt.Println("加入命令:")
		fmt.Println("  easytier-hub join " + tok)
	case "delete":
		confirm := false
		cForm := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title(fmt.Sprintf("确认删除实例 %s？", rec.Meta.Name)).
					Affirmative("删除").
					Negative("取消").
					Value(&confirm),
			),
		)
		if err := cForm.Run(); err != nil {
			return err
		}
		if confirm {
			if err := a.RemoveInstance(rec.Meta.Name); err != nil {
				return err
			}
			fmt.Println(okStyle.Render("已删除"))
		}
	}
	return nil
}

func RunInstallWizard(ctx context.Context, a *app.App) error {
	version := "latest"
	mirror := ""
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("目标版本").
				Placeholder("latest 或 v2.7.2").
				Value(&version),
			huh.NewInput().
				Title("下载加速前缀").
				Placeholder("可选，留空直连 GitHub").
				Value(&mirror),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}
	res, err := installer.Install(ctx, installer.Options{
		Version: strings.TrimSpace(version),
		Mirror:  strings.TrimSpace(mirror),
		BinDir:  a.BinDir,
	}, printProgress)
	if err != nil {
		return err
	}
	fmt.Println(okStyle.Render("已安装核心 " + res.Version))

	records, _ := a.Store.List()
	for _, r := range records {
		if a.Svc.IsActive(r.Meta.Name) {
			printProgress("重启运行中的实例 " + r.Meta.Name + " ...")
			if err := a.Svc.Restart(r.Meta.Name); err != nil {
				fmt.Println(errStyle.Render(fmt.Sprintf("重启 %s 失败: %v", r.Meta.Name, err)))
			}
		}
	}
	return nil
}

func RunUninstallWizard(a *app.App) error {
	confirm := false
	purge := false
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title("确认卸载 EasyTier 核心与服务？").
				Affirmative("卸载").
				Negative("取消").
				Value(&confirm),
			huh.NewConfirm().
				Title("同时删除所有配置文件").
				Affirmative("删除").
				Negative("保留").
				Value(&purge),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}
	if !confirm {
		return nil
	}
	if err := a.Uninstall(purge); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("卸载完成"))
	return nil
}

func PrintServerResult(res *app.ApplyResult) {
	fmt.Println()
	fmt.Println(okStyle.Render(fmt.Sprintf("服务端 %s 已启动", res.Record.Meta.Name)))
	fmt.Printf("网络名称: %s\n", res.Record.Config.NetworkIdentity.NetworkName)
	fmt.Printf("网络密钥: %s\n", res.Record.Config.NetworkIdentity.NetworkSecret)
	fmt.Printf("保护模式: %s\n", protectionLabel(res.Record.Meta.Protection))
	fmt.Printf("监听地址: %s\n", strings.Join(res.Record.Config.Listeners, ", "))
	if res.JoinCommand != "" {
		fmt.Println()
		fmt.Println("客户端一键加入:")
		fmt.Println("  " + res.JoinCommand)
	}
}

func PrintInstanceStatus(a *app.App, rec *config.InstanceRecord) {
	state := a.Svc.State(rec.Meta.Name)
	stateText := errStyle.Render(state)
	if state == "active" {
		stateText = okStyle.Render("运行中")
	}
	fmt.Printf("\n实例: %s | 角色: %s | 状态: %s\n", rec.Meta.Name, roleLabel(rec.Meta.Role), stateText)
	fmt.Printf("网络: %s", rec.Config.NetworkIdentity.NetworkName)
	if rec.Meta.Role == config.RoleServer {
		fmt.Printf(" | 保护: %s | 监听: %s", protectionLabel(rec.Meta.Protection), strings.Join(rec.Config.Listeners, ", "))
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

func pickInstance(a *app.App) (*config.InstanceRecord, error) {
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
		if a.Svc.IsActive(r.Meta.Name) {
			state = "运行中"
		}
		label := fmt.Sprintf("%s (%s · %s)", r.Meta.Name, roleLabel(r.Meta.Role), state)
		opts = append(opts, huh.NewOption(label, r.Meta.Name))
	}
	var chosen string
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("选择实例").
				Options(opts...).
				Value(&chosen),
		),
	)
	if err := form.Run(); err != nil {
		return nil, err
	}
	return a.Store.Load(chosen)
}

func printHeader(a *app.App) {
	fmt.Println()
	fmt.Println(titleStyle.Render("EasyTier Hub"))
	coreStatus := "未安装"
	if ver, err := installer.InstalledVersion(a.BinDir); err == nil && ver != "" {
		coreStatus = ver
	}
	records, _ := a.Store.List()
	active := 0
	for _, r := range records {
		if a.Svc.IsActive(r.Meta.Name) {
			active++
		}
	}
	fmt.Println(dimStyle.Render(fmt.Sprintf("核心: %s | 实例: %d/%d 运行中", coreStatus, active, len(records))))
	fmt.Println()
}

func roleLabel(r config.Role) string {
	if r == config.RoleServer {
		return "服务端"
	}
	return "客户端"
}

func protectionLabel(p config.ProtectionMode) string {
	if p == config.ProtectionWhitelist {
		return "网络白名单"
	}
	return "仅本网络"
}

func printProgress(msg string) {
	fmt.Println(dimStyle.Render("-> " + msg))
}

func waitEnter() {
	fmt.Print(dimStyle.Render("\n按回车继续..."))
	_, _ = bufio.NewReader(os.Stdin).ReadBytes('\n')
}
