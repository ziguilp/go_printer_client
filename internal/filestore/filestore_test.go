package filestore

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/print-agent/print-agent/internal/storage"
)

func newTestStore(t *testing.T, ttl time.Duration) *Store {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dir, "files"), db, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSaveAndPath(t *testing.T) {
	s := newTestStore(t, time.Hour)
	f, err := s.Save(strings.NewReader("hello"), "../../etc/passwd", "text/plain", 100)
	if err != nil {
		t.Fatal(err)
	}
	// 原始文件名含穿越字符，但存储名必须是安全 UUID
	if strings.Contains(f.StoredName, "..") || strings.Contains(f.StoredName, "/") {
		t.Fatalf("存储名不安全: %s", f.StoredName)
	}
	path, err := s.Path(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != f.StoredName {
		t.Fatal("路径与存储名不一致")
	}
}

func TestPathTraversalRejected(t *testing.T) {
	s := newTestStore(t, time.Hour)
	for _, id := range []string{"../x", "a/../../b", "..%2f", "not-a-uuid", ""} {
		if _, err := s.Path(id); err == nil {
			t.Fatalf("非法 ID %q 必须拒绝", id)
		}
	}
}

func TestSizeLimit(t *testing.T) {
	s := newTestStore(t, time.Hour)
	_, err := s.Save(strings.NewReader("0123456789"), "big.bin", "application/octet-stream", 5)
	if err == nil {
		t.Fatal("超限上传必须拒绝")
	}
}

func TestCleanup(t *testing.T) {
	s := newTestStore(t, -time.Second) // 立即过期
	f, err := s.Save(strings.NewReader("x"), "a.txt", "text/plain", 100)
	if err != nil {
		t.Fatal(err)
	}
	n, err := s.Cleanup()
	if err != nil || n != 1 {
		t.Fatalf("清理失败: n=%d err=%v", n, err)
	}
	if _, err := s.Path(f.ID); err == nil {
		t.Fatal("清理后文件应不存在")
	}
}
