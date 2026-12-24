package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
)

func RunWireGuardMenu(a *app.App, instanceName string) error {
	var (
		rec *config.InstanceRecord
		err error
	)
	if instanceName != "" {
		rec, err = a.Store.Load(instanceName)
	} else {
		rec, err = pickInstance(a, "选择要配置 WireGuard 入口的实例")
	}
	if err != nil {
		return err
	}
	if rec == nil {
		fmt.Println(warnStyle.Render("暂无已配置实例，请先配置服务端或客户端"))
		waitEnter()
		return nil
	}

	for {
		rec, err = a.Store.Load(rec.Meta.Name)
		if err != nil {
			return err
		}

		fmt.Println()
		fmt.Printf("%s  实例 %s\n", titleStyle.Render("WireGuard 入口"), rec.Meta.Name)
		if rec.Config.VpnPortalConfig == nil {
			fmt.Println(dimStyle.Render("状态: 未开启"))
		} else {
			fmt.Printf("状态: %s | 监听: %s | 客户端数: %d\n",
				okStyle.Render("已开启"),
				rec.Config.VpnPortalConfig.WireguardListen,
				len(rec.Config.VpnPortalConfig.Clients),
			)
			for _, c := range rec.Config.VpnPortalConfig.Clients {
				fmt.Printf("  - %s (%s)\n", c.Name, c.VirtualIP)
			}
		}
		fmt.Println()

		var opts []huh.Option[string]
		if rec.Config.VpnPortalConfig == nil {
			opts = append(opts, huh.NewOption("开启 WireGuard 入口 — 设置端口并生成首个客户端配置与二维码", "enable"))
		} else {
			if len(rec.Config.VpnPortalConfig.Clients) == 0 {
				opts = append(opts, huh.NewOption("添加 WireGuard 客户端 — 创建设备并生成 .conf 与二维码", "add_client"))
			} else {
				opts = append(opts,
					huh.NewOption("查看 / 导出客户端配置 — 打印 .conf、扫码二维码或保存文件", "export"),
					huh.NewOption("添加 WireGuard 客户端 — 新增一台手机/电脑设备", "add_client"),
				)
			}
			opts = append(opts,
				huh.NewOption("修改监听端口 — 更换 UDP 端口（保留原有密钥与客户端）", "change_port"),
				huh.NewOption("删除 WireGuard 客户端", "remove_client"),
				huh.NewOption("关闭 WireGuard 入口", "disable"),
			)
		}
		opts = append(opts, huh.NewOption("返回", "back"))

		var action string
		form := huh.NewForm(huh.NewGroup(
			huh.NewSelect[string]().Title("选择操作").Options(opts...).Value(&action),
		))
		if err := form.Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return nil
			}
			return err
		}

		switch action {
		case "enable":
			err = wgEnableFlow(a, rec)
		case "change_port":
			err = wgChangePortFlow(a, rec)
		case "add_client":
			err = wgAddClientFlow(a, rec)
		case "remove_client":
			err = wgRemoveClientFlow(a, rec)
		case "export":
			err = wgExportFlow(a, rec)
		case "disable":
			err = wgDisableFlow(a, rec)
		case "back":
			return nil
		}

		if err != nil && !errors.Is(err, huh.ErrUserAborted) {
			fmt.Println(errStyle.Render("操作失败: " + err.Error()))
		}
		waitEnter()
	}
}

func wgEnableFlow(a *app.App, rec *config.InstanceRecord) error {
	portStr := strconv.Itoa(a.Store.AllocateWireGuardPort(rec.Meta.Name))
	clientName := "phone"
	virtualIP := app.SuggestNextWGClientIP(rec.Config)

	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("WireGuard 监听端口（UDP）").
			Placeholder(portStr).
			Value(&portStr).
			Validate(validatePortInput),
		huh.NewInput().
			Title("首个客户端名称（用于生成手机接入配置）").
			Placeholder("phone").
			Value(&clientName).
			Validate(config.ValidateWGClientName),
		huh.NewInput().
			Title("客户端虚拟 IP（自动匹配当前实例网段）").
			Placeholder(virtualIP).
			Value(&virtualIP).
			Validate(func(s string) error {
				_, err := config.ValidateIPv4CIDRHost(s)
				return err
			}),
	))
	if err := form.Run(); err != nil {
		return err
	}
	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	clientName = strings.TrimSpace(clientName)
	if err := a.EnableWireGuardWithClient(rec.Meta.Name, port, clientName, strings.TrimSpace(virtualIP), printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render(fmt.Sprintf("WireGuard 入口已开启（UDP %d），已创建客户端 %s", port, clientName)))
	if res, err := a.ExportWireGuardConfig(rec.Meta.Name, clientName, nil); err == nil && res.Config != "" {
		printWGExportResult(res, true)
	}
	return nil
}

