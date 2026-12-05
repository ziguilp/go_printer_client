// Print Agent Manager —— 可选系统托盘程序（P1）。
//
// 独立于 Core 构建：systray 在 macOS/Linux 需要 cgo，
// 不影响 Core 的六平台纯 Go 交叉编译（prod.md 要求）。
//
// 重要：退出托盘程序不会停止后台打印服务。
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/energye/systray"

	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/service"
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
	icon := makeIcon()
	if runtime.GOOS == "windows" {
		systray.SetIcon(wrapICO(icon))
	} else {
		systray.SetTemplateIcon(icon, icon)
	}
	systray.SetTitle("Print Agent")
	systray.SetTooltip("Print Agent 打印服务")

	// 精简菜单（v1.1.5）：仅保留打开管理页与退出
	openConsole := systray.AddMenuItem("打开 Web 管理页", "")
	quit := systray.AddMenuItem("退出", "")

	openConsole.Click(func() { openBrowser(baseURL + "/") })
	quit.Click(func() { systray.Quit() }) // 仅退出托盘，不停止 Core 服务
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

// makeIcon 程序化生成 32x32 打印机图标（PNG，无外部资源依赖）。
func makeIcon() []byte {
	const s = 32
	img := image.NewRGBA(image.Rect(0, 0, s, s))
	ink := color.RGBA{30, 41, 59, 255}
	// 机身
	for y := 12; y < 24; y++ {
		for x := 4; x < 28; x++ {
			img.Set(x, y, ink)
		}
	}
	// 顶部进纸
	for y := 4; y < 12; y++ {
		for x := 9; x < 23; x++ {
			img.Set(x, y, ink)
		}
	}
	// 出纸口（白）
	for y := 18; y < 21; y++ {
		for x := 8; x < 24; x++ {
			img.Set(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	// 指示灯
	img.Set(25, 15, color.RGBA{34, 197, 94, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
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
