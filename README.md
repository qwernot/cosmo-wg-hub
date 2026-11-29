# Cosmo WG-Hub

自托管 WireGuard 可视化管理平台，单二进制集成 **Web 控制台（苹果液态毛玻璃 UI）**、**内置 DDNS 动态域名解析**、**点对点异地组网** 与 **云端桥接中继（Hub-Spoke）**。

## 核心特性

- **纯通用 Web 端**：独立账号密码体系（argon2id 哈希、TOTP 两步验证、受信任设备与应急安全码），任意 Linux 服务器 / 云服务器 / NAS / Docker 均可运行。
- **内置 DDNS 引擎**：支持阿里云、腾讯云/DNSPod、Cloudflare、华为云、百度云、Porkbun、Dynv6、自定义回调等 27 家 DNS 服务商；支持 IPv4 / IPv6，凭据 AES-256-GCM 加密存储，并可一键同步到 WireGuard 对外访问地址。
- **站点对站点互联（1 对 1）**：支持一端公网、一端纯内网，生成邀请文件导入即自动保活穿透。
- **云端桥接中继（Hub-Spoke 多点穿透）**：在云服务器上创建桥接中心，多个纯内网节点直接导入邀请即可经云端互通，新增节点自动汇总全网路由并支持原地幂等同步。
- **轻量低占用**：前端静态资源 Gzip 预压缩直出，Go 紧凑 GC + SQLite 内存调优，常驻内存约 20 MB，空载 CPU 接近 0%。

---

## 一键部署（Linux + systemd）

在仓库目录下执行：

```bash
sudo bash install.sh --port 9090
```

安装完成后会自动注册 `cosmo-wg-hub` 系统服务与 **`cosmowg`** 控制命令。

### `cosmowg` 系统控制命令

```bash
cosmowg start                           # 启动服务
cosmowg stop                            # 停止服务
cosmowg restart                         # 重启服务
cosmowg status                          # 查看运行状态与端口
cosmowg logs                            # 实时查看日志
cosmowg port 9090                       # 一键修改 Web 监听端口并重启
cosmowg reset-password admin            # 重置账号密码
cosmowg reset-2fa admin                 # 关闭两步验证
cosmowg cleanup                         # 清理本应用创建的网卡与转发规则
cosmowg update                          # 拉取最新源码并重新编译更新
cosmowg uninstall                       # 彻底卸载
cosmowg version                         # 查看版本
```

---

## Docker Compose 部署

```bash
docker compose up -d --build
```

## 本地开发 / 模拟运行（无需 root）

```bash
make build
./wghub serve --dev --port 9090 --data /tmp/wghub-dev
```
