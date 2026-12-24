package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/runtime"
)

func RunServerWizard(ctx context.Context, a *app.App) error {
	instanceName := "default"
	hostname := app.DefaultHostname()
	networkName := ""
	networkSecret := ""
	protection := string(config.ProtectionPrivate)
	whitelist := ""
	relayAllRPC := false
	publicAddr := runtime.DetectPublicIP(ctx)
	ipMode := string(app.IPModeDHCP)
	staticIP := "10.144.144.1/24"
	proxyCIDRs := ""
	gameOptimize := false
	enableWG := false
	wgPortStr := strconv.Itoa(config.DefaultWireGuardPort)

	baseForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("实例名称（本机配置标识，多开时需不同）").
				Placeholder("default").
				Value(&instanceName).
				Validate(config.ValidateInstanceName),
			huh.NewInput().
				Title("节点名称（组网列表中显示的本机设备名）").
				Placeholder(hostname).
				Value(&hostname),
			huh.NewInput().
				Title("网络名称（同一组网两端必须一致）").
				Placeholder("my-network").
				Value(&networkName).
				Validate(config.ValidateNetworkName),
			huh.NewInput().
				Title("网络密钥").
				Placeholder("留空自动生成随机密钥").
				Value(&networkSecret).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return nil
					}
					return config.ValidateSecret(s, true)
				}),
			huh.NewSelect[string]().
				Title("访问权限（谁可以连这台服务端）").
				Options(
					huh.NewOption("私有独享（推荐）— 自己或同组朋友凭网络名和密钥连入，外人全拒", string(config.ProtectionPrivate)),
					huh.NewOption("多网络共用（高级）— 同端口隔开多个互不连通的网做中转", string(config.ProtectionWhitelist)),
				).
				Value(&protection),
		),
	)
	if err := baseForm.Run(); err != nil {
		return err
	}

	if a.Store.Exists(instanceName) {
		overwrite := false
		if err := huh.NewForm(huh.NewGroup(
			huh.NewConfirm().
				Title(fmt.Sprintf("本机已存在实例 %q，是否覆盖原配置？", instanceName)).
				Affirmative("覆盖").
				Negative("取消").
				Value(&overwrite),
		)).Run(); err != nil {
			return err
		}
		if !overwrite {
			return nil
		}
	}

	if protection == string(config.ProtectionWhitelist) {
		whitelist = networkName
		wlForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("允许共用的网络名白名单").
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
					Value(&relayAllRPC),
			),
		)
		if err := wlForm.Run(); err != nil {
			return err
		}
	}

	portStr := strconv.Itoa(a.Store.AllocateServerListenPort(instanceName))
	netForm := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("监听端口（TCP+UDP）").
				Placeholder(portStr).
				Value(&portStr).
				Validate(validatePortInput),
			huh.NewInput().
				Title("对外公网 IP 或域名").
				Placeholder("用于生成客户端一键加入口令").
				Value(&publicAddr),
			huh.NewSelect[string]().
				Title("虚拟 IP").
				Options(
					huh.NewOption("自动分配（推荐）— 自动分配虚拟 IP，多实例自动错开网段", string(app.IPModeDHCP)),
					huh.NewOption("手动指定 — 固定本机虚拟 IP 地址", string(app.IPModeStatic)),
					huh.NewOption("仅中继 — 不建网卡仅转发（需开 WireGuard 请选自动分配）", string(app.IPModeNoTun)),
				).
				Value(&ipMode),
			huh.NewInput().
				Title("局域网子网代理").
				Placeholder("可选，如 192.168.1.0/24（公网服务端一般留空，在家里服务器填）").
				Value(&proxyCIDRs).
				Validate(func(s string) error {
					_, err := config.ParseProxyNetworks(s)
					return err
				}),
			huh.NewConfirm().
				Title("开启游戏联机优化（延迟优先 + 局域网广播转发，适合建房联机）").
				Affirmative("开启").
				Negative("暂不开启").
				Value(&gameOptimize),
			huh.NewConfirm().
				Title("开启 WireGuard 入口（供手机直接用 WireGuard 扫码连入）").
				Affirmative("开启").
				Negative("暂不开启").
				Value(&enableWG),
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
					Validate(validateRequiredIPv4),
			),
		)
		if err := ipForm.Run(); err != nil {
			return err
		}
	}

	wgPort := 0
	wgDefaultClient := ""
	if enableWG {
		wgPortStr = strconv.Itoa(a.Store.AllocateWireGuardPort(instanceName))
		wgDefaultClient = "phone"
		wgForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("WireGuard 监听端口（UDP）").
					Placeholder(wgPortStr).
					Value(&wgPortStr).
					Validate(validatePortInput),
				huh.NewInput().
					Title("首个 WireGuard 客户端名称（用于立即生成配置与二维码）").
					Placeholder("phone").
					Value(&wgDefaultClient).
					Validate(config.ValidateWGClientName),
			),
		)
		if err := wgForm.Run(); err != nil {
			return err
		}
		wgPort, _ = strconv.Atoi(strings.TrimSpace(wgPortStr))
	}

	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	res, err := a.ApplyServer(ctx, app.ServerInput{
		InstanceName:           instanceName,
		Hostname:               hostname,
		NetworkName:            networkName,
		NetworkSecret:          networkSecret,
		Protection:             config.ProtectionMode(protection),
		Whitelist:              whitelist,
		RelayAllPeerRPC:        relayAllRPC,
		ListenPort:             port,
		PublicAddr:             publicAddr,
		IPMode:                 app.IPMode(ipMode),
		StaticIPv4:             staticIP,
		ProxyCIDRs:             proxyCIDRs,
		GameOptimize:           gameOptimize,
		WireGuardPort:          wgPort,
		WireGuardDefaultClient: strings.TrimSpace(wgDefaultClient),
	}, printProgress)
	if err != nil {
		return err
	}

	PrintServerResult(res)
	if wgPort > 0 && strings.TrimSpace(wgDefaultClient) != "" {
		if wgRes, err := a.ExportWireGuardConfig(res.Record.Meta.Name, strings.TrimSpace(wgDefaultClient), nil); err == nil {
			printWGExportResult(wgRes, true)
		}
	}
	return nil
}

func validatePortInput(s string) error {
	p, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return errors.New("请输入有效端口号")
	}
	return config.ValidatePort(p)
}

func validateRequiredIPv4(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("不能为空")
	}
	return config.ValidateIPv4(s)
}
