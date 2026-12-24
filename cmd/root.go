package cmd

import (
	"context"

	"github.com/spf13/cobra"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/ui"
)

var (
	Version = "dev"
	Commit  = "none"

	cfgDir  string
	binDir  string
	backend string
)

func newApp() *app.App {
	return app.NewWithBackend(cfgDir, binDir, backend)
}

var rootCmd = &cobra.Command{
	Use:           "easytier-hub",
	Short:         "EasyTier Linux 交互式安装与配置工具",
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		return ui.RunMainMenu(context.Background(), newApp())
	},
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgDir, "config-dir", config.DefaultConfigDir, "实例配置目录")
	rootCmd.PersistentFlags().StringVar(&binDir, "bin-dir", config.DefaultInstallDir, "EasyTier 核心二进制目录")
	rootCmd.PersistentFlags().StringVar(&backend, "backend", "auto", "运行后端: auto | systemd | supervisor")
}
