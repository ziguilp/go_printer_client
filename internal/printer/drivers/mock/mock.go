// Package mock 提供 Mock 打印机驱动：测试、演示与无打印机环境下的功能验证。
//
// 重要：mock 仅用于显式创建的测试打印机（driver=mock），绝不冒充真实打印机。
// 提交的数据保存在内存中供断言，可配置延迟与失败注入。
package mock

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/print-agent/print-agent/internal/printer"
)

// Job 记录一次 mock 提交。
type Job struct {
	ID       string
	Printer  string
	Document string
	MIME     string
	Data     []byte
	Options  printer.Options
	State    printer.JobState
	At       time.Time
}

// Driver 实现 printer.Driver（进程内共享状态）。
type Driver struct {
	mu   sync.Mutex
	jobs map[string]*Job
	seq  int
	// FailSubmit 注入提交失败（测试用）
	FailSubmit bool
	// Delay 模拟打印耗时
	Delay time.Duration
}

// Shared 是注册到全局的共享实例（测试可访问）。
var Shared = &Driver{jobs: map[string]*Job{}}

func init() { printer.Register(Shared) }

func (d *Driver) Name() string { return "mock" }

func (d *Driver) Enumerate(ctx context.Context) ([]printer.DetectedPrinter, error) {
	return []printer.DetectedPrinter{{Name: "Mock Printer", Driver: "mock", MakeModel: "Print Agent Mock"}}, nil
}

func (d *Driver) Capabilities(ctx context.Context, p *printer.Printer) (printer.Capabilities, error) {
	return printer.Capabilities{
		Formats:   []string{"application/pdf", "image/png", "image/jpeg", "text/plain", "application/octet-stream"},
		Media:     []string{"a4", "letter", "receipt-80mm"},
		Sides:     []string{"one-sided", "two-sided-long-edge"},
		Color:     true,
		CopiesMax: 99,
		MakeModel: "Print Agent Mock",
		State:     "idle",
		Accepting: true,
	}, nil
}

func (d *Driver) Submit(ctx context.Context, p *printer.Printer, doc *printer.Document, opts printer.Options) (printer.SubmitResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.FailSubmit {
		return printer.SubmitResult{}, fmt.Errorf("mock: 注入的提交失败")
	}
	data, err := os.ReadFile(doc.Path)
	if err != nil {
		return printer.SubmitResult{}, err
	}
	if d.Delay > 0 {
		select {
		case <-time.After(d.Delay):
		case <-ctx.Done():
			return printer.SubmitResult{}, ctx.Err()
		}
	}
	d.seq++
	id := fmt.Sprintf("mock-%d", d.seq)
	d.jobs[id] = &Job{
		ID: id, Printer: p.Name, Document: doc.Name, MIME: doc.MIME,
		Data: data, Options: opts, State: printer.StateCompleted, At: time.Now(),
	}
	// mock 可确认「完成」（数据已记录），这是其作为测试驱动的定义行为
	return printer.SubmitResult{DriverJobID: id, State: printer.StateCompleted, Completed: true}, nil
}

func (d *Driver) JobStatus(ctx context.Context, p *printer.Printer, driverJobID string) (printer.JobState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	j, ok := d.jobs[driverJobID]
	if !ok {
		return printer.StateUnknown, fmt.Errorf("mock: 任务不存在 %s", driverJobID)
	}
	return j.State, nil
}

func (d *Driver) Cancel(ctx context.Context, p *printer.Printer, driverJobID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	j, ok := d.jobs[driverJobID]
	if !ok {
		return fmt.Errorf("mock: 任务不存在 %s", driverJobID)
	}
	j.State = printer.StateCanceled
	return nil
}

// Jobs 返回全部记录（测试断言用）。
func (d *Driver) Jobs() []Job {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Job, 0, len(d.jobs))
	for _, j := range d.jobs {
		out = append(out, *j)
	}
	return out
}

// Reset 清空记录与失败注入。
func (d *Driver) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.jobs = map[string]*Job{}
	d.seq = 0
	d.FailSubmit = false
	d.Delay = 0
}
