#!/bin/sh
# Print Agent macOS 卸载脚本（pkg 安装版）。
# 用法：sudo sh uninstall-macos.sh [--purge]
set -e
LABEL=com.print-agent.core
PLIST=/Library/LaunchAgents/$LABEL.plist

# 停止所有用户会话中的服务
launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null || true
if [ -f "$PLIST" ]; then
  launchctl unload "$PLIST" 2>/dev/null || true
  rm -f "$PLIST"
fi
# 用户级 LaunchAgent（service install 安装的）
USER_PLIST="$HOME/Library/LaunchAgents/$LABEL.plist"
if [ -f "$USER_PLIST" ]; then
  launchctl unload "$USER_PLIST" 2>/dev/null || true
  rm -f "$USER_PLIST"
fi

rm -rf /usr/local/print-agent
echo "Print Agent 已卸载。"
if [ "$1" = "--purge" ]; then
  rm -rf "$HOME/Library/Application Support/print-agent"
  echo "用户数据已清除。"
else
  echo "用户数据保留于 ~/Library/Application Support/print-agent（--purge 可清除）。"
fi