// Package api 实现 HTTP/HTTPS REST API 与 WebSocket 事件推送。
// 路由使用 Go 1.22+ 标准库方法+路径模式；全部接口在 api/openapi.yaml 描述。
package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/print-agent/print-agent/internal/api/apierr"
	"github.com/print-agent/print-agent/internal/audit"
	"github.com/print-agent/print-agent/internal/auth"
	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/discovery"
	"github.com/print-agent/print-agent/internal/event"
	"github.com/print-agent/print-agent/internal/filestore"
	"github.com/print-agent/print-agent/internal/job"
	"github.com/print-agent/print-agent/internal/pairing"
	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/security"
)

// Server 是 HTTP 服务。
type Server struct {
	Cfg      *config.Config
	CfgPath  string
	Auth     *auth.Store
	Printers *printer.Store
	Jobs     *job.Store
	Sched    *job.Scheduler
	Files    *filestore.Store
	Pairing  *pairing.Manager
	Bus      *event.Bus
	Audit    *audit.Logger
	Version  string

	hv          *security.HostValidator
	authLimiter *security.RateLimiter
	apiLimiter  *security.RateLimiter
	httpSrv     *http.Server
	mdns        *discovery.Advertiser
	log         *slog.Logger

	// OnSettingsChange 设置变更回调（app 层重启服务）。
	OnSettingsChange func()

	mu sync.Mutex
}

// NewServer 构造服务与路由。
func NewServer(cfg *config.Config, cfgPath string, a *auth.Store, ps *printer.Store, js *job.Store,
	sched *job.Scheduler, fs *filestore.Store, pm *pairing.Manager, bus *event.Bus, aud *audit.Logger, version string) *Server {
	s := &Server{
		Cfg: cfg, CfgPath: cfgPath, Auth: a, Printers: ps, Jobs: js, Sched: sched,
		Files: fs, Pairing: pm, Bus: bus, Audit: aud, Version: version,
		hv:          security.NewHostValidator(cfg.Port, cfg.CORSAllowOrigins),
		authLimiter: security.NewRateLimiter(0.2, 10), // 认证端点：10 次突发，12 秒 1 次
		apiLimiter:  security.NewRateLimiter(50, 300), // 普通 API：300 突发，50/s
		log:         slog.Default().With("module", "api"),
	}
	mux := http.NewServeMux()

	// 公开端点（无需认证）
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/setup/status", s.handleSetupStatus)
	mux.HandleFunc("POST /api/v1/setup/init", s.authLimited(s.handleSetupInit))
	mux.HandleFunc("POST /api/v1/auth/login", s.authLimited(s.handleLogin))
	mux.HandleFunc("POST /api/v1/auth/pair", s.authLimited(s.handlePair))

	// 打印机
	mux.HandleFunc("GET /api/v1/printers", s.requireAuth(s.handleListPrinters, ""))
	mux.HandleFunc("POST /api/v1/printers", s.requireAuth(s.handleCreatePrinter, auth.RoleAdmin))
	mux.HandleFunc("POST /api/v1/printers/rescan", s.requireAuth(s.handleRescan, auth.RoleAdmin))
	mux.HandleFunc("GET /api/v1/printers/{id}", s.requireAuth(s.handleGetPrinter, ""))
	mux.HandleFunc("PATCH /api/v1/printers/{id}", s.requireAuth(s.handlePatchPrinter, auth.RoleAdmin))
	mux.HandleFunc("DELETE /api/v1/printers/{id}", s.requireAuth(s.handleDeletePrinter, auth.RoleAdmin))
	mux.HandleFunc("GET /api/v1/printers/{id}/capabilities", s.requireAuth(s.handleCapabilities, ""))
	mux.HandleFunc("POST /api/v1/printers/{id}/test-page", s.requireAuth(s.handleTestPage, ""))
	mux.HandleFunc("GET /api/v1/printers/{id}/acl", s.requireAuth(s.handleListACL, auth.RoleAdmin))
	mux.HandleFunc("PUT /api/v1/printers/{id}/acl/{client_id}", s.requireAuth(s.handleSetACL, auth.RoleAdmin))

	// 任务
	mux.HandleFunc("POST /api/v1/jobs", s.requireAuth(s.handleCreateJob, ""))
	mux.HandleFunc("GET /api/v1/jobs", s.requireAuth(s.handleListJobs, ""))
	mux.HandleFunc("GET /api/v1/jobs/{id}", s.requireAuth(s.handleGetJob, ""))
	mux.HandleFunc("POST /api/v1/jobs/{id}/cancel", s.requireAuth(s.handleCancelJob, ""))

	// 客户端与 Token 管理
	mux.HandleFunc("GET /api/v1/clients", s.requireAuth(s.handleListClients, auth.RoleAdmin))
	mux.HandleFunc("POST /api/v1/clients/pairing-code", s.requireAuth(s.handlePairingCode, auth.RoleAdmin))
	mux.HandleFunc("DELETE /api/v1/clients/{id}", s.requireAuth(s.handleRevokeClient, auth.RoleAdmin))
	mux.HandleFunc("GET /api/v1/tokens", s.requireAuth(s.handleListTokens, auth.RoleAdmin))
	mux.HandleFunc("POST /api/v1/tokens", s.requireAuth(s.handleCreateToken, auth.RoleAdmin))
	mux.HandleFunc("DELETE /api/v1/tokens/{id}", s.requireAuth(s.handleRevokeToken, auth.RoleAdmin))

	// 设置与运维
	mux.HandleFunc("GET /api/v1/settings", s.requireAuth(s.handleGetSettings, auth.RoleAdmin))
	mux.HandleFunc("PATCH /api/v1/settings", s.requireAuth(s.handlePatchSettings, auth.RoleAdmin))
	mux.HandleFunc("GET /api/v1/audit", s.requireAuth(s.handleAudit, auth.RoleAdmin))
	mux.HandleFunc("GET /api/v1/discovery/printers", s.requireAuth(s.handleDiscovery, auth.RoleAdmin))
	mux.HandleFunc("GET /api/v1/connect/info", s.requireAuth(s.handleConnectInfo, ""))
	mux.HandleFunc("GET /api/v1/connect/qr", s.requireAuth(s.handleConnectQR, ""))

	// WebSocket 事件
	mux.HandleFunc("GET /api/v1/events", s.handleEvents)

	// 内嵌 Web UI（SPA）
	mux.Handle("GET /", webUIHandler())

	// 中间件链：Host 校验 → CORS → 限流 → 路由
	var handler http.Handler = mux
	handler = s.apiLimiter.Middleware(handler)
	handler = security.CORS(cfg.CORSAllowOrigins)(handler)
	handler = s.hv.Middleware(handler)

	s.httpSrv = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute, // 大文件上传
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	return s
}

