// Package app 负责应用生命周期：初始化依赖、启动服务、设置热重启、优雅退出。
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/print-agent/print-agent/internal/api"
	"github.com/print-agent/print-agent/internal/audit"
	"github.com/print-agent/print-agent/internal/auth"
	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/event"
	"github.com/print-agent/print-agent/internal/filestore"
	"github.com/print-agent/print-agent/internal/job"
	"github.com/print-agent/print-agent/internal/pairing"
	"github.com/print-agent/print-agent/internal/printer"
	_ "github.com/print-agent/print-agent/internal/printer/drivers" // 注册全部平台驱动
	"github.com/print-agent/print-agent/internal/storage"
)

// App 聚合核心依赖。
type App struct {
	Config  *config.Config
	CfgPath string
	Version string
	DB      *storage.DB
	Logger  *slog.Logger

	Auth     *auth.Store
	Printers *printer.Store
	Jobs     *job.Store
	Sched    *job.Scheduler
	Files    *filestore.Store
	Pairing  *pairing.Manager
	Bus      *event.Bus
	Audit    *audit.Logger

	mu sync.Mutex
}

// New 初始化应用：日志、数据目录、数据库、迁移、全部业务模块。
func New(cfg *config.Config, cfgPath, version string) (*App, error) {
	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("app: 创建数据目录失败: %w", err)
	}
	db, err := storage.Open(cfg.DBPath())
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(); err != nil {
		db.Close()
		return nil, err
	}
	files, err := filestore.New(cfg.FilesDir(), db, time.Duration(cfg.FileTTLHours)*time.Hour)
	if err != nil {
		db.Close()
		return nil, err
	}
	a := &App{
		Config: cfg, CfgPath: cfgPath, Version: version, DB: db, Logger: logger,
		Auth: auth.NewStore(db), Printers: printer.NewStore(db), Jobs: job.NewStore(db),
		Files: files, Pairing: pairing.NewManager(), Bus: event.NewBus(), Audit: audit.New(db),
	}
	a.Sched = job.NewScheduler(a.Jobs, a.Printers, a.Files, a.Bus, a.Audit)
	logger.Info("数据库就绪", "path", cfg.DBPath(), "mode", cfg.Mode)
	return a, nil
}

// Run 启动调度器、HTTP 服务与维护任务，阻塞直到 ctx 取消。
// 设置变更时热重启 HTTP 服务（重新绑定监听地址/TLS）。
func (a *App) Run(ctx context.Context) error {
	// 启动时同步系统打印机
	a.syncSystemPrinters()

	if err := a.Sched.Start(); err != nil {
		return err
	}
	defer a.Sched.Stop()

	cleanCtx, cleanCancel := context.WithCancel(ctx)
	defer cleanCancel()

	// 系统打印机状态周期刷新（每 30 秒重新枚举并同步实时状态）
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-cleanCtx.Done():
				return
			case <-t.C:
				a.syncSystemPrinters()
			}
		}
	}()

	// 文件 TTL 清理（每 10 分钟）
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-cleanCtx.Done():
				return
			case <-t.C:
				if n, err := a.Files.Cleanup(); err == nil && n > 0 {
					a.Logger.Info("过期文件清理", "count", n)
				}
			}
		}
	}()

	restart := make(chan struct{}, 1)
	for {
		a.mu.Lock()
		cfg := a.Config
		a.mu.Unlock()

		srv := api.NewServer(cfg, a.CfgPath, a.Auth, a.Printers, a.Jobs, a.Sched, a.Files, a.Pairing, a.Bus, a.Audit, a.Version)
		srv.OnSettingsChange = func() {
			// 重新加载配置并触发服务重启
			if newCfg, err := config.Load(a.CfgPath); err == nil {
				a.mu.Lock()
				a.Config = newCfg
				a.mu.Unlock()
			}
			select {
			case restart <- struct{}{}:
			default:
			}
		}
		errCh := make(chan error, 1)
		go func() { errCh <- srv.Start() }()

		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			srv.Shutdown(shutdownCtx)
			cancel()
			a.Logger.Info("Print Agent 已退出")
			return nil
		case err := <-errCh:
			if err != nil {
				return err
			}
		case <-restart:
			a.Logger.Info("设置变更，重启 HTTP 服务")
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			srv.Shutdown(shutdownCtx)
			cancel()
			<-errCh
		}
	}
}

// syncSystemPrinters 枚举本机系统打印机并入库。
func (a *App) syncSystemPrinters() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, name := range printer.Names() {
		d, err := printer.Get(name)
		if err != nil {
			continue
		}
		detected, err := d.Enumerate(ctx)
		if err != nil {
			a.Logger.Warn("系统打印机枚举失败", "driver", name, "err", err)
			continue
		}
		added, err := a.Printers.SyncSystemPrinters(detected, name)
		if err != nil {
			a.Logger.Warn("系统打印机同步失败", "driver", name, "err", err)
			continue
		}
		a.Logger.Debug("系统打印机同步", "driver", name, "total", len(detected), "added", added)
	}
}

// Close 释放资源。
func (a *App) Close() error {
	if a.DB != nil {
		return a.DB.Close()
	}
	return nil
}

// newLogger 按级别构造结构化日志（stderr，便于 systemd/服务管理器收集）。
func newLogger(level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lv}))
}
