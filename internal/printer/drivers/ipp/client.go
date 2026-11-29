package ipp

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// Client 是 IPP/IPPS 客户端。printerURI 支持 ipp://、ipps://、http://、https:// 形式。
type Client struct {
	PrinterURI string
	User       string
	HTTP       *http.Client
	// UnixSocket 非空时通过 Unix domain socket 连接（本机 CUPS 的可靠通道，
	// macOS cupsd 为按需启动，TCP 631 监听可能不存在）。
	UnixSocket string
	requestID  atomic.Uint32
}

// NewClient 创建客户端。insecureSkipVerify 仅用于自签名证书的局域网打印机（IPPS）。
func NewClient(printerURI, user string, timeout time.Duration, insecureSkipVerify bool) (*Client, error) {
	if _, err := normalizeURI(printerURI); err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: insecureSkipVerify}, // #nosec G402 -- 局域网打印机普遍使用自签名证书，由用户显式选择
		MaxIdleConnsPerHost: 2,
	}
	c := &Client{
		PrinterURI: printerURI,
		User:       user,
		HTTP:       &http.Client{Transport: tr, Timeout: timeout},
	}
	return c, nil
}

// SetUnixSocket 配置通过 Unix domain socket 访问本机 CUPS。
func (c *Client) SetUnixSocket(path string) {
	c.UnixSocket = path
	c.HTTP = &http.Client{
		Timeout: c.HTTP.Timeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", path)
			},
			MaxIdleConnsPerHost: 2,
		},
	}
}

