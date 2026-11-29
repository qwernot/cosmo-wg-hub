#!/usr/bin/env bash
# Cosmo WG-Hub 一键部署脚本
# 支持直接在本机源码目录执行，或在任意 Linux 服务器上远程拉取并自动编译安装。
set -euo pipefail

REPO_URL="${REPO_URL:-https://github.com/qwernot/cosmo-wg-hub.git}"
INSTALL_DIR="${INSTALL_DIR:-/opt/cosmo-wg-hub}"
DATA_DIR="${DATA_DIR:-/var/lib/cosmo-wg-hub}"
BIND_ADDR="${BIND_ADDR:-0.0.0.0}"
WEB_PORT="${WEB_PORT:-9090}"
SERVICE_NAME="cosmo-wg-hub"
SERVICE_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
BIN_PATH="/usr/local/bin/wghub"
CLI_PATH="/usr/local/bin/cosmowg"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

info() { echo -e "${BLUE}[install]${NC} $*"; }
ok()   { echo -e "${GREEN}[install]${NC} $*"; }
warn() { echo -e "${YELLOW}[install]${NC} $*"; }
err()  { echo -e "${RED}[install]${NC} $*" >&2; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --port)   WEB_PORT="$2"; shift 2 ;;
    --bind)   BIND_ADDR="$2"; shift 2 ;;
    --data)   DATA_DIR="$2"; shift 2 ;;
    --dir)    INSTALL_DIR="$2"; shift 2 ;;
    --repo)   REPO_URL="$2"; shift 2 ;;
    -h|--help)
      echo "用法: sudo bash install.sh [--port 9090] [--bind 0.0.0.0] [--data /var/lib/cosmo-wg-hub] [--repo <git-url>]"
      exit 0
      ;;
    *)
      err "未知参数: $1"
      exit 1
      ;;
  esac
done

if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
  err "请使用 root 或 sudo 运行此脚本：sudo bash install.sh"
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# 1. 确定源码目录：优先使用当前本地仓库，否则克隆到 /opt/cosmo-wg-hub
if [[ -f "${SCRIPT_DIR}/go.mod" && -d "${SCRIPT_DIR}/cmd/wghub" ]]; then
  SRC_DIR="$SCRIPT_DIR"
  info "检测到本地源码目录: ${SRC_DIR}"
else
  SRC_DIR="$INSTALL_DIR"
  if ! command -v git >/dev/null 2>&1; then
    err "未检测到 git，请先安装 git 后重试"
    exit 1
  fi
  if [[ -d "${SRC_DIR}/.git" ]]; then
    info "更新已有源码目录 ${SRC_DIR}..."
    git -C "$SRC_DIR" pull --ff-only
  else
    info "正在拉取源码: ${REPO_URL} -> ${SRC_DIR}"
    mkdir -p "$(dirname "$SRC_DIR")"
    git clone "$REPO_URL" "$SRC_DIR"
  fi
fi

# 2. 构建或复用已编译好的单二进制
if [[ -x "${SRC_DIR}/wghub" && "${FORCE_BUILD:-0}" != "1" ]]; then
  info "检测到已编译的二进制 ${SRC_DIR}/wghub，直接安装（如需强制重编请设 FORCE_BUILD=1）"
else
  if ! command -v go >/dev/null 2>&1; then
    err "未检测到 Go 环境（需要 Go 1.24+）。请先安装 Go 或预先编译好 wghub 二进制放到同目录。"
    exit 1
  fi
  if ! command -v npm >/dev/null 2>&1; then
    err "未检测到 Node.js / npm 环境（需要 Node 18+）。请先安装 Node.js 或预先编译好 wghub 二进制。"
    exit 1
  fi
  info "正在编译前端（含 Gzip 预压缩）与 Go 单二进制..."
  cd "$SRC_DIR"
  make build
fi

# 3. 启用内核 IPv4 转发（桥接中继与内网访问必需）
if [[ -w /proc/sys/net/ipv4/ip_forward ]]; then
  sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
fi
mkdir -p /etc/sysctl.d
cat >/etc/sysctl.d/99-cosmo-wg-hub.conf <<EOF
net.ipv4.ip_forward = 1
net.ipv4.conf.all.src_valid_mark = 1
EOF

# 4. 安装二进制与 cosmowg 控制命令
mkdir -p "$DATA_DIR"
systemctl stop "$SERVICE_NAME" 2>/dev/null || true
install -m 755 "${SRC_DIR}/wghub" "$BIN_PATH"
install -m 755 "${SRC_DIR}/deploy/cosmowg" "$CLI_PATH"

# 5. 写入 systemd 服务单元
cat >"$SERVICE_FILE" <<EOF
[Unit]
Description=Cosmo WG-Hub (WireGuard, DDNS & Cloud Bridge)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=${BIN_PATH} serve --bind ${BIND_ADDR} --port ${WEB_PORT} --data ${DATA_DIR}
Restart=on-failure
RestartSec=5
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable "$SERVICE_NAME" >/dev/null
systemctl restart "$SERVICE_NAME"

# 6. 等待端口就绪
sleep 1
HOST_IP="$(hostname -I 2>/dev/null | awk '{print $1}')"
[[ -z "$HOST_IP" ]] && HOST_IP="127.0.0.1"

echo ""
ok "======================================================="
ok "  Cosmo WG-Hub 部署成功！版本: $("$BIN_PATH" version)"
ok "======================================================="
echo -e "  Web 控制台: ${GREEN}http://${HOST_IP}:${WEB_PORT}${NC}"
echo -e "  数据目录:   ${DATA_DIR}"
echo -e "  控制命令:   ${GREEN}cosmowg${NC}"
echo ""
echo "  常用命令:"
echo "    cosmowg status                  查看状态"
echo "    cosmowg restart                 重启服务"
echo "    cosmowg logs                    查看实时日志"
echo "    cosmowg port 9090               修改 Web 端口"
echo "    cosmowg reset-password admin    重置管理员密码"
echo "    cosmowg uninstall               彻底卸载"
echo ""
