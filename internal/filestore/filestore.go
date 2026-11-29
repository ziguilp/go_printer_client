// Package filestore 管理上传文件的存储与清理。
// 安全：存储名由服务端生成（UUID），绝不使用用户提供的路径；
// 读取仅接受合法 UUID，杜绝目录穿越。
package filestore

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/print-agent/print-agent/internal/storage"
)

// File 是文件元数据。
type File struct {
	ID           string    `json:"id"`
	OriginalName string    `json:"original_name"`
	StoredName   string    `json:"-"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
	MIME         string    `json:"mime"`
	CreatedAt    time.Time `json:"created_at"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// uuidRe 严格校验文件 ID（防目录穿越）。
var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Store 文件存储。
type Store struct {
	dir string
	db  *storage.DB
	ttl time.Duration
}

func New(dir string, db *storage.DB, ttl time.Duration) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir, db: db, ttl: ttl}, nil
}

// Save 保存上传流。maxSize 限制写入字节数（超限报错并清理残留）。
func (s *Store) Save(r io.Reader, originalName, mime string, maxSize int64) (*File, error) {
	id := newUUID()
	stored := id + ".bin"
	path := filepath.Join(s.dir, stored)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, maxSize+1))
	f.Close()
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	if n > maxSize {
		os.Remove(path)
		return nil, fmt.Errorf("filestore: 文件超过上限 %d 字节", maxSize)
	}
	now := time.Now().UTC()
	file := &File{
		ID: id, OriginalName: originalName, StoredName: stored,
		Size: n, SHA256: hex.EncodeToString(h.Sum(nil)), MIME: mime,
		CreatedAt: now, ExpiresAt: now.Add(s.ttl),
	}
	_, err = s.db.Exec(`INSERT INTO files (id, original_name, stored_name, size, sha256, mime, created_at, expires_at)
		VALUES(?,?,?,?,?,?,?,?)`,
		file.ID, file.OriginalName, file.StoredName, file.Size, file.SHA256, file.MIME,
		file.CreatedAt.Format(time.RFC3339Nano), file.ExpiresAt.Format(time.RFC3339Nano))
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	return file, nil
}

// Path 返回文件物理路径（仅接受合法 UUID）。
func (s *Store) Path(id string) (string, error) {
	if !uuidRe.MatchString(id) {
		return "", fmt.Errorf("filestore: 非法文件 ID")
	}
	var stored string
	err := s.db.QueryRow(`SELECT stored_name FROM files WHERE id=?`, id).Scan(&stored)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("filestore: 文件不存在")
	}
	if err != nil {
		return "", err
	}
	// 二次校验存储名（数据库内容也视为不可信输入）
	if !uuidRe.MatchString(stored[:len(stored)-4]) || filepath.Base(stored) != stored {
		return "", fmt.Errorf("filestore: 存储名异常")
	}
	return filepath.Join(s.dir, stored), nil
}

// ByID 查询元数据。
func (s *Store) ByID(id string) (*File, error) {
	if !uuidRe.MatchString(id) {
		return nil, fmt.Errorf("filestore: 非法文件 ID")
	}
	var f File
	var created, expires string
	err := s.db.QueryRow(`SELECT id, original_name, stored_name, size, sha256, mime, created_at, expires_at FROM files WHERE id=?`, id).
		Scan(&f.ID, &f.OriginalName, &f.StoredName, &f.Size, &f.SHA256, &f.MIME, &created, &expires)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	f.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
	return &f, nil
}

// Cleanup 清理过期文件（仅删除未被非终态任务引用的文件）。
// 返回清理数量。应用自身管理的数据目录内的常规维护操作。
func (s *Store) Cleanup() (int, error) {
	rows, err := s.db.Query(`SELECT f.id, f.stored_name FROM files f
		WHERE f.expires_at < ? AND NOT EXISTS (
			SELECT 1 FROM jobs j WHERE j.file_id = f.id AND j.status IN ('RECEIVED','QUEUED','PRINTING','SUBMITTED')
		)`, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	type item struct{ id, stored string }
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.stored); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, it)
	}
	rows.Close()
	n := 0
	for _, it := range items {
		if !uuidRe.MatchString(it.id) {
			continue
		}
		path := filepath.Join(s.dir, filepath.Base(it.stored))
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			continue
		}
		if _, err := s.db.Exec(`DELETE FROM files WHERE id=?`, it.id); err == nil {
			n++
		}
	}
	return n, nil
}