func wgChangePortFlow(a *app.App, rec *config.InstanceRecord) error {
	portStr := strconv.Itoa(config.DefaultWireGuardPort)
	if rec.Config.VpnPortalConfig != nil {
		if idx := strings.LastIndex(rec.Config.VpnPortalConfig.WireguardListen, ":"); idx >= 0 {
			portStr = rec.Config.VpnPortalConfig.WireguardListen[idx+1:]
		}
	}
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("新的 WireGuard 监听端口（UDP）").
			Placeholder(portStr).
			Value(&portStr).
			Validate(validatePortInput),
	))
	if err := form.Run(); err != nil {
		return err
	}
	port, _ := strconv.Atoi(strings.TrimSpace(portStr))
	if err := a.ChangeWireGuardPort(rec.Meta.Name, port, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render(fmt.Sprintf("WireGuard 监听端口已更新为 UDP %d", port)))

	updated, err := a.Store.Load(rec.Meta.Name)
	if err == nil && updated.Config.VpnPortalConfig != nil && len(updated.Config.VpnPortalConfig.Clients) > 0 {
		fmt.Println(warnStyle.Render("提示: 监听端口已变更，请重新扫码或修改手机 WireGuard 的 Endpoint 端口"))
		showNow := true
		if err := huh.NewForm(huh.NewGroup(
			huh.NewConfirm().
				Title("立即展示更新后的客户端配置与二维码？").
				Affirmative("展示").
				Negative("稍后").
				Value(&showNow),
		)).Run(); err == nil && showNow {
			return wgExportFlow(a, updated)
		}
	}
	return nil
}

func wgAddClientFlow(a *app.App, rec *config.InstanceRecord) error {
	name := ""
	if rec.Config.VpnPortalConfig == nil || len(rec.Config.VpnPortalConfig.Clients) == 0 {
		name = "phone"
	}
	virtualIP := app.SuggestNextWGClientIP(rec.Config)

	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("客户端名称").
			Placeholder("如 phone、ipad、laptop").
			Value(&name).
			Validate(config.ValidateWGClientName),
		huh.NewInput().
			Title("客户端虚拟 IP（自动匹配当前实例网段）").
			Placeholder(virtualIP).
			Value(&virtualIP).
			Validate(func(s string) error {
				_, err := config.ValidateIPv4CIDRHost(s)
				return err
			}),
	))
	if err := form.Run(); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if err := a.AddWireGuardClient(rec.Meta.Name, name, strings.TrimSpace(virtualIP), printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render(fmt.Sprintf("已添加 WireGuard 客户端 %s", name)))
	if res, err := a.ExportWireGuardConfig(rec.Meta.Name, name, nil); err == nil && res.Config != "" {
		printWGExportResult(res, true)
	}
	return nil
}

func wgRemoveClientFlow(a *app.App, rec *config.InstanceRecord) error {
	if rec.Config.VpnPortalConfig == nil || len(rec.Config.VpnPortalConfig.Clients) == 0 {
		fmt.Println(warnStyle.Render("暂无 WireGuard 客户端"))
		return nil
	}
	opts := make([]huh.Option[string], 0, len(rec.Config.VpnPortalConfig.Clients))
	for _, c := range rec.Config.VpnPortalConfig.Clients {
		opts = append(opts, huh.NewOption(fmt.Sprintf("%s (%s)", c.Name, c.VirtualIP), c.Name))
	}
	var target string
	if err := huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().Title("选择要删除的客户端").Options(opts...).Value(&target),
	)).Run(); err != nil {
		return err
	}
	if err := a.RemoveWireGuardClient(rec.Meta.Name, target, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("已删除客户端 " + target))
	return nil
}

