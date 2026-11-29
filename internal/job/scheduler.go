package job

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/print-agent/print-agent/internal/audit"
	"github.com/print-agent/print-agent/internal/event"
	"github.com/print-agent/print-agent/internal/filestore"
	"github.com/print-agent/print-agent/internal/printer"
)

// Scheduler 是持久化任务调度器：每台打印机独立串行调度，
// 提交前失败安全重试，已提交任务仅轮询不重发（prod.md 可靠性要求）。
type Scheduler struct {
	jobs     *Store
	printers *printer.Store
	files    *filestore.Store
	bus      *event.Bus
	audit    *audit.Logger
	log      *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	workers map[string]chan struct{} // printerID → 唤醒通道
	pollers map[string]context.CancelFunc
	wg      sync.WaitGroup

	// Backoff 重试等待函数（测试可注入加速）。
	Backoff func(int) time.Duration
}

// NewScheduler 创建调度器。
func NewScheduler(jobs *Store, printers *printer.Store, files *filestore.Store, bus *event.Bus, aud *audit.Logger) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{
		jobs: jobs, printers: printers, files: files, bus: bus, audit: aud,
		log: slog.Default().With("module", "scheduler"),
		ctx: ctx, cancel: cancel,
		workers: map[string]chan struct{}{},
		pollers: map[string]context.CancelFunc{},
		Backoff: RetryBackoff,
	}
}

// Start 启动恢复与周期巡检。
func (s *Scheduler) Start() error {
	unknown, requeued, err := s.jobs.RecoverOnStartup()
	if err != nil {
		return err
	}
	if unknown > 0 || requeued > 0 {
		s.log.Info("重启恢复", "unknown", unknown, "requeued", requeued)
	}
	// 恢复 SUBMITTED 任务的状态轮询
	submitted, err := s.jobs.SubmittedJobs()
	if err != nil {
		return err
	}
	for _, j := range submitted {
		s.startPoller(j)
	}
	// 唤醒有排队任务的打印机
	s.sweep()
	// 周期巡检：兜底唤醒 + 防止通知丢失
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-t.C:
				s.sweep()
			}
		}
	}()
	return nil
}

// Stop 停止调度器（等待工作协程退出）。
func (s *Scheduler) Stop() {
	s.cancel()
	s.wg.Wait()
}

// sweep 扫描全部排队任务并唤醒对应打印机工作协程。
func (s *Scheduler) sweep() {
	rows, err := s.jobs.List("", "", 500)
	if err != nil {
		return
	}
	seen := map[string]bool{}
	for _, j := range rows {
		if (j.Status == StatusQueued || j.Status == StatusReceived) && !seen[j.PrinterID] {
			seen[j.PrinterID] = true
			s.wake(j.PrinterID)
		}
	}
}

// Submit 接收任务（幂等）并触发调度。
func (s *Scheduler) Submit(j *Job) (*Job, error) {
	if j.Status == "" {
		j.Status = StatusQueued
	}
	created, err := s.jobs.Create(j)
	if err != nil {
		return nil, err
	}
	if created.ID == j.ID && created.Status == StatusQueued {
		s.emit(created)
		s.wake(created.PrinterID)
	}
	return created, nil
}

// wake 唤醒打印机工作协程（不存在则启动）。
func (s *Scheduler) wake(printerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch, ok := s.workers[printerID]; ok {
		select {
		case ch <- struct{}{}:
		default:
		}
		return
	}
	ch := make(chan struct{}, 1)
	s.workers[printerID] = ch
	s.wg.Add(1)
	go s.worker(printerID, ch)
}

// worker 单打印机串行工作协程：空闲 10 秒后退出（由巡检兜底重启）。
func (s *Scheduler) worker(printerID string, ch chan struct{}) {
	defer s.wg.Done()
	idle := time.NewTimer(10 * time.Second)
	defer idle.Stop()
	for {
		j, err := s.jobs.NextQueued(printerID)
		if err != nil {
			s.log.Error("查询排队任务失败", "printer", printerID, "err", err)
		}
		if j != nil {
			s.process(j)
			idle.Reset(10 * time.Second)
			continue
		}
		select {
		case <-s.ctx.Done():
			s.removeWorker(printerID)
			return
		case <-ch:
			idle.Reset(10 * time.Second)
		case <-idle.C:
			s.removeWorker(printerID)
			return
		}
	}
}

func (s *Scheduler) removeWorker(printerID string) {
	s.mu.Lock()
	delete(s.workers, printerID)
	s.mu.Unlock()
}

