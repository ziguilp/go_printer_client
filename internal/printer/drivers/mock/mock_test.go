package mock

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/print-agent/print-agent/internal/printer"
)

func TestSubmitStatusCancel(t *testing.T) {
	Shared.Reset()
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.txt")
	os.WriteFile(path, []byte("hello"), 0o600)

	p := &printer.Printer{ID: "mock-1", Name: "Mock Printer", Driver: "mock"}
	doc := &printer.Document{Name: "doc.txt", MIME: "text/plain", Path: path, Size: 5}

	res, err := Shared.Submit(context.Background(), p, doc, printer.Options{Copies: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Completed || res.State != printer.StateCompleted {
		t.Fatalf("mock 应确认完成: %+v", res)
	}
	st, err := Shared.JobStatus(context.Background(), p, res.DriverJobID)
	if err != nil || st != printer.StateCompleted {
		t.Fatalf("状态查询失败: %v %v", st, err)
	}
	if err := Shared.Cancel(context.Background(), p, res.DriverJobID); err != nil {
		t.Fatal(err)
	}
	st, _ = Shared.JobStatus(context.Background(), p, res.DriverJobID)
	if st != printer.StateCanceled {
		t.Fatalf("取消后状态应为 canceled，实际 %v", st)
	}
	jobs := Shared.Jobs()
	if len(jobs) != 1 || string(jobs[0].Data) != "hello" {
		t.Fatalf("提交记录异常: %+v", jobs)
	}
}

func TestFailInjection(t *testing.T) {
	Shared.Reset()
	Shared.FailSubmit = true
	defer Shared.Reset()
	dir := t.TempDir()
	path := filepath.Join(dir, "d.txt")
	os.WriteFile(path, []byte("x"), 0o600)
	_, err := Shared.Submit(context.Background(),
		&printer.Printer{Name: "m"}, &printer.Document{Path: path}, printer.Options{})
	if err == nil {
		t.Fatal("失败注入必须生效")
	}
}
