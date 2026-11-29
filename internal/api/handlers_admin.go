package api

import (
	"net"
	"net/http"
	"regexp"
	"strconv"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/print-agent/print-agent/internal/api/apierr"
	"github.com/print-agent/print-agent/internal/auth"
	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/discovery"
	"github.com/print-agent/print-agent/internal/security"
)

// handleGetSettings 当前设置。
func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	apierr.JSON(w, http.StatusOK, s.Cfg)
}

// handlePatchSettings 修改设置（运行模式/TLS/mDNS 等）。
// 监听相关变更需要重启服务，由 app 层回调执行。
func (s *Server) handlePatchSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Mode        *string  `json:"mode"`
		Host        *string  `json:"host"`
		Port        *int     `json:"port"`
		TLSEnabled  *bool    `json:"tls_enabled"`
		MDNSEnabled *bool    `json:"mdns_enabled"`
		CORSOrigins []string `json:"cors_allow_origins"`
		LogLevel    *string  `json:"log_level"`
		AutoStart   *bool    `json:"auto_start"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	next := *s.Cfg
	if req.Mode != nil {
		// v1.1：切换模式时自动设置默认监听 IP（local→127.0.0.1，lan→0.0.0.0）；
		// 同请求显式指定 host 时以显式值为准（高级用法）
		if *req.Mode != s.Cfg.Mode && req.Host == nil {
			if *req.Mode == config.ModeLAN {
				next.Host = "0.0.0.0"
			} else {
				next.Host = "127.0.0.1"
			}
		}
		next.Mode = *req.Mode
	}
	if req.Host != nil {
		next.Host = *req.Host
	}
	if req.Port != nil {
		next.Port = *req.Port
	}
	if req.TLSEnabled != nil {
		next.TLSEnabled = *req.TLSEnabled
	}
	if req.MDNSEnabled != nil {
		next.MDNSEnabled = *req.MDNSEnabled
	}
	if req.CORSOrigins != nil {
		next.CORSAllowOrigins = req.CORSOrigins
	}
	if req.LogLevel != nil {
		next.LogLevel = *req.LogLevel
	}
	if req.AutoStart != nil {
		next.AutoStart = *req.AutoStart
	}
	if err := next.Validate(); err != nil {
		apierr.BadRequest(err.Error()).Write(w)
		return
	}
	if err := next.Save(s.CfgPath); err != nil {
		apierr.Internal("配置保存失败: " + err.Error()).Write(w)
		return
	}
	s.Audit.Append(p.Name, "settings.update", "", "mode="+next.Mode, security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, map[string]any{"saved": true, "restart_required": true})
	if s.OnSettingsChange != nil {
		go s.OnSettingsChange()
	}
}

// handleAudit 审计日志。
func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	limit := 200
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil {
			limit = n
		}
	}
	entries, err := s.Audit.List(limit)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	apierr.JSON(w, http.StatusOK, entries)
}

// handleDiscovery 局域网打印机自动发现（mDNS 浏览）。
func (s *Server) handleDiscovery(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	found, err := discovery.BrowsePrinters(4 * time.Second)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	apierr.JSON(w, http.StatusOK, found)
}

// handleConnectInfo 连接信息（手机扫码页用）。
func (s *Server) handleConnectInfo(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	scheme := "http"
	if s.Cfg.TLSEnabled {
		scheme = "https"
	}
	urls := []string{scheme + "://127.0.0.1:" + strconv.Itoa(s.Cfg.Port)}
	if s.Cfg.Mode == config.ModeLAN {
		if addrs, err := net.InterfaceAddrs(); err == nil {
			for _, a := range addrs {
				if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
					urls = append(urls, scheme+"://"+ipnet.IP.String()+":"+strconv.Itoa(s.Cfg.Port))
				}
			}
		}
		urls = append(urls, scheme+"://print-agent.local:"+strconv.Itoa(s.Cfg.Port))
	}
	resp := map[string]any{
		"mode": s.Cfg.Mode, "urls": urls, "tls": s.Cfg.TLSEnabled,
		"mdns_name": "print-agent.local",
	}
	// prod.md：LAN 明文 HTTP 必须明确提示安全风险
	if s.Cfg.Mode == config.ModeLAN && !s.Cfg.TLSEnabled {
		resp["security_warning"] = "局域网模式正在使用明文 HTTP，打印内容与凭证可能被同网段设备嗅探。建议在设置中启用 HTTPS。"
	}
	apierr.JSON(w, http.StatusOK, resp)
}

// handleConnectQR 手机连接二维码（PNG）。内容为服务地址。
func (s *Server) handleConnectQR(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	scheme := "http"
	if s.Cfg.TLSEnabled {
		scheme = "https"
	}
	url := scheme + "://127.0.0.1:" + strconv.Itoa(s.Cfg.Port)
	if s.Cfg.Mode == config.ModeLAN {
		if addrs, err := net.InterfaceAddrs(); err == nil {
			for _, a := range addrs {
				if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
					url = scheme + "://" + ipnet.IP.String() + ":" + strconv.Itoa(s.Cfg.Port)
					break
				}
			}
		}
	}
	// 可选 url 参数：仅允许本服务已公布的地址变体（防钓鱼二维码）
	if u := r.URL.Query().Get("url"); u != "" {
		allowed := false
		scheme := "http"
		if s.Cfg.TLSEnabled {
			scheme = "https"
		}
		if addrs, err := net.InterfaceAddrs(); err == nil {
			for _, a := range addrs {
				if ipnet, ok := a.(*net.IPNet); ok {
					if u == scheme+"://"+ipnet.IP.String()+":"+strconv.Itoa(s.Cfg.Port) {
						allowed = true
					}
				}
			}
		}
		if u == scheme+"://print-agent.local:"+strconv.Itoa(s.Cfg.Port) || u == scheme+"://127.0.0.1:"+strconv.Itoa(s.Cfg.Port) {
			allowed = true
		}
		if !allowed {
			apierr.BadRequest("url 必须是本服务地址").Write(w)
			return
		}
		url = u
	}
	// v1.1：pair 参数将一次性配对码嵌入二维码 URL，手机扫码后免输入自动配对
	if pair := r.URL.Query().Get("pair"); pair != "" {
		if !regexp.MustCompile(`^\d{6}$`).MatchString(pair) {
			apierr.BadRequest("pair 必须为 6 位数字配对码").Write(w)
			return
		}
		url += "/#/connect?pair=" + pair
	}
	png, err := qrcode.Encode(url, qrcode.Medium, 320)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}
