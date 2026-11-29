#!/bin/sh
# deb/rpm 安装后脚本：创建低权限用户与数据目录，启用服务。
set -e
if ! id print-agent >/dev/null 2>&1; then
  useradd --system --home-dir /var/lib/print-agent --shell /usr/sbin/nologin print-agent 2>/dev/null || \
  adduser --system --home /var/lib/print-agent --no-create-home print-agent 2>/dev/null || true
fi
mkdir -p /var/lib/print-agent
chown -R print-agent:print-agent /var/lib/print-agent 2>/dev/null || true
# 加入 lp 组以访问 CUPS（存在时）
if getent group lp >/dev/null 2>&1; then
  usermod -aG lp print-agent 2>/dev/null || true
fi
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
  systemctl enable print-agent.service || true
  systemctl start print-agent.service || true
fi
echo "Print Agent 已安装。管理控制台: http://127.0.0.1:17890"