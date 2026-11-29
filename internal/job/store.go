package job

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/print-agent/print-agent/internal/storage"
)

// Store 是任务持久化仓储。
type Store struct {
	db *storage.DB
}

func NewStore(db *storage.DB) *Store { return &Store{db: db} }

// Create 插入任务；幂等键冲突时返回已存在任务（幂等提交）。
func (s *Store) Create(j *Job) (*Job, error) {
	opts, _ := json.Marshal(j.Options)
	now := time.Now().UTC()
	j.CreatedAt, j.UpdatedAt = now, now
	_, err := s.db.Exec(`INSERT INTO jobs
		(id, printer_id, idempotency_key, status, document_name, document_format, file_id, options, copies, error, driver_job_id, retry_count, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		j.ID, j.PrinterID, nullable(j.IdempotencyKey), string(j.Status), j.DocumentName, j.DocumentFormat,
		nullable(j.FileID), string(opts), j.Copies, j.Error, j.DriverJobID, j.RetryCount,
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		// 幂等键唯一约束冲突 → 返回既有任务
		if j.IdempotencyKey != "" {
			if existing, qerr := s.ByIdempotencyKey(j.IdempotencyKey); qerr == nil && existing != nil {
				return existing, nil
			}
		}
		return nil, fmt.Errorf("job: 创建任务失败: %w", err)
	}
	return j, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ByIdempotencyKey 按幂等键查询。
func (s *Store) ByIdempotencyKey(key string) (*Job, error) {
	row := s.db.QueryRow(`SELECT `+cols+` FROM jobs WHERE idempotency_key=?`, key)
	return scanJob(row)
}

// ByID 按 ID 查询。
func (s *Store) ByID(id string) (*Job, error) {
	row := s.db.QueryRow(`SELECT `+cols+` FROM jobs WHERE id=?`, id)
	return scanJob(row)
}

const cols = `id, printer_id, idempotency_key, status, document_name, document_format, file_id, options, copies, error, driver_job_id, retry_count, created_at, updated_at, submitted_at, completed_at`

type scanner interface{ Scan(...any) error }

func scanJob(row scanner) (*Job, error) {
	var j Job
	var idem, fileID, opts, created, updated sql.NullString
	var submitted, completed sql.NullString
	err := row.Scan(&j.ID, &j.PrinterID, &idem, &j.Status, &j.DocumentName, &j.DocumentFormat,
		&fileID, &opts, &j.Copies, &j.Error, &j.DriverJobID, &j.RetryCount,
		&created, &updated, &submitted, &completed)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	j.IdempotencyKey, j.FileID = idem.String, fileID.String
	json.Unmarshal([]byte(opts.String), &j.Options)
	j.CreatedAt, _ = time.Parse(time.RFC3339Nano, created.String)
	j.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated.String)
	if submitted.Valid {
		t, _ := time.Parse(time.RFC3339Nano, submitted.String)
		j.SubmittedAt = &t
	}
	if completed.Valid {
		t, _ := time.Parse(time.RFC3339Nano, completed.String)
		j.CompletedAt = &t
	}
	return &j, nil
}

// UpdateStatus 原子迁移状态（校验状态机），返回更新后的任务。
func (s *Store) UpdateStatus(id string, to Status, errMsg string) (*Job, error) {
	j, err := s.ByID(id)
	if err != nil || j == nil {
		return nil, fmt.Errorf("job: 任务不存在 %s", id)
	}
	if err := ValidateTransition(j.Status, to); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var submitted, completed any
	if to == StatusSubmitted && j.SubmittedAt == nil {
		submitted = now.Format(time.RFC3339Nano)
	}
	if to.Terminal() {
		completed = now.Format(time.RFC3339Nano)
	}
	_, err = s.db.Exec(`UPDATE jobs SET status=?, error=?, updated_at=?,
		submitted_at=COALESCE(?, submitted_at), completed_at=COALESCE(?, completed_at) WHERE id=?`,
		string(to), errMsg, now.Format(time.RFC3339Nano), submitted, completed, id)
	if err != nil {
		return nil, err
	}
	return s.ByID(id)
}

// SetDriverJobID 记录驱动侧任务 ID 与重试计数。
func (s *Store) SetDriverJobID(id, driverJobID string, retryCount int) error {
	_, err := s.db.Exec(`UPDATE jobs SET driver_job_id=?, retry_count=?, updated_at=? WHERE id=?`,
		driverJobID, retryCount, time.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}

// NextQueued 取指定打印机最早的一个排队任务（FIFO）。
func (s *Store) NextQueued(printerID string) (*Job, error) {
	row := s.db.QueryRow(`SELECT `+cols+` FROM jobs WHERE printer_id=? AND status IN ('RECEIVED','QUEUED') ORDER BY created_at ASC LIMIT 1`, printerID)
	return scanJob(row)
}

// List 按状态/打印机过滤查询（limit 上限 500）。
func (s *Store) List(status string, printerID string, limit int) ([]*Job, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT ` + cols + ` FROM jobs WHERE 1=1`
	var args []any
	if status != "" {
		q += ` AND status=?`
		args = append(args, status)
	}
	if printerID != "" {
		q += ` AND printer_id=?`
		args = append(args, printerID)
	}
	q += ` ORDER BY created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// ActiveByPrinter 返回打印机全部非终态任务（调度用）。
func (s *Store) ActiveByPrinter(printerID string) ([]*Job, error) {
	rows, err := s.db.Query(`SELECT `+cols+` FROM jobs WHERE printer_id=? AND status IN ('RECEIVED','QUEUED','PRINTING','SUBMITTED') ORDER BY created_at ASC`, printerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// RecoverOnStartup 服务重启恢复（prod.md：无法判定结果标记 UNKNOWN）：
//   - PRINTING：提交进行中被中断，无法判定是否送达 → UNKNOWN
//   - SUBMITTED：保留状态，由调度器恢复轮询（可查询的驱动）
//   - RECEIVED/QUEUED：重新入队
func (s *Store) RecoverOnStartup() (unknown int64, requeued int64, err error) {
	r1, err := s.db.Exec(`UPDATE jobs SET status='UNKNOWN', error='服务重启，提交结果无法判定', updated_at=? WHERE status='PRINTING'`,
		time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, 0, err
	}
	unknown, _ = r1.RowsAffected()
	r2, err := s.db.Exec(`UPDATE jobs SET status='QUEUED', updated_at=? WHERE status='RECEIVED'`,
		time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return unknown, 0, err
	}
	requeued, _ = r2.RowsAffected()
	return unknown, requeued, nil
}

// SubmittedJobs 返回全部 SUBMITTED 任务（重启后恢复轮询）。
func (s *Store) SubmittedJobs() ([]*Job, error) {
	rows, err := s.db.Query(`SELECT ` + cols + ` FROM jobs WHERE status='SUBMITTED'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// CountByStatus 统计各状态任务数（仪表盘用）。
func (s *Store) CountByStatus() (map[string]int, error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM jobs GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}
