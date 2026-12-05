// Print Agent Manager —— 可选系统托盘程序（P1）。
//
// 独立于 Core 构建：systray 在 macOS/Linux 需要 cgo，
// 不影响 Core 的六平台纯 Go 交叉编译（prod.md 要求）。
//
// 注意（v1.1.8 起）：退出托盘会同时停止后台打印服务。
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/energye/systray"

	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/service"
)

// 品牌图标（scripts/gen-icon 生成，现代扁平风格）
var (
	//go:embed icons/tray-color-32.png
	trayColor32 []byte
	//go:embed icons/tray-color-64.png
	trayColor64 []byte
	//go:embed icons/tray-template-32.png
	trayTemplate32 []byte
	//go:embed icons/tray-template-64.png
	trayTemplate64 []byte
)

var baseURL string

func main() {
	// 读取 Core 配置（端口/模式）
	cfgPath := filepath.Join(service.DataDir(), "config.json")
	c, err := config.Load(cfgPath)
	if err != nil {
		c = config.Default()
	}
	scheme := "http"
	if c.TLSEnabled {
		scheme = "https"
	}
	baseURL = fmt.Sprintf("%s://127.0.0.1:%d", scheme, c.Port)
	systray.Run(onReady, onExit)
}

func onReady() {
	switch runtime.GOOS {
	case "windows":
		systray.SetIcon(wrapICO(trayColor32))
	case "darwin":
		// 模板图标：macOS 自动适配菜单栏明暗
		systray.SetTemplateIcon(trayTemplate32, trayTemplate64)
	default:
		systray.SetIcon(trayColor64)
	}
	systray.SetTitle("Print Agent")
	systray.SetTooltip("Print Agent 打印服务")

	// 精简菜单（v1.1.5）：仅保留打开管理页与退出
	openConsole := systray.AddMenuItem("打开 Web 管理页", "")
	quit := systray.AddMenuItem("退出", "")

	openConsole.Click(func() { openBrowser(baseURL + "/") })
	quit.Click(func() {
		// 按用户要求（v1.1.8）：退出托盘同时停止打印服务。
		// 服务停止后 Web 管理页不可用，下次登录自启或手动 service start 恢复。
		_ = service.Stop()
		systray.Quit()
	})

	// energye/systray 的 macOS 实现默认不挂载菜单（setMenu 被注释），
	// 必须显式 CreateMenu，否则点击状态栏图标无任何反应。其他平台为空操作。
	systray.CreateMenu()
}

func onExit() {}

// openBrowser 打开系统浏览器。
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// wrapICO 将 PNG 包装为 ICO 容器（Windows Vista+ 支持 PNG 压缩 ICO）。
func wrapICO(pngData []byte) []byte {
	var buf bytes.Buffer
	// ICONDIR
	buf.Write([]byte{0, 0, 1, 0, 1, 0})
	// ICONDIRENTRY: 32x32, 0 色, 0 保留, 1 平面, 32 位, 数据大小, 偏移 22
	size := len(pngData)
	buf.Write([]byte{32, 32, 0, 0, 0, 0, 1, 0, 32, 0})
	buf.Write([]byte{byte(size), byte(size >> 8), byte(size >> 16), byte(size >> 24)})
	buf.Write([]byte{22, 0, 0, 0})
	buf.Write(pngData)
	return buf.Bytes()
}