// normalizeURI 将 ipp/ipps scheme 转换为 http/https（IPP 基于 HTTP POST 传输）。
func normalizeURI(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("ipp: URI 解析失败: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "ipp":
		u.Scheme = "http"
	case "ipps":
		u.Scheme = "https"
	case "http", "https":
	default:
		return "", fmt.Errorf("ipp: 不支持的 scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("ipp: URI 缺少主机")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

// ippURI 返回用于 printer-uri 操作属性的 ipp/ipps 形式 URI。
func (c *Client) ippURI() string {
	u, _ := url.Parse(c.PrinterURI)
	switch u.Scheme {
	case "http":
		u.Scheme = "ipp"
	case "https":
		u.Scheme = "ipps"
	}
	return u.String()
}

// Do 发送 IPP 请求并解析响应。
func (c *Client) Do(ctx context.Context, m *Message) (*Message, error) {
	endpoint, err := normalizeURI(c.PrinterURI)
	if err != nil {
		return nil, err
	}
	body := m.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/ipp")
	// 与 CUPS 客户端行为保持一致：使用 100-continue 协商后再发送文档体，
	// 大文档可提前获得服务端拒绝响应；标准 IPP 服务端均兼容。
	req.Header.Set("Expect", "100-continue")
	req.ContentLength = int64(len(body))
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ipp: 请求失败: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("ipp: 读取响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ipp: HTTP %d: %s", resp.StatusCode, truncate(string(data), 200))
	}
	msg, err := Decode(data, 64<<20)
	if err != nil {
		return nil, err
	}
	// IPP 状态码 0x0000-0x00FF 为成功类
	if msg.OperationID > 0x00FF {
		return msg, fmt.Errorf("ipp: 服务端状态 0x%04x (%s)", msg.OperationID, statusText(msg.OperationID))
	}
	return msg, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func statusText(code uint16) string {
	switch code {
	case 0x0400:
		return "client-error-bad-request"
	case 0x0401:
		return "client-error-forbidden"
	case 0x0402:
		return "client-error-not-authenticated"
	case 0x0403:
		return "client-error-not-authorized"
	case 0x0406:
		return "client-error-not-found"
	case 0x0409:
		return "client-error-conflict"
	case 0x0500:
		return "server-error-internal-error"
	case 0x0501:
		return "server-error-operation-not-supported"
	default:
		return "unknown"
	}
}

func (c *Client) nextID() uint32 { return c.requestID.Add(1) }

// PrinterAttributes 查询打印机属性与能力。requested 为空时使用默认属性集。
func (c *Client) PrinterAttributes(ctx context.Context, requested []string) (*Message, error) {
	if len(requested) == 0 {
		requested = DefaultPrinterAttributes
	}
	m := NewRequest(OpGetPrinterAttributes, c.nextID(), c.ippURI(), c.User)
	vals := make([]Value, 0, len(requested))
	for _, r := range requested {
		vals = append(vals, Keyword(r))
	}
	m.AddOperationAttr("requested-attributes", vals...)
	return c.Do(ctx, m)
}

// DefaultPrinterAttributes 是能力检测的默认请求属性集。
var DefaultPrinterAttributes = []string{
	"printer-name", "printer-state", "printer-state-reasons", "printer-is-accepting-jobs",
	"printer-make-and-model", "printer-info", "printer-location",
	"document-format-supported", "media-supported", "media-default",
	"sides-supported", "sides-default", "printer-resolution-supported",
	"color-supported", "pages-per-minute", "queued-job-count",
	"printer-uri-supported", "operations-supported",
}

// PrintJob 提交文档打印（Print-Job 操作）。返回响应（含 job-id、job-state）。
// format 为 MIME 类型，如 application/pdf、image/jpeg、application/octet-stream（RAW 指令）。
// attrs 为任务属性（copies/media/sides 等），由调用方按类型构造。
func (c *Client) PrintJob(ctx context.Context, jobName, format string, data []byte, attrs []Attribute) (*Message, error) {
	m := NewRequest(OpPrintJob, c.nextID(), c.ippURI(), c.User)
	m.AddOperationAttr("job-name", Name(jobName))
	m.AddOperationAttr("document-format", MIME(format))
	// ipp-attribute-fidelity=true：打印机不支持的参数直接报错而非静默忽略
	m.AddOperationAttr("ipp-attribute-fidelity", Bool(true))
	for _, a := range attrs {
		m.AddJobAttr(a.Name, a.Values...)
	}
	m.Data = data
	return c.Do(ctx, m)
}

// ValidateJob 校验打印参数是否被打印机接受（不实际打印）。
func (c *Client) ValidateJob(ctx context.Context, format string, attrs []Attribute) (*Message, error) {
	m := NewRequest(OpValidateJob, c.nextID(), c.ippURI(), c.User)
	m.AddOperationAttr("document-format", MIME(format))
	for _, a := range attrs {
		m.AddJobAttr(a.Name, a.Values...)
	}
	return c.Do(ctx, m)
}

// JobAttributes 查询任务状态。jobURI 优先；为空时用 printer-uri + job-id。
// RFC 8011：job-uri 与 printer-uri 互斥，同时携带会被拒绝（client-error-bad-request）。
func (c *Client) JobAttributes(ctx context.Context, jobID int32, jobURI string) (*Message, error) {
	printerURI := c.ippURI()
	if jobURI != "" {
		printerURI = ""
	}
	m := NewRequest(OpGetJobAttributes, c.nextID(), printerURI, c.User)
	if jobURI != "" {
		m.AddOperationAttr("job-uri", URI(jobURI))
	} else {
		m.AddOperationAttr("job-id", IntVal(jobID))
	}
	m.AddOperationAttr("requested-attributes",
		Keyword("job-id"), Keyword("job-uri"), Keyword("job-state"), Keyword("job-state-reasons"),
		Keyword("job-impressions-completed"), Keyword("job-media-sheets-completed"), Keyword("job-name"))
	return c.Do(ctx, m)
}

// CancelJob 取消任务（job-uri 与 printer-uri 互斥）。
func (c *Client) CancelJob(ctx context.Context, jobID int32, jobURI string) error {
	printerURI := c.ippURI()
	if jobURI != "" {
		printerURI = ""
	}
	m := NewRequest(OpCancelJob, c.nextID(), printerURI, c.User)
	if jobURI != "" {
		m.AddOperationAttr("job-uri", URI(jobURI))
	} else {
		m.AddOperationAttr("job-id", IntVal(jobID))
	}
	_, err := c.Do(ctx, m)
	return err
}
