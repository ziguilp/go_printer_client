# Print Agent V1.0 测试报告（TEST_REPORT）

日期：2026-11-29
环境：macOS 26.7.3（Intel x86_64）/ Go 1.27.3 / CUPS 2.3.4 / Node 16.20.0
真实打印机：HP LaserJet M1522nf（USB）、Canon MG2500（网络 IPPS）、Samsung SCX-4x21（网络 IPP）

## 1. 单元测试

`go test ./internal/... ./sdk/...` —— **12 个测试包全部 PASS，41 个测试函数**。

| 包 | 覆盖内容 |
|----|----------|
| internal/config | 默认值/local 回环强制/lan 默认/文件+env 覆盖/非法模式拒绝 |
| internal/storage | 打开/WAL/迁移幂等/9 表存在/幂等键唯一约束 |
| internal/document | MIME 签名检测/扩展名兜底/RAW 授权校验/未识别拒绝 |
| internal/document/pdf | PDF 结构/转义/分页/CJK 诚实报错 |
| internal/document/pdf/pdfium | 动态加载+渲染自生成 PDF（白底/非白像素断言） |
| internal/filestore | 保存/穿越拒绝/大小限制/TTL 清理 |
| internal/job | 状态机/调度完成/幂等/失败重试/取消/重启恢复/UNKNOWN 诚实 |
| internal/printer/drivers/ipp | 编解码往返/1setOf/end-tag 0x03 回归/截断不 panic/resolution |
| internal/printer/drivers/ipp/ippdrv | mock 服务端全流程/格式协商转 PDF |
| internal/printer/drivers/raw | mock 9100 端到端/份数重复/unknown 诚实 |
| internal/printer/drivers/mock | 提交/状态/取消/失败注入 |
| internal/api | 全流程/配对与 ACL/Host 校验/格式拒绝/登录限流/设置重启/WS 事件 |

## 2. 集成与真机验证

| 验证 | 结果 |
|------|------|
| Phase 0 探针（RAW TCP mock / IPP mock / 本机 CUPS IPP / pdfium 渲染） | **PASS** |
| CUPS 驱动真机全链路（枚举 3 台→能力→挂起提交→状态→取消，不出纸） | **PASS** |
| macOS lp 挂起提交 + cancel（job-220） | **PASS** |
| Go SDK 端到端（登录→列表→上传→COMPLETED） | **PASS** |
| 真实服务冒烟：health/初始化/系统打印机自动同步（3 台） | **PASS** |
| mock 打印任务 API 提交→COMPLETED | **PASS** |
| HP 真机能力查询（43 格式 / 13 纸张 / idle） | **PASS** |
| 设置热重启：local→lan+HTTPS，curl -k 验证 | **PASS** |
| LAN 连接信息（含 192.168.3.108 / print-agent.local） | **PASS** |
| 连接二维码 PNG 320×320 | **PASS** |
| Web UI 嵌入服务（index.html + assets 200） | **PASS** |
| macOS LaunchAgent install/status/uninstall | **PASS** |

## 3. 构建验证

- 六平台交叉编译（windows/darwin/linux × amd64/arm64，CGO_ENABLED=0）：**全部通过**
- 托盘 Manager 本机 macOS 构建（cgo）：**通过**（GUI 运行 NOT TESTED）
- 前端构建（Vite 4 / Node 16）：**通过**，产物 196KB，零 CDN
- gofmt：**0 个未格式化文件**；go vet：**通过**

## 4. 发布产物（release/）

| 产物 | 状态 |
|------|------|
| print-agent-darwin-amd64.pkg / arm64.pkg | 已构建（pkgbuild，未签名） |
| print-agent-linux-amd64.tar.gz / arm64.tar.gz | 已构建 |
| print-agent-windows-amd64-portable.zip / arm64 | 已构建 |
| print-agent-linux-*.deb / *.rpm | 已构建（nfpm，deb 结构校验通过） |
| print-agent-windows-*-setup.exe | NSIS 脚本就绪，需 Windows runner（CI） |
| checksums.txt | 已生成 |

## 5. NOT TESTED（人工验证步骤见 docs/testing.md）

1. Windows Spooler/GDI/pdfium 运行时打印（无 Windows 真机）
2. Windows Service Session 0 打印机权限差异
3. Linux CUPS 真机（无 Linux 环境）
4. iOS/Android 移动浏览器访问（无移动设备）
5. 托盘 GUI 运行（沙箱无桌面会话）
6. macOS pkg 安装/卸载全流程（需管理员）
7. mDNS 跨网段（协议限制，文档说明）

## 6. 已知限制

- RAW TCP 与 Windows Spooler 任务最终状态为 UNKNOWN（无反馈通道，诚实标记）。
- IPP 直连文本打印仅 Latin-1（非 Latin 明确报错建议转 PDF）；CUPS 路径支持系统字体 CJK。
- macOS 自签名证书需手机手动信任；pkg 未签名需右键打开。
- pdfium 库经镜像下载验证（GitHub 直连在开发环境不可达）；CI 使用官方源。

## 7. 复现命令

```bash
go test ./internal/... ./sdk/...          # 单元+集成
go run ./tests/probes/phase0              # Phase 0 探针
go run ./tests/probes/cupsdrv             # CUPS 真机（macOS/Linux）
sh scripts/build-release.sh               # 发布构建
```