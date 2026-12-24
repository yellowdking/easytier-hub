package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/service"
	"github.com/yellowdking/easytier-hub/internal/ui"
)

func init() {
	statusCmd := &cobra.Command{
		Use:   "status [instance]",
		Short: "查看实例运行状态与节点表",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			if len(args) == 1 {
				rec, err := a.Store.Load(args[0])
				if err != nil {
					return err
				}
				ui.PrintInstanceStatus(a, rec)
				return nil
			}
			records, err := a.Store.List()
			if err != nil {
				return err
			}
			if len(records) == 0 {
				fmt.Println("暂无已配置实例")
				return nil
			}
			for _, rec := range records {
				ui.PrintInstanceStatus(a, rec)
			}
			return nil
		},
	}

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "列出所有实例",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			records, err := a.Store.List()
			if err != nil {
				return err
			}
			if len(records) == 0 {
				fmt.Println("暂无已配置实例")
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "实例\t角色\t网络\t保护\t状态")
			for _, r := range records {
				role := "客户端"
				prot := "-"
				if r.Meta.Role == config.RoleServer {
					role = "服务端"
					if r.Meta.Protection == config.ProtectionWhitelist {
						prot = "网络白名单"
					} else {
						prot = "仅本网络"
					}
				}
				state := a.Svc.State(r.Meta.Name)
				if state == "active" {
					state = "运行中"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Meta.Name, role, r.Config.NetworkIdentity.NetworkName, prot, state)
			}
			return w.Flush()
		},
	}

	startCmd := &cobra.Command{
		Use:   "start [instance]",
		Short: "启动实例",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := service.CheckRoot(); err != nil {
				return err
			}
			name := defaultInstanceArg(args)
			return newApp().Svc.Start(name)
		},
	}

	stopCmd := &cobra.Command{
		Use:   "stop [instance]",
		Short: "停止实例",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := service.CheckRoot(); err != nil {
				return err
			}
			name := defaultInstanceArg(args)
			return newApp().Svc.Stop(name)
		},
	}

	restartCmd := &cobra.Command{
		Use:   "restart [instance]",
		Short: "重启实例",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := service.CheckRoot(); err != nil {
				return err
			}
			name := defaultInstanceArg(args)
			return newApp().Svc.Restart(name)
		},
	}

	var logLines int
	logsCmd := &cobra.Command{
		Use:   "logs [instance]",
		Short: "查看实例日志",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := defaultInstanceArg(args)
			out, err := newApp().Svc.Logs(name, logLines)
			if out != "" {
				fmt.Println(out)
			}
			return err
		},
	}
	logsCmd.Flags().IntVarP(&logLines, "lines", "n", 40, "显示最近日志行数")

	removeCmd := &cobra.Command{
		Use:   "remove <instance>",
		Short: "删除实例及配置",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := newApp().RemoveInstance(args[0]); err != nil {
				return err
			}
			fmt.Printf("已删除实例 %s\n", args[0])
			return nil
		},
	}

	rootCmd.AddCommand(statusCmd, listCmd, startCmd, stopCmd, restartCmd, logsCmd, removeCmd)
}

func defaultInstanceArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "default"
}
