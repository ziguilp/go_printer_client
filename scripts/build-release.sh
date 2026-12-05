#!/bin/sh
# Print Agent 发布构建脚本。
# 产物（release/）：
#   print-agent-windows-amd64-portable.zip / arm64
#   print-agent-darwin-amd64.pkg / arm64（仅 macOS 主机）
#   print-agent-linux-amd64.deb / arm64 / .rpm / .tar.gz
#   checksums.txt
# Windows setup.exe 由 NSIS 在 Windows runner 构建（见 .github/workflows/release.yml）。
set -e
cd "$(dirname "$0")/.."
VERSION="${VERSION:-1.1.5}"
LDFLAGS="-s -w -X main.version=$VERSION -X main.commit=$(git rev-parse --short HEAD 2>/dev/null || echo dev)"
mkdir -p dist release

echo "== 1/5 六平台核心构建"
for os in windows darwin linux; do
  for arch in amd64 arm64; do
    ext=""
    [ "$os" = "windows" ] && ext=".exe"
    echo "   $os/$arch"
    GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags "$LDFLAGS" \
      -o "dist/print-agent-$os-$arch$ext" ./cmd/print-agent
  done
done

echo "== 2/5 pdfium 库（可选，离线时跳过）"
if [ ! -d dist/pdfium-linux-amd64 ]; then
  sh scripts/fetch-pdfium.sh || echo "   pdfium 下载失败，产物将不含渲染库（Windows PDF 打印需手动补充）"
fi

echo "== 3/5 Windows 便携版 zip"
for arch in amd64 arm64; do
  stage="dist/portable-windows-$arch"
  mkdir -p "$stage/lib"
  cp "dist/print-agent-windows-$arch.exe" "$stage/print-agent.exe"
  [ -f "dist/pdfium-windows-$arch/bin/pdfium.dll" ] && cp "dist/pdfium-windows-$arch/bin/pdfium.dll" "$stage/lib/"
  cp LICENSE THIRD_PARTY_NOTICES.md "$stage/" 2>/dev/null || true
  printf 'Print Agent 便携版\r\n运行: print-agent.exe\r\n管理控制台: http://127.0.0.1:17890\r\n' > "$stage/README.txt"
  (cd "$stage" && zip -qr "../../release/print-agent-windows-$arch-portable.zip" .)
done

echo "== 4/5 Linux tar.gz / deb / rpm"
for arch in amd64 arm64; do
  stage="dist/tar-linux-$arch"
  mkdir -p "$stage/lib" "$stage/docs"
  cp "dist/print-agent-linux-$arch" "$stage/print-agent"
  [ -f "dist/pdfium-linux-$arch/lib/libpdfium.so" ] && cp "dist/pdfium-linux-$arch/lib/libpdfium.so" "$stage/lib/"
  cp LICENSE THIRD_PARTY_NOTICES.md "$stage/docs/" 2>/dev/null || true
  cp installer/linux/print-agent.service "$stage/docs/" 2>/dev/null || true
  printf '#!/bin/sh\n# 用户级安装：复制二进制并注册 systemd 用户服务\nset -e\nmkdir -p "$HOME/.local/bin"\ncp print-agent "$HOME/.local/bin/"\nexport PATH="$HOME/.local/bin:$PATH"\nprint-agent service install\nprint-agent service autostart on\nprint-agent service start\necho "完成: http://127.0.0.1:17890"\n' > "$stage/install.sh"
  chmod +x "$stage/install.sh"
  tar -czf "release/print-agent-linux-$arch.tar.gz" -C "$stage" .

  # deb/rpm（nfpm 纯 Go，跨平台可用；contents 路径不展开环境变量，按架构生成配置）
  if [ -f "dist/pdfium-linux-$arch/lib/libpdfium.so" ]; then
    sed "s/\${GOARCH}/$arch/g" installer/linux/nfpm.yaml > "dist/nfpm-$arch.yaml"
    go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.3 package \
      --config "dist/nfpm-$arch.yaml" --packager deb --target "release/print-agent-linux-$arch.deb"
    go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.3 package \
      --config "dist/nfpm-$arch.yaml" --packager rpm --target "release/print-agent-linux-$arch.rpm"
  else
    echo "   跳过 deb/rpm（缺 pdfium 库）"
  fi
done

echo "== 5/5 macOS pkg（仅 macOS 主机）与校验和"
if [ "$(uname)" = "Darwin" ]; then
  sh installer/macos/build-pkg.sh x86_64
  sh installer/macos/build-pkg.sh arm64
fi
if command -v sha256sum >/dev/null 2>&1; then
  (cd release && sha256sum * > checksums.txt)
else
  (cd release && shasum -a 256 * > checksums.txt)
fi
echo "== 发布产物:"
ls -la release/