package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultIsLocalLoopback(t *testing.T) {
	cfg := Default()
	if cfg.Mode != ModeLocal || cfg.Host != "127.0.0.1" || cfg.Port != DefaultPort {
		t.Fatalf("默认配置应为 local/127.0.0.1:%d，实际 %+v", DefaultPort, cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLocalModeRejectsNonLoopback(t *testing.T) {
	cfg := Default()
	cfg.Host = "0.0.0.0"
	if err := cfg.Validate(); err == nil {
		t.Fatal("local 模式必须拒绝非回环监听")
	}
	cfg.Host = "192.168.1.100"
	if err := cfg.Validate(); err == nil {
		t.Fatal("local 模式必须拒绝局域网地址")
	}
}

func TestLANModeDefaults(t *testing.T) {
	cfg := Default()
	cfg.Mode = ModeLAN
	cfg.Host = ""
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Host != "0.0.0.0" {
		t.Fatalf("lan 模式空 host 应默认 0.0.0.0，实际 %q", cfg.Host)
	}
}

func TestLoadFileAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"mode":"lan","host":"192.168.1.50","port":18000}`), 0o600)
	t.Setenv("PRINT_AGENT_PORT", "19000")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != ModeLAN || cfg.Host != "192.168.1.50" || cfg.Port != 19000 {
		t.Fatalf("环境变量应覆盖文件端口: %+v", cfg)
	}
}

func TestInvalidMode(t *testing.T) {
	cfg := Default()
	cfg.Mode = "cloud"
	if err := cfg.Validate(); err == nil {
		t.Fatal("必须拒绝 cloud 等被排除的模式")
	}
}
