# easytier-hub

Linux 端 EasyTier 部署与管理工具，提供两种清晰形态：
- **宿主机二进制版**：交互式菜单向导，适合直接 SSH 登录服务器快速安装与修改。
- **Docker 版**：声明式配置启动（`docker-compose.yml` 环境变量或直接挂载 `.toml`），改完配置 `docker compose up -d` 即运行。

服务端默认强制开启私有节点保护（仅本网络接入，拒绝其他网络握手与中继，管理端口仅绑定本地回环）。

---

## 一、宿主机二进制版（交互向导 + systemd）

```bash
curl -fsSL https://raw.githubusercontent.com/yellowdking/easytier-hub/main/scripts/install.sh | sudo bash
```

安装完成后自动进入交互菜单，后续随时执行 `sudo easytier-hub`（或 `sudo ethub`）打开：
- 配置服务端 / 客户端（含选项说明，客户端支持口令一键加入）
- 修改已有配置（网络、虚拟 IP、访问保护、子网代理、出口节点、SOCKS5、端口转发、高级参数）
- WireGuard 入口管理（增删手机等客户端并直接导出带公网地址的 `.conf`）
- 查看节点状态、延迟、路由与日志

---

## 二、Docker 版（配置文件启动）

### 方式 1：用 `docker-compose.yml` 环境变量配置（推荐）

1. **部署服务端**：参考 [docker-compose.yml](docker-compose.yml)，改好 `ET_NETWORK` 和 `ET_SECRET` 后启动：
   ```bash
   docker compose up -d
   docker logs easytier-hub
   ```
   启动日志会直接输出客户端加入口令 `ET_TOKEN`。

2. **部署客户端**：参考 [docker-compose.client.yml](docker-compose.client.yml)，填入 `ET_TOKEN` 后启动：
   ```bash
   docker compose -f docker-compose.client.yml up -d
   ```

3. **常用运维查询（按需使用）**：
   ```bash
   # 查看节点在线状态与延迟
   docker exec easytier-hub easytier-hub status

   # 导出手机 WireGuard 配置（开启了 ET_WG_PORT 时）
   docker exec easytier-hub easytier-hub wg export default --client-name phone
   ```

### 方式 2：直接挂载现成的 `.toml` 文件

如果你已有标准 EasyTier 配置文件，不设置 `ET_ROLE` / `ET_TOKEN`，直接只读挂载即可启动：

```yaml
services:
  easytier-hub:
    image: <dockerhub-user>/easytier-hub:latest
    container_name: easytier-hub
    restart: unless-stopped
    network_mode: host
    cap_add: [NET_ADMIN, NET_RAW]
    devices: [/dev/net/tun:/dev/net/tun]
    volumes:
      - ./easytier.toml:/etc/easytier-hub/instances/default.toml:ro
      - /etc/machine-id:/etc/machine-id:ro
```

---

## 环境变量参考（Docker 模式）

| 变量 | 说明 | 示例 |
| :--- | :--- | :--- |
| `ET_ROLE` | 节点角色（仅填 `ET_TOKEN` 时自动识别为 `client`） | `server` / `client` |
| `ET_NETWORK` | 网络名称 | `my-network` |
| `ET_SECRET` | 网络密钥（服务端留空首次自动生成并持久化） | `your-secret-123` |
| `ET_PORT` | 服务端主监听端口（TCP+UDP） | `11010` |
| `ET_PROTECTION` | 服务端访问保护（默认 `private`） | `private` / `whitelist` |
| `ET_WHITELIST` | 白名单网络名（`whitelist` 模式必填，禁止 `*`） | `net1 net2` |
| `ET_PUBLIC_ADDR` | 服务端公网 IP 或域名（留空自动探测） | `1.2.3.4` |
| `ET_TOKEN` | 客户端一键加入口令 | `ethub://v1....` |
| `ET_PEERS` | 客户端手动服务端地址 | `1.2.3.4:11010` |
| `ET_IP_MODE` | 虚拟 IP 模式 | `dhcp` / `static` / `no_tun` |
| `ET_IPV4` | 手动指定虚拟 IP | `10.144.144.1/24` |
| `ET_PROXY` | 局域网子网代理（支持 `源->映射`） | `192.168.1.0/24` |
| `ET_WG_PORT` | WireGuard 入口 UDP 端口（私钥自动持久化） | `51820` |
| `ET_WG_CLIENTS` | WireGuard 客户端列表 | `phone=10.126.126.200/24` |
| `ET_SOCKS5` | 本地 SOCKS5 代理 | `1080` |
| `ET_PORT_FORWARD` | 端口转发规则 | `tcp:127.0.0.1:8080->10.126.126.1:80` |
| `ET_ENABLE_EXIT_NODE` | 允许本机作为出口节点 | `true` |
| `ET_EXIT_NODES` | 指定出口节点虚拟 IP | `10.126.126.1` |
| `ET_ACCEPT_DNS` | 开启魔法 DNS | `true` |
| `ET_GAME_OPTIMIZE` | 游戏联机优化（延迟优先 + 局域网广播转发） | `true` |

---

## 典型用法示例

1. **公网服务端 + 家里开放内网 + 外网手机访问**：
   - 公网服务端创建实例 `home`（选 **私有独享**，如需手机用 WireGuard 则顺手开启 WireGuard 入口）。
   - 家里服务器执行服务端输出的 `easytier-hub join ...` 或交互选择“配置客户端”，一键勾选开放家里局域网网段。
   - 外网手机：装 EasyTier App 照 `easytier-hub info home` 参数填入即可；或执行 `easytier-hub wg export home --client-name phone --qr`，用 WireGuard 扫码直连（自动合并家里内网网段到 `AllowedIPs`）。

2. **给朋友联机玩游戏（与家里内网完全隔离）**：
   - 在同一台公网服务器新建独立实例 `game`（同样选 **私有独享**，开启 **游戏联机优化**，工具自动错开端口和虚拟网段）。
   - 执行 `easytier-hub info game`，把 3 行 App 参数发给朋友填入 EasyTier 客户端，玩完随时 `easytier-hub stop game` 关闭。