// Start 启动监听（HTTP 或 HTTPS）与 mDNS 广播。阻塞直到服务退出。
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.Cfg.ListenAddr())
	if err != nil {
		return fmt.Errorf("api: 监听 %s 失败: %w", s.Cfg.ListenAddr(), err)
	}
	scheme := "http"
	if s.Cfg.TLSEnabled {
		certPath, keyPath := s.Cfg.TLSCertFile, s.Cfg.TLSKeyFile
		if certPath == "" || keyPath == "" {
			certPath, keyPath, err = security.EnsureSelfSignedCert(s.Cfg.CertsDir())
			if err != nil {
				ln.Close()
				return err
			}
		}
		tlsCfg, err := security.TLSConfig(certPath, keyPath)
		if err != nil {
			ln.Close()
			return err
		}
		ln = tls.NewListener(ln, tlsCfg)
		scheme = "https"
	}
	s.log.Info("HTTP 服务就绪", "addr", s.Cfg.ListenAddr(), "scheme", scheme, "mode", s.Cfg.Mode)

	// LAN 模式广播 mDNS
	if s.Cfg.Mode == config.ModeLAN && s.Cfg.MDNSEnabled {
		if adv, err := discovery.Advertise("Print Agent", s.Cfg.Port, s.Cfg.Mode, s.Version); err == nil {
			s.mu.Lock()
			s.mdns = adv
			s.mu.Unlock()
		} else {
			s.log.Warn("mDNS 广播失败（不影响服务）", "err", err)
		}
	}
	if s.Cfg.Mode == config.ModeLAN && !s.Cfg.TLSEnabled {
		s.log.Warn("局域网模式使用明文 HTTP，凭证与文档内容可能被嗅探，建议启用 HTTPS")
	}

	err = s.httpSrv.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Shutdown 优雅停止。
func (s *Server) Shutdown(ctx context.Context) {
	s.mu.Lock()
	if s.mdns != nil {
		s.mdns.Shutdown()
		s.mdns = nil
	}
	s.mu.Unlock()
	s.httpSrv.Shutdown(ctx)
}

// principalKey 从请求上下文取认证主体。
type ctxKey int

const principalCtxKey ctxKey = 1

// requireAuth 认证与角色校验包装器。role 为空表示任意已认证主体。
func (s *Server) requireAuth(next func(http.ResponseWriter, *http.Request, *auth.Principal), role string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			apierr.Unauthorized("缺少 Bearer Token").Write(w)
			return
		}
		p, err := s.Auth.Authenticate(token)
		if err != nil {
			apierr.Unauthorized("凭证无效或已过期").Write(w)
			return
		}
		if role != "" && p.Role != role {
			apierr.Forbidden("需要 " + role + " 权限").Write(w)
			return
		}
		next(w, r, p)
	}
}

// authLimited 认证端点限流（防爆破）。
func (s *Server) authLimited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authLimiter.Allow(security.ClientIP(r)) {
			apierr.New(http.StatusTooManyRequests, apierr.CodeRateLimited, "尝试过于频繁，请稍后再试").Write(w)
			return
		}
		next(w, r)
	}
}

// bearerToken 提取 Authorization: Bearer 或 ?token=（WebSocket 用）。
func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return r.URL.Query().Get("token")
}

// decodeJSON 解析请求体（限制 1MB）。
func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(v)
}

// handleHealth 健康检查（公开）。
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	apierr.JSON(w, http.StatusOK, map[string]any{
		"status": "ok", "version": s.Version, "mode": s.Cfg.Mode,
		"tls": s.Cfg.TLSEnabled,
	})
}
