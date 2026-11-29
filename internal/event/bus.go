// Package event 提供进程内事件总线：任务/打印机状态变更通知。
// WebSocket/SSE 推送（Phase 4）订阅此总线。
package event

import (
	"sync"
	"time"
)

// Type 事件类型。
type Type string

const (
	JobStatusChanged Type = "job.status"
	PrinterChanged   Type = "printer.changed"
	ServiceChanged   Type = "service.changed"
)

// Event 是一条事件。
type Event struct {
	Type      Type      `json:"type"`
	JobID     string    `json:"job_id,omitempty"`
	PrinterID string    `json:"printer_id,omitempty"`
	Status    string    `json:"status,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	Time      time.Time `json:"time"`
}

// Bus 是发布/订阅总线（非持久化，断线客户端重连后应主动拉取状态）。
type Bus struct {
	mu   sync.RWMutex
	subs map[chan Event]struct{}
}

func NewBus() *Bus { return &Bus{subs: map[chan Event]struct{}{}} }

// Subscribe 订阅事件。返回的通道带缓冲；消费过慢时丢弃旧事件（不阻塞发布方）。
func (b *Bus) Subscribe() chan Event {
	ch := make(chan Event, 64)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

// Unsubscribe 取消订阅并关闭通道。
func (b *Bus) Unsubscribe(ch chan Event) {
	b.mu.Lock()
	if _, ok := b.subs[ch]; ok {
		delete(b.subs, ch)
		close(ch)
	}
	b.mu.Unlock()
}

// Publish 发布事件（非阻塞）。
func (b *Bus) Publish(e Event) {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.subs {
		select {
		case ch <- e:
		default: // 慢消费者丢弃，避免阻塞调度器
		}
	}
}
