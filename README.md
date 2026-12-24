# easytier-hub

Linux 端 EasyTier 交互式安装与配置工具，支持一键部署服务端与客户端，服务端默认开启私有节点保护。

## 一键安装

```bash
curl -fsSL https://raw.githubusercontent.com/yellowdking/easytier-hub/main/scripts/install.sh | sudo bash
```

安装完成后会自动进入交互菜单，后续随时执行 `sudo easytier-hub`（或 `sudo ethub`）打开菜单。

## 核心能力

- **服务端模式**：默认开启私有模式（仅允许同网络名称与密钥节点接入，拒绝外部网络中继），支持切换网络白名单模式、自动生成随机密钥、本地回环隔离管理端口、生成客户端一键加入口令。
- **客户端模式**：支持粘贴服务端加入口令一键连接，或手动输入服务端地址与网络凭据。
- **多实例与系统服务**：配置落盘为标准 TOML（`/etc/easytier-hub/instances/<name>.toml`，权限 `0600`），由 `systemd` 守护（`easytier-hub@<name>.service`），启动失败自动回滚配置。
- **核心管理**：自动拉取对应架构（`amd64` / `arm64`）官方二进制并校验 SHA256，支持升级与卸载。

## 常用命令

```bash
# 打开交互菜单
sudo easytier-hub

# 非交互配置服务端（默认私有保护）
sudo easytier-hub init server --network my-net --port 11010

# 查看服务端加入口令
sudo easytier-hub token default

# 客户端一键加入
sudo easytier-hub join ethub://v1.xxxxx

# 查看状态与节点连接
sudo easytier-hub status

# 管理实例
sudo easytier-hub list
sudo easytier-hub restart default
sudo easytier-hub logs default
sudo easytier-hub remove default
```
