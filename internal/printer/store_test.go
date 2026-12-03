package printer

import (
	"path/filepath"
	"testing"

	"github.com/print-agent/print-agent/internal/storage"
)

// TestSyncRefreshesState 验证每次同步都会刷新实时状态（列表状态不准的回归测试）。
func TestSyncRefreshesState(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := NewStore(db)

	yes := true
	no := false
	// 首次同步：idle
	if _, err := s.SyncSystemPrinters([]DetectedPrinter{
		{Name: "HP", DeviceURI: "usb://HP", State: "idle", Accepting: &yes},
	}, "cups"); err != nil {
		t.Fatal(err)
	}
	p, _ := s.ByID("sys:cups:HP")
	if p.Capabilities.State != "idle" {
		t.Fatalf("首次同步应为 idle，实际 %q", p.Capabilities.State)
	}
	// 预置能力缓存，验证同步只刷新状态、不丢能力
	p.Capabilities.MakeModel = "HP LaserJet"
	p.Capabilities.Formats = []string{"application/pdf"}
	if err := s.Upsert(p); err != nil {
		t.Fatal(err)
	}

	// 第二次同步：设备关机（offline + 原因），能力缓存必须保留
	if _, err := s.SyncSystemPrinters([]DetectedPrinter{
		{Name: "HP", DeviceURI: "usb://HP", State: "offline",
			StateReason: []string{"offline-report"}, Accepting: &no},
	}, "cups"); err != nil {
		t.Fatal(err)
	}
	p, _ = s.ByID("sys:cups:HP")
	if p.Capabilities.State != "offline" {
		t.Fatalf("同步后应为 offline，实际 %q", p.Capabilities.State)
	}
	if len(p.Capabilities.StateReason) != 1 || p.Capabilities.StateReason[0] != "offline-report" {
		t.Fatalf("状态原因未同步: %v", p.Capabilities.StateReason)
	}
	if p.Capabilities.Accepting {
		t.Fatal("accepting 应同步为 false")
	}
	if p.Capabilities.MakeModel != "HP LaserJet" || len(p.Capabilities.Formats) != 1 {
		t.Fatal("同步不应丢失已缓存能力")
	}

	// 驱动未提供状态时不得覆盖（禁止伪造）
	if _, err := s.SyncSystemPrinters([]DetectedPrinter{
		{Name: "HP", DeviceURI: "usb://HP"},
	}, "cups"); err != nil {
		t.Fatal(err)
	}
	p, _ = s.ByID("sys:cups:HP")
	if p.Capabilities.State != "offline" {
		t.Fatalf("无状态枚举不应覆盖已有状态，实际 %q", p.Capabilities.State)
	}
}
