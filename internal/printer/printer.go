// Package printer 定义统一打印抽象：PrinterDriver 接口、打印机模型与驱动注册表。
// 所有平台驱动（winspool/cups/raw/ipp/mock）实现同一接口，上层任务调度与 API 不感知平台差异。
package printer

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// JobState 是驱动层任务状态（与 job 包的状态机映射）。
type JobState string

const (
	StatePending    JobState = "pending"    // 排队中
	StateProcessing JobState = "processing" // 打印中
	StateCompleted  JobState = "completed"  // 确认完成
	StateCanceled   JobState = "canceled"   // 已取消
	StateAborted    JobState = "aborted"    // 异常终止
	StateUnknown    JobState = "unknown"    // 无法判定（如 RAW TCP 无反馈通道）
)

// Capabilities 描述打印机能力。禁止伪造：未知字段留空，由上层如实展示。
type Capabilities struct {
	Formats     []string `json:"formats"`      // 支持的 MIME 类型
	Media       []string `json:"media"`        // 纸张（a4/letter/...）
	Sides       []string `json:"sides"`        // 单双面（one-sided/two-sided-long-edge/...）
	Color       bool     `json:"color"`        // 是否彩色
	Resolutions []string `json:"resolutions"`  // 分辨率（如 600dpi）
	CopiesMax   int      `json:"copies_max"`   // 最大份数（0=未知）
	MakeModel   string   `json:"make_model"`   // 厂商型号
	State       string   `json:"state"`        // idle/processing/stopped
	StateReason []string `json:"state_reason"` // 状态原因（缺纸/卡纸等）
	Accepting   bool     `json:"accepting"`    // 是否接受任务
}

// Printer 是统一打印机资源（系统打印机或网络打印机）。
type Printer struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Driver       string        `json:"driver"` // winspool/cups/raw/ipp/mock
	URI          string        `json:"uri"`    // 网络打印机地址；系统打印机为设备 URI
	Config       PrinterConfig `json:"config"`
	Capabilities Capabilities  `json:"capabilities"`
	IsSystem     bool          `json:"is_system"`
	Enabled      bool          `json:"enabled"`
}

// PrinterConfig 是驱动相关配置。
type PrinterConfig struct {
	Host               string `json:"host,omitempty"`                 // raw/ipp 主机
	Port               int    `json:"port,omitempty"`                 // 端口（raw 默认 9100，ipp 默认 631）
	Queue              string `json:"queue,omitempty"`                // IPP 队列路径
	InsecureSkipVerify bool   `json:"insecure_skip_verify,omitempty"` // IPPS 自签名证书
	DeviceURI          string `json:"device_uri,omitempty"`           // 系统打印机设备 URI
}

// Options 是打印参数。
type Options struct {
	Copies     int    `json:"copies"`
	Media      string `json:"media,omitempty"`      // 纸张
	Sides      string `json:"sides,omitempty"`      // 单双面
	Color      *bool  `json:"color,omitempty"`      // 彩色/黑白（nil=驱动默认）
	Resolution string `json:"resolution,omitempty"` // DPI
	FitPage    bool   `json:"fit_page"`             // 图像/PDF 缩放适配页面
	Raw        bool   `json:"raw"`                  // 原始指令直通（需独立授权）
	Hold       bool   `json:"hold,omitempty"`       // 挂起任务（CUPS job-hold-until=indefinite，需手动释放）
}

// Document 是待打印文档（字节存于 filestore，驱动按需读取）。
type Document struct {
	Name string // 文档名
	MIME string // application/pdf、image/png、text/plain、application/octet-stream 等
	Path string // 文件存储路径
	Size int64
}

// SubmitResult 区分「已提交」与「已完成」——prod.md 可靠性要求。
type SubmitResult struct {
	DriverJobID string   // 驱动侧任务 ID（可能为空）
	State       JobState // 提交后的即时状态
	// Completed=true 仅当驱动能确认实际打印完成（如 mock）；
	// 系统打印队列通常只能确认「已提交」，最终结果需轮询 JobStatus。
	Completed bool
}

// DetectedPrinter 是驱动枚举到的系统打印机。
type DetectedPrinter struct {
	Name      string
	DeviceURI string
	Driver    string
	IsDefault bool
	MakeModel string
	// 枚举时一并采集的实时状态（空 State = 驱动无法提供，禁止伪造）。
	State       string   // idle/processing/stopped/offline/paused
	StateReason []string // 状态原因（缺纸/卡纸/离线报告等）
	Accepting   *bool    // 是否接受任务（nil = 未知）
}

// Driver 是统一打印驱动接口。
type Driver interface {
	// Name 驱动标识（winspool/cups/raw/ipp/mock）
	Name() string
	// Enumerate 枚举系统打印机（网络驱动返回空）。
	Enumerate(ctx context.Context) ([]DetectedPrinter, error)
	// Capabilities 检测打印机能力。
	Capabilities(ctx context.Context, p *Printer) (Capabilities, error)
	// Submit 提交打印任务。doc 为已校验的文档。
	Submit(ctx context.Context, p *Printer, doc *Document, opts Options) (SubmitResult, error)
	// JobStatus 查询驱动侧任务状态；无反馈通道时返回 StateUnknown。
	JobStatus(ctx context.Context, p *Printer, driverJobID string) (JobState, error)
	// Cancel 取消驱动侧任务。
	Cancel(ctx context.Context, p *Printer, driverJobID string) error
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Driver{}
)

// Register 注册驱动（各驱动包 init 调用）。
func Register(d Driver) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[d.Name()] = d
}

// Get 按名称获取驱动。
func Get(name string) (Driver, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	d, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("printer: 未知驱动 %q", name)
	}
	return d, nil
}

// Names 返回已注册驱动名（排序，稳定输出）。
func Names() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
