//go:build darwin || linux

// Package cups 通过本机 CUPS 服务实现系统打印（macOS/Linux）。
//
// 实现方式：IPP 客户端直连本机 cupsd——
//   - macOS：优先 Unix domain socket /private/var/run/cupsd（cupsd 按需启动，TCP 监听可能不存在）；
//   - Linux：/var/run/cups/cups.sock 或 TCP localhost:631。
//
// 文档过滤（PDF/图片/文本 → 打印机语言）由 CUPS 滤镜链完成，本驱动不重复造轮子。
// RAW 指令使用 application/vnd.cups-raw 格式绕过过滤。
package cups

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/printer/drivers/ipp"
)

func init() { printer.Register(&Driver{}) }

// Driver 实现 printer.Driver。
type Driver struct{}

func (d *Driver) Name() string { return "cups" }

// socketCandidates 返回本机 cupsd 的候选连接地址。
func socketCandidates() []string {
	return []string{
		"/private/var/run/cupsd",  // macOS
		"/var/run/cups/cups.sock", // Debian/Ubuntu
		"/run/cups/cups.sock",     // 部分发行版
	}
}

// client 构造到本机 CUPS 的 IPP 客户端（queue 为打印队列名）。
func client(queue string) (*ipp.Client, error) {
	c, err := ipp.NewClient("ipp://localhost:631/printers/"+queue, "print-agent", 60*time.Second, false)
	if err != nil {
		return nil, err
	}
	for _, s := range socketCandidates() {
		if fi, err := os.Stat(s); err == nil && fi.Mode()&os.ModeSocket != 0 {
			c.SetUnixSocket(s)
			return c, nil
		}
	}
	// 无 socket 时回退 TCP；IPv4 未监听时尝试 IPv6 回环
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:631", time.Second); err == nil {
		conn.Close()
		return c, nil
	}
	c6, err := ipp.NewClient("ipp://[::1]:631/printers/"+queue, "print-agent", 60*time.Second, false)
	if err != nil {
		return nil, err
	}
	return c6, nil
}

// adminClient 构造不带队列的客户端（CUPS-Get-Printers 用）。
func adminClient() (*ipp.Client, error) { return client("") }

// Enumerate 通过 CUPS-Get-Printers 枚举全部打印队列（与语言环境无关）。
func (d *Driver) Enumerate(ctx context.Context) ([]printer.DetectedPrinter, error) {
	c, err := adminClient()
	if err != nil {
		return nil, err
	}
	m := ipp.NewRequest(ipp.OpCUPSGetPrinters, 1, "ipp://localhost:631/", "print-agent")
	m.AddOperationAttr("requested-attributes",
		ipp.Keyword("printer-name"), ipp.Keyword("device-uri"),
		ipp.Keyword("printer-make-and-model"), ipp.Keyword("printer-state"),
		ipp.Keyword("printer-state-reasons"), ipp.Keyword("printer-is-accepting-jobs"))
	resp, err := c.Do(ctx, m)
	if err != nil {
		return nil, fmt.Errorf("cups: 枚举打印机失败: %w", err)
	}
	var out []printer.DetectedPrinter
	// 每个打印机一个 printer-attributes 组
	for _, g := range resp.Groups {
		if g.Tag != ipp.TagPrinterAttributes {
			continue
		}
		get := func(name string) string {
			for _, a := range g.Attributes {
				if a.Name == name && len(a.Values) > 0 {
					return a.Values[0].String()
				}
			}
			return ""
		}
		getInt := func(name string) int32 {
			for _, a := range g.Attributes {
				if a.Name == name && len(a.Values) > 0 {
					return a.Values[0].Int()
				}
			}
			return 0
		}
		getStrings := func(name string) []string {
			for _, a := range g.Attributes {
				if a.Name == name {
					var out []string
					for _, v := range a.Values {
						out = append(out, v.String())
					}
					return out
				}
			}
			return nil
		}
		name := get("printer-name")
		if name == "" {
			continue
		}
		accepting := get("printer-is-accepting-jobs") == "true"
		state, reasons := mapPrinterState(getInt("printer-state"), getStrings("printer-state-reasons"), accepting)
		out = append(out, printer.DetectedPrinter{
			Name:        name,
			DeviceURI:   get("device-uri"),
			Driver:      "cups",
			MakeModel:   get("printer-make-and-model"),
			State:       state,
			StateReason: reasons,
			Accepting:   &accepting,
		})
	}
	return out, nil
}

// mapPrinterState 由 IPP printer-state + state-reasons + accepting 推导有效状态。
// CUPS 语义要点：设备关机/断线时 printer-state 可能仍为 idle，
// 必须结合 state-reasons（offline-report / connecting-to-device）判定离线；
// printer-is-accepting-jobs=false 表示队列被暂停。
func mapPrinterState(state int32, reasons []string, accepting bool) (string, []string) {
	clean := make([]string, 0, len(reasons))
	offline := false
	for _, r := range reasons {
		r = strings.TrimSpace(r)
		if r == "" || r == "none" {
			continue
		}
		// 去掉严重级后缀（-report/-warning/-error）再比较，展示保留原值
		base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(r, "-report"), "-warning"), "-error")
		if base == "offline" || base == "connecting-to-device" {
			offline = true
		}
		clean = append(clean, r)
	}
	switch {
	case offline:
		return "offline", clean
	case !accepting:
		return "paused", clean
	case state == ipp.PrinterStopped:
		return "stopped", clean
	case state == ipp.PrinterProcessing:
		return "processing", clean
	case state == ipp.PrinterIdle:
		return "idle", clean
	default:
		return "", clean // 未知状态如实留空
	}
}

