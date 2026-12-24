package ui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/installer"
)

func RunInstallWizard(ctx context.Context, a *app.App) error {
	version := "latest"
	mirror := strings.TrimSpace(os.Getenv("EASYTIER_HUB_MIRROR"))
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
		if a.Runner.IsActive(r.Meta.Name) {
			printProgress("重启运行中的实例 " + r.Meta.Name + " ...")
			if err := a.Runner.Restart(r.Meta.Name); err != nil {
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
