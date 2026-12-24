package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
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
			huh.NewInput().
				Title("局域网子网代理").
				Placeholder("可选，如 192.168.10.0/24 或 192.168.1.0/24->10.200.1.0/24").
				Value(&in.ProxyCIDRs).
				Validate(func(s string) error {
					_, err := config.ParseProxyNetworks(s)
					return err
				}),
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

	res, err := a.ApplyClient(ctx, in, printProgress)
	if err != nil {
		return err
	}
	fmt.Println(okStyle.Render(fmt.Sprintf("客户端 %s 已启动（节点: %s | 网络: %s）",
		res.Record.Meta.Name,
		res.Record.Config.Hostname,
		res.Record.Config.NetworkIdentity.NetworkName,
	)))
	return nil
}
