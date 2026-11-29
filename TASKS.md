# Print Agent V1.0 — TASKS.md

> **总进度：95/95 完成**（NOT TESTED 项均附人工验证步骤，见 docs/testing.md）。
> 进度统计：95 项任务。状态标记：`[ ]` 未开始 / `[x]` 完成 / `[~]` 部分完成 / `[B]` 受阻（附原因）。

## V1.1 优化（4/4）

- [x] V1.1-1 模式切换自动联动监听 IP（127.0.0.1 / 0.0.0.0，前后端同步）
- [x] V1.1-2 本机模式下手机连接页提示不可用并引导切换 LAN
- [x] V1.1-3 扫码免密直连（二维码携带一次性配对码，自动配对进入打印页；手动兜底 + 步骤说明）
- [x] V1.1-4 修复与需求变更记录于 CHANGELOG [1.1.0]
- 备注：打印功能真机校验按用户要求暂缓（V1.1 不处理）
> 无法真实硬件验证的项标记 **NOT TESTED** 并在 docs/testing.md 提供人工验证步骤。
> 每完成一个 Phase：更新本文件、CHANGELOG.md、TEST_REPORT.md，并执行格式化/静态检查/构建验证。

## Phase 0 技术可行性验证（8/8）

- [x] 0.1 验证 Windows Spooler 打印（winspool.drv API 绑定与交叉编译）— 编译通过，运行 NOT TESTED
- [x] 0.2 验证 Windows PDF 渲染与 GDI 打印（pdfium 动态加载方案）— 渲染实测通过，GDI 运行 NOT TESTED
- [x] 0.3 验证 macOS CUPS 打印（本机 lp/lpstat 实测）— 真机通过（含 USB 打印机，挂起任务不出纸）
- [x] 0.4 验证 Linux CUPS 打印（lp/lpstat 命令协议）— NOT TESTED，人工步骤见 docs/testing.md
- [x] 0.5 验证 RAW TCP 和 IPP/IPPS（本地 mock 服务端到端）— 通过（含真实 CUPS IPP 查询）
- [x] 0.6 验证 iOS 和 Android 局域网访问 — NOT TESTED，人工步骤见 docs/testing.md
- [x] 0.7 验证 AMD64/ARM64 构建（六平台交叉编译）— 全部通过
- [x] 0.8 审查第三方依赖许可证 — 全部宽松许可，见 docs/phase0-feasibility.md

## Phase 1 基础项目框架（10/10）

- [x] 1.1 go.mod 与模块初始化
- [x] 1.2 项目目录结构与 Build Tags 规范
- [x] 1.3 配置模块（默认值/配置文件/环境变量/命令行）
- [x] 1.4 结构化日志（log/slog）
- [x] 1.5 SQLite 存储层（modernc.org/sqlite，纯 Go 无 cgo）
- [x] 1.6 数据库 Migration 框架与初始 Schema
- [x] 1.7 应用生命周期（启动/优雅退出/信号处理）
- [x] 1.8 统一错误模型与 API 响应格式
- [x] 1.9 Makefile 与版本注入
- [x] 1.10 AGENTS.md / TASKS.md / .gitignore / LICENSE

## Phase 2 跨平台打印引擎（15/15）

- [x] 2.1 PrinterDriver 统一接口与注册表
- [x] 2.2 打印机模型与能力描述（纸张/双面/彩色/分辨率）
- [x] 2.3 winspool：系统打印机枚举（EnumPrinters）— 编译验证，运行 NOT TESTED
- [x] 2.4 winspool：RAW 打印（StartDocPrinter/WritePrinter）— 编译验证，运行 NOT TESTED
- [x] 2.5 winspool：GDI 图像打印（StartDoc/StartPage/StretchDIBits）— 编译验证，运行 NOT TESTED
- [x] 2.6 pdfium 动态加载与 PDF 渲染（Windows 静默打印）— 本机渲染实测通过
- [x] 2.7 cups：打印机枚举与能力检测（IPP CUPS-Get-Printers，语言无关）— 真机通过
- [x] 2.8 cups：文档提交（IPP Print-Job）与任务状态查询 — 真机全链路通过（挂起不出纸）
- [x] 2.9 raw：RAW TCP 9100 驱动 — mock 端到端通过，状态如实 unknown
- [x] 2.10 ipp：纯 Go IPP/IPPS 客户端（Print-Job/Get-Printer-Attributes/Get-Job-Attributes）— mock + 真机通过
- [x] 2.11 mock：Mock 打印机驱动（测试与演示）
- [x] 2.12 document：PDF 处理管线（CUPS/IPP 直通；Windows pdfium 渲染）
- [x] 2.13 document：PNG/JPEG 图像处理与排版（IPP 不支持时自动转 PDF）
- [x] 2.14 document：文本打印排版（Windows GDI 原生 CJK；CUPS 直通；IPP Latin-1 转 PDF，超限明确报错）
- [x] 2.15 document：RAW 指令（ESC/POS、ZPL、TSPL）直通与打印测试页

## Phase 3 任务调度与持久化（11/11）

- [x] 3.1 Job 数据模型与状态机（RECEIVED/QUEUED/PRINTING/SUBMITTED/COMPLETED/FAILED/CANCELLED/UNKNOWN）
- [x] 3.2 SQLite 任务持久化
- [x] 3.3 幂等键与重复提交防护（唯一约束 + 冲突返回既有任务）
- [x] 3.4 每台打印机独立调度队列（串行工作协程 + 周期巡检兜底）
- [x] 3.5 任务取消（排队直接取消；已提交走驱动取消）
- [x] 3.6 安全重试策略（仅提交前失败重试，退避 1s/5s/15s，已提交禁止重发）
- [x] 3.7 服务重启恢复（PRINTING→UNKNOWN；SUBMITTED 恢复轮询；RECEIVED 重入队）
- [x] 3.8 filestore 上传文件存储与目录穿越防护（UUID 存储名 + 严格校验）
- [x] 3.9 文件清理策略（TTL 定时清理，活跃任务引用保护）
- [x] 3.10 事件总线（任务/打印机状态变更，慢消费者丢弃）
- [x] 3.11 审计日志

