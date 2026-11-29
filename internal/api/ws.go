package api

import (
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"github.com/print-agent/print-agent/internal/api/apierr"
	"github.com/print-agent/print-agent/internal/security"
)

// handleEvents WebSocket 事件推送（任务/打印机状态变更）。
// 认证：Authorization 头或 ?token=；Origin 校验与 Host 策略一致。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		apierr.Unauthorized("缺少凭证").Write(w)
		return
	}
	p, err := s.Auth.Authenticate(token)
	if err != nil {
		apierr.Unauthorized("凭证无效").Write(w)
		return
	}
	if !security.OriginAllowed(r, s.hv) {
		apierr.Forbidden("Origin 校验失败").Write(w)
		return
	}
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 4096,
		CheckOrigin:     func(r *http.Request) bool { return security.OriginAllowed(r, s.hv) },
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	sub := s.Bus.Subscribe()
	defer s.Bus.Unsubscribe(sub)

	// 读协程：处理关闭帧与 pong
	conn.SetReadLimit(512)
	conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})
	closeCh := make(chan struct{})
	go func() {
		defer close(closeCh)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	// 连接确认
	conn.WriteJSON(map[string]any{"type": "connected", "principal": p.Name})
	for {
		select {
		case <-closeCh:
			return
		case <-ping.C:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case ev, ok := <-sub:
			if !ok {
				return
			}
			// 客户端仅接收其权限内的事件（任务事件按打印机 ACL 过滤）
			if p.IsClient && ev.PrinterID != "" && !s.clientCanPrint(p, ev.PrinterID) {
				continue
			}
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteJSON(ev); err != nil {
				return
			}
		}
	}
}
