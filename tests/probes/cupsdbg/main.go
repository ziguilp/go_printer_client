package main

import (
	"context"
	"fmt"
	"time"

	"github.com/print-agent/print-agent/internal/printer/drivers/ipp"
)

func main() {
	c, err := ipp.NewClient("ipp://localhost:6317/printers/HP_LaserJet_M1522nf_MFP", "probe", 8*time.Second, false)
	if err != nil {
		fmt.Println(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	resp, err := c.PrinterAttributes(ctx, []string{"printer-state", "printer-make-and-model"})
	if err != nil {
		fmt.Println("ERR:", err)
		return
	}
	fmt.Println("OK state:", resp.FirstInt("printer-state"), "model:", resp.FirstString("printer-make-and-model"))
}
