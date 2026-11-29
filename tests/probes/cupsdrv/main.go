// CUPS 驱动真机验证探针（macOS/Linux）。
// 使用 job-hold-until=indefinite 挂起任务，验证提交/状态/取消全链路，不消耗纸张。
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/print-agent/print-agent/internal/printer"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/cups"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, err := printer.Get("cups")
	if err != nil {
		fmt.Println("[SKIP]", err)
		return
	}
	// 1. 枚举
	printers, err := d.Enumerate(ctx)
	if err != nil {
		fmt.Println("[FAIL] 枚举:", err)
		os.Exit(1)
	}
	fmt.Printf("[PASS] 枚举 %d 台打印机\n", len(printers))
	if len(printers) == 0 {
		fmt.Println("[SKIP] 无打印机")
		return
	}
	target := printers[0]
	for _, p := range printers {
		fmt.Printf("       - %s (%s) %s\n", p.Name, p.DeviceURI, p.MakeModel)
	}
	p := &printer.Printer{ID: "sys:" + target.Name, Name: target.Name, Driver: "cups"}

	// 2. 能力
	caps, err := d.Capabilities(ctx, p)
	if err != nil {
		fmt.Println("[FAIL] 能力:", err)
		os.Exit(1)
	}
	fmt.Printf("[PASS] 能力: state=%s formats=%d media=%d\n", caps.State, len(caps.Formats), len(caps.Media))

	// 3. 挂起提交（不出纸）
	dir, _ := os.MkdirTemp("", "cupsdrv")
	path := filepath.Join(dir, "probe.txt")
	os.WriteFile(path, []byte("Print Agent cups driver probe\n"), 0o600)
	doc := &printer.Document{Name: "probe.txt", MIME: "text/plain", Path: path, Size: 30}
	res, err := d.Submit(ctx, p, doc, printer.Options{Copies: 1, Hold: true})
	if err != nil {
		fmt.Println("[FAIL] 提交:", err)
		os.Exit(1)
	}
	fmt.Printf("[PASS] 提交: driverJobID=%s state=%s\n", res.DriverJobID, res.State)

	// 4. 状态查询
	st, err := d.JobStatus(ctx, p, res.DriverJobID)
	if err != nil {
		fmt.Println("[FAIL] 状态:", err)
		os.Exit(1)
	}
	fmt.Printf("[PASS] 状态: %s\n", st)

	// 5. 取消
	if err := d.Cancel(ctx, p, res.DriverJobID); err != nil {
		fmt.Println("[FAIL] 取消:", err)
		os.Exit(1)
	}
	st, _ = d.JobStatus(ctx, p, res.DriverJobID)
	fmt.Printf("[PASS] 取消后状态: %s\n", st)
	fmt.Println("CUPS 驱动全链路验证通过")
}
