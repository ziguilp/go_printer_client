Printer Agent V1.0 开发方案
一、项目定位
项目 最终设计
项目名称 Print Agent
核心语言 Go
软件类型 跨平台原生应用程序及后台服务
支持系统 Windows、macOS、Linux
CPU 架构 AMD64、ARM64
运行模式 Local Mode、LAN Mode
部署方式 可执行程序、原生安装包
对外服务 HTTP、HTTPS、WebSocket
管理界面 内嵌响应式 Web UI
本地数据库 SQLite
移动端支持 iPhone、iPad、Android 手机及平板
网络要求 支持完全离线的局域网
开源协议 建议 Apache 2.0
商业软件依赖 无强制付费依赖
Docker 不考虑
Cloud Server 不考虑

软件安装完成后即可独立运行，不需要另外部署任何服务器、数据库、中间件或前端运行环境。 Linux 系统仍可能需要安装 CUPS 等系统打印组件，具体取决于使用的打印方式。
二、最终系统架构
全部功能运行于同一套原生程序内部，无云端依赖，无容器依赖。所有代码关键节点保留好中文注释和说明

三、仅保留两种运行模式

Local Mode · 本机模式

默认运行模式，仅允许当前电脑访问。

http://127.0.0.1:17890

适合 Web ERP、收银系统、桌面软件等场景。局域网其他设备无法直接连接。

LAN Mode · 局域网模式

管理员主动开启，允许同一局域网内的设备访问。

http://192.168.1.100:17890

http://print-agent.local:17890

手机和平板无须安装额外 App，即可通过浏览器上传文件并打印。

两个模式使用同一套程序、数据库、打印引擎及 HTTP API，仅网络监听范围及访问权限存在区别。

四、原生程序运行及安装方式
既然不考虑 Docker，我建议将软件设计为以下两个组成部分，但最终打包在同一套安装程序中。
组件 功能
Print Agent Core 后台服务、HTTP API、打印引擎、任务管理
Print Agent Manager 系统托盘、启动停止、状态显示、打开管理页面

Core 可以完全独立运行，Manager 属于可选的桌面管理组件。Linux 无桌面环境也可以正常使用。
4.1 Windows
建议支持 Windows 10、Windows 11。

- 提供 .exe 安装程序。
- 支持免安装便携版本。
- 支持 Windows Service 后台运行。
- 支持当前用户模式运行。
- 支持开机自动启动。
- 支持系统托盘。
- 支持安装、升级和卸载。
- 使用 Windows Spooler 和 GDI 实现系统打印。
  4.2 macOS
  同时支持 Intel 和 Apple Silicon 芯片。
- 提供 .pkg 安装包。
- 提供独立可执行程序。
- 支持 LaunchAgent 后台运行。
- 支持 LaunchDaemon（需要验证权限）。
- 支持菜单栏图标。
- 支持登录后自动启动。
- 支持安装、升级和卸载。
- 优先使用系统 CUPS 打印能力。
  4.3 Linux
  优先支持 Ubuntu、Debian，同时兼顾其他主流发行版。
- 提供 .deb、.rpm 安装包。
- 提供独立二进制程序。
- 支持 systemd 后台运行。
- 支持开机自动启动。
- 支持无桌面环境。
- 支持树莓派、ARM64 小型主机。
- 使用 CUPS、IPP、RAW TCP 实现打印。
  4.4 最终发布产物
  release/
  ├── print-agent-windows-amd64-setup.exe
  ├── print-agent-windows-amd64-portable.zip
  ├── print-agent-windows-arm64-setup.exe
  ├── print-agent-darwin-amd64.pkg
  ├── print-agent-darwin-arm64.pkg
  ├── print-agent-linux-amd64.deb
  ├── print-agent-linux-arm64.deb
  ├── print-agent-linux-amd64.rpm
  ├── print-agent-linux-arm64.rpm
  ├── print-agent-linux-amd64.tar.gz
  ├── print-agent-linux-arm64.tar.gz
  └── checksums.txt

以上为计划交付的安装产物，而非已经开发完成的文件。

五、系统托盘设计
虽然管理界面使用内嵌 Web UI，但我建议桌面系统增加一个轻量级系统托盘程序，方便普通用户使用。

---

## Printer Agent

