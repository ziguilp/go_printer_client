// Print Agent Manager —— 可选系统托盘程序（P1）。
//
// 独立于 Core 构建：systray 在 macOS/Linux 需要 cgo，
// 不影响 Core 的六平台纯 Go 交叉编译（prod.md 要求）。
//
// 重要：退出托盘程序不会停止后台打印服务。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/energye/systray"

	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/service"
)

var (
	cfg        *config.Config
	baseURL    string
	statusItem *systray.MenuItem
	modeItem   *systray.MenuItem
	autoItem   *systray.MenuItem
)

func main() {
	// 读取 Core 配置（端口/模式）
	cfgPath := filepath.Join(service.DataDir(), "config.json")
	c, err := config.Load(cfgPath)
	if err != nil {
		c = config.Default()
	}
	cfg = c
	scheme := "http"
	if cfg.TLSEnabled {
		scheme = "https"
	}
	baseURL = fmt.Sprintf("%s://127.0.0.1:%d", scheme, cfg.Port)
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

	statusItem = systray.AddMenuItem("服务状态检测中…", "")
	statusItem.Disable()
	modeItem = systray.AddMenuItem("运行模式：-", "")
	modeItem.Disable()
	systray.AddSeparator()

	openConsole := systray.AddMenuItem("打开管理控制台", "")
	printers := systray.AddMenuItem("打印机管理", "")
	jobs := systray.AddMenuItem("打印任务", "")
	qr := systray.AddMenuItem("手机连接二维码", "")
	copyAddr := systray.AddMenuItem("复制服务地址", "")
	systray.AddSeparator()

	lan := systray.AddMenuItem("启用局域网访问（打开设置）", "")
	autoItem = systray.AddMenuItemCheckbox("开机自动启动", "", false)
	systray.AddSeparator()

	restart := systray.AddMenuItem("重启打印服务", "")
	stop := systray.AddMenuItem("停止打印服务", "")
	systray.AddSeparator()
	quit := systray.AddMenuItem("退出托盘程序（不停止服务）", "")

	// 状态轮询
	go pollStatus()

	// 菜单事件（energye/systray v1.0.3 回调风格）
	openConsole.Click(func() { openBrowser(baseURL + "/") })
	printers.Click(func() { openBrowser(baseURL + "/#/printers") })
	jobs.Click(func() { openBrowser(baseURL + "/#/jobs") })
	qr.Click(func() { openBrowser(baseURL + "/#/connect") })
	copyAddr.Click(func() { copyClipboard(baseURL) })
	lan.Click(func() { openBrowser(baseURL + "/#/settings") })
	autoItem.Click(func() {
		enable := !autoItem.Checked()
		if err := service.SetAutoStart(enable); err == nil {
			if enable {
				autoItem.Check()
			} else {
				autoItem.Uncheck()
			}
		}
	})
	restart.Click(func() {
		_ = service.Stop()
		time.Sleep(time.Second)
		_ = service.Start()
	})
	stop.Click(func() { _ = service.Stop() })
	quit.Click(func() { systray.Quit() }) // 仅退出托盘，不停止 Core 服务
}

func onExit() {}

// pollStatus 每 5 秒刷新服务状态。
func pollStatus() {
	client := &http.Client{Timeout: 3 * time.Second}
	for {
		resp, err := client.Get(baseURL + "/api/v1/health")
		if err != nil {
			statusItem.SetTitle("● 服务未运行")
			modeItem.SetTitle("运行模式：-")
		} else {
			var body struct {
				Data struct {
					Version string `json:"version"`
					Mode    string `json:"mode"`
				} `json:"data"`
			}
			json.NewDecoder(resp.Body).Decode(&body)
			resp.Body.Close()
			statusItem.SetTitle(fmt.Sprintf("● 服务运行中 %s", body.Data.Version))
			mode := "本机模式"
			if body.Data.Mode == "lan" {
				mode = "局域网模式"
			}
			modeItem.SetTitle("运行模式：" + mode + "  " + baseURL)
		}
		time.Sleep(5 * time.Second)
	}
}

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

// copyClipboard 复制地址到剪贴板（各平台原生工具）。
func copyClipboard(text string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("clip")
	default:
		cmd = exec.Command("xclip", "-selection", "clipboard")
	}
	cmd.Stdin = bytes.NewReader([]byte(text))
	_ = cmd.Run()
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
	buf.Write([]byte{32, 32, 0, 0, 1, 0, 32, 0})
	buf.Write([]byte{byte(size), byte(size >> 8), byte(size >> 16), byte(size >> 24)})
	buf.Write([]byte{22, 0, 0, 0})
	buf.Write(pngData)
	return buf.Bytes()
}
