// Go SDK 端到端验证探针：对运行中的服务执行 登录→建打印机→上传→等待完成。
package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"time"

	printagent "github.com/print-agent/print-agent/sdk/go"
)

func main() {
	base := os.Getenv("PRINT_AGENT_URL")
	if base == "" {
		base = "http://127.0.0.1:17890"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c := printagent.New(base, "")
	if _, err := c.Health(ctx); err != nil {
		fmt.Println("[FAIL] health:", err)
		os.Exit(1)
	}
	token, err := c.Login(ctx, "admin", "password123")
	if err != nil {
		fmt.Println("[FAIL] login:", err)
		os.Exit(1)
	}
	c.Token = token
	fmt.Println("[PASS] 登录")

	// 创建 mock 打印机（直接 HTTP，SDK 聚焦核心流程）
	printers, err := c.ListPrinters(ctx)
	if err != nil {
		fmt.Println("[FAIL] printers:", err)
		os.Exit(1)
	}
	var mockID string
	for _, p := range printers {
		if p.Driver == "mock" {
			mockID = p.ID
		}
	}
	if mockID == "" {
		fmt.Println("[FAIL] 无 mock 打印机（请先通过 API 创建）")
		os.Exit(1)
	}
	fmt.Printf("[PASS] 打印机列表 %d 台\n", len(printers))

	job, err := c.CreateJob(ctx, mockID, "sdk-test.txt", "text/plain",
		bytes.NewReader([]byte("Go SDK end-to-end test")), printagent.JobOptions{Copies: 1}, "sdk-probe-1")
	if err != nil {
		fmt.Println("[FAIL] create job:", err)
		os.Exit(1)
	}
	fmt.Println("[PASS] 任务提交:", job.ID)

	final, err := c.WaitJob(ctx, job.ID, 30*time.Second)
	if err != nil {
		fmt.Println("[FAIL] wait:", err)
		os.Exit(1)
	}
	if final.Status != "COMPLETED" {
		fmt.Println("[FAIL] 状态:", final.Status, final.Error)
		os.Exit(1)
	}
	fmt.Println("[PASS] 任务完成:", final.Status)
	fmt.Println("Go SDK 端到端验证通过")
}