● 服务运行中 V1.0.0
运行模式：局域网模式
地址：192.168.1.100:17890

### 打开管理控制台

- 打印机管理 3台

- 打印任务 0

- 手机连接二维码

- 复制服务地址

- 启用局域网访问

- 开机自动启动

### 设置

- 重启打印服务
- 停止打印服务
- 退出托盘程序

系统托盘交互原型，实际界面使用各操作系统原生菜单风格。
注意，退出托盘程序不应默认停止后台打印服务。

---

这样用户不需要了解 Go、HTTP 服务以及端口配置，安装后就可以正常使用。

系统托盘建议作为 P1 功能，不要让 GUI 依赖影响核心程序的跨平台构建。
六、重新确定功能优先级
功能模块 优先级 V1.0
Windows 系统打印驱动 P0 必须
macOS 系统打印驱动 P0 必须
Linux CUPS 打印驱动 P0 必须
RAW TCP 打印 P0 必须
IPP/IPPS 打印 P0 必须
PDF 打印 P0 必须
图片打印 P0 必须
文本打印 P0 必须
ESC/POS、ZPL、TSPL P0 必须
HTTP REST API P0 必须
HTTPS P0 必须
WebSocket/SSE P0 必须
SQLite 持久化 P0 必须
本机模式 P0 必须
局域网模式 P0 必须
客户端认证与配对 P0 必须
mDNS 设备发现 P0 必须
手机连接二维码 P0 必须
响应式 Web UI P0 必须
JavaScript SDK P0 必须
原生安装程序 P0 必须
系统服务与自动启动 P0 必须
系统托盘 P1 建议
SNMP 状态检测 P1 建议
LPR/LPD 打印 P1 建议
HTML 转换打印 P1 建议
自动更新 P1 建议
AirPrint Server P2 后续评估
Android 系统打印集成 P2 后续评估
云端打印 — 不开发
Docker 部署 — 不开发

七、精简后的项目目录
print-agent/
├── cmd/
│ ├── print-agent/
│ │ └── main.go
│ └── print-agent-manager/
│ └── main.go
├── internal/
│ ├── app/
│ ├── api/
│ ├── config/
│ ├── auth/
│ ├── pairing/
│ ├── security/
│ ├── printer/
│ │ └── drivers/
│ │ ├── winspool/
│ │ ├── cups/
│ │ ├── raw/
│ │ ├── ipp/
│ │ ├── lpr/
│ │ └── mock/
│ ├── document/
│ │ ├── pdf/
│ │ ├── image/
│ │ ├── text/
│ │ └── raw/
│ ├── discovery/
│ ├── job/
│ ├── storage/
│ ├── filestore/
│ ├── event/
│ ├── service/
│ │ ├── service_windows.go
│ │ ├── service_darwin.go
│ │ └── service_linux.go
│ ├── tray/
│ ├── audit/
│ └── diagnostics/
├── web/
├── sdk/
│ ├── javascript/
│ └── go/
├── installer/
│ ├── windows/
│ ├── macos/
│ └── linux/
├── examples/
│ ├── javascript/
│ ├── php/
│ ├── python/
│ ├── ios/
│ └── android/
├── configs/
├── migrations/
├── api/
│ └── openapi.yaml
├── tests/
├── docs/
├── .github/
│ └── workflows/
├── .goreleaser.yaml
├── AGENTS.md
├── TASKS.md
├── README.md
├── LICENSE
├── Makefile
└── go.mod

完全删除 Docker、Cloud Server、远程调度、多租户以及云端设备注册相关模块，也不需要为这些功能提前设计抽象层。

八、重新制定 AI 开发任务清单
下面是调整后的开发路线，可以直接复制给 AI，替换上一版任务清单。
V1.0 开发任务进度0 / 95

0%

Phase 0技术可行性验证0/8[ ] 验证 Windows Spooler 打印
[ ] 验证 Windows PDF 渲染与 GDI 打印
[ ] 验证 macOS CUPS 打印
[ ] 验证 Linux CUPS 打印
[ ] 验证 RAW TCP 和 IPP/IPPS
[ ] 验证 iOS 和 Android 局域网访问
[ ] 验证 AMD64/ARM64 构建
[ ] 审查第三方依赖许可证

