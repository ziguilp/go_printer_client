package job

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/print-agent/print-agent/internal/audit"
	"github.com/print-agent/print-agent/internal/event"
	"github.com/print-agent/print-agent/internal/filestore"
	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/printer/drivers/mock"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/mock"
	"github.com/print-agent/print-agent/internal/storage"
)

// testEnv 搭建完整调度环境（临时 SQLite + mock 打印机）。
func testEnv(t *testing.T) (*Scheduler, *Store, *printer.Store, *filestore.Store) {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	ps := printer.NewStore(db)
	ps.Upsert(&printer.Printer{ID: "mock-1", Name: "Mock Printer", Driver: "mock", Enabled: true})
	fs, err := filestore.New(filepath.Join(dir, "files"), db, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	js := NewStore(db)
	s := NewScheduler(js, ps, fs, event.NewBus(), audit.New(db))
	s.Backoff = func(int) time.Duration { return time.Millisecond }
	mock.Shared.Reset()
	t.Cleanup(func() { s.Stop(); mock.Shared.Reset() })
	return s, js, ps, fs
}

func saveDoc(t *testing.T, fs *filestore.Store, content string) *filestore.File {
	t.Helper()
	f, err := fs.Save(bytes.NewReader([]byte(content)), "test.txt", "text/plain", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func waitStatus(t *testing.T, js *Store, id string, want Status) *Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j, err := js.ByID(id)
		if err != nil {
			t.Fatal(err)
		}
		if j != nil && j.Status == want {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	j, _ := js.ByID(id)
	t.Fatalf("等待状态 %s 超时，当前 %+v", want, j)
	return nil
}

func TestSubmitComplete(t *testing.T) {
	s, js, _, fs := testEnv(t)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	f := saveDoc(t, fs, "hello scheduler")
	j, err := s.Submit(&Job{ID: "j1", PrinterID: "mock-1", FileID: f.ID, DocumentName: "test.txt", DocumentFormat: "text/plain", Copies: 1})
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, js, j.ID, StatusCompleted)
	jobs := mock.Shared.Jobs()
	if len(jobs) != 1 || string(jobs[0].Data) != "hello scheduler" {
		t.Fatalf("mock 未收到正确数据: %+v", jobs)
	}
}

func TestIdempotency(t *testing.T) {
	s, js, _, fs := testEnv(t)
	s.Start()
	f := saveDoc(t, fs, "x")
	j1, _ := s.Submit(&Job{ID: "a1", PrinterID: "mock-1", FileID: f.ID, IdempotencyKey: "order-123", DocumentName: "t", DocumentFormat: "text/plain"})
	j2, _ := s.Submit(&Job{ID: "a2", PrinterID: "mock-1", FileID: f.ID, IdempotencyKey: "order-123", DocumentName: "t", DocumentFormat: "text/plain"})
	if j1.ID != j2.ID {
		t.Fatalf("幂等键应返回同一任务: %s vs %s", j1.ID, j2.ID)
	}
	waitStatus(t, js, j1.ID, StatusCompleted)
	if len(mock.Shared.Jobs()) != 1 {
		t.Fatal("重复提交不得重复打印")
	}
}

func TestFailAfterRetries(t *testing.T) {
	s, js, _, fs := testEnv(t)
	s.Start()
	mock.Shared.FailSubmit = true
	f := saveDoc(t, fs, "x")
	j, _ := s.Submit(&Job{ID: "f1", PrinterID: "mock-1", FileID: f.ID, DocumentName: "t", DocumentFormat: "text/plain"})
	waitStatus(t, js, j.ID, StatusFailed)
}

func TestCancelQueued(t *testing.T) {
	s, js, _, fs := testEnv(t)
	// 不启动调度器，任务保持排队
	f := saveDoc(t, fs, "x")
	js.Create(&Job{ID: "c1", PrinterID: "mock-1", FileID: f.ID, Status: StatusQueued, DocumentName: "t", DocumentFormat: "text/plain"})
	j, err := s.Cancel("c1")
	if err != nil {
		t.Fatal(err)
	}
	if j.Status != StatusCancelled {
		t.Fatalf("应为 CANCELLED: %s", j.Status)
	}
	// 终态不可再取消
	if _, err := s.Cancel("c1"); err == nil {
		t.Fatal("终态任务取消必须报错")
	}
}

func TestRecoveryMarksUnknown(t *testing.T) {
	_, js, _, fs := testEnv(t)
	f := saveDoc(t, fs, "x")
	// 模拟服务中断时正在提交的任务
	js.Create(&Job{ID: "r1", PrinterID: "mock-1", FileID: f.ID, Status: StatusPrinting, DocumentName: "t", DocumentFormat: "text/plain"})
	js.Create(&Job{ID: "r2", PrinterID: "mock-1", FileID: f.ID, Status: StatusReceived, DocumentName: "t", DocumentFormat: "text/plain"})
	unknown, requeued, err := js.RecoverOnStartup()
	if err != nil {
		t.Fatal(err)
	}
	if unknown != 1 || requeued != 1 {
		t.Fatalf("恢复统计错误: unknown=%d requeued=%d", unknown, requeued)
	}
	j, _ := js.ByID("r1")
	if j.Status != StatusUnknown {
		t.Fatalf("PRINTING 中断必须标记 UNKNOWN: %s", j.Status)
	}
}

// unknownDriver 模拟无反馈通道驱动（验证 UNKNOWN 诚实标记）。
type unknownDriver struct{}

func (unknownDriver) Name() string { return "test-unknown" }
func (unknownDriver) Enumerate(context.Context) ([]printer.DetectedPrinter, error) {
	return nil, nil
}
func (unknownDriver) Capabilities(context.Context, *printer.Printer) (printer.Capabilities, error) {
	return printer.Capabilities{}, nil
}
func (unknownDriver) Submit(context.Context, *printer.Printer, *printer.Document, printer.Options) (printer.SubmitResult, error) {
	return printer.SubmitResult{State: printer.StateUnknown}, nil
}
func (unknownDriver) JobStatus(context.Context, *printer.Printer, string) (printer.JobState, error) {
	return printer.StateUnknown, nil
}
func (unknownDriver) Cancel(context.Context, *printer.Printer, string) error { return nil }

func TestUnknownHonesty(t *testing.T) {
	printer.Register(unknownDriver{})
	s, js, ps, fs := testEnv(t)
	ps.Upsert(&printer.Printer{ID: "u1", Name: "NoFeedback", Driver: "test-unknown", Enabled: true})
	s.Start()
	f := saveDoc(t, fs, "x")
	j, _ := s.Submit(&Job{ID: "u-job", PrinterID: "u1", FileID: f.ID, DocumentName: "t", DocumentFormat: "application/octet-stream", Options: Options{Raw: true}})
	waitStatus(t, js, j.ID, StatusUnknown)
}

func TestStateMachine(t *testing.T) {
	if !ValidTransition(StatusQueued, StatusPrinting) {
		t.Fatal("合法迁移被拒绝")
	}
	if ValidTransition(StatusCompleted, StatusQueued) {
		t.Fatal("终态禁止迁移")
	}
	if ValidTransition(StatusSubmitted, StatusQueued) {
		t.Fatal("已提交任务禁止回队重发")
	}
}