func wgExportFlow(a *app.App, rec *config.InstanceRecord) error {
	if rec.Config.VpnPortalConfig == nil {
		fmt.Println(warnStyle.Render("请先开启 WireGuard 入口"))
		return nil
	}
	clients := rec.Config.VpnPortalConfig.Clients
	if len(clients) == 0 {
		fmt.Println(warnStyle.Render("当前还没有 WireGuard 客户端，先添加一个即可生成配置文件与二维码"))
		return wgAddClientFlow(a, rec)
	}

	clientName := clients[0].Name
	if len(clients) > 1 {
		opts := make([]huh.Option[string], 0, len(clients))
		for _, c := range clients {
			opts = append(opts, huh.NewOption(fmt.Sprintf("%s (%s)", c.Name, c.VirtualIP), c.Name))
		}
		if err := huh.NewForm(huh.NewGroup(
			huh.NewSelect[string]().Title("选择要导出的客户端").Options(opts...).Value(&clientName),
		)).Run(); err != nil {
			return err
		}
	}

	extraRaw := ""
	showQR := true
	if err := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("额外追加允许访问的内网网段（可选）").
			Placeholder("已在线节点的子网会自动加入；如需手动补充可填如 192.168.1.0/24").
			Value(&extraRaw).
			Validate(func(s string) error {
				_, err := config.ParseProxyNetworks(s)
				return err
			}),
		huh.NewConfirm().
			Title("在终端显示二维码（手机 WireGuard 直接扫码导入）").
			Affirmative("显示").
			Negative("仅文本").
			Value(&showQR),
	)).Run(); err != nil {
		return err
	}

	var extraCIDRs []string
	if parsedExtras, err := config.ParseProxyNetworks(extraRaw); err == nil {
		for _, item := range parsedExtras {
			if item.MappedCIDR != "" {
				extraCIDRs = append(extraCIDRs, item.MappedCIDR)
			} else {
				extraCIDRs = append(extraCIDRs, item.CIDR)
			}
		}
	}

	res, err := a.ExportWireGuardConfig(rec.Meta.Name, clientName, extraCIDRs)
	if err != nil {
		return err
	}
	printWGExportResult(res, showQR)

	savePath := ""
	if err := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Title("保存到文件（可选）").
			Placeholder(fmt.Sprintf("留空不保存，或输入路径如 ./%s.conf", clientName)).
			Value(&savePath),
	)).Run(); err == nil && strings.TrimSpace(savePath) != "" {
		cleanPath := filepath.Clean(strings.TrimSpace(savePath))
		if err := os.WriteFile(cleanPath, []byte(res.Config+"\n"), 0o600); err != nil {
			return err
		}
		fmt.Println(okStyle.Render("已保存到 " + cleanPath))
	}
	return nil
}

func printWGExportResult(res *app.WGExportResult, showQR bool) {
	fmt.Println()
	if res.ClientName != "" {
		fmt.Println(titleStyle.Render(fmt.Sprintf("WireGuard 客户端配置 (%s):", res.ClientName)))
	}
	if len(res.MergedCIDRs) > 0 {
		fmt.Println(okStyle.Render("已自动将局域网内网网段加入 AllowedIPs: " + strings.Join(res.MergedCIDRs, ", ")))
	}
	fmt.Println(res.Config)
	if showQR {
		if qr, err := app.RenderQRCode(res.Config); err == nil {
			fmt.Println("\n手机 WireGuard 扫码导入:")
			fmt.Print(qr)
		}
	}
}

func wgDisableFlow(a *app.App, rec *config.InstanceRecord) error {
	confirm := false
	if err := huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("确认关闭 WireGuard 入口？").
			Affirmative("关闭").
			Negative("取消").
			Value(&confirm),
	)).Run(); err != nil {
		return err
	}
	if !confirm {
		return nil
	}
	if err := a.DisableWireGuard(rec.Meta.Name, printProgress); err != nil {
		return err
	}
	fmt.Println(okStyle.Render("WireGuard 入口已关闭"))
	return nil
}