// process 处理单个任务：状态迁移 + 提交 + 安全重试。
func (s *Scheduler) process(j *Job) {
	// QUEUED → PRINTING
	origID := j.ID
	var err error
	j, err = s.jobs.UpdateStatus(origID, StatusPrinting, "")
	if err != nil {
		s.log.Warn("状态迁移失败", "job", origID, "err", err)
		return
	}
	s.emit(j)

	p, err := s.printers.ByID(j.PrinterID)
	if err != nil || p == nil || !p.Enabled {
		s.fail(j, "打印机不存在或已禁用")
		return
	}
	driver, err := printer.Get(p.Driver)
	if err != nil {
		s.fail(j, err.Error())
		return
	}
	path, err := s.files.Path(j.FileID)
	if err != nil {
		s.fail(j, "文档文件不可用: "+err.Error())
		return
	}
	doc := &printer.Document{Name: j.DocumentName, MIME: j.DocumentFormat, Path: path}
	opts := printer.Options{
		Copies: j.Copies, Media: j.Options.Media, Sides: j.Options.Sides,
		Color: j.Options.Color, Resolution: j.Options.Resolution,
		FitPage: j.Options.FitPage, Raw: j.Options.Raw, Hold: j.Options.Hold,
	}

	// 提交前失败的安全重试（指数退避）；已送达打印机的任务绝不在此重试
	var res printer.SubmitResult
	for attempt := 0; ; attempt++ {
		res, err = driver.Submit(s.ctx, p, doc, opts)
		if err == nil {
			break
		}
		if s.ctx.Err() != nil {
			return // 服务退出，重启恢复处理
		}
		if attempt >= MaxRetries {
			s.fail(j, fmt.Sprintf("提交失败（已重试 %d 次）: %v", attempt, err))
			return
		}
		s.log.Warn("提交失败，安全重试", "job", j.ID, "attempt", attempt+1, "err", err)
		s.jobs.SetDriverJobID(j.ID, "", attempt+1)
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(s.Backoff(attempt + 1)):
		}
	}

	s.jobs.SetDriverJobID(j.ID, res.DriverJobID, 0)
	switch {
	case res.Completed:
		s.transition(j.ID, StatusCompleted, "")
	case res.State == printer.StateUnknown:
		// 无反馈通道（RAW TCP）：如实标记 UNKNOWN，不伪造完成
		s.transition(j.ID, StatusSubmitted, "")
		s.transition(j.ID, StatusUnknown, "驱动无状态反馈通道，无法确认实际打印结果")
	default:
		s.transition(j.ID, StatusSubmitted, "")
		if jj, _ := s.jobs.ByID(j.ID); jj != nil {
			s.startPoller(jj)
		}
	}
}

// fail 标记失败并记录审计。
func (s *Scheduler) fail(j *Job, msg string) {
	s.transition(j.ID, StatusFailed, msg)
	s.audit.Append("scheduler", "job.failed", j.ID, msg, "")
}

// transition 执行状态迁移并发布事件。
func (s *Scheduler) transition(id string, to Status, errMsg string) {
	j, err := s.jobs.UpdateStatus(id, to, errMsg)
	if err != nil {
		s.log.Warn("状态迁移失败", "job", id, "to", to, "err", err)
		return
	}
	s.emit(j)
	if to.Terminal() {
		s.audit.Append("scheduler", "job."+string(to), id, errMsg, "")
	}
}

func (s *Scheduler) emit(j *Job) {
	s.bus.Publish(event.Event{
		Type: event.JobStatusChanged, JobID: j.ID, PrinterID: j.PrinterID,
		Status: string(j.Status), Detail: j.Error,
	})
}

// startPoller 轮询已提交任务的最终状态。
// 超时或驱动返回 unknown 时如实标记 UNKNOWN；绝不重新提交。
func (s *Scheduler) startPoller(j *Job) {
	s.mu.Lock()
	if _, ok := s.pollers[j.ID]; ok {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.pollers[j.ID] = cancel
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.pollers, j.ID)
			s.mu.Unlock()
		}()
		p, err := s.printers.ByID(j.PrinterID)
		if err != nil || p == nil {
			s.transition(j.ID, StatusUnknown, "打印机记录丢失")
			return
		}
		driver, err := printer.Get(p.Driver)
		if err != nil {
			s.transition(j.ID, StatusUnknown, err.Error())
			return
		}
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		timeout := time.After(10 * time.Minute)
		for {
			select {
			case <-ctx.Done():
				return
			case <-timeout:
				s.transition(j.ID, StatusUnknown, "状态轮询超时，无法确认最终结果")
				return
			case <-ticker.C:
				st, err := driver.JobStatus(ctx, p, j.DriverJobID)
				if err != nil {
					continue // 瞬时查询错误，继续轮询
				}
				switch st {
				case printer.StateCompleted:
					s.transition(j.ID, StatusCompleted, "")
					return
				case printer.StateCanceled:
					s.transition(j.ID, StatusCancelled, "")
					return
				case printer.StateAborted:
					s.transition(j.ID, StatusFailed, "打印机报告任务异常终止")
					return
				case printer.StateUnknown:
					s.transition(j.ID, StatusUnknown, "驱动无法判定任务最终结果")
					return
				}
			}
		}
	}()
}

// Cancel 取消任务。排队中直接取消；已提交调用驱动取消。
func (s *Scheduler) Cancel(id string) (*Job, error) {
	j, err := s.jobs.ByID(id)
	if err != nil || j == nil {
		return nil, fmt.Errorf("job: 任务不存在")
	}
	if j.Status.Terminal() {
		return nil, fmt.Errorf("job: 任务已处于终态 %s，不可取消", j.Status)
	}
	if j.Status == StatusReceived || j.Status == StatusQueued {
		return s.jobs.UpdateStatus(id, StatusCancelled, "用户取消（排队中）")
	}
	// PRINTING/SUBMITTED：尝试驱动侧取消
	p, err := s.printers.ByID(j.PrinterID)
	if err != nil || p == nil {
		return s.jobs.UpdateStatus(id, StatusCancelled, "用户取消")
	}
	driver, err := printer.Get(p.Driver)
	if err != nil {
		return nil, err
	}
	if j.DriverJobID != "" {
		if err := driver.Cancel(s.ctx, p, j.DriverJobID); err != nil {
			return nil, fmt.Errorf("job: 驱动取消失败: %w", err)
		}
	}
	s.mu.Lock()
	if cancel, ok := s.pollers[id]; ok {
		cancel()
	}
	s.mu.Unlock()
	return s.jobs.UpdateStatus(id, StatusCancelled, "用户取消")
}
