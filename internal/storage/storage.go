// Package storage 提供 SQLite 持久化层（modernc.org/sqlite，纯 Go 无 cgo）。
package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // 纯 Go SQLite 驱动
)

// DB 封装数据库连接。
type DB struct {
	*sql.DB
	path string
}

// Open 打开（或创建）数据库，启用 WAL 与外键约束。
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("storage: 创建数据目录失败: %w", err)
	}
	// WAL 提升并发读写性能；busy_timeout 避免锁等待立即失败；外键保证引用完整
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", path)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: 打开数据库失败: %w", err)
	}
	// SQLite 单写者模型：限制连接数避免 SQLITE_BUSY
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("storage: 数据库不可用: %w", err)
	}
	return &DB{DB: sqlDB, path: path}, nil
}

// Path 返回数据库文件路径。
func (d *DB) Path() string { return d.path }
