# 第三方组件声明（THIRD PARTY NOTICES）

Print Agent 以 Apache-2.0 发布。以下第三方组件随产品分发或用于构建。
全部组件许可证与 Apache-2.0 兼容；MPL-2.0 组件以未修改库形式使用（文件级 copyleft，不传染）。

## 随二进制分发的 Go 依赖

| 组件 | 版本 | 许可证 | 用途 |
|------|------|--------|------|
| modernc.org/sqlite | v1.63.0 | BSD-3-Clause | 纯 Go SQLite 驱动 |
| modernc.org/libc | v1.80.1 | BSD-3-Clause | sqlite 运行时 |
| modernc.org/memory | v1.12.1 | BSD-3-Clause | 内存管理 |
| modernc.org/mathutil | v1.7.1 | BSD-3-Clause | 数学工具 |
| modernc.org/cc/v4, ccgo/v4, fileutil, gc/v2, gc/v3, goabi0, opt, sortutil, strutil, token | 见 go.mod | BSD-3-Clause | sqlite 传递依赖 |
| github.com/hashicorp/golang-lru/v2 | v2.0.7 | **MPL-2.0**（未修改库使用） | sqlite 缓存 |
| github.com/ncruces/go-strftime | v1.1.0 | MIT | 时间格式化 |
| github.com/dustin/go-humanize | v1.1.0 | MIT | 数值格式化 |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129 | BSD-3-Clause | 大数 FFT |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause | UUID |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause | Win32 API |
| golang.org/x/crypto | v0.59.0 | BSD-3-Clause | bcrypt |
| golang.org/x/net, x/text, x/sync, x/term, x/mod, x/tools, x/xerrors | 见 go.mod | BSD-3-Clause | 传递依赖 |
| github.com/ebitengine/purego | v0.11.3 | Apache-2.0 | 动态库加载（无 cgo） |
| github.com/grandcat/zeroconf | v1.0.0 | MIT | mDNS |
| github.com/miekg/dns | v1.1.27 | BSD-3-Clause | DNS（zeroconf 依赖） |
| github.com/cenkalti/backoff | v2.2.1 | MIT | 退避（zeroconf 依赖） |
| github.com/skip2/go-qrcode | v0.0.0-20200617 | MIT | 二维码 |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause | WebSocket |
| github.com/pkg/errors | v0.9.1 | BSD-2-Clause | 错误包装（传递） |
| github.com/mattn/go-isatty | v0.0.24 | MIT | 终端检测（传递） |
| github.com/google/pprof | 见 go.mod | Apache-2.0 | 性能分析（传递） |

## 托盘 Manager 额外依赖（可选组件）

| 组件 | 版本 | 许可证 |
|------|------|--------|
| github.com/energye/systray | v1.0.3 | Apache-2.0 |
| github.com/godbus/dbus/v5 | v5.1.0 | BSD-2-Clause |

## 随安装包附带的原生库

| 组件 | 版本 | 许可证 | 说明 |
|------|------|--------|------|
| pdfium | chromium/7690 (147.0) | BSD-3-Clause | PDF 渲染（Windows 静默打印） |
| pdfium-binaries 打包脚本 | — | MIT | bblanchon/pdfium-binaries 预编译分发 |

pdfium 完整许可文本见原生库分发目录 `licenses/`。

## 前端（构建期依赖，产物为 MIT 许可代码编译结果）

| 组件 | 许可证 |
|------|--------|
| vue 3.x | MIT |
| vue-router 4.x | MIT |
| vite 4.x / @vitejs/plugin-vue | MIT |
| typescript 5.x | Apache-2.0 |

前端运行时产物仅包含 vue 与 vue-router（均 MIT），无 CDN 外部资源。

## 许可证全文

各组件许可证全文见 Go 模块缓存对应目录的 LICENSE 文件；
Apache-2.0 全文见本仓库 LICENSE；BSD/MIT/MPL-2.0 为标准许可证文本。
MPL-2.0 组件（golang-lru）源码未修改，按 MPL §3.3 以库形式分发，不影响整体 Apache-2.0 许可。