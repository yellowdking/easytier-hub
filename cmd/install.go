package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yellowdking/easytier-hub/internal/installer"
	"github.com/yellowdking/easytier-hub/internal/runner"
)

func init() {
	var (
		targetVersion string
		mirror        string
		purge         bool
	)

	installCmd := &cobra.Command{
		Use:   "install",
		Short: "安装或升级 EasyTier 核心",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runner.CheckRoot(); err != nil {
				return err
			}
			a := newApp()
			resolvedMirror := a.ResolveMirror(mirror)
			if resolvedMirror != "" {
				fmt.Println("-> 使用加速地址:", resolvedMirror)
			}
			res, err := installer.Install(context.Background(), installer.Options{
				Version: targetVersion,
				Mirror:  resolvedMirror,
				BinDir:  a.BinDir,
			}, func(msg string) {
				fmt.Println("->", msg)
			})
			if err != nil {
				return err
			}
			fmt.Println("已安装 EasyTier", res.Version)
			records, _ := a.Store.List()
			for _, r := range records {
				if a.Runner.IsActive(r.Meta.Name) {
					fmt.Printf("-> 重启实例 %s ...\n", r.Meta.Name)
					if err := a.Runner.Restart(r.Meta.Name); err != nil {
						return fmt.Errorf("重启 %s 失败: %w", r.Meta.Name, err)
					}
				}
			}
			return nil
		},
	}
	installCmd.Flags().StringVar(&targetVersion, "version", "latest", "EasyTier 版本号 (如 latest 或 v2.7.2)")
	installCmd.Flags().StringVar(&mirror, "mirror", "", "GitHub 下载加速前缀（留空使用已保存的加速设置）")

	var (
		selfVersion string
		selfMirror  string
	)
	selfUpdateCmd := &cobra.Command{
		Use:   "self-update",
		Short: "升级 easytier-hub 自身",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runner.CheckRoot(); err != nil {
				return err
			}
			a := newApp()
			resolvedMirror := a.ResolveMirror(selfMirror)
			if resolvedMirror != "" {
				fmt.Println("-> 使用加速地址:", resolvedMirror)
			}
			tag, err := installer.SelfUpdate(context.Background(), selfVersion, resolvedMirror, func(msg string) {
				fmt.Println("->", msg)
			})
			if err != nil {
				return err
			}
			fmt.Println("easytier-hub 已升级到", tag)
			return nil
		},
	}
	selfUpdateCmd.Flags().StringVar(&selfVersion, "version", "latest", "目标版本号 (如 latest 或 v0.8.0)")
	selfUpdateCmd.Flags().StringVar(&selfMirror, "mirror", "", "GitHub 下载加速前缀（留空使用已保存的加速设置）")

	var clearMirror bool
	mirrorCmd := &cobra.Command{
		Use:   "mirror [url]",
		Short: "查看或设置下载加速地址",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			if clearMirror {
				if err := runner.CheckRoot(); err != nil {
					return err
				}
				if _, err := a.SetMirror(""); err != nil {
					return err
				}
				fmt.Println("已清除下载加速设置（恢复直连 GitHub）")
				return nil
			}
			if len(args) == 1 {
				if err := runner.CheckRoot(); err != nil {
					return err
				}
				saved, err := a.SetMirror(args[0])
				if err != nil {
					return err
				}
				if saved == "" {
					fmt.Println("已清除下载加速设置（恢复直连 GitHub）")
				} else {
					fmt.Println("已保存下载加速地址:", saved)
				}
				return nil
			}
			cur := a.SavedMirror()
			if cur == "" {
				fmt.Println("下载加速: 未设置（直连）")
			} else {
				fmt.Println("下载加速:", cur)
			}
			if env := strings.TrimSpace(a.ResolveMirror("")); env != "" && env != cur {
				fmt.Println("当前生效（环境变量）:", env)
			}
			return nil
		},
	}
	mirrorCmd.Flags().BoolVar(&clearMirror, "clear", false, "清除已保存的加速地址")

	uninstallCmd := &cobra.Command{
		Use:   "uninstall",
		Short: "卸载 EasyTier 核心与服务",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			if err := a.Uninstall(purge); err != nil {
				return err
			}
			fmt.Println("卸载完成")
			return nil
		},
	}
	uninstallCmd.Flags().BoolVar(&purge, "purge", false, "同时删除所有配置文件")

	versionCmd := &cobra.Command{
		Use:   "version",
		Short: "查看版本信息",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			fmt.Printf("easytier-hub: %s (%s)\n", Version, Commit)
			if ver, err := installer.InstalledVersion(a.BinDir); err == nil {
				fmt.Printf("easytier-core: %s\n", ver)
			} else {
				fmt.Println("easytier-core: 未安装")
			}
			if m := a.SavedMirror(); m != "" {
				fmt.Printf("下载加速: %s\n", m)
			}
			return nil
		},
	}

	rootCmd.AddCommand(installCmd, selfUpdateCmd, mirrorCmd, uninstallCmd, versionCmd)
}
