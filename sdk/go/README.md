# Print Agent Go SDK

```go
import printagent "github.com/print-agent/print-agent/sdk/go"

c := printagent.New("http://127.0.0.1:17890", "")
token, err := c.Login(ctx, "admin", "password123")
c.Token = token

printers, _ := c.ListPrinters(ctx)
job, _ := c.CreateJob(ctx, printers[0].ID, "doc.pdf", "application/pdf",
    fileReader, printagent.JobOptions{Copies: 1}, "order-123")
final, _ := c.WaitJob(ctx, job.ID, 60*time.Second)
```

错误类型为 `*printagent.Error`（含稳定 `Code` 与 HTTP `Status`）。
完整 API 见 `api/openapi.yaml`。