package ui

import (
	"context"
	"errors"
	"fmt"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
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
						huh.NewOption("配置服务端 — 创建私有服务端或中继节点", "server"),
						huh.NewOption("配置客户端 — 通过口令或地址加入网络", "client"),
						huh.NewOption("修改配置 — 调整已有实例的网络、保护与高级选项", "edit"),
						huh.NewOption("WireGuard 入口 — 添加手机/WG 客户端并导出配置", "wg"),
						huh.NewOption("查看状态 — 查看在线节点、延迟与路由", "status"),
						huh.NewOption("管理实例 — 启停、重启、日志、口令与删除", "manage"),
						huh.NewOption("升级与加速 — 升级核心/程序、设置下载加速", "install"),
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
		case "edit":
			err = RunEditMenu(a, "")
		case "wg":
			err = RunWireGuardMenu(a, "")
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
		if action != "edit" && action != "wg" && action != "manage" && action != "install" {
			waitEnter()
		}
	}
}
