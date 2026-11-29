// Package app 负责应用生命周期：初始化依赖、启动服务、优雅退出。
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/storage"
)

// App 聚合核心依赖。后续阶段逐步注入打印引擎、任务队列、HTTP 服务。
type App struct {
	Config *config.Config
	DB     *storage.DB
	Logger *slog.Logger
}

// New 初始化应用：日志、数据目录、数据库与迁移。
func New(cfg *config.Config) (*App, error) {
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
	logger.Info("数据库就绪", "path", cfg.DBPath(), "mode", cfg.Mode)
	return &App{Config: cfg, DB: db, Logger: logger}, nil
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

// WaitForShutdown 阻塞直到 ctx 取消（信号处理在 main 中完成）。
func WaitForShutdown(ctx context.Context) {
	<-ctx.Done()
}
