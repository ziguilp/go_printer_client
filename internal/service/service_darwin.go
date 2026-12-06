//go:build darwin

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const launchAgentLabel = "com.print-agent.core"

// plistPath 用户 LaunchAgent 路径。
func plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchAgentLabel+".plist")
}

// systemPlistPath 系统级 LaunchAgent 路径（pkg 安装包注册位置）。
func systemPlistPath() string {
	return "/Library/LaunchAgents/" + launchAgentLabel + ".plist"
}

// Install 安装 LaunchAgent（登录后自动启动，当前用户身份，无需 root）。
// 若已存在系统级安装（pkg），不重复创建用户级同名项，避免标签冲突。
func Install() error {
	if _, err := os.Stat(systemPlistPath()); err == nil {
		return nil
	}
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

// startTrayIfRegistered 服务启动后联动启动托盘（v1.1.9）。
// 仅当托盘登录项已注册时生效；kickstart 对已运行的托盘为空操作，幂等。
// 托盘启动失败不影响服务启动结果。
func startTrayIfRegistered() {
	home, _ := os.UserHomeDir()
	managerPlist := filepath.Join(home, "Library", "LaunchAgents", "com.print-agent.manager.plist")
	if _, err := os.Stat(managerPlist); err != nil {
		return
	}
	if err := exec.Command("launchctl", "kickstart", guiDomain()+"/com.print-agent.manager").Run(); err == nil {
		return
	}
	// bootout 后标签不在域内，kickstart 找不到，需重新 bootstrap
	out, err := exec.Command("launchctl", "bootstrap", guiDomain(), managerPlist).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "already") {
		_ = exec.Command("launchctl", "load", managerPlist).Run()
	}
}

// Start 加载并启动。兼容用户级与系统级（pkg）两种安装位置。
// 启动成功后联动拉起托盘（若已注册）。
func Start() error {
	plist := plistPath()
	if _, err := os.Stat(plist); err != nil {
		// 用户级未安装：尝试系统级（pkg 安装到 /Library/LaunchAgents）
		if _, err2 := os.Stat(systemPlistPath()); err2 != nil {
			return fmt.Errorf("service: 未安装，请先执行 service install")
		}
		plist = systemPlistPath()
	}
	// 已注册时 kickstart 可直接拉起（含被 Stop/bootout 后重新加载的场景）
	if err := exec.Command("launchctl", "kickstart", guiDomain()+"/"+launchAgentLabel).Run(); err == nil {
		startTrayIfRegistered()
		return nil
	}
	// bootstrap 到当前 GUI 会话（macOS 10.10+）
	out, err := exec.Command("launchctl", "bootstrap", guiDomain(), plist).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "already") {
		// 回退旧式 load
		if out2, err2 := exec.Command("launchctl", "load", plist).CombinedOutput(); err2 != nil {
			return fmt.Errorf("service: 启动失败: %s / %s", out, out2)
		}
	}
	startTrayIfRegistered()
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
	// 兜底：清理脱离 launchd 的前台残留实例（v1.2.2）
	stopStrayProcess()
	return nil
}

// stopStrayProcess 终止监听服务端口且进程名为 print-agent 的残留进程。
// 场景：误用命令（如拼写错误的子命令）曾以前台模式启动服务，
// 该进程不受 launchd 管理，bootout 无法停止它。仅按端口+进程名精确匹配，避免误杀。
func stopStrayProcess() {
	port := 17890
	if b, err := os.ReadFile(filepath.Join(DataDir(), "config.json")); err == nil {
		var c struct {
			Port int `json:"port"`
		}
		if json.Unmarshal(b, &c) == nil && c.Port > 0 {
			port = c.Port
		}
	}
	out, err := exec.Command("lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-t").Output()
	if err != nil {
		return
	}
	for _, s := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(s)
		if err != nil || pid <= 0 {
			continue
		}
		comm, err := exec.Command("ps", "-o", "comm=", "-p", s).Output()
		if err != nil {
			continue
		}
		if !strings.Contains(filepath.Base(strings.TrimSpace(string(comm))), "print-agent") {
			continue
		}
		_ = exec.Command("kill", "-TERM", s).Run()
	}
}

// Status 查询状态（用户级或系统级安装均识别）。
func Status() (string, error) {
	_, errUser := os.Stat(plistPath())
	_, errSys := os.Stat(systemPlistPath())
	if errUser != nil && errSys != nil {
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
