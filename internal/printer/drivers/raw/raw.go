// Package raw 实现 RAW TCP 9100 打印（JetDirect/AppSocket）。
// 用于 ESC/POS、ZPL、TSPL、PCL 等原始指令直送网络打印机。
//
// 可靠性边界：RAW TCP 无状态反馈通道，提交成功仅代表字节已送达打印机网口，
// 无法确认实际打印完成——JobStatus 恒返回 unknown，由上层按 prod.md 要求标记 UNKNOWN。
package raw

import (
	"context"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/print-agent/print-agent/internal/printer"
)

func init() { printer.Register(&Driver{}) }

// Driver 实现 printer.Driver。
type Driver struct{}

func (d *Driver) Name() string { return "raw" }

// Enumerate RAW 驱动不枚举系统打印机。
func (d *Driver) Enumerate(ctx context.Context) ([]printer.DetectedPrinter, error) {
	return nil, nil
}

// Capabilities RAW 通道仅支持原始字节流，能力如实声明为 octet-stream。
func (d *Driver) Capabilities(ctx context.Context, p *printer.Printer) (printer.Capabilities, error) {
	return printer.Capabilities{
		Formats:   []string{"application/octet-stream"},
		Accepting: true,
		State:     "idle", // 仅表示 TCP 可连接，不代表打印机就绪
	}, nil
}

// addr 返回 host:port（默认 9100）。
func addr(p *printer.Printer) string {
	port := p.Config.Port
	if port == 0 {
		port = 9100
	}
	return net.JoinHostPort(p.Config.Host, fmt.Sprintf("%d", port))
}

// Submit 建立 TCP 连接并发送全部字节。
func (d *Driver) Submit(ctx context.Context, p *printer.Printer, doc *printer.Document, opts printer.Options) (printer.SubmitResult, error) {
	if p.Config.Host == "" {
		return printer.SubmitResult{}, fmt.Errorf("raw: 打印机未配置主机地址")
	}
	data, err := os.ReadFile(doc.Path)
	if err != nil {
		return printer.SubmitResult{}, fmt.Errorf("raw: 读取文档失败: %w", err)
	}
	// 份数：RAW 通道无协议级 copies，按字节重复发送（ESC/POS 等指令幂等性由调用方保证）
	copies := opts.Copies
	if copies < 1 {
		copies = 1
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr(p))
	if err != nil {
		return printer.SubmitResult{}, fmt.Errorf("raw: 连接 %s 失败: %w", addr(p), err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	} else {
		conn.SetDeadline(time.Now().Add(60 * time.Second))
	}
	for i := 0; i < copies; i++ {
		if _, err := conn.Write(data); err != nil {
			return printer.SubmitResult{}, fmt.Errorf("raw: 发送失败: %w", err)
		}
	}
	// 送达 ≠ 打印完成：状态如实标记 unknown
	return printer.SubmitResult{State: printer.StateUnknown}, nil
}

// JobStatus RAW 无反馈通道，恒为 unknown。
func (d *Driver) JobStatus(ctx context.Context, p *printer.Printer, driverJobID string) (printer.JobState, error) {
	return printer.StateUnknown, nil
}

// Cancel RAW 通道无法取消已发送字节。
func (d *Driver) Cancel(ctx context.Context, p *printer.Printer, driverJobID string) error {
	return fmt.Errorf("raw: RAW TCP 通道不支持取消已发送任务")
}
