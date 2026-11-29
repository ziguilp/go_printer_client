//go:build darwin

package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const launchAgentLabel = "com.print-agent.core"

// plistPath 用户 LaunchAgent 路径。
func plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist")
}

// Install 安装 LaunchAgent（登录后自动启动，当前用户身份，无需 root）。
func Install() error {
	exe, err := ExecutablePath()
	if err != nil {
		return err
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%s</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <dict>
        <key>SuccessfulExit</key>
        <false/>
    </dict>
    <key>StandardOutPath</key>
    <string>%s</string>
    <key>StandardErrorPath</key>
    <string>%s</string>
    <key>ProcessType</key>
    <string>Background</string>
</dict>
</plist>
`, launchAgentLabel, exe,
		filepath.Join(DataDir(), "stdout.log"), filepath.Join(DataDir(), "stderr.log"))
	if err := os.MkdirAll(filepath.Dir(plistPath()), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(DataDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(plistPath(), []byte(plist), 0o644)
}

// Uninstall 卸载 LaunchAgent。
func Uninstall() error {
	_ = exec.Command("launchctl", "unload", plistPath()).Run()
	err := os.Remove(plistPath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Start 加载并启动。
func Start() error {
	if _, err := os.Stat(plistPath()); err != nil {
		return fmt.Errorf("service: 未安装，请先执行 service install")
	}
	// bootstrap 到当前 GUI 会话（macOS 10.10+）
	out, err := exec.Command("launchctl", "bootstrap", guiDomain(), plistPath()).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "already") {
		// 回退旧式 load
		if out2, err2 := exec.Command("launchctl", "load", plistPath()).CombinedOutput(); err2 != nil {
			return fmt.Errorf("service: 启动失败: %s / %s", out, out2)
		}
	}
	return nil
}

// Stop 停止服务。
func Stop() error {
	out, err := exec.Command("launchctl", "bootout", guiDomain()+"/"+launchAgentLabel).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "No such") {
		if out2, err2 := exec.Command("launchctl", "unload", plistPath()).CombinedOutput(); err2 != nil {
			return fmt.Errorf("service: 停止失败: %s / %s", out, out2)
		}
	}
	return nil
}

// Status 查询状态。
func Status() (string, error) {
	if _, err := os.Stat(plistPath()); err != nil {
		return "not_installed", nil
	}
	out, err := exec.Command("launchctl", "print", guiDomain()+"/"+launchAgentLabel).CombinedOutput()
	if err != nil {
		return "stopped", nil
	}
	if strings.Contains(string(out), "state = running") {
		return "running", nil
	}
	return "stopped", nil
}

// SetAutoStart LaunchAgent 的 RunAtLoad 即自启动；安装即启用。
func SetAutoStart(enable bool) error {
	if enable {
		return Install()
	}
	return Uninstall()
}

// RunIfService Unix 平台无服务接管模式。
func RunIfService(run func(ctx context.Context) error) (bool, error) {
	return false, nil
}

func guiDomain() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}
