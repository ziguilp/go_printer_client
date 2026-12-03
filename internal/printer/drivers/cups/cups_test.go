//go:build darwin || linux

package cups

import (
	"reflect"
	"testing"

	"github.com/print-agent/print-agent/internal/printer/drivers/ipp"
)

// TestMapPrinterState 验证 CUPS 状态推导语义：
// 设备离线时 printer-state 可能仍为 idle，必须结合 state-reasons 判定。
func TestMapPrinterState(t *testing.T) {
	cases := []struct {
		name      string
		state     int32
		reasons   []string
		accepting bool
		want      string
	}{
		{"正常空闲", ipp.PrinterIdle, []string{"none"}, true, "idle"},
		{"打印中", ipp.PrinterProcessing, nil, true, "processing"},
		{"队列停止", ipp.PrinterStopped, nil, true, "stopped"},
		{"USB 关机（idle + offline-report）", ipp.PrinterIdle, []string{"offline-report"}, true, "offline"},
		{"离线警告后缀", ipp.PrinterIdle, []string{"offline-warning"}, true, "offline"},
		{"连接中", ipp.PrinterIdle, []string{"connecting-to-device"}, true, "offline"},
		{"队列暂停", ipp.PrinterIdle, nil, false, "paused"},
		{"离线优先于暂停", ipp.PrinterIdle, []string{"offline-report"}, false, "offline"},
		{"缺纸但接受任务", ipp.PrinterStopped, []string{"media-empty-error"}, true, "stopped"},
		{"未知状态留空", 0, nil, true, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _ := mapPrinterState(c.state, c.reasons, c.accepting)
			if got != c.want {
				t.Fatalf("期望 %q，实际 %q", c.want, got)
			}
		})
	}
	// none/空原因必须被过滤
	_, reasons := mapPrinterState(ipp.PrinterIdle, []string{"none", "", "media-low-warning"}, true)
	if !reflect.DeepEqual(reasons, []string{"media-low-warning"}) {
		t.Fatalf("原因过滤异常: %v", reasons)
	}
}
