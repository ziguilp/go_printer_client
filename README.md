# Print Agent

**安装即用的跨平台局域网打印代理** —— 把电脑上的打印机变成全局域网可用的打印服务。
手机、平板、Web 系统无需安装 App，浏览器上传文件即可打印。完全离线可用。

[English](#english) | 中文

## 特性

- **跨平台**：Windows 10/11、macOS（Intel / Apple Silicon）、Linux（含树莓派 ARM64）
- **两种模式**：本机模式（默认，仅 127.0.0.1）/ 局域网模式（管理员开启，手机扫码打印）
- **打印能力**：系统打印机（USB）、RAW TCP 9100、IPP/IPPS；PDF / PNG / JPEG / 文本 / ESC/POS / ZPL / TSPL
- **静默打印**：Windows Spooler + GDI + pdfium 渲染；macOS/Linux CUPS
- **现代接口**：HTTP / HTTPS / WebSocket REST API，内嵌响应式 Web 管理界面
- **SDK**：JavaScript、Go；示例：PHP、Python、Swift、Kotlin
- **安全**：管理员初始化、API Token、客户端配对与撤销、打印机级 ACL、RAW 独立授权、
  Host/CORS/CSRF/SSRF/目录穿越防护、限流、审计日志
- **可靠**：SQLite 持久化队列、幂等提交、每打印机独立调度、安全重试、重启恢复、
  无法判定结果诚实标记 UNKNOWN
- **零外部依赖运行**：单二进制 + SQLite 内嵌；无云端、无 Docker、无 Node/Java 运行时

## 快速开始

```bash
# 下载对应平台安装包（release/），或从源码构建：
make build
./bin/print-agent
# 浏览器打开 http://127.0.0.1:17890 → 设置管理员 → 重新扫描打印机 → 打印测试页
```

手机打印：设置 → 局域网模式 → 客户端与配对 → 生成配对码 → 手机扫码连接。

详见 [用户手册](docs/manual.md)。

## 系统集成

```bash
curl -X POST http://127.0.0.1:17890/api/v1/jobs \
  -H "Authorization: Bearer <token>" \
  -F "file=@doc.pdf" -F "printer_id=<id>" \
  -F 'options={"copies":1}' -F "idempotency_key=order-123"
```

- API 规范：[api/openapi.yaml](api/openapi.yaml)
- SDK：[sdk/javascript](sdk/javascript/) · [sdk/go](sdk/go/)
- 示例：[examples/](examples/)（JS / PHP / Python / Swift / Kotlin）

## 构建

```bash
make build     # 本机构建（核心程序纯 Go 无 cgo）
make test      # 单元测试
make cross     # 六平台交叉编译
make web       # 前端构建（Node.js 仅构建期需要）
make manager   # 系统托盘（本机平台，需 cgo）
sh scripts/build-release.sh   # 发布产物（zip/pkg/deb/rpm/tar.gz/checksums）
```

## 文档

- [用户手册](docs/manual.md) · [安全说明](docs/security.md) · [测试指南](docs/testing.md)
- [Phase 0 可行性报告](docs/phase0-feasibility.md) · [测试报告](TEST_REPORT.md)
- [任务清单](TASKS.md) · [变更日志](CHANGELOG.md) · [第三方声明](THIRD_PARTY_NOTICES.md)

## 许可证

Apache-2.0。pdfium 原生库为 BSD 许可（随安装包附带）。

---

<a name="english"></a>
# Print Agent (English)

**Install-and-run cross-platform LAN print agent.** Turns printers attached to your
computer into a print service for the whole local network. Phones, tablets and web
apps print via browser upload — no app install, fully offline capable.

## Features

- Windows 10/11, macOS (Intel/Apple Silicon), Linux (incl. Raspberry Pi ARM64)
- Local mode (127.0.0.1 only, default) / LAN mode (admin-enabled, QR pairing)
- System/USB printers, RAW TCP 9100, IPP/IPPS; PDF/PNG/JPEG/text/ESC-POS/ZPL/TSPL
- Silent printing: Win32 Spooler + GDI + pdfium; CUPS on macOS/Linux
- HTTP/HTTPS/WebSocket REST API, embedded responsive Web UI
- JavaScript & Go SDKs; PHP/Python/Swift/Kotlin examples
- Security: admin setup, API tokens, client pairing/revocation, per-printer ACL,
  separate RAW authorization, Host/CORS/CSRF/SSRF/path-traversal protections,
  rate limiting, audit log
- Reliability: SQLite job queue, idempotency, per-printer scheduling, safe retries,
  restart recovery, honest UNKNOWN status when outcome cannot be determined
- Single binary, embedded SQLite; no cloud, no Docker, no Node/Java runtime

## Quick start

```bash
make build && ./bin/print-agent
# Open http://127.0.0.1:17890 → set admin → rescan printers → print test page
```

See [docs/manual.md](docs/manual.md) (Chinese) and [api/openapi.yaml](api/openapi.yaml).

## License

Apache-2.0. Bundled pdfium library is BSD-licensed.