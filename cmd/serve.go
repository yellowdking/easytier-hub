package cmd

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/yellowdking/easytier-hub/internal/runner"
)

func init() {
	var (
		sockPath string
		logDir   string
	)

	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "以容器守护模式运行并管理所有实例",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
			defer stop()
			d := runner.NewSupervisorDaemon(binDir, cfgDir, sockPath, logDir)
			return d.Run(ctx)
		},
	}
	serveCmd.Flags().StringVar(&sockPath, "socket", runner.DefaultSupervisorSocket, "守护进程控制 Unix Socket 路径")
	serveCmd.Flags().StringVar(&logDir, "log-dir", runner.DefaultSupervisorLogDir, "实例日志目录")

	rootCmd.AddCommand(serveCmd)
}
