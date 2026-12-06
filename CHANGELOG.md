# Changelog

本项目遵循语义化版本。格式参考 Keep a Changelog。

## [1.2.2] - 2026-12-06

### Fixed（问题修复）
- **托盘「退出」后 Web 管理端仍可访问**：
  - 根因：终端曾执行拼写错误的命令 `print-agent sercie start`
    （service 误拼为 sercie）。CLI 未识别该子命令时**静默落入前台运行
    模式**，产生脱离 launchd 管理的残留进程；托盘退出时 bootout 只能
    移除 launchd 注册，无法停止该进程，服务实际一直在运行。
  - 修复①（CLI 健壮性）：未知非选项参数一律报错并打印用法（退出码 2），
    不再静默启动服务。实测 `sercie start` 正确拒绝。
  - 修复②（停止兜底）：`service stop`/托盘退出在 bootout 后检查服务
    端口，若仍有进程名为 print-agent 的监听进程则发送 SIGTERM 清理
    （按端口+进程名精确匹配，避免误杀）。
  - 验证：真机实测 stop 后健康检查不可达（含残留进程场景）；
    start 后服务由 launchd 管理（PPID=1）且托盘自动拉起。
  - 说明：已安装 pkg（1.1.9）的 CLI 仍含旧行为，安装 1.2.2 pkg 后
    彻底修复；托盘侧兜底清理已即时部署生效。

## [1.2.1] - 2026-12-06

### Fixed（问题修复）
- **「应用程序里出现 2 个 PrintAgent / 2 个 print-agent.service」**：
  - 根因：并非重复安装——/Applications 实际只有 1 个 App。
    Spotlight/Finder 搜索把项目构建目录 dist/ 中的中间副本也索引了
    （组装用 dist/Print Agent.app + 两个 Linux tar 暂存目录里的
    print-agent.service）。
  - 修复：删除 dist 中的 App 中间副本；dist/ 放置 .metadata_never_index
    排除 Spotlight 索引（构建产物不再出现在搜索结果）。
- **状态栏图标消失**：托盘进程被「退出」停止后，双击 App 只确保服务运行、
  不会恢复托盘。启动器补充托盘拉起逻辑（kickstart 优先，bootout 后
  回退 bootstrap），App 成为「服务+托盘」完整恢复入口。
  本机已更新 /Applications 中的启动器并重启托盘验证。

## [1.2.0] - 2026-12-06

### Added（新增）
- **macOS 启动器 App（/Applications/Print Agent.app）**：
  - pkg 安装后出现在「应用程序」/启动台，带品牌图标（icns 全尺寸）。
  - 双击行为：检测服务健康 → 未运行则自动 `service start`
    （v1.1.9 起联动拉起托盘）→ 等待就绪（最多 15 秒）→ 打开 Web 管理页。
  - 端口/TLS 自动读取用户配置；App 为便捷入口，不常驻进程。
  - 源文件：installer/macos/app/（Info.plist + 启动脚本），
    build-pkg.sh 自动组装进 pkg；图标素材 scripts/gen-icon 输出
    iconset，iconutil 预生成 docs/brand/icon.icns。
  - 本机已安装并实测启动成功。

## [1.1.9] - 2026-12-06

### Changed（需求变更）
- **服务启动联动托盘（macOS）**：`print-agent service start` 成功后，
  若托盘登录项 `com.print-agent.manager` 已注册则自动拉起托盘
  （kickstart 优先，bootout 后回退 bootstrap；托盘未注册时静默跳过，
  托盘启动失败不影响服务启动）。
  - 手动启动服务命令（pkg 安装）：`/usr/local/print-agent/bin/print-agent service start`
  - 真机验证：bootout 托盘 + 停止服务后执行 service start，
    服务与托盘均恢复 running。

## [1.1.8] - 2026-12-06

### Changed（需求变更）
- **托盘「退出」行为变更**：按用户要求，退出托盘现在会**同时停止打印服务**
  （原行为为仅退出托盘、服务继续运行）。停止后 Web 管理页不可用，
  下次登录自启或手动执行 `print-agent service start` 恢复。
  docs/manual.md 第 8 节已同步更新。

## [1.1.7] - 2026-12-06

