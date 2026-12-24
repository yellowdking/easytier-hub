package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/installer"
)

func RunInstallWizard(ctx context.Context, a *app.App) error {
	for {
		coreVer := "未安装"
		if v, err := installer.InstalledVersion(a.BinDir); err == nil && v != "" {
			coreVer = v
		}
		activeMirror := a.ResolveMirror("")
		mirrorDisplay := "未设置（直连）"
		if activeMirror != "" {
			mirrorDisplay = activeMirror
		}

		fmt.Println()
		fmt.Println(titleStyle.Render("升级与加速"))
		fmt.Printf("  EasyTier 核心: %s\n", coreVer)
		fmt.Printf("  下载加速: %s\n\n", mirrorDisplay)

		var action string
		form := huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("选择操作").
					Options(
						huh.NewOption("升级 / 安装 EasyTier 核心", "core"),
						huh.NewOption("升级 easytier-hub 程序", "self"),
						huh.NewOption("设置下载加速地址", "mirror"),
						huh.NewOption("返回", "back"),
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

		switch action {
		case "core":
			if err := upgradeCoreFlow(ctx, a); err != nil && !errors.Is(err, huh.ErrUserAborted) {
				fmt.Println(errStyle.Render("升级失败: " + err.Error()))
			}
			waitEnter()
		case "self":
			if err := upgradeSelfFlow(ctx, a); err != nil && !errors.Is(err, huh.ErrUserAborted) {
				fmt.Println(errStyle.Render("升级失败: " + err.Error()))
			}
			waitEnter()
		case "mirror":
			if err := editMirrorFlow(a); err != nil && !errors.Is(err, huh.ErrUserAborted) {
				fmt.Println(errStyle.Render("保存失败: " + err.Error()))
			}
			waitEnter()
		case "back":
			return nil
		}
	}
}

func upgradeCoreFlow(ctx context.Context, a *app.App) error {
	version := "latest"
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("目标版本").
				Placeholder("latest 或 v2.7.2").
				Value(&version),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}
	mirror := a.ResolveMirror("")
	if mirror != "" {
		printProgress("使用加速地址: " + mirror)
	}
	res, err := installer.Install(ctx, installer.Options{
		Version: strings.TrimSpace(version),
		Mirror:  mirror,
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

func upgradeSelfFlow(ctx context.Context, a *app.App) error {
	mirror := a.ResolveMirror("")
	if mirror != "" {
		printProgress("使用加速地址: " + mirror)
	}
	tag, err := installer.SelfUpdate(ctx, "latest", mirror, printProgress)
	if err != nil {
		return err
	}
	fmt.Println(okStyle.Render("easytier-hub 已升级到 " + tag + "（重新运行 ethub 生效）"))
	return nil
}

func editMirrorFlow(a *app.App) error {
	mirror := a.SavedMirror()
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("下载加速地址").
				Placeholder("例如 https://proxy.example.com，留空恢复直连").
				Value(&mirror).
				Validate(func(s string) error {
					_, err := config.NormalizeMirror(s)
					return err
				}),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}
	saved, err := a.SetMirror(mirror)
	if err != nil {
		return err
	}
	if saved == "" {
		fmt.Println(okStyle.Render("已清除加速地址（恢复直连）"))
	} else {
		fmt.Println(okStyle.Render("已保存加速地址: " + saved))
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
