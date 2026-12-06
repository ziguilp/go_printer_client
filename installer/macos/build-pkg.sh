#!/bin/sh
# macOS pkg 安装包构建（在 macOS 上执行，pkgbuild 为系统自带）。
# 产物：release/print-agent-darwin-<arch>.pkg（未签名；签名/公证见 docs/manual.md）
set -e
cd "$(dirname "$0")/../.."
ARCH="${1:-$(uname -m)}"
case "$ARCH" in
  x86_64) GOARCH=amd64 ;;
  arm64) GOARCH=arm64 ;;
  *) echo "不支持的架构: $ARCH"; exit 1 ;;
esac
VERSION=1.2.2
PKGROOT="$(mktemp -d)/payload"
mkdir -p "$PKGROOT/usr/local/print-agent/bin" "$PKGROOT/usr/local/print-agent/lib" "$PKGROOT/Library/LaunchAgents"

echo "== 构建 darwin/$GOARCH"
GOOS=darwin GOARCH=$GOARCH CGO_ENABLED=0 go build -trimpath \
  -ldflags "-s -w -X main.version=$VERSION" \
  -o "$PKGROOT/usr/local/print-agent/bin/print-agent" ./cmd/print-agent

# pdfium 库（若已下载）
if [ -f "dist/pdfium-darwin-$GOARCH/libpdfium.dylib" ]; then
  cp "dist/pdfium-darwin-$GOARCH/libpdfium.dylib" "$PKGROOT/usr/local/print-agent/lib/"
fi

cp LICENSE THIRD_PARTY_NOTICES.md "$PKGROOT/usr/local/print-agent/" 2>/dev/null || true

# 启动器 App（/Applications/Print Agent.app）：双击确保服务运行并打开 Web 管理页。
# icns 为预生成产物（docs/brand/icon.icns，由 scripts/gen-icon + iconutil 生成）。
APP="$PKGROOT/Applications/Print Agent.app/Contents"
mkdir -p "$APP/MacOS" "$APP/Resources"
sed "s|<string>1.2.0</string>|<string>$VERSION</string>|g" installer/macos/app/Info.plist > "$APP/Info.plist"
cp installer/macos/app/PrintAgent "$APP/MacOS/PrintAgent"
chmod 755 "$APP/MacOS/PrintAgent"
cp docs/brand/icon.icns "$APP/Resources/icon.icns"

# 系统级 LaunchAgent（所有用户登录时启动，用户身份运行）
cat > "$PKGROOT/Library/LaunchAgents/com.print-agent.core.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key><string>com.print-agent.core</string>
    <key>ProgramArguments</key>
    <array><string>/usr/local/print-agent/bin/print-agent</string></array>
    <key>RunAtLoad</key><true/>
    <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
    <key>StandardOutPath</key><string>/tmp/print-agent.log</string>
    <key>StandardErrorPath</key><string>/tmp/print-agent.err</string>
</dict>
</plist>
EOF

mkdir -p release
pkgbuild --root "$PKGROOT" \
  --identifier com.print-agent.core \
  --version "$VERSION" \
  --install-location / \
  "release/print-agent-darwin-$GOARCH.pkg"
echo "== 完成: release/print-agent-darwin-$GOARCH.pkg"
echo "提示：未签名 pkg 首次打开需右键→打开，或在 系统设置→隐私与安全性 允许。"