### Fixed（问题修复）
- **macOS 点击状态栏图标无反应**：
  - 根因：energye/systray v1.0.3 的 macOS 实现默认不把菜单挂载到
    NSStatusItem（库内 `setMenu` 被注释，改为按需 `create_menu`），
    托盘程序未显式调用 `CreateMenu()`，导致点击图标无任何反应。
    该缺陷自托盘首版即存在。
  - 修复：菜单项添加完成后显式调用 `systray.CreateMenu()`
    （非 darwin 平台为空操作，不影响 Windows/Linux）。
  - 验证：本机重启托盘后由用户点击确认菜单弹出（两项菜单）。

## [1.1.6] - 2026-12-06

### Added（新增）
- **品牌图标（现代扁平风格）**：蓝色圆角方块 + 白色打印机 + Wi-Fi 信号弧，
  体现局域网无线打印代理定位。
  - 设计源文件：`web/public/favicon.svg`（矢量）；
    渲染器 `scripts/gen-icon`（纯 Go 程序化渲染，4x 超采样抗锯齿，
    同一几何定义输出全部尺寸，无第三方依赖、无 AI 生成水印/噪点）。
  - Web favicon：SVG + 16/32 PNG + favicon.ico + apple-touch-icon(180)，
    index.html 已引用，另加 theme-color。
  - 托盘图标：彩色 32/64（Windows ICO/Linux）+ macOS 单色模板 32/64
    （黑色+alpha，镂空透明，自动适配菜单栏明暗），go:embed 嵌入 Manager，
    替换原程序化像素图标。模板图 alpha 通道已程序化验证。
  - 品牌主视觉：docs/brand/icon-1024.png / icon-512.png。

## [1.1.5] - 2026-12-05

### Changed（需求变更）
- **托盘菜单精简**：仅保留「打开 Web 管理页」与「退出」两项，
  移除状态轮询/模式显示/二维码/复制地址/启停服务等菜单项
  （服务启停仍可用 `print-agent service` 命令或 Web 管理页）。
  退出托盘依旧不停止后台打印服务。
- **托盘支持开机登录自启（macOS）**：用户 LaunchAgent
  `com.print-agent.manager`（RunAtLoad，不设 KeepAlive——手动退出后
  不再拉起，下次登录自动出现图标）。安装步骤见 docs/manual.md 第 8 节。
  已在本机注册并实测由 launchd 启动运行。

## [1.1.4] - 2026-12-05

### Fixed（问题修复）
- **macOS 服务管理兼容系统级（pkg）安装**：
  - 根因：pkg 安装包将 LaunchAgent 注册到 `/Library/LaunchAgents/`（系统级），
    而 `service start/status` 与托盘 Manager 的「重启打印服务」只识别
    用户级 `~/Library/LaunchAgents/`——导致状态误报 not_installed，
    托盘重启会停止服务后无法再拉起。
  - 修复：`Start` 优先 kickstart 已注册标签，用户级 plist 缺失时回退
    系统级 plist bootstrap；`Status` 同时识别两种安装位置；`Install`
    检测到系统级安装时不再创建同名用户级项（避免标签冲突）。
  - 验证：真机实测 `service stop` → 健康检查不可达 → `service start` →
    running + 健康检查恢复（系统级 pkg 安装环境）。

## [1.1.3] - 2026-12-03

### Fixed（问题修复）
- **移动端切换页面后整页字号/底部导航变小**：
  - 根因：并非 CSS 字号被改动（全站均为固定 px），而是移动端浏览器的
    页面级缩放被触发——① iOS 文本自动缩放（text-size-adjust）按页面内容
    宽度自动放大/缩小文字；② 输入框字号 14px < 16px，iOS 聚焦时自动放大
    整页且返回后不一定还原；③ 文档级横向溢出会使 iOS 扩大布局视口
    （整页缩小）。
  - 修复：全局启用 `text-size-adjust: 100%` 禁用自动缩放；移动端
    输入框/下拉框统一 16px 消除聚焦缩放源；`body` 禁止横向溢出，
    宽表格限定在 `.table-wrap` 内部滚动（max-width:100% + 惯性滚动）。
  - 说明：开发环境无移动真机，修复效果需在手机上验证（步骤见下）。
    验证步骤：手机打开上传打印页 → 依次切换仪表盘/任务/打印机/设置 →
    底部导航与各页字号应始终一致；点击份数输入框不应引起页面缩放。

## [1.1.2] - 2026-12-03

