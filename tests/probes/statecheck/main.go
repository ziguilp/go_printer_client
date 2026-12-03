// 状态枚举探针：验证 CUPS 枚举携带实时状态（v1.1.1 修复验证）。
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/print-agent/print-agent/internal/printer"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/cups"
)

func main() {
	d, err := printer.Get("cups")
	if err != nil {
		panic(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	list, err := d.Enumerate(ctx)
	if err != nil {
		panic(err)
	}
	for _, p := range list {
		acc := "未知"
		if p.Accepting != nil {
			acc = fmt.Sprintf("%v", *p.Accepting)
		}
		fmt.Printf("%-32s state=%-10s accepting=%-5s reasons=%v\n", p.Name, p.State, acc, p.StateReason)
	}
}
