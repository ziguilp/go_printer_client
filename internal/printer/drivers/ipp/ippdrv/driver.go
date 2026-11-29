// Package ippdrv 实现网络 IPP/IPPS 打印驱动（直连网络打印机，不经本机 CUPS）。
package ippdrv

import (
	"bytes"
	"context"
	"fmt"
	gimage "image"
	"image/png"
	"os"
	"strings"
	"time"

	pdfdoc "github.com/print-agent/print-agent/internal/document/pdf"
	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/printer/drivers/ipp"
)

func init() { printer.Register(&Driver{}) }

// Driver 实现 printer.Driver。
type Driver struct{}

func (d *Driver) Name() string { return "ipp" }

func (d *Driver) Enumerate(ctx context.Context) ([]printer.DetectedPrinter, error) {
	return nil, nil
}

// printerURI 构造打印机 URI（ipp/ipps）。
func printerURI(p *printer.Printer) string {
	if p.URI != "" {
		return p.URI
	}
	scheme := "ipp"
	port := p.Config.Port
	if port == 0 {
		port = 631
	}
	queue := p.Config.Queue
	if queue == "" {
		queue = "ipp/print"
	}
	return fmt.Sprintf("%s://%s:%d/%s", scheme, p.Config.Host, port, strings.TrimPrefix(queue, "/"))
}

func newClient(p *printer.Printer) (*ipp.Client, error) {
	return ipp.NewClient(printerURI(p), "print-agent", 60*time.Second, p.Config.InsecureSkipVerify)
}

// Capabilities 查询网络打印机能力。
func (d *Driver) Capabilities(ctx context.Context, p *printer.Printer) (printer.Capabilities, error) {
	c, err := newClient(p)
	if err != nil {
		return printer.Capabilities{}, err
	}
	resp, err := c.PrinterAttributes(ctx, nil)
	if err != nil {
		return printer.Capabilities{}, err
	}
	caps := printer.Capabilities{
		Formats:     resp.Strings("document-format-supported"),
		Media:       resp.Strings("media-supported"),
		Sides:       resp.Strings("sides-supported"),
		Resolutions: resp.Strings("printer-resolution-supported"),
		MakeModel:   resp.FirstString("printer-make-and-model"),
		StateReason: resp.Strings("printer-state-reasons"),
		Color:       resp.FirstString("color-supported") == "true",
		Accepting:   resp.FirstString("printer-is-accepting-jobs") == "true",
	}
	switch resp.FirstInt("printer-state") {
	case ipp.PrinterIdle:
		caps.State = "idle"
	case ipp.PrinterProcessing:
		caps.State = "processing"
	case ipp.PrinterStopped:
		caps.State = "stopped"
	}
	return caps, nil
}

// Submit 通过 IPP Print-Job 直送网络打印机。
// 格式协商：打印机不支持图片/文本时自动转换为 PDF（禁止不支持格式直送 RAW）。
func (d *Driver) Submit(ctx context.Context, p *printer.Printer, doc *printer.Document, opts printer.Options) (printer.SubmitResult, error) {
	data, err := os.ReadFile(doc.Path)
	if err != nil {
		return printer.SubmitResult{}, fmt.Errorf("ipp: 读取文档失败: %w", err)
	}
	c, err := newClient(p)
	if err != nil {
		return printer.SubmitResult{}, err
	}
	var attrs []ipp.Attribute
	if opts.Copies > 0 {
		attrs = append(attrs, ipp.Attribute{Name: "copies", Values: []ipp.Value{ipp.IntVal(int32(opts.Copies))}})
	}
	if opts.Media != "" {
		attrs = append(attrs, ipp.Attribute{Name: "media", Values: []ipp.Value{ipp.Keyword(opts.Media)}})
	}
	if opts.Sides != "" {
		attrs = append(attrs, ipp.Attribute{Name: "sides", Values: []ipp.Value{ipp.Keyword(opts.Sides)}})
	}
	format := doc.MIME
	if opts.Raw {
		format = "application/octet-stream"
	} else {
		format, data, err = negotiateFormat(ctx, c, doc, data)
		if err != nil {
			return printer.SubmitResult{}, err
		}
	}
	resp, err := c.PrintJob(ctx, doc.Name, format, data, attrs)
	if err != nil {
		return printer.SubmitResult{}, err
	}
	id := resp.FirstString("job-uri")
	if id == "" {
		id = fmt.Sprintf("%d", resp.FirstInt("job-id"))
	}
	state := mapState(resp.FirstInt("job-state"))
	return printer.SubmitResult{DriverJobID: id, State: state, Completed: state == printer.StateCompleted}, nil
}

