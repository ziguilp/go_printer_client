// Package config 负责配置加载与校验。
// 优先级：命令行参数 > 环境变量 > 配置文件 > 默认值。
package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// 运行模式常量
const (
	ModeLocal = "local" // 本机模式：仅 127.0.0.1 可访问
	ModeLAN   = "lan"   // 局域网模式：管理员主动开启
)

// DefaultPort 是 prod.md 规定的默认服务端口。
const DefaultPort = 17890

// Config 是应用全部可配置项。
type Config struct {
	// Mode 运行模式：local（默认）或 lan
	Mode string `json:"mode"`
	// Host 监听地址。local 模式强制回环；lan 默认 0.0.0.0
	Host string `json:"host"`
	// Port 监听端口
	Port int `json:"port"`
	// DataDir 数据目录（数据库、上传文件、证书）
	DataDir string `json:"data_dir"`
	// TLSEnabled 是否启用 HTTPS（自签名证书自动生成）
	TLSEnabled bool `json:"tls_enabled"`
	// TLSCertFile/TLSKeyFile 可选外部证书；为空则使用自签名
	TLSCertFile string `json:"tls_cert_file"`
	TLSKeyFile  string `json:"tls_key_file"`
	// CORSAllowOrigins CORS 白名单（空 = 仅同源）
	CORSAllowOrigins []string `json:"cors_allow_origins"`
	// MDNSEnabled 局域网模式下的 mDNS 服务发现
	MDNSEnabled bool `json:"mdns_enabled"`
	// LogLevel 日志级别 debug/info/warn/error
	LogLevel string `json:"log_level"`
	// FileTTLHours 上传文件保留时长（小时），到期清理
	FileTTLHours int `json:"file_ttl_hours"`
	// MaxUploadMB 单文件上传上限（MB）
	MaxUploadMB int `json:"max_upload_mb"`
	// AutoStart 开机自动启动（由 service 模块读写）
	AutoStart bool `json:"auto_start"`
}

// Default 返回默认配置（本机模式）。
func Default() *Config {
	return &Config{
		Mode:         ModeLocal,
		Host:         "127.0.0.1",
		Port:         DefaultPort,
		DataDir:      defaultDataDir(),
		LogLevel:     "info",
		FileTTLHours: 24,
		MaxUploadMB:  100,
		MDNSEnabled:  true,
	}
}

// defaultDataDir 优先用户配置目录，回退到可执行文件旁 data/（便携模式）。
func defaultDataDir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "print-agent")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "data")
	}
	return "data"
}

// Load 从文件加载配置（不存在则用默认值），再应用环境变量覆盖。
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("config: 读取 %s 失败: %w", path, err)
			}
		} else if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("config: 解析 %s 失败: %w", path, err)
		}
	}
	applyEnv(cfg)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// applyEnv 应用 PRINT_AGENT_* 环境变量覆盖。
func applyEnv(cfg *Config) {
	if v := os.Getenv("PRINT_AGENT_MODE"); v != "" {
		cfg.Mode = v
	}
	if v := os.Getenv("PRINT_AGENT_HOST"); v != "" {
		cfg.Host = v
	}
	if v := os.Getenv("PRINT_AGENT_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Port = p
		}
	}
	if v := os.Getenv("PRINT_AGENT_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("PRINT_AGENT_TLS"); v != "" {
		cfg.TLSEnabled = v == "1" || strings.EqualFold(v, "true")
	}
	if v := os.Getenv("PRINT_AGENT_LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}
}

// Validate 校验配置合法性，并强制本机模式的回环约束。
func (c *Config) Validate() error {
	if c.Mode != ModeLocal && c.Mode != ModeLAN {
		return fmt.Errorf("config: 无效模式 %q（仅 local/lan）", c.Mode)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("config: 端口越界 %d", c.Port)
	}
	if c.DataDir == "" {
		return fmt.Errorf("config: 数据目录为空")
	}
	if c.FileTTLHours < 1 {
		c.FileTTLHours = 24
	}
	if c.MaxUploadMB < 1 {
		c.MaxUploadMB = 100
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		c.LogLevel = "info"
	}
	if c.Mode == ModeLocal {
		// 本机模式强制回环监听，禁止局域网访问（prod.md 硬性要求）
		ip := net.ParseIP(c.Host)
		if c.Host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return fmt.Errorf("config: local 模式必须监听回环地址，当前 %q", c.Host)
		}
	} else if c.Host == "" {
		c.Host = "0.0.0.0"
	}
	return nil
}

// ListenAddr 返回监听地址字符串。
func (c *Config) ListenAddr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Save 将配置写回文件（管理员修改运行模式等设置时使用）。
func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// DBPath 返回 SQLite 数据库路径。
func (c *Config) DBPath() string { return filepath.Join(c.DataDir, "print-agent.db") }

// FilesDir 返回上传文件存储目录。
func (c *Config) FilesDir() string { return filepath.Join(c.DataDir, "files") }

// CertsDir 返回证书目录。
func (c *Config) CertsDir() string { return filepath.Join(c.DataDir, "certs") }