Phase 1基础项目框架0/10
Phase 2跨平台打印引擎0/15
Phase 3任务调度和持久化0/11
Phase 4本地与局域网服务0/13
Phase 5Web UI 与 SDK0/11
Phase 6原生应用及安装部署0/12
Phase 7测试及正式发布0/15
复制完整 TASKS.md

九、修订后的 AI 开发指令（AGENTS.md）
以下指令可以覆盖上一版 AGENTS.md，技术细节仍以前面的需求文档为基础。
Print Agent V1.0 — AI 开发执行规范

1. 项目目标
   使用 Golang 开发一个轻量级、跨平台、独立安装运行的打印代理程序 Print Agent。

将操作系统打印机、USB 打印机、局域网打印机统一抽象为标准网络打印资源，通过 HTTP、HTTPS、WebSocket API 向 Web、PC、手机和平板设备提供打印服务。

软件必须支持完全离线的局域网环境。2. 项目范围
支持：

- Windows AMD64、ARM64。
- macOS Intel、Apple Silicon。
- Linux AMD64、ARM64。
- Local Mode 本机模式。
- LAN Mode 局域网模式。
- 原生安装程序。
- 独立可执行程序。
- 操作系统后台服务。
- 开机自动启动。
- 响应式内嵌 Web UI。
- 可选系统托盘程序。
  明确禁止引入：
- Cloud Mode。
- 云端 Print Server。
- 远程设备注册及调度。
- Docker 和 Docker Compose。
- Kubernetes。
- MySQL、Redis、RabbitMQ。
- 微服务架构。
- 强制联网认证。
- 强制商业授权组件。
- Java、Node.js、Electron 等额外运行时依赖。
  不要为被排除的功能开发模块、接口、数据库表或复杂的扩展抽象。

3. 技术架构
   采用模块化单体架构。

- Go 标准库 net/http。
- SQLite 本地数据库。
- 统一 PrinterDriver 接口。
- Go Build Tags 隔离平台代码。
- Windows 使用 Win32 Spooler 和 GDI。
- macOS、Linux 优先使用 CUPS。
- 网络打印支持 RAW TCP 和 IPP/IPPS。
- Windows PDF 打印采用经过验证的开源 PDF 渲染组件。
- Vue 3 + TypeScript 开发管理界面。
- 使用 Go embed 嵌入 Web UI。
- 使用 mDNS 实现局域网服务发现。
- 使用 OpenAPI 规范描述所有 HTTP 接口。
  Node.js 仅作为前端构建工具，不作为最终软件的运行依赖。

允许随安装程序提供必要的原生库及 PDF 渲染组件。

所有依赖必须经过许可证审查。4. 核心打印功能
必须实现：

- 系统打印机枚举。
- 网络打印机管理。
- 打印机自动发现。
- USB 系统打印机支持。
- RAW TCP 打印。
- IPP/IPPS 打印。
- PDF 打印。
- PNG/JPEG 打印。
- 文本打印。
- ESC/POS、ZPL、TSPL 原始指令打印。
- 静默打印。
- 打印机能力检测。
- 打印状态查询。
- 打印参数配置。
- 打印测试页。
  禁止将不支持的文档格式直接作为 RAW 数据发送。

禁止伪造打印机能力或打印成功状态。5. 网络运行模式
Local Mode：

- 默认监听 127.0.0.1:17890。
- 禁止其他局域网设备访问。
  LAN Mode：
- 由管理员主动开启。
- 支持指定网络接口及监听地址。
- 支持手机和平板浏览器访问。
- 支持客户端配对和二维码连接。
- 支持 HTTP 和 HTTPS。
- 支持 mDNS 服务发现。
- 支持离线局域网运行。
  任何模式均必须执行身份认证及权限检查。

不得通过关闭浏览器安全机制或系统防火墙来实现兼容性。6. 安全要求
必须实现：

- 首次启动管理员初始化。
- API Token。
- 客户端临时配对。
- 客户端权限撤销。
- 打印机级别访问控制。
- CORS 白名单。
- WebSocket Origin 校验。
- Host 校验及 DNS Rebinding 防护。
- CSRF 防护。
- SSRF 防护。
- 命令注入防护。
- 目录穿越防护。
- 文件上传安全。
- 请求频率限制。
- RAW 打印独立授权。
- 审计日志。
  默认禁止任意 URL 文件下载及本地文件路径读取。

