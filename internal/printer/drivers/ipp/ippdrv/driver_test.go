package ippdrv

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/printer/drivers/ipp"
)

// mockIPPServer 模拟网络 IPP 打印机：能力查询 + Print-Job + 任务状态 + 取消。
func mockIPPServer(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	jobState := int32(ipp.JobPending)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := ipp.DecodeReader(r.Body, 4<<20)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		resp := &ipp.Message{VersionMajor: 1, VersionMinor: 1, RequestID: req.RequestID}
		resp.Groups = append(resp.Groups, ipp.Group{Tag: ipp.TagOperationAttributes, Attributes: []ipp.Attribute{
			{Name: "attributes-charset", Values: []ipp.Value{ipp.Charset("utf-8")}},
			{Name: "attributes-natural-language", Values: []ipp.Value{ipp.NaturalLanguage("en")}},
		}})
		switch req.OperationID {
		case ipp.OpGetPrinterAttributes:
			resp.Groups = append(resp.Groups, ipp.Group{Tag: ipp.TagPrinterAttributes, Attributes: []ipp.Attribute{
				{Name: "printer-state", Values: []ipp.Value{ipp.Enum(ipp.PrinterIdle)}},
				{Name: "document-format-supported", Values: []ipp.Value{ipp.MIME("application/pdf"), ipp.MIME("application/octet-stream")}},
				{Name: "media-supported", Values: []ipp.Value{ipp.Keyword("a4")}},
				{Name: "printer-is-accepting-jobs", Values: []ipp.Value{ipp.Bool(true)}},
			}})
		case ipp.OpPrintJob:
			resp.Groups = append(resp.Groups, ipp.Group{Tag: ipp.TagJobAttributes, Attributes: []ipp.Attribute{
				{Name: "job-id", Values: []ipp.Value{ipp.IntVal(7)}},
				{Name: "job-uri", Values: []ipp.Value{ipp.URI("ipp://" + ln.Addr().String() + "/jobs/7")}},
				{Name: "job-state", Values: []ipp.Value{ipp.Enum(jobState)}},
			}})
		case ipp.OpGetJobAttributes:
			resp.Groups = append(resp.Groups, ipp.Group{Tag: ipp.TagJobAttributes, Attributes: []ipp.Attribute{
				{Name: "job-state", Values: []ipp.Value{ipp.Enum(jobState)}},
			}})
		case ipp.OpCancelJob:
			jobState = ipp.JobCanceled
		}
		w.Header().Set("Content-Type", "application/ipp")
		w.Write(resp.Encode())
	})}
	go srv.Serve(ln)
	return ln.Addr().String(), func() { srv.Close(); ln.Close() }
}

func TestIPPDriverFlow(t *testing.T) {
	addr, cleanup := mockIPPServer(t)
	defer cleanup()
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	for _, c := range portStr {
		port = port*10 + int(c-'0')
	}
	p := &printer.Printer{Driver: "ipp", Config: printer.PrinterConfig{Host: host, Port: port, Queue: "ipp/print"}}
	d := &Driver{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	caps, err := d.Capabilities(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if caps.State != "idle" || len(caps.Formats) != 2 {
		t.Fatalf("能力异常: %+v", caps)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "doc.pdf")
	os.WriteFile(path, []byte("%PDF-1.4 test"), 0o600)
	res, err := d.Submit(ctx, p, &printer.Document{Name: "doc.pdf", MIME: "application/pdf", Path: path}, printer.Options{Copies: 1, Media: "a4"})
	if err != nil {
		t.Fatal(err)
	}
	if res.DriverJobID == "" || res.State != printer.StatePending {
		t.Fatalf("提交结果异常: %+v", res)
	}
	st, err := d.JobStatus(ctx, p, res.DriverJobID)
	if err != nil || st != printer.StatePending {
		t.Fatalf("状态异常: %v %v", st, err)
	}
	if err := d.Cancel(ctx, p, res.DriverJobID); err != nil {
		t.Fatal(err)
	}
	st, _ = d.JobStatus(ctx, p, res.DriverJobID)
	if st != printer.StateCanceled {
		t.Fatalf("取消后应为 canceled: %v", st)
	}
}

// TestFormatNegotiation 验证不支持图片的打印机自动转 PDF（不得直送 RAW）。
func TestFormatNegotiation(t *testing.T) {
	addr, cleanup := mockIPPServer(t)
	defer cleanup()
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	for _, c := range portStr {
		port = port*10 + int(c-'0')
	}
	c, err := ipp.NewClient("ipp://"+addr+"/ipp/print", "test", 5*time.Second, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// mock 打印机仅支持 PDF：PNG 必须被转换
	pngData := []byte("\x89PNG\r\n\x1a\n") // 非法 PNG 仅用于触发解码错误路径
	_, _, err = negotiateFormat(ctx, c, &printer.Document{MIME: "image/png"}, pngData)
	if err == nil {
		t.Fatal("非法 PNG 应报错")
	}
	// 合法文本转 PDF
	format, data, err := negotiateFormat(ctx, c, &printer.Document{MIME: "text/plain"}, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if format != "application/pdf" || len(data) == 0 {
		t.Fatalf("文本应转换为 PDF: %s %d", format, len(data))
	}
	_ = host
	_ = port
}
