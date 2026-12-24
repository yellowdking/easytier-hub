package cmd

import (
	"context"
	"fmt"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/bootstrap"
	"github.com/yellowdking/easytier-hub/internal/config"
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

			a := app.NewWithBackend(cfgDir, binDir, runner.BackendSupervisor)
			sum, err := bootstrap.ApplyFromEnv(ctx, a)
			if err != nil {
				return fmt.Errorf("环境变量配置错误: %w", err)
			}
			if sum.Configured {
				printBootstrapSummary(sum)
			}

			d := runner.NewSupervisorDaemon(binDir, cfgDir, sockPath, logDir)
			return d.Run(ctx)
		},
	}
	serveCmd.Flags().StringVar(&sockPath, "socket", runner.DefaultSupervisorSocket, "守护进程控制 Unix Socket 路径")
	serveCmd.Flags().StringVar(&logDir, "log-dir", runner.DefaultSupervisorLogDir, "实例日志目录")

	rootCmd.AddCommand(serveCmd)
}

func printBootstrapSummary(sum *bootstrap.Summary) {
	rec := sum.Record
	if rec.Meta.Role == config.RoleServer {
		fmt.Printf("[easytier-hub] 已按环境变量生成服务端配置 %s | 网络: %s | 监听: %s\n",
			rec.Meta.Name,
			rec.Config.NetworkIdentity.NetworkName,
			strings.Join(rec.Config.Listeners, ", "),
		)
		if sum.JoinToken != "" {
			fmt.Printf("[easytier-hub] 客户端加入口令 (ET_TOKEN): %s\n", sum.JoinToken)
			fmt.Printf("[easytier-hub] 宿主机一键加入命令: %s\n", sum.JoinCommand)
		}
		if rec.Config.VpnPortalConfig != nil {
			fmt.Printf("[easytier-hub] WireGuard 入口已开启: %s（查看手机配置: docker exec easytier-hub easytier-hub wg export %s）\n",
				rec.Config.VpnPortalConfig.WireguardListen,
				rec.Meta.Name,
			)
		}
		return
	}
	fmt.Printf("[easytier-hub] 已按环境变量生成客户端配置 %s | 网络: %s\n",
		rec.Meta.Name,
		rec.Config.NetworkIdentity.NetworkName,
	)
}
