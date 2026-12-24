# easytier-hub

Linux 端 EasyTier 交互式安装与配置工具，支持一键部署服务端与客户端、交互式修改配置、WireGuard 入口管理及私有节点保护。

## 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/yellowdking/easytier-hub/main/scripts/install.sh | sudo bash
```

安装完成后会自动打开交互菜单，后续随时执行 `sudo easytier-hub`（或 `sudo ethub`）管理。

## 核心能力

- **服务端模式**：默认开启私有模式（仅本网络接入，拒绝其他网络握手与中继），支持切换网络白名单模式、自动生成强随机密钥、本地回环隔离管理端口、一键生成客户端加入口令。
- **客户端模式**：支持粘贴服务端口令一键加入，或手动填写服务端地址与凭据。
- **交互式修改配置**：支持随时修改已有实例的基础网络、虚拟 IP 模式（自动分配 / 手动指定 / 仅中继）、访问保护、子网代理与网段映射、出口节点、SOCKS5 代理、端口转发及高级参数，并自动保留用户手工写入的扩展 TOML 字段。
- **WireGuard 入口**：支持开启 WireGuard UDP 监听、增删客户端、直接查看或导出标准 `.conf` 客户端配置供手机等设备接入。
- **多实例与系统服务**：配置落盘为标准 TOML（`/etc/easytier-hub/instances/<name>.toml`，权限 `0600`），由 `systemd` 守护，修改启动失败自动回滚。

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
