# Print Agent V1.0 — AI 开发执行规范（AGENTS.md）

完整需求见 `docs/requirements-prod.md`（原始 prod.md）。本文件为执行摘要。

## 项目目标
Go 开发的轻量级、跨平台、独立安装运行的打印代理。将系统/USB/局域网打印机统一抽象为标准网络打印资源，
通过 HTTP/HTTPS/WebSocket 向 Web、PC、手机、平板提供打印服务。必须支持完全离线局域网。

## 范围与禁止项
- 支持：Windows/macOS/Linux × AMD64/ARM64；Local/LAN 两种模式；原生安装包；系统服务；自启动；内嵌 Web UI；可选托盘。
- 禁止：Cloud Mode、云端服务器、远程注册调度、Docker/K8s、MySQL/Redis/RabbitMQ、微服务、强制联网认证、
  强制商业组件、Java/Node.js/Electron 运行时依赖（Node 仅作前端构建工具）。
- 不为被排除功能预留模块、接口、表或抽象层。

## 技术架构（已拍板决策）
- 模块化单体；Go 标准库 net/http；Build Tags 隔离平台代码。
- SQLite：`modernc.org/sqlite`（纯 Go，无 cgo，保证六平台交叉编译）。
- Windows：Win32 Spooler（RAW）+ GDI（图像）；PDF 渲染用 **pdfium 动态加载**（BSD 许可，随安装包附带原生库）。
- macOS/Linux：CUPS（IPP 直连本机 cupsd：macOS 走 Unix socket，Linux 走 socket/TCP 631；
  相比 lp/lpstat 命令解析，IPP 结构化响应不受系统语言影响，且无命令注入面）。
- 网络打印：RAW TCP 9100、纯 Go IPP/IPPS 客户端。
- 前端：Vue 3 + TypeScript + Vite，go:embed 嵌入。
- mDNS 服务发现；OpenAPI 描述全部 HTTP 接口。
- 托盘 Manager 为独立可选程序（cgo 依赖隔离，不影响 Core 交叉编译）。

## 核心打印要求
系统打印机枚举、网络打印机管理、自动发现、RAW/IPP、PDF/PNG/JPEG/文本、ESC/POS/ZPL/TSPL、
静默打印、能力检测、状态查询、参数配置、测试页。
**禁止**将不支持的文档格式直接作为 RAW 发送；**禁止**伪造打印机能力或打印成功状态。

## 网络模式
- Local：默认 127.0.0.1:17890，禁止局域网访问。
- LAN：管理员主动开启；支持接口/地址选择、配对、二维码、HTTP/HTTPS、mDNS、离线运行。
- 任何模式必须认证与权限检查。不得关闭浏览器安全机制或系统防火墙。

## 安全清单
管理员初始化、API Token、临时配对、权限撤销、打印机级 ACL、RAW 独立授权、CORS 白名单、
WS Origin 校验、Host 校验（DNS Rebinding 防护）、CSRF、SSRF、命令注入、目录穿越、上传安全、
频率限制、审计日志。默认禁止任意 URL 下载与本地路径读取。LAN 明文 HTTP 必须提示风险。

## 任务可靠性
SQLite 持久化队列、每打印机独立调度、幂等、状态机、取消、安全重试、重启恢复、文件清理。
区分「已接收/已提交/实际完成」；无法判定最终结果标记 UNKNOWN；已提交任务禁止无条件自动重试。

## 开发规范
- 严格按 TASKS.md Phase 0–7 实施；每阶段更新任务状态、测试、格式化、静态检查、构建验证、文档、CHANGELOG、遗留问题。
- 关键节点与模块保留中文注释。
- 不得空实现/伪造数据/TODO 替代核心功能；交叉编译成功 ≠ 实际运行成功。
- 无法真机验证标记 NOT TESTED 并给出人工验证步骤（docs/testing.md）。
- 服务默认不得以 root/管理员高权限运行。

## 常用命令
```bash
make build          # 本机构建
make test           # 单元测试
make vet            # go vet
make cross          # 六平台交叉编译
make web            # 前端构建（需要 Node.js，仅构建期）
```