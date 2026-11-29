// Package audit 提供审计日志（安全要求：关键操作留痕）。
package audit

import (
	"time"

	"github.com/print-agent/print-agent/internal/storage"
)

// Logger 审计日志写入器。
type Logger struct {
	db *storage.DB
}

func New(db *storage.DB) *Logger { return &Logger{db: db} }

// Append 记录一条审计事件。
func (l *Logger) Append(actor, action, resource, detail, ip string) {
	// 审计失败不阻塞业务，但必须留痕到标准日志
	_, err := l.db.Exec(`INSERT INTO audit_log (ts, actor, action, resource, detail, ip) VALUES(?,?,?,?,?,?)`,
		time.Now().UTC().Format(time.RFC3339Nano), actor, action, resource, detail, ip)
	if err != nil {
		println("audit: 写入失败:", err.Error())
	}
}

// Entry 审计记录。
type Entry struct {
	ID       int64  `json:"id"`
	TS       string `json:"ts"`
	Actor    string `json:"actor"`
	Action   string `json:"action"`
	Resource string `json:"resource"`
	Detail   string `json:"detail"`
	IP       string `json:"ip"`
}

// List 查询最近审计记录。
func (l *Logger) List(limit int) ([]Entry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := l.db.Query(`SELECT id, ts, actor, action, resource, detail, ip FROM audit_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.TS, &e.Actor, &e.Action, &e.Resource, &e.Detail, &e.IP); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
