//go:build linux

package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const unitName = "print-agent.service"

// unitPath systemd 用户单元路径（无桌面环境也可用 systemctl --user）。
func unitPath() string {
	cfg, _ := os.UserConfigDir()
	return filepath.Join(cfg, "systemd", "user", unitName)
}

// Install 安装 systemd 用户服务（当前用户身份，无需 root）。
func Install() error {
	exe, err := ExecutablePath()
	if err != nil {
		return err
	}
	unit := fmt.Sprintf(`[Unit]
Description=Print Agent 打印服务
After=network.target

[Service]
Type=simple
ExecStart=%s
Restart=on-failure
RestartSec=3
# 默认用户身份运行，禁止提权（prod.md 安全要求）
NoNewPrivileges=true

[Install]
WantedBy=default.target
`, exe)
	if err := os.MkdirAll(filepath.Dir(unitPath()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(unitPath(), []byte(unit), 0o644); err != nil {
		return err
	}
	return exec.Command("systemctl", "--user", "daemon-reload").Run()
}

// Uninstall 卸载用户服务。
func Uninstall() error {
	_ = exec.Command("systemctl", "--user", "disable", "--now", unitName).Run()
	err := os.Remove(unitPath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Start 启动。
func Start() error {
	out, err := exec.Command("systemctl", "--user", "start", unitName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("service: 启动失败: %s", out)
	}
	return nil
}

// Stop 停止。
func Stop() error {
	out, err := exec.Command("systemctl", "--user", "stop", unitName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("service: 停止失败: %s", out)
	}
	return nil
}

// Status 查询状态。
func Status() (string, error) {
	if _, err := os.Stat(unitPath()); err != nil {
		return "not_installed", nil
	}
	out, _ := exec.Command("systemctl", "--user", "is-active", unitName).Output()
	st := strings.TrimSpace(string(out))
	switch st {
	case "active":
		return "running", nil
	case "inactive", "failed":
		return "stopped", nil
	default:
		return st, nil
	}
}

// SetAutoStart 开机自启（systemctl --user enable）。
// 注意：无登录会话时需 loginctl enable-linger（安装脚本处理）。
func SetAutoStart(enable bool) error {
	op := "disable"
	if enable {
		op = "enable"
	}
	out, err := exec.Command("systemctl", "--user", op, unitName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("service: %s 失败: %s", op, out)
	}
	return nil
}

// RunIfService Unix 平台无服务接管模式。
func RunIfService(run func(ctx context.Context) error) (bool, error) {
	return false, nil
}
