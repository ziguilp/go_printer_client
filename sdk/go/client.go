// Package printagent 是 Print Agent 的 Go SDK。
//
// 用法：
//
//	c := printagent.New("http://127.0.0.1:17890", token)
//	job, err := c.CreateJob(ctx, printerID, "doc.pdf", "application/pdf", fileReader, printagent.JobOptions{Copies: 1})
package printagent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client 是 API 客户端。
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// New 创建客户端。
func New(baseURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: 5 * time.Minute},
	}
}

// Error 是 API 错误。
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, contentType string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error Error `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error.Code != "" {
			e.Error.Status = resp.StatusCode
			return &e.Error
		}
		return &Error{Code: fmt.Sprintf("http_%d", resp.StatusCode), Message: resp.Status, Status: resp.StatusCode}
	}
	if out != nil {
		var wrap struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(data, &wrap); err != nil {
			return err
		}
		return json.Unmarshal(wrap.Data, out)
	}
	return nil
}

func (c *Client) json(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	return c.do(ctx, method, path, body, "application/json", out)
}

// Health 健康检查。
func (c *Client) Health(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.json(ctx, "GET", "/api/v1/health", nil, &out)
	return out, err
}

// Login 管理员登录，返回 Token。
func (c *Client) Login(ctx context.Context, username, password string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.json(ctx, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, &out)
	return out.Token, err
}

// Pair 客户端配对。
func (c *Client) Pair(ctx context.Context, code, name string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.json(ctx, "POST", "/api/v1/auth/pair", map[string]string{"code": code, "name": name}, &out)
	return out.Token, err
}

// Printer 打印机。
type Printer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Driver   string `json:"driver"`
	URI      string `json:"uri"`
	Enabled  bool   `json:"enabled"`
	IsSystem bool   `json:"is_system"`
}

// ListPrinters 打印机列表。
func (c *Client) ListPrinters(ctx context.Context) ([]Printer, error) {
	var out []Printer
	err := c.json(ctx, "GET", "/api/v1/printers", nil, &out)
	return out, err
}

// RescanPrinters 重新枚举系统打印机。
func (c *Client) RescanPrinters(ctx context.Context) error {
	return c.json(ctx, "POST", "/api/v1/printers/rescan", nil, nil)
}

// JobOptions 打印参数。
type JobOptions struct {
	Copies     int    `json:"copies,omitempty"`
	Media      string `json:"media,omitempty"`
	Sides      string `json:"sides,omitempty"`
	Color      *bool  `json:"color,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	FitPage    bool   `json:"fit_page,omitempty"`
	Raw        bool   `json:"raw,omitempty"`
	Hold       bool   `json:"hold,omitempty"`
}

// Job 打印任务。
type Job struct {
	ID           string `json:"id"`
	PrinterID    string `json:"printer_id"`
	Status       string `json:"status"`
	DocumentName string `json:"document_name"`
	Error        string `json:"error"`
	CreatedAt    string `json:"created_at"`
}

// CreateJob 上传文档并创建打印任务。idempotencyKey 可为空。
func (c *Client) CreateJob(ctx context.Context, printerID, filename, mime string, file io.Reader, opts JobOptions, idempotencyKey string) (*Job, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("printer_id", printerID)
	if opts.Copies == 0 {
		opts.Copies = 1
	}
	ob, _ := json.Marshal(opts)
	mw.WriteField("options", string(ob))
	if idempotencyKey != "" {
		mw.WriteField("idempotency_key", idempotencyKey)
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(fw, file); err != nil {
		return nil, err
	}
	mw.Close()
	var out Job
	err = c.do(ctx, "POST", "/api/v1/jobs", &buf, mw.FormDataContentType(), &out)
	return &out, err
}

// GetJob 任务详情。
func (c *Client) GetJob(ctx context.Context, id string) (*Job, error) {
	var out Job
	err := c.json(ctx, "GET", "/api/v1/jobs/"+url.PathEscape(id), nil, &out)
	return &out, err
}

// ListJobs 任务列表。
func (c *Client) ListJobs(ctx context.Context, status string, limit int) ([]Job, error) {
	q := url.Values{}
	if status != "" {
		q.Set("status", status)
	}
	if limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", limit))
	}
	var out []Job
	err := c.json(ctx, "GET", "/api/v1/jobs?"+q.Encode(), nil, &out)
	return out, err
}

// CancelJob 取消任务。
func (c *Client) CancelJob(ctx context.Context, id string) (*Job, error) {
	var out Job
	err := c.json(ctx, "POST", "/api/v1/jobs/"+url.PathEscape(id)+"/cancel", nil, &out)
	return &out, err
}

// WaitJob 轮询等待终态。
func (c *Client) WaitJob(ctx context.Context, id string, timeout time.Duration) (*Job, error) {
	deadline := time.Now().Add(timeout)
	for {
		j, err := c.GetJob(ctx, id)
		if err != nil {
			return nil, err
		}
		switch j.Status {
		case "COMPLETED", "FAILED", "CANCELLED", "UNKNOWN":
			return j, nil
		}
		if time.Now().After(deadline) {
			return j, fmt.Errorf("printagent: 等待超时，当前状态 %s", j.Status)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// TestPage 打印测试页。
func (c *Client) TestPage(ctx context.Context, printerID string) (*Job, error) {
	var out Job
	err := c.json(ctx, "POST", "/api/v1/printers/"+url.PathEscape(printerID)+"/test-page", nil, &out)
	return &out, err
}
