// Package service 提供操作系统服务集成：安装/卸载/启动/停止/开机自启。
//
// Windows：Windows Service（x/sys/windows/svc）+ 用户模式注册表自启动。
// macOS：LaunchAgent（登录后启动）；LaunchDaemon 可选（见 installer/macos）。
// Linux：systemd 用户服务（无桌面环境可用 systemctl --user；系统级见安装包）。
//
// 安全：默认以当前用户身份运行，绝不默认请求 root/管理员权限（prod.md）。
package service

import (
	"fmt"
	"os"
	"path/filepath"
)

// ExecutablePath 返回当前可执行文件绝对路径（服务注册用）。
func ExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// DataDir 返回默认数据目录（与 config 默认一致）。
func DataDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "print-agent")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "data")
	}
	return "data"
}

// ErrUnsupported 平台不支持该操作。
var ErrUnsupported = fmt.Errorf("service: 当前平台不支持该操作")
