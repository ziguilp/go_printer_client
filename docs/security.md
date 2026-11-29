# Print Agent 安全说明（SECURITY）

## 威胁模型

Print Agent 暴露局域网打印能力，主要威胁：
1. 未授权设备滥用打印机（耗材/信息泄露）
2. 恶意网页通过浏览器攻击本机服务（DNS Rebinding / CSRF）
3. 恶意文档/路径/指令注入
4. 局域网嗅探（明文 HTTP）
5. 凭证爆破与泄露

## 已实现防护

### 认证与授权
- 首次启动强制管理员初始化（用户名≥3、密码≥8，bcrypt 哈希存储）。
- 全部 API（除 health/setup/login/pair）要求 Bearer Token。
- Token 为 32 字节加密随机数，数据库仅存 SHA-256 哈希；支持过期与撤销。
- 三级角色：admin（全部）/ operator（打印与查询）/ client（按打印机 ACL）。
- 客户端配对码：6 位数字、10 分钟有效、一次性；配对范围由管理员指定。
- **RAW 打印独立授权**：客户端 ACL `can_raw` 或 Token `raw_allowed` 显式开启。
- 打印机级 ACL：客户端仅能看到/使用已授权打印机；WS 事件同样过滤。

### 浏览器攻击防护
- **Host 校验**：仅允许回环/本机主机名/本机网卡 IP/print-agent.local/配置白名单，
  其余返回 421（DNS Rebinding 防护）。
- **CORS 白名单**：默认不输出 ACAO（仅同源）；白名单外 Origin 的写请求直接 403。
- **CSRF**：认证仅用 Authorization 头（无 Cookie），跨站表单无法携带凭证；
  叠加 CORS 写拒绝形成纵深防御。
- **WebSocket Origin 校验**：与 Host 策略一致。

### 输入与文件安全
- 上传：大小限制（默认 100MB）、MIME 文件头签名检测、未识别格式拒绝（415）。
- 存储名服务端生成 UUID，读取严格校验 UUID 格式——**目录穿越防护**。
- **禁止任意 URL 下载与本地路径读取**：API 不接受 URL/路径参数获取文件。
- 打印机主机名校验（字符白名单）；IPP URI 仅允许 ipp/ipps scheme（SSRF 防护）。
- 二维码 url 参数仅允许本服务已公布地址（防钓鱼）。
- CUPS 集成走 IPP 协议（无 shell 命令拼接），杜绝命令注入。
- 请求体大小限制（JSON 1MB、头部 1MB）。

### 频率限制
- 认证端点（init/login/pair）：每 IP 10 次突发、12 秒恢复 1 次（防爆破）。
- 普通 API：每 IP 300 突发、50/s。
- 仅信任 RemoteAddr，不信任可伪造的 X-Forwarded-For。

### 传输安全
- HTTPS：ECDSA P-256 自签名证书，SAN 覆盖回环/主机名/全部网卡 IP/mDNS 名，5 年有效。
- TLS 1.2+。
- LAN 明文 HTTP 时 API 与 UI 均输出明确安全警告。
- 不关闭任何浏览器安全机制或系统防火墙。

### 运行权限
- 默认当前用户身份运行；Linux 系统服务使用专用低权限用户（NoNewPrivileges、ProtectSystem=strict）。
- macOS LaunchDaemon（root 场景）为可选手动启用，文档明确风险。

### 审计
- 关键操作（初始化/登录/配对/撤销/打印/设置变更/ACL）写入 audit_log，含操作者/IP/时间。

## 已知限制与建议

1. **自签名证书**：手机需手动信任；生产环境建议替换为内部 CA 签发证书
   （设置 `tls_cert_file`/`tls_key_file`）。
2. **LAN 明文 HTTP**：凭证与文档可被嗅探——务必启用 HTTPS 或限制可信网段。
3. **配对码强度**：6 位数字配合限流与 10 分钟时效；高敏环境建议缩短 ttl_hours。
   v1.1 起配对码可嵌入二维码 URL（扫码免密直连）：URL 可能留存于浏览器历史/Referer，
   由一次性消费 + 短时效缓解；管理员向可信设备展示二维码即视为授权意图，
   展示后请尽快让目标设备扫码，避免被旁人抢先消费。
4. **Windows Service Session 0**：用户打印机可见性差异，推荐用户模式部署。
5. **RAW 指令**：可消耗耗材/执行打印机动作，授权需谨慎。
6. **mDNS**：仅同子网；广播暴露服务存在（不暴露凭证）。

## 漏洞报告

请通过项目 Issue 私下联系维护者（勿公开利用细节）。