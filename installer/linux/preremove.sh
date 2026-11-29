#!/bin/sh
# deb/rpm 卸载前脚本：停止并禁用服务。
set -e
if command -v systemctl >/dev/null 2>&1; then
  systemctl stop print-agent.service || true
  systemctl disable print-agent.service || true
fi
# 用户数据 /var/lib/print-agent 默认保留