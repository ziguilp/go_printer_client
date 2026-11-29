# Phase 0 技术可行性验证报告

日期：2026-11-29　环境：macOS 26.7.3（Intel x86_64）/ Go 1.27.3 / CUPS 2.3.4

## 验证结果汇总

| # | 验证项 | 结果 | 说明 |
|---|--------|------|------|
| 0.1 | Windows Spooler 打印 | 编译验证通过 / 运行 NOT TESTED | winspool.drv 纯 syscall 绑定（EnumPrinters/RAW/GDI），windows/amd64 与 arm64 交叉编译通过；无 Windows 真机 |
| 0.2 | Windows PDF 渲染与 GDI 打印 | 渲染引擎实测通过 / GDI 运行 NOT TESTED | pdfium 147.0.7690 动态加载（purego，无 cgo），本机渲染 1275×1650px 成功；GDI 路径需 Windows 真机 |
| 0.3 | macOS CUPS 打印 | **真机验证通过** | 本机 3 台打印机（含 USB HP LaserJet M1522nf）；lpstat 枚举、IPP 属性查询（43 种文档格式）、lp 挂起任务提交（job-220）、cancel 取消均成功，未消耗纸张 |
| 0.4 | Linux CUPS 打印 | NOT TESTED | 无 Linux 真机；驱动复用 lp/lpstat/lpoptions 命令协议（与 macOS 相同），人工步骤见 docs/testing.md |
| 0.5 | RAW TCP 与 IPP/IPPS | **端到端验证通过** | RAW：本地 mock 9100 服务端收发 ESC/POS 字节一致；IPP：mock Print-Job 往返 + 本机真实 CUPS Get-Printer-Attributes |
| 0.6 | iOS/Android 局域网访问 | NOT TESTED | 无移动设备；人工步骤见 docs/testing.md |
| 0.7 | AMD64/ARM64 构建 | **六平台交叉编译通过** | windows/darwin/linux × amd64/arm64 全部编译成功（含 pdfium 动态加载层） |
| 0.8 | 第三方依赖许可证 | 通过 | 全部宽松许可，与 Apache-2.0 兼容，见下表 |

## 关键技术发现（实测）

1. **IPP end-of-attributes 标签为 0x03**（RFC 8010 §3.5.1）。开发中曾误用 0x01
   （operation-attributes），导致 cupsd 报「无效的群组标记」。已修正并回归验证。
2. **macOS cupsd 按需启动**：TCP 631 监听随 cupsd 空闲退出而消失；
   Unix domain socket `/private/var/run/cupsd` 由 launchd 常驻，是本机 CUPS 的可靠通道。
   IPP 客户端已支持 `SetUnixSocket`。
3. **pdfium 页面尺寸**用 `FPDF_GetPageSizeByIndex`（出参 double）获取，
   避免浮点返回值 ABI 问题；全部绑定函数为整数/指针签名，六平台安全。
4. **pdfium 输出透明背景**，打印管线必须预填白底；BGRA→RGBA 在 Go 侧转换。
5. GitHub 直连不可达（沙箱网络），pdfium 预编译库经镜像下载验证；
   CI 与用户构建脚本使用官方 GitHub Releases 地址。

## 依赖许可证审查（0.8）

| 依赖 | 版本 | 许可证 | 用途 |
|------|------|--------|------|
| modernc.org/sqlite | v1.63.0 | BSD-3-Clause | SQLite 纯 Go 驱动 |
| modernc.org/libc 等 | v1.80.1 | BSD-3-Clause | sqlite 传递依赖 |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause | Win32 API |
| golang.org/x/image | v0.48.0 | BSD-3-Clause | 字体/图像处理 |
| github.com/ebitengine/purego | v0.11.3 | Apache-2.0 | 动态库加载（无 cgo） |
| github.com/grandcat/zeroconf | v1.0.0 | MIT | mDNS 发现 |
| github.com/miekg/dns | v1.1.27 | BSD-3-Clause | zeroconf 传递依赖 |
| github.com/skip2/go-qrcode | v0.0.0-20200617 | MIT | 二维码生成 |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause | WebSocket |
| pdfium（原生库，随包附带） | 147.0.7690 | BSD-3-Clause（打包脚本 MIT） | PDF 渲染 |

结论：无 GPL/AGPL/商业强制依赖，满足 prod.md 许可证要求。

## 遗留风险与人工验证

- Windows Spooler/GDI 运行、Linux CUPS、移动端浏览器访问均标记 NOT TESTED，
  人工验证步骤集中在 docs/testing.md（Phase 7 完善）。
- macOS 安装包签名/公证需要 Apple Developer 账号（$99/年），V1.0 提供未签名 pkg +
  右键打开说明，CI 预留签名钩子。
- Windows Service（Session 0）访问当前用户打印机的权限差异需在真机验证，
  文档建议默认以用户模式运行。

## 复现命令

```bash
# 探针（RAW TCP / IPP mock / 本机 CUPS / pdfium 渲染）
PDFIUM_LIB_DIR=<pdfium库目录> go run ./tests/probes/phase0
# 六平台交叉编译
for os in windows darwin linux; do for arch in amd64 arm64; do
  GOOS=$os GOARCH=$arch go build ./...
done; done
```