LAN Mode 使用明文 HTTP 时必须明确提示安全风险。7. 任务可靠性
实现 SQLite 持久化任务队列，每台打印机独立调度。

实现任务幂等、状态机、任务取消、安全重试、服务重启恢复及文件清理。

区分打印任务已接收、已提交和实际打印完成。

无法判断任务最终结果时，必须标记 UNKNOWN。

禁止对可能已经打印的任务无条件自动重试。8. 安装和运行
Windows：

- 原生 EXE 安装包。
- 免安装便携版本。
- Windows Service。
- 用户模式运行。
- 自动启动。
- 可选系统托盘。
  macOS：
- Intel 和 ARM64 构建产物。
- PKG 安装包。
- LaunchAgent。
- 可选 LaunchDaemon。
- 可选菜单栏程序。
  Linux：
- AMD64 和 ARM64 可执行程序。
- DEB、RPM 安装包。
- systemd 后台服务。
- 支持无桌面环境。
  核心打印服务必须可以在没有系统托盘和 GUI 的情况下独立运行。

不得默认使用 root 或管理员高权限运行服务。9. 移动端支持
第一版通过内嵌 Web UI 和标准 HTTP API 实现移动端打印。

必须支持：

- iPhone Safari。
- iPad Safari。
- Android Chrome。
- Android 平板。
- 手机上传 PDF 和图片。
- 选择打印机。
- 设置打印参数。
- 查询任务状态。
- 扫码连接打印服务。
  不要求第一版实现 AirPrint Server 或 Android 原生系统打印服务。

10. 开发规范
    严格按照 TASKS.md 中 Phase 0 至 Phase 7 实施。

首先完成跨平台打印技术验证，再实现项目基础架构。

每个阶段必须：

1. 更新任务状态。
2. 实现对应功能。
3. 编写单元测试和集成测试。
4. 执行格式化及静态检查。
5. 验证目标平台构建。
6. 更新技术文档。
7. 更新 CHANGELOG.md。
8. 记录测试结果及遗留问题。
   不得使用空实现、伪造数据或 TODO 替代核心功能。

不得将交叉编译成功视为实际系统运行成功。

无法完成真实打印机验证时，标记 NOT TESTED，并提供人工验证步骤。11. 最终交付

- 完整项目源码。
- Windows、macOS、Linux 可运行程序。
- 原生安装包及安装卸载脚本。
- 跨平台打印驱动。
- 内嵌 Web 管理界面。
- HTTP/HTTPS/WebSocket API。
- JavaScript 和 Go SDK。
- PHP、Python、Swift、Kotlin 调用示例。
- SQLite 数据库及 Migration。
- Mock Printer。
- 单元测试及集成测试。
- 自动构建发布流水线。
- OpenAPI 文档。
- 中英文 README。
- 用户安装使用手册。
- 安全说明。
- TEST_REPORT.md。
- TASKS.md。
- CHANGELOG.md。
- LICENSE。
- THIRD_PARTY_NOTICES.md。
- SBOM。
  最终目标是一个安装即可使用、无需云端服务、无需容器环境、能够长期稳定运行的跨平台局域网打印软件。

请从 Phase 0 开始执行。

十、最终用户使用效果
以一台连接 USB 打印机的 Windows 电脑为例：
1

安装程序

下载并安装 Print Agent。

2

自动识别

程序读取操作系统已经安装的打印机。

3

启用局域网模式

管理员允许局域网设备连接。

4

手机扫码

手机连接同一 Wi-Fi，扫描配对二维码。

5

选择打印文件

上传 PDF 或图片，设置纸张及份数。

6

执行打印

后台服务调用 Windows 打印驱动完成打印。

整个过程不需要互联网，不需要公网 IP，不需要云服务器，也不需要 Docker。
十一、需要特别注意的技术边界
目前还存在以下需要在 Phase 0 中验证的问题：
技术问题 重要程度
Windows PDF 静默打印及排版质量 高
系统服务与当前用户打印机权限差异 高
移动浏览器访问局域网 HTTPS/HTTP 服务 高
ARM64 原生 PDF 渲染库支持 中高
macOS 安装包签名及公证成本 中高
不同品牌打印机的状态反馈能力 中高
跨平台系统托盘兼容性 中
mDNS 跨网段设备发现 中
