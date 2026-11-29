// Package pairing 实现客户端临时配对码（管理员生成，手机扫码/输入后换取客户端 Token）。
// 配对码短时效、一次性使用，存于内存（重启失效，符合临时凭证语义）。
package pairing

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sync"
	"time"
)

// Scope 配对授权范围。
type Scope struct {
	Printers []string `json:"printers"`  // 打印机 ID 列表；["*"] 表示全部
	Raw      bool     `json:"raw"`       // 是否授予 RAW 权限
	TTLHours int      `json:"ttl_hours"` // 客户端凭证有效期
}

// Code 是一个配对码。
type Code struct {
	Code      string    `json:"code"`
	Scope     Scope     `json:"scope"`
	ExpiresAt time.Time `json:"expires_at"`
	Used      bool      `json:"used"`
}

// Manager 配对码管理。
type Manager struct {
	mu    sync.Mutex
	codes map[string]*Code
}

func NewManager() *Manager { return &Manager{codes: map[string]*Code{}} }

// Generate 生成 6 位数字配对码（10 分钟有效）。
func (m *Manager) Generate(scope Scope) (*Code, error) {
	if scope.TTLHours <= 0 {
		scope.TTLHours = 24 * 7 // 默认 7 天
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gc()
	for i := 0; i < 10; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return nil, err
		}
		code := fmt.Sprintf("%06d", n.Int64())
		if _, exists := m.codes[code]; exists {
			continue
		}
		c := &Code{Code: code, Scope: scope, ExpiresAt: time.Now().Add(10 * time.Minute)}
		m.codes[code] = c
		return c, nil
	}
	return nil, fmt.Errorf("pairing: 生成配对码失败")
}

// Consume 校验并消费配对码（一次性）。
func (m *Manager) Consume(code string) (*Scope, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[code]
	if !ok {
		return nil, fmt.Errorf("pairing: 配对码无效")
	}
	if c.Used {
		return nil, fmt.Errorf("pairing: 配对码已使用")
	}
	if time.Now().After(c.ExpiresAt) {
		delete(m.codes, code)
		return nil, fmt.Errorf("pairing: 配对码已过期")
	}
	c.Used = true
	scope := c.Scope
	return &scope, nil
}

// gc 清理过期码（调用方持锁）。
func (m *Manager) gc() {
	now := time.Now()
	for k, c := range m.codes {
		if now.After(c.ExpiresAt) {
			delete(m.codes, k)
		}
	}
}
