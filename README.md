# easytier-hub

Linux 端 EasyTier 交互式安装与配置工具，支持二进制与 Docker 两种部署形态，内置服务端私有节点保护、交互式修改配置与 WireGuard 入口管理。

## 一、纯二进制一键安装（systemd）

```bash
curl -fsSL https://raw.githubusercontent.com/yellowdking/easytier-hub/main/scripts/install.sh | sudo bash
```

安装后自动打开交互菜单，后续随时执行 `sudo easytier-hub`（或 `sudo ethub`）进入管理。

## 二、Docker 部署（推荐容器环境）

使用 [docker-compose.yml](docker-compose.yml) 启动容器：

```bash
docker compose up -d
```

进入交互菜单配置服务端、客户端、修改配置或管理 WireGuard 入口：

```bash
docker exec -it easytier-hub easytier-hub
```

容器内支持与宿主机完全一致的全部子命令，例如：

```bash
docker exec easytier-hub easytier-hub init server --network my-net --port 11010
docker exec easytier-hub easytier-hub join ethub://v1.xxxxx
docker exec easytier-hub easytier-hub status
docker exec easytier-hub easytier-hub wg add-client default --client-name phone --ip 10.126.126.200/24
docker exec easytier-hub easytier-hub wg export default --client-name phone
```

## 核心能力

- **服务端模式**：默认开启私有模式（仅本网络接入，拒绝其他网络握手与中继），支持切换网络白名单模式、自动生成强随机密钥、本地回环隔离管理端口、一键生成客户端加入口令。
- **客户端模式**：支持粘贴服务端口令一键加入，或手动填写服务端地址与凭据。
- **交互式修改配置**：随时修改基础网络、虚拟 IP 模式（自动分配 / 手动指定 / 仅中继）、访问保护、子网代理与网段映射、出口节点、SOCKS5 代理、端口转发及高级参数，并保留用户手工添加的扩展 TOML 字段。
- **WireGuard 入口**：支持开启 WireGuard UDP 监听、自动生成并持久化 X25519 私钥、增删客户端、直接导出带公网 Endpoint 的标准 `.conf` 配置。
- **双后端解耦**：宿主机自动使用 `systemd`，容器内自动使用内置守护进程 `serve`，配置与交互体验完全一致，启动失败自动回滚。

## 常用命令

```bash
# 打开交互菜单
sudo easytier-hub

# 配置服务端 / 客户端
sudo easytier-hub init server --network my-net --port 11010
sudo easytier-hub token default
sudo easytier-hub join ethub://v1.xxxxx

# 交互式修改配置
sudo easytier-hub edit default

# WireGuard 入口管理
sudo easytier-hub wg default
sudo easytier-hub wg enable default --port 51820
sudo easytier-hub wg add-client default --client-name phone --ip 10.126.126.200/24
sudo easytier-hub wg export default --client-name phone -o phone.conf

# 查看状态与管理实例
sudo easytier-hub status
sudo easytier-hub list
sudo easytier-hub restart default
sudo easytier-hub logs default
```
