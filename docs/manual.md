# Print Agent 用户安装使用手册

## 1. 简介

Print Agent 是一个安装即用的跨平台打印代理：把电脑上的打印机（USB/系统/网络）
变成局域网内所有设备可用的打印服务。手机、平板、网页系统无需安装 App，
浏览器上传文件即可打印。**完全离线可用，无需互联网、云服务器或 Docker。**

支持：Windows 10/11、macOS（Intel/Apple Silicon）、Linux（含树莓派 ARM64）。

## 2. 安装

### Windows
- 安装版：运行 `print-agent-windows-amd64-setup.exe`（自动注册后台服务）。
- 便携版：解压 `print-agent-windows-amd64-portable.zip`，运行 `print-agent.exe`。
- 首次运行后浏览器打开 http://127.0.0.1:17890。

### macOS
- 双击 `print-agent-darwin-<arch>.pkg` 安装（未签名：右键→打开）。
- 安装后重新登录，服务自动启动；或手动运行 `/usr/local/print-agent/bin/print-agent`。
- 卸载：`sudo sh uninstall-macos.sh`。

### Linux
```bash
# Debian/Ubuntu
sudo dpkg -i print-agent-linux-amd64.deb
# Fedora/RHEL
sudo rpm -i print-agent-linux-amd64.rpm
# 通用（用户级，无需 root）
tar xzf print-agent-linux-amd64.tar.gz && ./install.sh
```
需要系统打印组件：`sudo apt install cups`（Debian/Ubuntu）。

## 3. 首次使用

1. 打开管理控制台 http://127.0.0.1:17890。
2. 设置管理员用户名（≥3 字符）与密码（≥8 字符）。
3. 「打印机管理」→「重新扫描」，系统打印机自动出现。
4. 点「打印测试页」验证。

## 4. 手机打印（局域网模式）

1. 「设置」→ 运行模式改为「局域网模式」（监听地址自动变为 0.0.0.0，建议同时开启 HTTPS）。
2. 「客户端与配对」→ 生成配对码，页面显示携带配对码的二维码。
3. 手机连接同一 Wi-Fi，**扫描二维码即自动连接**（免输入、免登录），直接进入打印页。
   - 若无法扫码：手机浏览器打开服务地址 → 手机连接页 → 手动输入 6 位配对码。
   - 本机模式下手机连接页会提示不可用，需先切换局域网模式。
4. 手机浏览器选择文件 → 选打印机 → 打印。

> 安全提示：局域网明文 HTTP 会被同网段设备嗅探，界面会显示黄色警告。
> 启用 HTTPS 后手机需信任自签名证书（iOS：安装描述文件并启用完全信任；Android：安装 CA）。

## 5. 网络打印机

「打印机管理」→「添加打印机」：
- RAW TCP（9100）：填主机 IP 与端口，用于 ESC/POS 小票机、ZPL/TSPL 标签机。
- IPP/IPPS：填 `ipp://IP:631/ipp/print` 或主机+队列。
- 「自动发现」可扫描局域网 mDNS 打印机。

RAW 打印需要独立授权：管理员在打印机 ACL 或 API Token 上显式开启。

## 6. 系统集成（Web ERP / 收银系统）

创建 API Token（「客户端与配对」→ Token 管理），然后：

```bash
curl -X POST http://127.0.0.1:17890/api/v1/jobs \
  -H "Authorization: Bearer <token>" \
  -F "file=@receipt.pdf" \
  -F "printer_id=<打印机ID>" \
  -F 'options={"copies":1}' \
  -F "idempotency_key=order-10086"
```

SDK 与示例：JavaScript / Go / PHP / Python / Swift / Kotlin（见 sdk/ 与 examples/）。
完整接口文档：api/openapi.yaml。

## 7. 后台服务与自启动

```bash
print-agent service install     # 注册系统服务
print-agent service start|stop|status
print-agent service autostart on|off
print-agent service uninstall
```

- Windows：Windows Service（安装版自动注册）；用户模式自启动写 HKCU Run。
- macOS：LaunchAgent（用户登录启动）。无头服务器可选 LaunchDaemon（见 installer/macos，需手动启用）。
- Linux：systemd 用户服务；deb/rpm 安装为系统服务（低权限 print-agent 用户）。

## 8. 系统托盘（可选）

`print-agent-manager`（独立可选程序）：状态栏图标，菜单仅两项——
**打开 Web 管理页**、**退出**。**退出托盘会同时停止打印服务**（v1.1.8 起），
Web 管理页随之不可用；下次登录自启或手动执行 `print-agent service start` 恢复
（pkg 安装路径：`/usr/local/print-agent/bin/print-agent service start`）。
服务启动成功后会**自动联动拉起托盘**（v1.1.9 起，需托盘登录项已注册）。

macOS 登录自启（重启后图标自动出现）：将二进制放到稳定路径并注册用户 LaunchAgent：

```bash
APPDIR="$HOME/Library/Application Support/print-agent"
mkdir -p "$APPDIR/bin"
cp bin/print-agent-manager "$APPDIR/bin/"
# 写入 ~/Library/LaunchAgents/com.print-agent.manager.plist：
#   Label=com.print-agent.manager，ProgramArguments 指向上面的二进制，
#   RunAtLoad=true，ProcessType=Interactive（不设 KeepAlive，退出后不再拉起）
launchctl bootstrap gui/$(id -u) "$HOME/Library/LaunchAgents/com.print-agent.manager.plist"
```

## 9. 数据与卸载

- 数据目录：Windows `%APPDATA%\print-agent`；macOS `~/Library/Application Support/print-agent`；
  Linux `~/.config/print-agent`（系统服务为 `/var/lib/print-agent`）。
- 上传文件默认保留 24 小时后自动清理。
- 卸载默认保留用户数据（配置/任务历史）。

## 10. 常见问题

| 问题 | 处理 |
|------|------|
| 端口被占用 | `-port 17891` 或设置页修改 |
| 手机打不开页面 | 确认同一 Wi-Fi、LAN 模式已开启、防火墙放行 17890 |
| PDF 打印空白（Windows） | 确认 pdfium.dll 在程序目录 lib/ 下 |
| 任务状态 UNKNOWN | RAW/Spooler 无反馈通道，属诚实标记；到打印机确认出纸 |
| 中文文本乱码（IPP 直连） | 该打印机不支持 UTF-8 文本，请转 PDF 后打印 |