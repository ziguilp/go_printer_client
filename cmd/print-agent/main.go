// Print Agent Core 入口：后台服务、HTTP API、打印引擎、任务管理。
// 可完全独立运行（无托盘、无 GUI）；系统服务集成见 internal/service。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/print-agent/print-agent/internal/app"
	"github.com/print-agent/print-agent/internal/config"
)

// 由 Makefile -ldflags 注入
var (
	version = "dev"
	commit  = "none"
)

func main() {
	var (
		configPath = flag.String("config", "", "配置文件路径（JSON）")
		mode       = flag.String("mode", "", "运行模式 local|lan（覆盖配置文件）")
		host       = flag.String("host", "", "监听地址（覆盖配置文件）")
		port       = flag.Int("port", 0, "监听端口（覆盖配置文件）")
		dataDir    = flag.String("data-dir", "", "数据目录（覆盖配置文件）")
		showVer    = flag.Bool("version", false, "打印版本并退出")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("Print Agent %s (%s)\n", version, commit)
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// 命令行参数优先级最高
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
	// 未指定配置文件时默认使用数据目录内 config.json（设置持久化）
	cfgPath := *configPath
	if cfgPath == "" {
		cfgPath = filepath.Join(cfg.DataDir, "config.json")
	}

	a, err := app.New(cfg, cfgPath, version)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer a.Close()

	// SIGINT/SIGTERM 触发优雅退出
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a.Logger.Info("Print Agent 启动", "version", version, "listen", cfg.ListenAddr(), "mode", cfg.Mode)
	if err := a.Run(ctx); err != nil {
		a.Logger.Error("服务异常退出", "err", err)
		os.Exit(1)
	}
}
