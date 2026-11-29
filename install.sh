#!/usr/bin/env bash
# Cosmo WG-Hub 一键部署脚本
# 优先从 GitHub Releases 直接下载预编译单二进制（无需安装 Go / Node.js / Git），
# 也可在本地源码目录中直接安装或编译。
set -euo pipefail

REPO_SLUG="${REPO_SLUG:-qwernot/cosmo-wg-hub}"
REPO_URL="${REPO_URL:-https://github.com/${REPO_SLUG}.git}"
RELEASE_BASE="${RELEASE_BASE:-https://github.com/${REPO_SLUG}/releases/latest/download}"
RAW_BASE="${RAW_BASE:-https://raw.githubusercontent.com/${REPO_SLUG}/main}"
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
      echo "用法: sudo bash install.sh [--port 9090] [--bind 0.0.0.0] [--data /var/lib/cosmo-wg-hub]"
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

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)   echo "amd64" ;;
    aarch64|arm64)  echo "arm64" ;;
    *)
      err "暂不支持的 CPU 架构: $(uname -m)"
      exit 1
      ;;
  esac
}

download_file() {
  local url="$1" dest="$2"
  local candidates=("$url")
  if [[ "$url" == https://github.com/* || "$url" == https://raw.githubusercontent.com/* ]]; then
    candidates+=("https://ghfast.top/${url}" "https://gh-proxy.com/${url}")
  fi
  for u in "${candidates[@]}"; do
    if command -v curl >/dev/null 2>&1; then
      if curl -fsSL --connect-timeout 12 --retry 1 "$u" -o "$dest" 2>/dev/null; then
        return 0
      fi
    elif command -v wget >/dev/null 2>&1; then
      if wget -q --timeout=12 -O "$dest" "$u" 2>/dev/null; then
        return 0
      fi
    else
      err "未检测到 curl 或 wget，无法下载预编译包"
      return 1
    fi
  done
  return 1
}

ARCH="$(detect_arch)"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TMP_BIN="/tmp/wghub-install-${ARCH}.$$"
TMP_CLI="/tmp/cosmowg-install.$$"
trap 'rm -f "$TMP_BIN" "$TMP_CLI"' EXIT

# 1. 获取二进制（优先级：本地已编好 -> GitHub Release 预编译包 -> 本地源码编译）
if [[ -x "${SCRIPT_DIR}/wghub" && "${FORCE_BUILD:-0}" != "1" ]]; then
  info "使用本地预编译二进制: ${SCRIPT_DIR}/wghub"
  cp "${SCRIPT_DIR}/wghub" "$TMP_BIN"
elif [[ "${FORCE_BUILD:-0}" != "1" ]] && { info "正在从 GitHub Releases 下载预编译二进制 (linux-${ARCH})..."; download_file "${RELEASE_BASE}/wghub-linux-${ARCH}" "$TMP_BIN"; }; then
  chmod +x "$TMP_BIN"
  ok "预编译二进制下载完成"
else
  warn "未能获取预编译包，尝试源码编译..."
  if [[ -f "${SCRIPT_DIR}/go.mod" && -d "${SCRIPT_DIR}/cmd/wghub" ]]; then
    SRC_DIR="$SCRIPT_DIR"
  else
    SRC_DIR="$INSTALL_DIR"
    if [[ -d "${SRC_DIR}/.git" ]]; then
      git -C "$SRC_DIR" pull --ff-only
    else
      mkdir -p "$(dirname "$SRC_DIR")"
      git clone "$REPO_URL" "$SRC_DIR"
    fi
  fi
  if ! command -v go >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
    err "源码编译需要 Go 1.24+ 和 Node.js 18+；若只需快速部署，请确保网络可访问 GitHub Releases。"
    exit 1
  fi
  cd "$SRC_DIR"
  make build
  cp "${SRC_DIR}/wghub" "$TMP_BIN"
fi

# 2. 获取 cosmowg 控制脚本
if [[ -f "${SCRIPT_DIR}/deploy/cosmowg" ]]; then
  cp "${SCRIPT_DIR}/deploy/cosmowg" "$TMP_CLI"
elif download_file "${RELEASE_BASE}/cosmowg" "$TMP_CLI" 2>/dev/null || download_file "${RAW_BASE}/deploy/cosmowg" "$TMP_CLI"; then
  :
else
  err "无法获取 cosmowg 控制脚本"
  exit 1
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
install -m 755 "$TMP_BIN" "$BIN_PATH"
install -m 755 "$TMP_CLI" "$CLI_PATH"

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

# 6. 输出结果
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
echo "    cosmowg update                  一键拉取最新版预编译包更新"
echo "    cosmowg reset-password admin    重置管理员密码"
echo "    cosmowg uninstall               彻底卸载"
echo ""