// Capabilities 查询打印机能力（Get-Printer-Attributes）。
func (d *Driver) Capabilities(ctx context.Context, p *printer.Printer) (printer.Capabilities, error) {
	c, err := client(p.Name)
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
		Accepting:   resp.FirstString("printer-is-accepting-jobs") == "true",
	}
	caps.State, caps.StateReason = mapPrinterState(resp.FirstInt("printer-state"),
		resp.Strings("printer-state-reasons"), caps.Accepting)
	caps.Color = resp.FirstString("color-supported") == "true"
	return caps, nil
}

// Submit 通过 IPP Print-Job 提交到本机 CUPS 队列。
// CUPS 负责文档过滤；RAW 指令使用 application/vnd.cups-raw。
func (d *Driver) Submit(ctx context.Context, p *printer.Printer, doc *printer.Document, opts printer.Options) (printer.SubmitResult, error) {
	data, err := os.ReadFile(doc.Path)
	if err != nil {
		return printer.SubmitResult{}, fmt.Errorf("cups: 读取文档失败: %w", err)
	}
	c, err := client(p.Name)
	if err != nil {
		return printer.SubmitResult{}, err
	}
	format := doc.MIME
	if opts.Raw {
		format = "application/vnd.cups-raw"
	}
	attrs := buildJobAttrs(opts)
	resp, err := c.PrintJob(ctx, doc.Name, format, data, attrs)
	if err != nil {
		return printer.SubmitResult{}, err
	}
	jobID := resp.FirstInt("job-id")
	jobURI := resp.FirstString("job-uri")
	id := jobURI
	if id == "" {
		id = fmt.Sprintf("%s-%d", p.Name, jobID)
	}
	state := mapJobState(resp.FirstInt("job-state"))
	return printer.SubmitResult{
		DriverJobID: id,
		State:       state,
		// CUPS 返回 completed 才确认完成；否则仅「已提交」
		Completed: state == printer.StateCompleted,
	}, nil
}

// buildJobAttrs 将打印参数转换为 IPP 任务属性。
func buildJobAttrs(opts printer.Options) []ipp.Attribute {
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
	if opts.Color != nil {
		mode := "monochrome"
		if *opts.Color {
			mode = "color"
		}
		attrs = append(attrs, ipp.Attribute{Name: "print-color-mode", Values: []ipp.Value{ipp.Keyword(mode)}})
	}
	if opts.Resolution != "" {
		if dpi := parseDPI(opts.Resolution); dpi > 0 {
			attrs = append(attrs, ipp.Attribute{Name: "printer-resolution", Values: []ipp.Value{ipp.Resolution(dpi, dpi, 3)}})
		}
	}
	if opts.Hold {
		attrs = append(attrs, ipp.Attribute{Name: "job-hold-until", Values: []ipp.Value{ipp.Keyword("indefinite")}})
	}
	return attrs
}

// parseDPI 解析 "600dpi" 形式。
func parseDPI(s string) int32 {
	s = strings.TrimSuffix(strings.ToLower(s), "dpi")
	var n int32
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		return 0
	}
	return n
}

// mapJobState 将 IPP job-state 映射为驱动状态。
func mapJobState(s int32) printer.JobState {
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

// JobStatus 查询任务状态（Get-Job-Attributes）。
func (d *Driver) JobStatus(ctx context.Context, p *printer.Printer, driverJobID string) (printer.JobState, error) {
	c, err := client(p.Name)
	if err != nil {
		return printer.StateUnknown, err
	}
	var jobID int32
	jobURI := ""
	if strings.HasPrefix(driverJobID, "ipp://") || strings.HasPrefix(driverJobID, "ipps://") {
		jobURI = driverJobID
	} else {
		// 形如 NAME-123
		if i := strings.LastIndex(driverJobID, "-"); i >= 0 {
			fmt.Sscanf(driverJobID[i+1:], "%d", &jobID)
		}
	}
	resp, err := c.JobAttributes(ctx, jobID, jobURI)
	if err != nil {
		return printer.StateUnknown, err
	}
	return mapJobState(resp.FirstInt("job-state")), nil
}

// Cancel 取消任务。
func (d *Driver) Cancel(ctx context.Context, p *printer.Printer, driverJobID string) error {
	c, err := client(p.Name)
	if err != nil {
		return err
	}
	var jobID int32
	jobURI := ""
	if strings.HasPrefix(driverJobID, "ipp://") {
		jobURI = driverJobID
	} else if i := strings.LastIndex(driverJobID, "-"); i >= 0 {
		fmt.Sscanf(driverJobID[i+1:], "%d", &jobID)
	}
	return c.CancelJob(ctx, jobID, jobURI)
}
