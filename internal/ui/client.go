package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/runtime"
	"github.com/yellowdking/easytier-hub/internal/share"
)

func RunClientWizard(ctx context.Context, a *app.App) error {
	mode := "token"
	modeForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("连接方式").
				Options(
					huh.NewOption("使用加入口令 — 粘贴服务端生成的 ethub:// 口令", "token"),
					huh.NewOption("手动输入 — 填写服务端地址、网络名与密钥", "manual"),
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
		if payload, err := share.Decode(in.Token); err == nil {
			if payload.InstanceName != "" {
				in.InstanceName = payload.InstanceName
			}
			fmt.Println(dimStyle.Render(fmt.Sprintf("已识别网络: %s | 服务端: %s", payload.NetworkName, strings.Join(payload.Peers, ", "))))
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
				Title("实例名称（本机配置标识）").
				Placeholder(in.InstanceName).
				Value(&in.InstanceName).
				Validate(config.ValidateInstanceName),
			huh.NewInput().
				Title("节点名称（组网列表中显示的本机设备名）").
				Placeholder(in.Hostname).
				Value(&in.Hostname),
			huh.NewSelect[string]().
				Title("虚拟 IP").
				Options(
					huh.NewOption("自动分配 — 跟随服务端自动分配虚拟 IP", string(app.IPModeDHCP)),
					huh.NewOption("手动指定 — 固定本机虚拟 IP 地址", string(app.IPModeStatic)),
				).
				Value(&ipMode),
		),
	)
	if err := optForm.Run(); err != nil {
		return err
	}

	if a.Store.Exists(in.InstanceName) {
		overwrite := false
		if err := huh.NewForm(huh.NewGroup(
			huh.NewConfirm().
				Title(fmt.Sprintf("本机已存在实例 %q，是否覆盖原配置？", in.InstanceName)).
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

	in.IPMode = app.IPMode(ipMode)
	if in.IPMode == app.IPModeStatic {
		ipForm := huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("指定虚拟 IP").
					Placeholder("10.144.144.2/24").
					Value(&staticIP).
					Validate(validateRequiredIPv4),
			),
		)
		if err := ipForm.Run(); err != nil {
			return err
		}
		in.StaticIPv4 = staticIP
	}

	proxyCIDRs, err := promptProxySubnets()
	if err != nil {
		return err
	}
	in.ProxyCIDRs = proxyCIDRs

	res, err := a.ApplyClient(ctx, in, printProgress)
	if err != nil {
		return err
	}
	fmt.Println(okStyle.Render(fmt.Sprintf("客户端 %s 已启动（节点: %s | 网络: %s）",
		res.Record.Meta.Name,
		res.Record.Config.Hostname,
		res.Record.Config.NetworkIdentity.NetworkName,
	)))
	if len(res.Record.Config.ProxyNetworks) > 0 {
		fmt.Printf("已开放局域网内网: %s（手机等设备接入后可直接访问）\n", config.FormatProxyNetworks(res.Record.Config.ProxyNetworks))
	}
	return nil
}

func promptProxySubnets() (string, error) {
	detected := runtime.DetectLocalLANSubnets()
	if len(detected) == 0 {
		raw := ""
		err := huh.NewForm(huh.NewGroup(
			huh.NewInput().
				Title("开放本机局域网内网（可选）").
				Placeholder("留空不开放；例如 192.168.1.0/24（外网冲突可用 192.168.1.0/24->10.200.1.0/24）").
				Value(&raw).
				Validate(func(s string) error {
					_, err := config.ParseProxyNetworks(s)
					return err
				}),
		)).Run()
		return raw, err
	}

	choice := "none"
	opts := []huh.Option[string]{
		huh.NewOption("不开放内网（普通客户端或游戏联机推荐）", "none"),
	}
	for _, sub := range detected {
		opts = append(opts, huh.NewOption(fmt.Sprintf("开放本机内网 %s（家里服务器供外网手机访问）", sub), sub))
	}
	if len(detected) > 1 {
		all := strings.Join(detected, ", ")
		opts = append(opts, huh.NewOption("全部开放 ("+all+")", all))
	}
	opts = append(opts, huh.NewOption("手动输入 / 配置网段映射（如外网 Wi-Fi 网段与家里重复）", "custom"))

	if err := huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("是否开放本机所在局域网？").
			Options(opts...).
			Value(&choice),
	)).Run(); err != nil {
		return "", err
	}
	if choice == "none" {
		return "", nil
	}
	if choice != "custom" {
		return choice, nil
	}
	raw := detected[0]
	err := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("输入开放的局域网网段").
			Placeholder("如 192.168.1.0/24 或冲突映射 192.168.1.0/24->10.200.1.0/24").
			Value(&raw).
			Validate(func(s string) error {
				_, err := config.ParseProxyNetworks(s)
				return err
			}),
	)).Run()
	return raw, err
}
