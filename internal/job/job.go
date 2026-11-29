// Package job 实现持久化打印任务队列：状态机、幂等、每打印机独立调度、
// 安全重试、重启恢复。核心可靠性规则来自 prod.md 第 7 节。
package job

import (
	"fmt"
	"time"
)

// Status 任务状态机。
//
//	RECEIVED → QUEUED → PRINTING → SUBMITTED → COMPLETED
//	                                  ↘ UNKNOWN（无法判定最终结果）
//	QUEUED/PRINTING → FAILED（提交前失败，可安全重试）
//	非终态 → CANCELLED
type Status string

const (
	StatusReceived  Status = "RECEIVED"  // 已接收（文件已保存）
	StatusQueued    Status = "QUEUED"    // 排队中
	StatusPrinting  Status = "PRINTING"  // 正在提交驱动
	StatusSubmitted Status = "SUBMITTED" // 已提交打印机（未确认完成）
	StatusCompleted Status = "COMPLETED" // 确认打印完成
	StatusFailed    Status = "FAILED"    // 失败
	StatusCancelled Status = "CANCELLED" // 已取消
	StatusUnknown   Status = "UNKNOWN"   // 无法判定（RAW 无反馈/重启丢失上下文）
)

// Terminal 判断是否终态。
func (s Status) Terminal() bool {
	switch s {
	case StatusCompleted, StatusFailed, StatusCancelled, StatusUnknown:
		return true
	}
	return false
}

// ValidTransition 校验状态迁移合法性（禁止伪造状态跳跃）。
func ValidTransition(from, to Status) bool {
	if from == to {
		return true
	}
	switch from {
	case StatusReceived:
		return to == StatusQueued || to == StatusCancelled || to == StatusFailed
	case StatusQueued:
		return to == StatusPrinting || to == StatusCancelled || to == StatusFailed
	case StatusPrinting:
		return to == StatusSubmitted || to == StatusCompleted || to == StatusFailed ||
			to == StatusCancelled || to == StatusUnknown || to == StatusQueued // 重试回队
	case StatusSubmitted:
		return to == StatusCompleted || to == StatusFailed || to == StatusCancelled || to == StatusUnknown
	default:
		return false // 终态不可迁移
	}
}

// Job 是打印任务。
type Job struct {
	ID             string     `json:"id"`
	PrinterID      string     `json:"printer_id"`
	IdempotencyKey string     `json:"idempotency_key,omitempty"`
	Status         Status     `json:"status"`
	DocumentName   string     `json:"document_name"`
	DocumentFormat string     `json:"document_format"`
	FileID         string     `json:"file_id,omitempty"`
	Options        Options    `json:"options"`
	Copies         int        `json:"copies"`
	Error          string     `json:"error,omitempty"`
	DriverJobID    string     `json:"driver_job_id,omitempty"`
	RetryCount     int        `json:"retry_count"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	SubmittedAt    *time.Time `json:"submitted_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
}

// Options 与 printer.Options 对齐的持久化结构。
type Options struct {
	Media      string `json:"media,omitempty"`
	Sides      string `json:"sides,omitempty"`
	Color      *bool  `json:"color,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	FitPage    bool   `json:"fit_page,omitempty"`
	Raw        bool   `json:"raw,omitempty"`
	Hold       bool   `json:"hold,omitempty"`
}

// MaxRetries 提交前失败的最大自动重试次数。
// 注意：仅限「未送达打印机」的失败；已提交任务禁止无条件自动重试（prod.md）。
const MaxRetries = 3

// RetryBackoff 第 n 次重试的等待时长。
func RetryBackoff(n int) time.Duration {
	switch n {
	case 1:
		return 1 * time.Second
	case 2:
		return 5 * time.Second
	default:
		return 15 * time.Second
	}
}

// ValidateTransition 返回迁移错误（供调用方统一处理）。
func ValidateTransition(from, to Status) error {
	if !ValidTransition(from, to) {
		return fmt.Errorf("job: 非法状态迁移 %s → %s", from, to)
	}
	return nil
}
