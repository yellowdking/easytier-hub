#!/usr/bin/env bash
set -euo pipefail

REPO="yellowdking/easytier-hub"
INSTALL_BIN="/usr/local/bin/easytier-hub"
ALIAS_BIN="/usr/local/bin/ethub"
VERSION="${EASYTIER_HUB_VERSION:-latest}"
MIRROR="${EASYTIER_HUB_MIRROR:-}"
MIRROR="${MIRROR%/}"

if [ "$(id -u)" -ne 0 ]; then
  echo "请使用 root 或 sudo 运行安装脚本" >&2
  exit 1
fi

OS="$(uname -s)"
if [ "$OS" != "Linux" ]; then
  echo "当前仅支持 Linux，检测到: $OS" >&2
  exit 1
fi

case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *)
    echo "不支持的架构: $(uname -m)" >&2
    exit 1
    ;;
esac

apply_mirror() {
  local url="$1"
  if [ -z "$MIRROR" ]; then
    echo "$url"
    return
  fi
  case "$url" in
    "${MIRROR}/"*|*://*"https://"*|*://*"http://"*)
      echo "$url"
      ;;
    *)
      echo "${MIRROR}/${url}"
      ;;
  esac
}

if [ "$VERSION" = "latest" ]; then
  API_URL="https://api.github.com/repos/${REPO}/releases/latest"
  MIRRORED_API="$(apply_mirror "$API_URL")"
  VERSION=""
  if [ "$MIRRORED_API" != "$API_URL" ]; then
    VERSION="$(curl -fsSL "$MIRRORED_API" 2>/dev/null \
      | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1 || true)"
  fi
  if [ -z "$VERSION" ]; then
    VERSION="$(curl -fsSL "$API_URL" \
      | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  fi
  if [ -z "$VERSION" ]; then
    echo "获取最新版本失败" >&2
    exit 1
  fi
fi

ASSET="easytier-hub-linux-${ARCH}"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
DOWNLOAD_URL="$(apply_mirror "${BASE_URL}/${ASSET}")"
SUMS_URL="$(apply_mirror "${BASE_URL}/SHA256SUMS")"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "下载 easytier-hub ${VERSION} (${ARCH}) ..."
curl -fsSL "$DOWNLOAD_URL" -o "${TMP_DIR}/${ASSET}"

if curl -fsSL "$SUMS_URL" -o "${TMP_DIR}/SHA256SUMS" 2>/dev/null; then
  EXPECTED="$(awk -v f="$ASSET" '$2 == f || $2 == "*"f {print $1}' "${TMP_DIR}/SHA256SUMS" | head -n 1)"
  if [ -n "$EXPECTED" ]; then
    ACTUAL="$(sha256sum "${TMP_DIR}/${ASSET}" | awk '{print $1}')"
    if [ "$ACTUAL" != "$EXPECTED" ]; then
      echo "SHA256 校验失败: 期望 $EXPECTED，实际 $ACTUAL" >&2
      exit 1
    fi
  fi
fi

install -m 0755 "${TMP_DIR}/${ASSET}" "$INSTALL_BIN"
ln -sf "$INSTALL_BIN" "$ALIAS_BIN"

echo "已安装 easytier-hub ${VERSION} 到 ${INSTALL_BIN}"
if [ "${EASYTIER_HUB_NO_LAUNCH:-0}" != "1" ] && [ -r /dev/tty ]; then
  exec "$INSTALL_BIN" </dev/tty
fi
