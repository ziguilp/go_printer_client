# 测试与人工验证指南（TESTING）

自动化测试覆盖见 TEST_REPORT.md。本文件列出**无法在当前开发环境完成真机验证**的项目
（标记 NOT TESTED）及人工验证步骤。

## 1. Windows Spooler / GDI 打印（NOT TESTED）

环境：Windows 10/11 x64 或 ARM64，已安装任意打印机（USB 或网络）。

```powershell
# 1. 运行（便携版解压后）
.\print-agent.exe
# 2. 浏览器打开 http://127.0.0.1:17890 完成初始化
# 3. 打印机管理 → 重新扫描，确认系统打印机出现
# 4. 对目标打印机点「打印测试页」，确认出纸且排版完整（边距/灰阶/标尺）
# 5. 上传 PDF 打印：确认静默完成（无弹窗）、内容正确
# 6. 上传 PNG/JPEG：确认缩放适配页面
# 7. 上传 .txt（含中文）：确认 GDI 文本渲染正常
# 8. RAW 授权后上传 ESC/POS/ZPL 指令文件到对应打印机
```

验收点：测试页边距不被裁切；PDF 无乱码；中文文本正常；RAW 指令被打印机执行。

## 2. Windows Service 与用户打印机权限差异（NOT TESTED，高风险项）

```powershell
# 管理员 PowerShell
.\print-agent.exe service install
.\print-agent.exe service start
.\print-agent.exe service status   # running
# 验证 Session 0 服务能否看到当前用户安装的打印机：
# 浏览器 → 打印机管理 → 重新扫描
```

**已知风险**：Windows Service 运行于 Session 0，部分用户级打印机连接可能不可见。
若枚举为空：改用用户模式（`service uninstall` 后直接运行 + `service autostart on`），
这是文档推荐的默认部署方式。

## 3. Linux CUPS（NOT TESTED）

环境：Ubuntu 22.04+/Debian 12+，`sudo apt install cups`，已配置打印机。

```bash
# deb 安装
sudo dpkg -i print-agent-linux-amd64.deb
systemctl status print-agent
# 或 tar.gz 用户级
tar xzf print-agent-linux-amd64.tar.gz && ./install.sh
# 验证：lpstat -p 有打印机 → Web UI 重新扫描 → 打印测试页
```

验收点：低权限用户 print-agent 可提交任务（lp 组）；无桌面环境正常运行。

## 4. iOS / Android 局域网访问（NOT TESTED）

环境：手机与服务器同一 Wi-Fi；服务器启用 LAN 模式。

1. 服务器 Web UI → 设置 → 局域网模式（建议同时启用 HTTPS）。
2. 手机扫描「手机连接二维码」或直接访问 `http://<服务器IP>:17890`。
3. iPhone Safari / iPad Safari / Android Chrome / Android 平板各验证：
   - 页面响应式布局（底部导航）
   - 上传 PDF/图片 → 选择打印机 → 打印 → 任务状态实时更新
   - 配对码连接流程
4. HTTPS 自签名证书：手机需信任证书（iOS 安装描述文件并启用完全信任；
   Android 安装 CA）。不信任时浏览器会警告——这是预期行为，文档已说明。

## 5. 系统托盘 Manager（NOT TESTED GUI 运行）

```bash
make manager   # 本机平台构建（macOS/Linux 需 cgo）
./bin/print-agent-manager
```

验收点：菜单栏/托盘出现图标；状态轮询正确；打开控制台/二维码/复制地址可用；
「退出托盘程序」后 Core 服务仍在运行（curl health 验证）。

## 6. macOS pkg 安装（部分验证）

pkg 已在开发机构建成功（pkgbuild）。安装/卸载需人工：

```bash
sudo installer -pkg release/print-agent-darwin-amd64.pkg -target /
# 重新登录后服务自动启动（LaunchAgent）
curl http://127.0.0.1:17890/api/v1/health
sudo sh installer/macos/uninstall-macos.sh
```

未签名 pkg：首次打开需右键→打开。签名/公证需 Apple Developer 账号（CI 预留钩子）。

## 7. mDNS 跨网段发现（已知限制）

mDNS 仅同一子网有效（协议限制）。跨网段需手动输入地址或路由器 mDNS 反射。
V1.0 不实现跨网段发现（prod.md 列为中风险，文档说明）。

## 8. 打印机状态反馈差异（已知限制）

- RAW TCP：无反馈通道，任务最终状态恒为 UNKNOWN（诚实标记，不伪造完成）。
- Windows Spooler：V1.0 未绑定 EnumJobs，提交后状态为 UNKNOWN。
- CUPS/IPP：可查询真实任务状态（已真机验证）。
- SNMP/LPR：P1 后续版本。

### 8.1 Windows 打印机列表状态（v1.1.1，NOT TESTED）

开发环境无 Windows 真机，状态位映射（mapStatus）仅通过交叉编译验证。人工步骤：

1. 安装并启动 Print Agent，打开「打印机管理」；
2. 对照系统「设置 → 打印机和扫描仪」：正常打印机应显示「空闲」；
3. 关闭打印机电源或拔 USB，等待 ≤30 秒（或点「重新扫描」），列表应变「离线」；
4. 系统内暂停打印队列，列表应显示「已暂停/拒绝任务」；
5. 制造缺纸/开舱门等故障，状态原因行应显示对应中文提示。