### Changed（需求变更）
- **上传打印页选择打印机时可见实时状态**：
  - 下拉选项显示「名称（状态）」（空闲/处理中/离线/已暂停/已停止/未知）；
  - 选中后下方展示状态徽标与中文原因（缺纸/卡纸/设备离线等），
    队列暂停另显「拒绝任务」；
  - 选中离线/停止/暂停打印机时给出黄色提示，建议改选空闲打印机
    （不强制阻止提交——CUPS 队列允许离线排队，设备恢复后自动输出）；
  - 默认选中首台状态可用的打印机；列表每 30 秒自动刷新，
    与后端状态周期同步保持一致。
- 状态中文/颜色映射抽取为前端共享模块（printerState.ts），
  打印机管理页与上传打印页共用，避免两处文案漂移。

## [1.1.1] - 2026-12-03

### Fixed（问题修复）
- **打印机列表状态不准确**：
  - 根因 1：CUPS 枚举（CUPS-Get-Printers）请求了 printer-state 却未解析，
    状态从未入库；列表只展示启动时的陈旧缓存。
  - 根因 2：状态仅在手动点击「能力详情」时更新，无周期刷新。
  - 根因 3：CUPS 语义下设备关机/断线时 printer-state 仍可能为 idle，
    未结合 printer-state-reasons（offline-report/connecting-to-device）
    与 printer-is-accepting-jobs 判定，导致离线打印机显示「空闲」。
  - 修复：DetectedPrinter 携带实时状态；CUPS/winspool 枚举即采集并推导
    有效状态（idle/processing/stopped/offline/paused）；每次同步刷新状态
    （保留其余能力缓存，驱动未提供状态时不覆盖）；后台每 30 秒自动重新
    枚举同步；前端列表每 30 秒自动刷新，新增「已暂停/拒绝任务」徽标与
    状态原因中文展示（缺纸/卡纸/设备离线等）。
  - 验证：本机 3 台真实打印机（均关机/断线）枚举正确报告 offline，
    与系统 lpstat「Looking for printer」一致；新增状态映射与同步回归测试。
  - Windows Spooler 状态位映射同步修正（离线/暂停优先级），
    真机验证标记 NOT TESTED（见 docs/testing.md）。

## [1.1.0] - 2026-11-29

### Changed（需求变更）
- **模式切换自动联动监听 IP**：切换本机/局域网模式时，监听地址自动设为
  127.0.0.1 / 0.0.0.0（后端 PATCH /settings 与前端设置页同步联动）；
  同请求显式指定 host 时以显式值为准。
- **手机扫码免密直连**：管理端生成配对码后，连接二维码 URL 携带一次性配对码
  （`/#/connect?pair=xxxxxx`）；手机扫码后自动完成配对并进入打印页，
  无需手动输入配对码/登录。设备名按 User-Agent 自动识别（iPhone/iPad/Android 等）。
  手动输入配对码保留为兜底方式，连接页补充清晰步骤说明。
- **本机模式手机连接提示**：手机连接页探测到本机模式时，明确提示
  「手机连接不可用，需切换局域网模式」，管理员可一键跳转设置页。

### Fixed（问题修复）
- 修复 CORS 中间件误拒同源请求：浏览器对同源 POST 也携带 Origin 头，
  空白名单下初始化/登录被错误返回「Origin 不在 CORS 白名单」。
  现同源请求始终放行，跨站写请求仍按白名单拒绝（含回归测试）。

### Security
- 二维码 URL 中的一次性配对码：10 分钟有效、仅可使用一次、6 位数字配合限流；
  管理员向可信设备展示二维码即视为授权意图（docs/security.md 已补充说明）。

## [1.0.0] - 2026-11-29

### Added
- Phase 6 原生应用及安装部署：
  - Windows Service（svc/mgr）+ HKCU 自启动；macOS LaunchAgent（实测）+ 可选 LaunchDaemon；
    Linux systemd 用户/系统服务（低权限用户）。
  - 系统托盘 Manager（energye/systray，独立 cgo 构建，程序化图标，退出不会停止服务）。
  - NSIS 安装脚本、macOS pkg（amd64/arm64 已构建）、Linux deb/rpm（nfpm）+ tar.gz、
    Windows 便携 zip、卸载脚本、checksums。
  - .goreleaser.yaml + GitHub Actions CI/Release 流水线。
