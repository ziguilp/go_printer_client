// Package drivers 汇总注册全部打印驱动（导入即注册）。
// 平台驱动通过 Build Tags 自动隔离：winspool 仅 Windows，cups 仅 macOS/Linux。
package drivers

import (
	_ "github.com/print-agent/print-agent/internal/printer/drivers/cups"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/ipp/ippdrv"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/mock"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/raw"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/winspool"
)
