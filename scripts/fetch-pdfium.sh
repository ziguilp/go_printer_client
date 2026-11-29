#!/bin/sh
# 下载 pdfium 预编译库（BSD 许可，bblanchon/pdfium-binaries）。
# 用法：sh scripts/fetch-pdfium.sh [平台...]
#   平台：windows-amd64 windows-arm64 darwin-amd64 darwin-arm64 linux-amd64 linux-arm64
# 默认下载全部。GitHub 不可达时可设置 PDFIUM_MIRROR（如 https://gh-proxy.com/）。
set -e
cd "$(dirname "$0")/.."
TAG="chromium%2F7690"
BASE="https://github.com/bblanchon/pdfium-binaries/releases/download/${TAG}"
MIRROR="${PDFIUM_MIRROR:-}"

PLATFORMS="${*:-windows-amd64 windows-arm64 darwin-amd64 darwin-arm64 linux-amd64 linux-arm64}"
mkdir -p dist
for p in $PLATFORMS; do
  name="pdfium-$p"
  # 上游资产命名映射（bblanchon/pdfium-binaries）
  case "$p" in
    windows-amd64) asset="pdfium-win-x64" ;;
    windows-arm64) asset="pdfium-win-arm64" ;;
    darwin-amd64)  asset="pdfium-mac-x64" ;;
    darwin-arm64)  asset="pdfium-mac-arm64" ;;
    linux-amd64)   asset="pdfium-linux-x64" ;;
    linux-arm64)   asset="pdfium-linux-arm64" ;;
    *) echo "未知平台 $p"; exit 1 ;;
  esac
  if [ -d "dist/$name" ]; then
    echo "== $p 已存在，跳过"
    continue
  fi
  url="$BASE/$asset.tgz"
  if [ -n "$MIRROR" ]; then
    url="$MIRROR/$url"
  fi
  echo "== 下载 $p"
  curl -fL --retry 2 --connect-timeout 20 -o "dist/$name.tgz" "$url"
  mkdir -p "dist/$name"
  tar -xzf "dist/$name.tgz" -C "dist/$name"
  echo "   OK: dist/$name/lib"
done
echo "完成。库文件位于 dist/pdfium-*/lib/"