- Phase 7 测试及正式发布：
  - 41 测试函数 / 12 包全部 PASS；gofmt/go vet 通过；六平台交叉编译通过。
  - TEST_REPORT.md、用户手册、安全说明、中英文 README、THIRD_PARTY_NOTICES、
    CycloneDX SBOM（42 组件）。
- Phase 5 Web UI 与 SDK：
  - Vue 3 + TS + Vite 4 响应式管理界面（8 页面，移动端底部导航，零 CDN，196KB）。
  - go:embed 嵌入，实测静态资源与 SPA 路由正常。
  - JavaScript SDK（零依赖，上传进度/幂等/WS 重连/等待终态）+ Go SDK（端到端实测通过）。
  - OpenAPI 3.0 完整规范；JS/PHP/Python/Swift/Kotlin 调用示例。
- Phase 4 本地与局域网服务：
  - REST API（打印机/任务/客户端/Token/设置/审计/发现/连接信息），OpenAPI 风格统一响应。
  - 管理员初始化、bcrypt 密码、Bearer Token（SHA-256 存储）、三级角色权限。
  - 一次性配对码 + 客户端 ACL（RAW 独立授权）+ 撤销级联。
  - HTTPS 自签名证书（SAN 覆盖 LAN IP/mDNS），设置热重启实测通过。
  - Host 校验（DNS Rebinding）、CORS 白名单、WS Origin 校验、认证限流、Bearer-only CSRF 防护。
  - WebSocket 事件推送（ACL 过滤）、mDNS 广播与打印机浏览、连接二维码（PNG）。
  - 集成测试：全流程/配对/ACL/Host/格式拒绝/限流/设置重启/WS 事件全部通过；
    真实服务冒烟：系统打印机自动同步、mock 打印 COMPLETED、真机能力查询、HTTPS 切换。
- Phase 3 任务调度与持久化：状态机（8 态）、幂等提交、每打印机串行调度、
  提交前安全重试（已提交禁止重发）、重启恢复（UNKNOWN 诚实标记）、
  filestore（UUID 存储名/穿越防护/TTL 清理）、事件总线、审计日志。
  调度器端到端测试（完成/幂等/失败重试/取消/恢复/UNKNOWN）全部通过。
- Phase 2 跨平台打印引擎：
  - PrinterDriver 统一接口与注册表；打印机/能力/参数模型。
  - winspool 驱动：枚举、RAW、GDI 图像、GDI 文本（原生 CJK）、能力检测（编译验证）。
  - cups 驱动：IPP 直连本机 cupsd（Unix socket/TCP），枚举/能力/提交/状态/取消，真机全链路验证。
  - raw 驱动：TCP 9100 直送，份数重复发送，状态如实 unknown。
  - ipp 驱动：网络 IPP/IPPS 直连，格式协商（不支持的图片/文本自动转 PDF）。
  - mock 驱动：内存记录、失败注入、延迟模拟。
  - 文档处理：MIME 签名检测、RAW 授权校验、PNG/JPEG 解码、PDF 生成（图像/文本）、打印测试页。
- Phase 1 基础框架：配置模块（local/lan 模式、回环强制校验）、slog 结构化日志、
  SQLite 存储层（WAL）、内嵌迁移框架与初始 Schema（9 张表）、应用生命周期、
  统一 API 错误模型、Makefile 与版本注入。单元测试 + 启动冒烟通过。
- Phase 0 技术可行性验证：
  - Windows Spooler（winspool.drv）纯 syscall 绑定：枚举/RAW/GDI 图像打印/能力检测（双架构编译验证）。
  - pdfium 动态加载渲染层（purego，无 cgo，六平台），本机渲染实测通过。
  - 纯 Go IPP/1.1 协议栈与客户端（Print-Job/Get-Printer-Attributes/Get-Job-Attributes/Cancel-Job，IPPS、Unix socket）。
  - RAW TCP 9100 与 IPP mock 端到端探针；macOS 真机 CUPS 枚举/属性/挂起提交/取消验证。
  - 六平台（win/mac/linux × amd64/arm64）交叉编译验证。
  - 第三方依赖许可证审查（全部宽松许可）。
- 项目骨架：AGENTS.md、TASKS.md（95 项）、LICENSE（Apache-2.0）、Makefile。

### Fixed
- IPP end-of-attributes 标签修正为 0x03（RFC 8010），修复 cupsd「无效的群组标记」拒绝。