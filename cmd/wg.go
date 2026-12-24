package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/ui"
)

func init() {
	wgCmd := &cobra.Command{
		Use:   "wg [instance]",
		Short: "管理 WireGuard 入口与客户端配置",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			return ui.RunWireGuardMenu(newApp(), name)
		},
	}

	var wgPort int
	var wgInitClient string
	enableCmd := &cobra.Command{
		Use:   "enable [instance]",
		Short: "开启 WireGuard 入口（可同时创建首个客户端）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			inst := defaultInstanceArg(args)
			a := newApp()
			if err := a.EnableWireGuardWithClient(inst, wgPort, wgInitClient, "", func(msg string) {
				fmt.Println("->", msg)
			}); err != nil {
				return err
			}
			fmt.Printf("实例 %s 已开启 WireGuard 入口（UDP %d）\n", inst, wgPort)
			if wgInitClient != "" {
				if res, err := a.ExportWireGuardConfig(inst, wgInitClient, nil); err == nil {
					fmt.Println()
					fmt.Println(res.Config)
				}
			}
			return nil
		},
	}
	enableCmd.Flags().IntVar(&wgPort, "port", config.DefaultWireGuardPort, "WireGuard UDP 监听端口")
	enableCmd.Flags().StringVar(&wgInitClient, "client-name", "", "可选：顺便创建首个客户端名称（如 phone）")

	var setPort int
	setPortCmd := &cobra.Command{
		Use:   "set-port [instance]",
		Short: "修改 WireGuard 监听端口（保留原有密钥与客户端）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			inst := defaultInstanceArg(args)
			if err := newApp().ChangeWireGuardPort(inst, setPort, func(msg string) {
				fmt.Println("->", msg)
			}); err != nil {
				return err
			}
			fmt.Printf("实例 %s 的 WireGuard 监听端口已更新为 UDP %d（请重新导出/扫码更新客户端配置）\n", inst, setPort)
			return nil
		},
	}
	setPortCmd.Flags().IntVar(&setPort, "port", 0, "新的 WireGuard UDP 监听端口")
	_ = setPortCmd.MarkFlagRequired("port")

	disableCmd := &cobra.Command{
		Use:   "disable [instance]",
		Short: "关闭 WireGuard 入口",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			inst := defaultInstanceArg(args)
			if err := newApp().DisableWireGuard(inst, func(msg string) {
				fmt.Println("->", msg)
			}); err != nil {
				return err
			}
			fmt.Printf("实例 %s 已关闭 WireGuard 入口\n", inst)
			return nil
		},
	}

	var clientName, clientIP string
	addClientCmd := &cobra.Command{
		Use:   "add-client [instance]",
		Short: "添加 WireGuard 客户端",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			inst := defaultInstanceArg(args)
			a := newApp()
			if err := a.AddWireGuardClient(inst, clientName, clientIP, func(msg string) {
				fmt.Println("->", msg)
			}); err != nil {
				return err
			}
			fmt.Printf("已添加 WireGuard 客户端 %s (%s)\n", clientName, clientIP)
			return nil
		},
	}
	addClientCmd.Flags().StringVar(&clientName, "client-name", "", "客户端名称（必填）")
	addClientCmd.Flags().StringVar(&clientIP, "ip", "", "客户端虚拟 IP（必填，如 10.126.126.200/24）")
	_ = addClientCmd.MarkFlagRequired("client-name")
	_ = addClientCmd.MarkFlagRequired("ip")

	var rmClientName string
	removeClientCmd := &cobra.Command{
		Use:   "remove-client [instance]",
		Short: "删除 WireGuard 客户端",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			inst := defaultInstanceArg(args)
			if err := newApp().RemoveWireGuardClient(inst, rmClientName, func(msg string) {
				fmt.Println("->", msg)
			}); err != nil {
				return err
			}
			fmt.Printf("已删除 WireGuard 客户端 %s\n", rmClientName)
			return nil
		},
	}
	removeClientCmd.Flags().StringVar(&rmClientName, "client-name", "", "要删除的客户端名称")
	_ = removeClientCmd.MarkFlagRequired("client-name")

	var exportClient, exportOut, extraCIDRsRaw string
	var showQR bool
	exportCmd := &cobra.Command{
		Use:   "export [instance]",
		Short: "查看或导出 WireGuard 客户端配置（自动合并内网路由，支持二维码）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			inst := defaultInstanceArg(args)
			var extraCIDRs []string
			if extraCIDRsRaw != "" {
				parsed, err := config.ParseProxyNetworks(extraCIDRsRaw)
				if err != nil {
					return err
				}
				for _, item := range parsed {
					if item.MappedCIDR != "" {
						extraCIDRs = append(extraCIDRs, item.MappedCIDR)
					} else {
						extraCIDRs = append(extraCIDRs, item.CIDR)
					}
				}
			}
			res, err := newApp().ExportWireGuardConfig(inst, exportClient, extraCIDRs)
			if err != nil {
				return err
			}
			if exportOut != "" {
				if err := os.WriteFile(exportOut, []byte(res.Config+"\n"), 0o600); err != nil {
					return err
				}
				fmt.Println("已导出到", exportOut)
				return nil
			}
			fmt.Println(res.Config)
			if showQR {
				if qr, err := app.RenderQRCode(res.Config); err == nil {
					fmt.Println()
					fmt.Print(qr)
				}
			}
			return nil
		},
	}
	exportCmd.Flags().StringVar(&exportClient, "client-name", "", "指定导出的客户端名称（留空输出全部）")
	exportCmd.Flags().StringVar(&extraCIDRsRaw, "extra-cidrs", "", "额外追加到 AllowedIPs 的内网网段（逗号分隔，如 192.168.1.0/24）")
	exportCmd.Flags().BoolVar(&showQR, "qr", false, "在终端打印二维码供手机 WireGuard 扫码导入")
	exportCmd.Flags().StringVarP(&exportOut, "output", "o", "", "保存到指定文件路径")

	wgCmd.AddCommand(enableCmd, setPortCmd, disableCmd, addClientCmd, removeClientCmd, exportCmd)
	rootCmd.AddCommand(wgCmd)
}
