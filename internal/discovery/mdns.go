// Package discovery 实现 mDNS 局域网服务发现（离线局域网可用）。
// 服务类型：_print-agent._tcp.local.，手机/平板可通过 Bonjour 发现本服务。
package discovery

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/grandcat/zeroconf"
)

// ServiceType mDNS 服务类型。
const ServiceType = "_print-agent._tcp"

// Advertiser 广播本服务。
type Advertiser struct {
	server *zeroconf.Server
	log    *slog.Logger
}

// Advertise 注册 mDNS 服务（仅 LAN 模式调用）。
func Advertise(instance string, port int, mode string, version string) (*Advertiser, error) {
	txt := []string{
		"path=/",
		"mode=" + mode,
		"version=" + version,
		"product=PrintAgent",
	}
	srv, err := zeroconf.Register(instance, ServiceType, "local.", port, txt, nil)
	if err != nil {
		return nil, fmt.Errorf("discovery: mDNS 注册失败: %w", err)
	}
	slog.Info("mDNS 服务已广播", "instance", instance+".local", "port", port)
	return &Advertiser{server: srv, log: slog.Default()}, nil
}

// Shutdown 停止广播。
func (a *Advertiser) Shutdown() {
	if a.server != nil {
		a.server.Shutdown()
	}
}

// DiscoveredPrinter 是发现的网络打印机（_ipp._tcp / _printer._tcp）。
type DiscoveredPrinter struct {
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Type      string `json:"type"` // ipp/ipps/pdl-datastream
	Queue     string `json:"queue"`
	MakeModel string `json:"make_model,omitempty"`
}

// BrowsePrinters 扫描局域网打印机（IPP/IPPS/RAW 9100），timeout 内收集结果。
// 用于「打印机自动发现」功能。
func BrowsePrinters(timeout time.Duration) ([]DiscoveredPrinter, error) {
	var out []DiscoveredPrinter
	seen := map[string]bool{}
	for _, svc := range []struct {
		typ  string
		kind string
	}{
		{"_ipp._tcp", "ipp"},
		{"_ipps._tcp", "ipps"},
		{"_pdl-datastream._tcp", "raw"},
	} {
		resolver, err := zeroconf.NewResolver(nil)
		if err != nil {
			return nil, err
		}
		entries := make(chan *zeroconf.ServiceEntry, 32)
		done := make(chan struct{})
		go func() {
			for e := range entries {
				key := e.Instance + svc.kind
				if seen[key] {
					continue
				}
				seen[key] = true
				host := ""
				if len(e.AddrIPv4) > 0 {
					host = e.AddrIPv4[0].String()
				} else if len(e.AddrIPv6) > 0 {
					host = e.AddrIPv6[0].String()
				}
				if host == "" {
					continue
				}
				dp := DiscoveredPrinter{
					Name: e.Instance, Host: host, Port: e.Port, Type: svc.kind,
				}
				for _, txt := range e.Text {
					if len(txt) > 3 && txt[:3] == "rp=" {
						dp.Queue = txt[3:]
					}
					if len(txt) > 5 && txt[:5] == "ty=" {
						dp.MakeModel = txt[5:]
					}
				}
				if dp.Queue == "" && svc.kind != "raw" {
					dp.Queue = "ipp/print"
				}
				out = append(out, dp)
			}
			close(done)
		}()
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		if err := resolver.Browse(ctx, svc.typ, "local.", entries); err != nil {
			cancel()
			return nil, err
		}
		<-done // Browse 在 ctx 结束时关闭 entries
		cancel()
	}
	return out, nil
}
