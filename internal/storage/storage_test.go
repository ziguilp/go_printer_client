package storage

import (
	"path/filepath"
	"testing"
)

func TestOpenAndMigrate(t *testing.T) {
	// 使用临时文件而非 :memory:（WAL 需要真实文件）
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	// 幂等：重复执行不报错
	if err := db.Migrate(); err != nil {
		t.Fatalf("重复迁移应幂等: %v", err)
	}

	// 核心表必须存在
	for _, table := range []string{"settings", "admin", "tokens", "clients", "printers", "printer_acl", "jobs", "files", "audit_log"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); err != nil || n != 1 {
			t.Fatalf("表 %s 不存在", table)
		}
	}

	// WAL 模式已启用
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("期望 WAL，实际 %s", mode)
	}
}

func TestJobsIdempotencyUnique(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO jobs(id,printer_id,idempotency_key,status,document_name,document_format,created_at,updated_at)
		VALUES('j1','p1','key-1','QUEUED','a.pdf','application/pdf','t','t')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO jobs(id,printer_id,idempotency_key,status,document_name,document_format,created_at,updated_at)
		VALUES('j2','p1','key-1','QUEUED','a.pdf','application/pdf','t','t')`)
	if err == nil {
		t.Fatal("幂等键唯一约束必须生效")
	}
}
