package cmd

import (
	"context"
	"fmt"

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
			res, err := installer.Install(context.Background(), installer.Options{
				Version: targetVersion,
				Mirror:  mirror,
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
	installCmd.Flags().StringVar(&mirror, "mirror", "", "GitHub 下载加速前缀")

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
			return nil
		},
	}

	rootCmd.AddCommand(installCmd, uninstallCmd, versionCmd)
}
