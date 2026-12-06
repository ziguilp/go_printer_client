// Print Agent Core 入口：后台服务、HTTP API、打印引擎、任务管理。
// 可完全独立运行（无托盘、无 GUI）；系统服务集成见 internal/service。
//
// 用法：
//
//	print-agent [-config path] [-mode local|lan] [-host addr] [-port n] [-data-dir dir]
//	print-agent service install|uninstall|start|stop|status|autostart on|off
//	print-agent -version
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/print-agent/print-agent/internal/app"
	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/service"
)

// 由 Makefile -ldflags 注入
var (
	version = "dev"
	commit  = "none"
)

func main() {
	// 服务管理子命令
	if len(os.Args) > 1 && os.Args[1] == "service" {
		serviceCmd(os.Args[2:])
		return
	}

	var (
		configPath = flag.String("config", "", "配置文件路径（JSON）")
		mode       = flag.String("mode", "", "运行模式 local|lan（覆盖配置文件）")
		host       = flag.String("host", "", "监听地址（覆盖配置文件）")
		port       = flag.Int("port", 0, "监听端口（覆盖配置文件）")
		dataDir    = flag.String("data-dir", "", "数据目录（覆盖配置文件）")
		showVer    = flag.Bool("version", false, "打印版本并退出")
	)
	flag.Parse()

	// 拒绝未知子命令（v1.2.2）：如拼写错误的 "sercie start" 曾被静默当作
	// 前台运行，产生脱离 launchd 管理的残留进程，导致托盘退出无法停止服务。
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "未知命令: %s\n", strings.Join(flag.Args(), " "))
		fmt.Fprintln(os.Stderr, "用法: print-agent [-config path] [-mode local|lan] [-host addr] [-port n] [-data-dir dir]")
		fmt.Fprintln(os.Stderr, "      print-agent service install|uninstall|start|stop|status|autostart on|off")
		os.Exit(2)
	}

	if *showVer {
		fmt.Printf("Print Agent %s (%s)\n", version, commit)
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *mode != "" {
		cfg.Mode = *mode
	}
	if *host != "" {
		cfg.Host = *host
	}
	if *port != 0 {
		cfg.Port = *port
	}
	if *dataDir != "" {
		cfg.DataDir = *dataDir
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cfgPath := *configPath
	if cfgPath == "" {
		cfgPath = filepath.Join(cfg.DataDir, "config.json")
	}

	// run 是统一运行函数（控制台与 Windows Service 共用）
	run := func(ctx context.Context) error {
		a, err := app.New(cfg, cfgPath, version)
		if err != nil {
			return err
		}
		defer a.Close()
		a.Logger.Info("Print Agent 启动", "version", version, "listen", cfg.ListenAddr(), "mode", cfg.Mode)
		return a.Run(ctx)
	}

	// Windows Service 启动接管
	if handled, err := service.RunIfService(run); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, "服务运行失败:", err)
			os.Exit(1)
		}
		return
	}

	// 控制台模式：SIGINT/SIGTERM 优雅退出
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// serviceCmd 处理服务管理子命令。
func serviceCmd(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: print-agent service install|uninstall|start|stop|status|autostart on|off")
		os.Exit(2)
	}
	var err error
	switch args[0] {
	case "install":
		err = service.Install()
	case "uninstall":
		err = service.Uninstall()
	case "start":
		err = service.Start()
	case "stop":
		err = service.Stop()
	case "status":
		var st string
		st, err = service.Status()
		if err == nil {
			fmt.Println(st)
		}
	case "autostart":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "用法: print-agent service autostart on|off")
			os.Exit(2)
		}
		err = service.SetAutoStart(args[1] == "on")
	default:
		fmt.Fprintln(os.Stderr, "未知子命令:", args[0])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if args[0] != "status" {
		fmt.Println("OK")
	}
}
