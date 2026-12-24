package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
	"github.com/yellowdking/easytier-hub/internal/ui"
)

func init() {
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "配置服务端或客户端",
	}

	var srv app.ServerInput
	var srvProtection string
	var srvIPMode string

	serverCmd := &cobra.Command{
		Use:   "server",
		Short: "配置服务端（默认开启私有保护）",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			if !cmd.Flags().Changed("network") {
				return ui.RunServerWizard(context.Background(), a)
			}
			srv.Protection = config.ProtectionMode(srvProtection)
			srv.IPMode = app.IPMode(srvIPMode)
			if strings.TrimSpace(srv.StaticIPv4) != "" && !cmd.Flags().Changed("ip-mode") {
				srv.IPMode = app.IPModeStatic
			}
			res, err := a.ApplyServer(context.Background(), srv, func(msg string) {
				fmt.Println("->", msg)
			})
			if err != nil {
				return err
			}
			ui.PrintServerResult(res)
			return nil
		},
	}
	serverCmd.Flags().StringVar(&srv.InstanceName, "name", "default", "实例名称")
	serverCmd.Flags().StringVar(&srv.Hostname, "hostname", "", "节点名称")
	serverCmd.Flags().StringVar(&srv.NetworkName, "network", "", "网络名称")
	serverCmd.Flags().StringVar(&srv.NetworkSecret, "secret", "", "网络密钥（留空自动生成）")
	serverCmd.Flags().StringVar(&srvProtection, "protection", string(config.ProtectionPrivate), "保护模式: private | whitelist")
	serverCmd.Flags().StringVar(&srv.Whitelist, "whitelist", "", "白名单网络名称（空格分隔，whitelist 模式必填）")
	serverCmd.Flags().BoolVar(&srv.RelayAllPeerRPC, "relay-all-rpc", false, "是否协助白名单外节点打洞")
	serverCmd.Flags().Uint64Var(&srv.ForeignLimitMBs, "foreign-limit-mbs", 0, "外部网络中继限速 (MB/s，0 表示不限)")
	serverCmd.Flags().IntVar(&srv.ListenPort, "port", config.DefaultListenPort, "监听端口")
	serverCmd.Flags().StringVar(&srv.ExtraListeners, "extra-listeners", "", "额外监听地址（逗号分隔，如 ws://0.0.0.0:11011）")
	serverCmd.Flags().StringVar(&srv.MappedListeners, "mapped-listeners", "", "公网映射监听地址（NAT 转发场景）")
	serverCmd.Flags().StringVar(&srv.PublicAddr, "public-addr", "", "对外公网 IP 或域名")
	serverCmd.Flags().StringVar(&srvIPMode, "ip-mode", string(app.IPModeDHCP), "虚拟 IP 模式: dhcp | static | no_tun")
	serverCmd.Flags().StringVar(&srv.DHCPSubnet, "dhcp-subnet", "", "自定义 DHCP 初始网段（如 10.144.0.0/24）")
	serverCmd.Flags().StringVar(&srv.StaticIPv4, "ipv4", "", "手动指定的虚拟 IP")
	serverCmd.Flags().StringVar(&srv.ProxyCIDRs, "proxy", "", "局域网子网代理 CIDR（支持 源->映射）")
	serverCmd.Flags().BoolVar(&srv.EnableExitNode, "enable-exit-node", false, "允许本机作为出口节点")
	serverCmd.Flags().StringVar(&srv.Socks5Proxy, "socks5", "", "开启 SOCKS5 代理（如 1080 或 127.0.0.1:1080）")
	serverCmd.Flags().StringVar(&srv.PortForwards, "port-forward", "", "端口转发（如 tcp:0.0.0.0:8080->10.126.126.2:80）")
	serverCmd.Flags().BoolVar(&srv.AcceptDNS, "accept-dns", false, "开启魔法 DNS")
	serverCmd.Flags().BoolVar(&srv.LatencyFirst, "latency-first", false, "优先低延迟路径")
	serverCmd.Flags().BoolVar(&srv.EnableUDPBroadcastRelay, "udp-broadcast", false, "开启局域网 UDP 广播转发")
	serverCmd.Flags().BoolVar(&srv.GameOptimize, "game", false, "开启游戏联机优化（延迟优先 + 局域网广播转发）")
	serverCmd.Flags().IntVar(&srv.WireGuardPort, "wg-port", 0, "开启 WireGuard 入口监听端口（UDP，如 51820）")
	serverCmd.Flags().StringVar(&srv.Mirror, "mirror", "", "GitHub 下载加速前缀")

	var cli app.ClientInput
	var cliIPMode string

	clientCmd := &cobra.Command{
		Use:   "client",
		Short: "配置客户端并连接服务端",
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			if !cmd.Flags().Changed("token") && !cmd.Flags().Changed("peers") {
				return ui.RunClientWizard(context.Background(), a)
			}
			cli.IPMode = app.IPMode(cliIPMode)
			if strings.TrimSpace(cli.StaticIPv4) != "" && !cmd.Flags().Changed("ip-mode") {
				cli.IPMode = app.IPModeStatic
			}
			res, err := a.ApplyClient(context.Background(), cli, func(msg string) {
				fmt.Println("->", msg)
			})
			if err != nil {
				return err
			}
			fmt.Printf("客户端 %s 已启动（节点: %s | 网络: %s）\n",
				res.Record.Meta.Name,
				res.Record.Config.Hostname,
				res.Record.Config.NetworkIdentity.NetworkName,
			)
			return nil
		},
	}
	clientCmd.Flags().StringVar(&cli.InstanceName, "name", "", "实例名称（口令模式默认与服务端一致，手动模式默认 default）")
	clientCmd.Flags().StringVar(&cli.Hostname, "hostname", "", "节点名称")
	clientCmd.Flags().StringVar(&cli.Token, "token", "", "服务端加入口令")
	clientCmd.Flags().StringVar(&cli.PeersRaw, "peers", "", "服务端地址（如 IP:11010 或 tcp://IP:11010）")
	clientCmd.Flags().StringVar(&cli.NetworkName, "network", "", "网络名称")
	clientCmd.Flags().StringVar(&cli.NetworkSecret, "secret", "", "网络密钥")
	clientCmd.Flags().StringVar(&cliIPMode, "ip-mode", string(app.IPModeDHCP), "虚拟 IP 模式: dhcp | static")
	clientCmd.Flags().StringVar(&cli.DHCPSubnet, "dhcp-subnet", "", "自定义 DHCP 初始网段")
	clientCmd.Flags().StringVar(&cli.StaticIPv4, "ipv4", "", "手动指定的虚拟 IP")
	clientCmd.Flags().StringVar(&cli.ProxyCIDRs, "proxy", "", "局域网子网代理 CIDR（支持 源->映射）")
	clientCmd.Flags().StringVar(&cli.ExitNodes, "exit-nodes", "", "指定出口节点虚拟 IP（逗号分隔）")
	clientCmd.Flags().BoolVar(&cli.EnableExitNode, "enable-exit-node", false, "允许本机作为出口节点")
	clientCmd.Flags().StringVar(&cli.Socks5Proxy, "socks5", "", "开启 SOCKS5 代理（如 1080 或 127.0.0.1:1080）")
	clientCmd.Flags().StringVar(&cli.PortForwards, "port-forward", "", "端口转发（如 tcp:0.0.0.0:8080->10.126.126.2:80）")
	clientCmd.Flags().BoolVar(&cli.AcceptDNS, "accept-dns", false, "开启魔法 DNS")
	clientCmd.Flags().BoolVar(&cli.LatencyFirst, "latency-first", false, "优先低延迟路径")
	clientCmd.Flags().BoolVar(&cli.DisableP2P, "disable-p2p", false, "禁用 P2P 直连")
	clientCmd.Flags().BoolVar(&cli.EnableUDPBroadcastRelay, "udp-broadcast", false, "开启局域网 UDP 广播转发")
	clientCmd.Flags().BoolVar(&cli.GameOptimize, "game", false, "开启游戏联机优化（延迟优先 + 局域网广播转发）")
	clientCmd.Flags().IntVar(&cli.WireGuardPort, "wg-port", 0, "开启 WireGuard 入口监听端口（UDP）")
	clientCmd.Flags().StringVar(&cli.Mirror, "mirror", "", "GitHub 下载加速前缀")

	var joinIn app.ClientInput
	joinCmd := &cobra.Command{
		Use:   "join <token>",
		Short: "使用服务端加入口令一键连接",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a := newApp()
			joinIn.Token = args[0]
			if strings.TrimSpace(joinIn.StaticIPv4) != "" {
				joinIn.IPMode = app.IPModeStatic
			} else {
				joinIn.IPMode = app.IPModeDHCP
			}
			res, err := a.ApplyClient(context.Background(), joinIn, func(msg string) {
				fmt.Println("->", msg)
			})
			if err != nil {
				return err
			}
			fmt.Printf("客户端 %s 已启动（节点: %s | 网络: %s）\n",
				res.Record.Meta.Name,
				res.Record.Config.Hostname,
				res.Record.Config.NetworkIdentity.NetworkName,
			)
			return nil
		},
	}
	joinCmd.Flags().StringVar(&joinIn.InstanceName, "name", "", "实例名称（留空默认与服务端实例名一致）")
	joinCmd.Flags().StringVar(&joinIn.Hostname, "hostname", "", "节点名称")
	joinCmd.Flags().StringVar(&joinIn.StaticIPv4, "ipv4", "", "手动指定的虚拟 IP")
	joinCmd.Flags().StringVar(&joinIn.ProxyCIDRs, "proxy", "", "局域网子网代理 CIDR")
	joinCmd.Flags().StringVar(&joinIn.Socks5Proxy, "socks5", "", "开启 SOCKS5 代理")
	joinCmd.Flags().StringVar(&joinIn.Mirror, "mirror", "", "GitHub 下载加速前缀")

	tokenCmd := &cobra.Command{
		Use:   "token [instance]",
		Short: "查看服务端加入口令",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := "default"
			if len(args) == 1 {
				name = args[0]
			}
			a := newApp()
			rec, err := a.Store.Load(name)
			if err != nil {
				return err
			}
			tok, err := app.BuildJoinToken(rec)
			if err != nil {
				return err
			}
			fmt.Println(tok)
			return nil
		},
	}

	infoCmd := &cobra.Command{
		Use:   "info [instance]",
		Short: "查看服务端接入信息（Linux 一键命令与手机/电脑 App 参数）",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := "default"
			if len(args) == 1 {
				name = args[0]
			}
			a := newApp()
			rec, err := a.Store.Load(name)
			if err != nil {
				return err
			}
			ui.PrintServerAccessInfo(rec)
			return nil
		},
	}

	initCmd.AddCommand(serverCmd, clientCmd)
	rootCmd.AddCommand(initCmd, joinCmd, tokenCmd, infoCmd)
}