// negotiateFormat 按打印机能力转换文档格式。
func negotiateFormat(ctx context.Context, c *ipp.Client, doc *printer.Document, data []byte) (string, []byte, error) {
	supported := map[string]bool{}
	if resp, err := c.PrinterAttributes(ctx, []string{"document-format-supported"}); err == nil {
		for _, f := range resp.Strings("document-format-supported") {
			supported[f] = true
		}
	}
	if supported[doc.MIME] || doc.MIME == "application/pdf" {
		return doc.MIME, data, nil
	}
	switch doc.MIME {
	case "image/jpeg":
		cfg, _, err := gimage.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return "", nil, fmt.Errorf("ipp: JPEG 解析失败: %w", err)
		}
		pdfData, err := pdfdoc.JPEGToPDF(data, cfg.Width, cfg.Height)
		if err != nil {
			return "", nil, err
		}
		return "application/pdf", pdfData, nil
	case "image/png":
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return "", nil, fmt.Errorf("ipp: PNG 解析失败: %w", err)
		}
		rgba := gimage.NewRGBA(img.Bounds())
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				rgba.Set(x, y, img.At(x, y))
			}
		}
		pdfData, err := pdfdoc.ImageToPDF(rgba)
		if err != nil {
			return "", nil, err
		}
		return "application/pdf", pdfData, nil
	case "text/plain":
		pdfData, err := pdfdoc.TextToPDF(string(data))
		if err != nil {
			return "", nil, err
		}
		return "application/pdf", pdfData, nil
	default:
		return "", nil, fmt.Errorf("ipp: 打印机不支持格式 %q 且无法转换", doc.MIME)
	}
}

func mapState(s int32) printer.JobState {
	switch s {
	case ipp.JobPending, ipp.JobHeld:
		return printer.StatePending
	case ipp.JobProcessing, ipp.JobStopped:
		return printer.StateProcessing
	case ipp.JobCompleted:
		return printer.StateCompleted
	case ipp.JobCanceled:
		return printer.StateCanceled
	case ipp.JobAborted:
		return printer.StateAborted
	default:
		return printer.StateUnknown
	}
}

// JobStatus 查询任务状态。
func (d *Driver) JobStatus(ctx context.Context, p *printer.Printer, driverJobID string) (printer.JobState, error) {
	c, err := newClient(p)
	if err != nil {
		return printer.StateUnknown, err
	}
	var jobID int32
	jobURI := ""
	if strings.Contains(driverJobID, "://") {
		jobURI = driverJobID
	} else {
		fmt.Sscanf(driverJobID, "%d", &jobID)
	}
	resp, err := c.JobAttributes(ctx, jobID, jobURI)
	if err != nil {
		return printer.StateUnknown, err
	}
	return mapState(resp.FirstInt("job-state")), nil
}

// Cancel 取消任务。
func (d *Driver) Cancel(ctx context.Context, p *printer.Printer, driverJobID string) error {
	c, err := newClient(p)
	if err != nil {
		return err
	}
	var jobID int32
	jobURI := ""
	if strings.Contains(driverJobID, "://") {
		jobURI = driverJobID
	} else {
		fmt.Sscanf(driverJobID, "%d", &jobID)
	}
	return c.CancelJob(ctx, jobID, jobURI)
}
