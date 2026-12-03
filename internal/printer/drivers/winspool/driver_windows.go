//go:build windows

package winspool

import (
	"context"
	"fmt"
	gimage "image"
	"os"

	"github.com/print-agent/print-agent/internal/document"
	imgdoc "github.com/print-agent/print-agent/internal/document/image"
	"github.com/print-agent/print-agent/internal/document/pdf/pdfium"
	"github.com/print-agent/print-agent/internal/printer"
)

func init() { printer.Register(&Driver{}) }

// Driver 实现 printer.Driver（Windows Spooler + GDI + pdfium）。
type Driver struct{}

func (d *Driver) Name() string { return "winspool" }

// Enumerate 枚举系统打印机（含实时状态位）。
func (d *Driver) Enumerate(ctx context.Context) ([]printer.DetectedPrinter, error) {
	infos, err := List()
	if err != nil {
		return nil, err
	}
	out := make([]printer.DetectedPrinter, 0, len(infos))
	for _, pi := range infos {
		state, reasons, accepting := mapStatus(pi.Status)
		out = append(out, printer.DetectedPrinter{
			Name:        pi.Name,
			DeviceURI:   pi.Port,
			Driver:      "winspool",
			IsDefault:   pi.IsDefault,
			MakeModel:   pi.Driver,
			State:       state,
			StateReason: reasons,
			Accepting:   &accepting,
		})
	}
	return out, nil
}

// mapStatus 由 Spooler 状态位推导有效状态与原因（与 CUPS 驱动语义一致）。
func mapStatus(st uint32) (state string, reasons []string, accepting bool) {
	accepting = st&StatusPaused == 0
	switch {
	case st&(StatusOffline|StatusNotAvailable) != 0:
		state = "offline"
	case st&StatusPaused != 0:
		state = "paused"
	case st&(StatusError|StatusPaperJam|StatusPaperOut|StatusDoorOpen|StatusNoToner) != 0:
		state = "stopped"
	case st&(StatusPrinting|StatusBusy) != 0:
		state = "processing"
	default:
		state = "idle"
	}
	for _, m := range []struct {
		bit    uint32
		reason string
	}{
		{StatusPaperJam, "media-jam"},
		{StatusPaperOut, "media-empty"},
		{StatusTonerLow, "toner-low"},
		{StatusNoToner, "toner-empty"},
		{StatusDoorOpen, "door-open"},
		{StatusOutputBinFull, "output-bin-full"},
		{StatusOffline, "offline-report"},
		{StatusError, "error"},
	} {
		if st&m.bit != 0 {
			reasons = append(reasons, m.reason)
		}
	}
	return state, reasons, accepting
}

// Capabilities 通过 DeviceCapabilities 检测纸张/双面/彩色。
func (d *Driver) Capabilities(ctx context.Context, p *printer.Printer) (printer.Capabilities, error) {
	caps := printer.Capabilities{
		Formats:   []string{document.MIMEPDF, document.MIMEPNG, document.MIMEJPEG, document.MIMEText, document.MIMERaw},
		Accepting: true,
	}
	// DC_PAPERNAMES=16, DC_DUPLEX=12, DC_COLORDEVICE=32, DC_COPIES=18
	if names, err := DeviceCapabilities(p.Name, "", 16); err == nil {
		caps.Media = names
	}
	if v, err := DeviceCapabilities(p.Name, "", 12); err == nil && len(v) > 0 {
		caps.Sides = []string{"one-sided"}
		if v[0] != "0" && v[0] != "" {
			caps.Sides = append(caps.Sides, "two-sided-long-edge")
		}
	}
	if v, err := DeviceCapabilities(p.Name, "", 32); err == nil && len(v) > 0 {
		caps.Color = v[0] != "0"
	}
	if st, _, err := Status(p.Name); err == nil {
		caps.State, caps.StateReason, caps.Accepting = mapStatus(st)
	}
	return caps, nil
}

// Submit 按文档类型选择通道：RAW 直送 / PDF 渲染 / 图像 / GDI 文本。
func (d *Driver) Submit(ctx context.Context, p *printer.Printer, doc *printer.Document, opts printer.Options) (printer.SubmitResult, error) {
	if opts.Raw {
		data, err := os.ReadFile(doc.Path)
		if err != nil {
			return printer.SubmitResult{}, err
		}
		if err := PrintRAW(p.Name, doc.Name, data); err != nil {
			return printer.SubmitResult{}, err
		}
		// Spooler 接收成功 ≠ 打印完成
		return printer.SubmitResult{State: printer.StatePending}, nil
	}

	// 份数：GDI/渲染通道按份重复提交（Spooler 无协议级 copies）
	copies := opts.Copies
	if copies < 1 {
		copies = 1
	}
	for i := 0; i < copies; i++ {
		if err := d.submitOnce(p, doc, opts); err != nil {
			return printer.SubmitResult{}, err
		}
	}
	return printer.SubmitResult{State: printer.StatePending}, nil
}

// submitOnce 提交单份文档。
func (d *Driver) submitOnce(p *printer.Printer, doc *printer.Document, opts printer.Options) error {
	switch doc.MIME {
	case document.MIMEPDF:
		data, err := os.ReadFile(doc.Path)
		if err != nil {
			return err
		}
		lib, err := pdfium.Default()
		if err != nil {
			return fmt.Errorf("winspool: PDF 渲染组件不可用: %w", err)
		}
		pages, err := lib.Render(data, 300)
		if err != nil {
			return err
		}
		return PrintImages(p.Name, doc.Name, pages, ImageOptions{FitPage: opts.FitPage})
	case document.MIMEPNG, document.MIMEJPEG:
		img, err := imgdoc.Load(doc.Path, doc.MIME)
		if err != nil {
			return err
		}
		return PrintImages(p.Name, doc.Name, []*gimage.RGBA{img}, ImageOptions{FitPage: opts.FitPage})
	case document.MIMEText:
		data, err := os.ReadFile(doc.Path)
		if err != nil {
			return err
		}
		return PrintText(p.Name, doc.Name, string(data), TextOptions{})
	default:
		return fmt.Errorf("winspool: 不支持的格式 %q", doc.MIME)
	}
}

// JobStatus Windows Spooler 任务级状态需 EnumJobs 绑定；V1.0 通过打印机队列状态近似，
// 无法精确判定单任务完成时如实返回 unknown（prod.md 要求）。
func (d *Driver) JobStatus(ctx context.Context, p *printer.Printer, driverJobID string) (printer.JobState, error) {
	return printer.StateUnknown, nil
}

// Cancel V1.0 未实现 Spooler 任务级取消（需 SetJob 绑定），如实报错。
func (d *Driver) Cancel(ctx context.Context, p *printer.Printer, driverJobID string) error {
	return fmt.Errorf("winspool: V1.0 暂不支持取消已提交到 Spooler 的任务")
}