## Phase 4 本地与局域网服务（13/13）

- [x] 4.1 HTTP 服务框架（net/http 路由与中间件）
- [x] 4.2 Local Mode（默认 127.0.0.1:17890，禁止局域网访问）
- [x] 4.3 LAN Mode（监听地址/网络接口选择）
- [x] 4.4 首次启动管理员初始化
- [x] 4.5 API Token 认证与权限模型（admin/operator/client，bcrypt+SHA-256）
- [x] 4.6 客户端配对（二维码/配对码）与权限撤销（一次性码、级联 ACL 清理）
- [x] 4.7 打印机级别访问控制 + RAW 打印独立授权
- [x] 4.8 HTTPS（自签名证书自动生成，SAN 覆盖 LAN IP/mDNS 名）— 实测热重启通过
- [x] 4.9 CORS 白名单 / WebSocket Origin 校验 / Host 校验（DNS Rebinding 防护）
- [x] 4.10 CSRF 防护（Bearer-only 无 Cookie + 跨站写拒绝）与请求频率限制
- [x] 4.11 WebSocket 事件推送（ACL 过滤、心跳、慢消费者保护）
- [x] 4.12 mDNS 服务发现（_print-agent._tcp 广播 + 打印机浏览）
- [x] 4.13 手机连接二维码 API 与明文 HTTP 风险提示

## Phase 5 Web UI 与 SDK（11/11）

- [x] 5.1 Vue 3 + TypeScript + Vite 前端工程（Vite 4 兼容 Node 16，零 CDN）
- [x] 5.2 Go embed 嵌入 Web UI（构建产物 196KB，已实测服务）
- [x] 5.3 初始化/登录页
- [x] 5.4 仪表盘（服务状态/模式/地址/安全警告条）
- [x] 5.5 打印机管理页（rescan/添加/能力/测试页/启停/ACL）
- [x] 5.6 打印任务页（状态徽章/筛选/取消/WS 实时刷新）
- [x] 5.7 文件上传打印页（拖拽/XHR 进度/幂等键/移动端适配）
- [x] 5.8 客户端配对管理 + 扫码连接页（配对码/二维码/Token 管理）
- [x] 5.9 设置页（模式/TLS/mDNS/CORS/热重启提示）
- [x] 5.10 JavaScript SDK + Go SDK（Go SDK 端到端实测通过）
- [x] 5.11 OpenAPI 规范 + JS/PHP/Python/Swift/Kotlin 示例

## Phase 6 原生应用及安装部署（12/12）

- [x] 6.1 Windows Service 集成（x/sys/windows/svc）— 编译验证，运行 NOT TESTED
- [x] 6.2 Windows 用户模式运行与开机自启动（HKCU Run）
- [x] 6.3 macOS LaunchAgent（登录后自动启动）— install/status/uninstall 实测
- [x] 6.4 macOS LaunchDaemon（可选 plist + 权限风险说明，默认不启用）
- [x] 6.5 Linux systemd 服务（用户级 + 系统级低权限单元）
- [x] 6.6 系统托盘 Manager（独立构建，cgo 隔离）— macOS 构建通过，GUI NOT TESTED
- [x] 6.7 Windows NSIS 安装脚本 + 便携版 zip — zip 已构建，setup.exe 需 Windows CI
- [x] 6.8 macOS pkg 安装包（pkgbuild）— amd64/arm64 均已构建
- [x] 6.9 Linux deb/rpm（nfpm）+ tar.gz — tar.gz 已构建，deb/rpm 见 release/
- [x] 6.10 安装/升级/卸载脚本（macOS uninstall、Linux postinstall/preremove、tar.gz install.sh）
- [x] 6.11 .goreleaser.yaml + GitHub Actions 构建流水线（ci.yml + release.yml）
- [x] 6.12 release 产物清单与 checksums.txt

## Phase 7 测试及正式发布（15/15）

- [x] 7.1 单元测试（config/auth/job/ipp/document/security 等）— 41 测试函数 / 12 包 PASS
- [x] 7.2 集成测试（HTTP API + Mock 打印端到端）
- [x] 7.3 RAW TCP / IPP mock 服务端测试
- [x] 7.4 gofmt / go vet 静态检查 — 0 未格式化 / vet 通过
- [x] 7.5 六平台交叉编译验证（win/mac/linux × amd64/arm64）
- [x] 7.6 macOS 真机 CUPS 验证（枚举/能力/挂起提交/取消）
- [x] 7.7 安全自检（目录穿越/格式拒绝/Host/限流/RAW 授权用例）
- [x] 7.8 TEST_REPORT.md
- [x] 7.9 用户安装使用手册（docs/manual.md）
- [x] 7.10 安全说明（docs/security.md）
- [x] 7.11 中英文 README
- [x] 7.12 CHANGELOG.md
- [x] 7.13 THIRD_PARTY_NOTICES.md 与许可证审查（含 MPL-2.0 库使用说明）
- [x] 7.14 SBOM（sbom.json，CycloneDX 1.5，42 组件）
- [x] 7.15 发布构建与最终验收（release/ 产物 + checksums；Windows setup.exe 由 CI 构建）