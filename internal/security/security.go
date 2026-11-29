// Package security 实现网络安全防护：Host 校验（DNS Rebinding）、CORS 白名单、
// WebSocket Origin 校验、请求频率限制、自签名 TLS 证书。
package security

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// hostName 返回本机主机名。
func hostName() (string, error) { return os.Hostname() }

// HostValidator 校验请求 Host 头，防御 DNS Rebinding 攻击。
// 允许：回环地址、本机主机名、本机网卡 IP、mDNS 名称、配置白名单。
type HostValidator struct {
	allowed map[string]bool
}

// NewHostValidator 构造校验器。extra 为额外允许的主机名（如反向代理域名）。
func NewHostValidator(port int, extra []string) *HostValidator {
	allowed := map[string]bool{}
	add := func(host string) {
		host = strings.ToLower(host)
		allowed[host] = true
		allowed[net.JoinHostPort(host, itoa(port))] = true
	}
	add("localhost")
	add("127.0.0.1")
	add("::1")
	add("[::1]")
	add("print-agent.local")
	if hn, err := hostName(); err == nil && hn != "" {
		add(hn)
		add(hn + ".local")
	}
	// 本机全部网卡 IP（LAN 模式手机通过 IP 访问）
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok {
				add(ipnet.IP.String())
			}
		}
	}
	for _, e := range extra {
		add(e)
	}
	return &HostValidator{allowed: allowed}
}

// Valid 判断 Host 头是否合法（空 Host 按 HTTP/1.0 兼容放行回环场景）。
func (v *HostValidator) Valid(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	// 去掉端口后比较主机名部分
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	return v.allowed[host] || v.allowed[h]
}

// Middleware Host 校验中间件。
func (v *HostValidator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !v.Valid(r.Host) {
			http.Error(w, `{"error":{"code":"host_invalid","message":"Host 头不在允许列表（DNS Rebinding 防护）"}}`, http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CORS 白名单中间件。空名单 = 仅同源。
// 同源请求（Origin 主机与请求 Host 一致）始终放行——浏览器对同源 POST 也携带 Origin。
// 白名单外的跨站写请求拒绝（CSRF 纵深防御）。
func CORS(allowOrigins []string) func(http.Handler) http.Handler {
	set := map[string]bool{}
	for _, o := range allowOrigins {
		set[strings.ToLower(o)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				originHost := strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://")
				sameOrigin := strings.EqualFold(originHost, r.Host)
				if sameOrigin {
					// 同源无需 CORS 头，直接放行
				} else if set[strings.ToLower(origin)] {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Requested-With, Idempotency-Key")
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					w.Header().Set("Access-Control-Max-Age", "600")
				} else if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
					// 非白名单跨站写请求直接拒绝
					http.Error(w, `{"error":{"code":"forbidden","message":"Origin 不在 CORS 白名单"}}`, http.StatusForbidden)
					return
				}
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// OriginAllowed 校验 WebSocket Origin（与 Host 同源策略一致）。
func OriginAllowed(r *http.Request, hv *HostValidator) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // 非浏览器客户端
	}
	// 提取 origin 的 host 部分
	u := strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://")
	return hv.Valid(u)
}

// RateLimiter 每 IP 令牌桶限流。
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64 // 每秒补充令牌数
	burst   float64 // 桶容量
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewRateLimiter 构造限流器（rate 次/秒，burst 突发容量）。
func NewRateLimiter(rate, burst float64) *RateLimiter {
	return &RateLimiter{buckets: map[string]*bucket{}, rate: rate, burst: burst}
}

// Allow 判断请求是否放行。
func (rl *RateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[key]
	if !ok {
		b = &bucket{tokens: rl.burst, last: now}
		rl.buckets[key] = b
	}
	b.tokens += now.Sub(b.last).Seconds() * rl.rate
	if b.tokens > rl.burst {
		b.tokens = rl.burst
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	// 防止内存无限增长：桶数量超限时清理最旧
	if len(rl.buckets) > 10000 {
		for k, v := range rl.buckets {
			if now.Sub(v.last) > 10*time.Minute {
				delete(rl.buckets, k)
			}
		}
	}
	return true
}

// Middleware 限流中间件（按客户端 IP）。
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ClientIP(r)
		if !rl.Allow(ip) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, `{"error":{"code":"rate_limited","message":"请求过于频繁"}}`, http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ClientIP 提取客户端 IP（仅信任 RemoteAddr，不信任可伪造的 X-Forwarded-For）。
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
