package api

import (
	"bytes"
	"net/http"
	"strings"

	"github.com/print-agent/print-agent/internal/api/apierr"
	"github.com/print-agent/print-agent/internal/auth"
	"github.com/print-agent/print-agent/internal/document"
	"github.com/print-agent/print-agent/internal/job"
	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/security"
)

// handleListPrinters 打印机列表（客户端仅返回有权限的）。
func (s *Server) handleListPrinters(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	list, err := s.Printers.List()
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	if p.IsClient {
		var filtered []*printer.Printer
		for _, pr := range list {
			acl, _ := s.Printers.GetACL(pr.ID, p.ID)
			if acl != nil && acl.CanPrint {
				filtered = append(filtered, pr)
			}
		}
		list = filtered
	}
	apierr.JSON(w, http.StatusOK, list)
}

// handleCreatePrinter 添加网络打印机（raw/ipp）。
func (s *Server) handleCreatePrinter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Name   string                `json:"name"`
		Driver string                `json:"driver"`
		URI    string                `json:"uri"`
		Config printer.PrinterConfig `json:"config"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	if req.Name == "" || len(req.Name) > 128 {
		apierr.BadRequest("name 必填且不超过 128 字符").Write(w)
		return
	}
	switch req.Driver {
	case "raw":
		if req.Config.Host == "" {
			apierr.BadRequest("raw 打印机必须配置 host").Write(w)
			return
		}
		if err := validateHost(req.Config.Host); err != nil {
			apierr.BadRequest(err.Error()).Write(w)
			return
		}
	case "ipp":
		if req.URI == "" && req.Config.Host == "" {
			apierr.BadRequest("ipp 打印机必须配置 uri 或 host").Write(w)
			return
		}
		if req.URI != "" && !strings.HasPrefix(req.URI, "ipp://") && !strings.HasPrefix(req.URI, "ipps://") {
			apierr.BadRequest("uri 仅支持 ipp:// 或 ipps://（SSRF 防护）").Write(w)
			return
		}
		if req.Config.Host != "" {
			if err := validateHost(req.Config.Host); err != nil {
				apierr.BadRequest(err.Error()).Write(w)
				return
			}
		}
	case "mock":
		// 测试打印机允许创建
	default:
		apierr.BadRequest("driver 仅支持 raw/ipp/mock（系统打印机通过 rescan 同步）").Write(w)
		return
	}
	pr := &printer.Printer{
		ID: newID(), Name: req.Name, Driver: req.Driver, URI: req.URI,
		Config: req.Config, Enabled: true,
	}
	if err := s.Printers.Upsert(pr); err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "printer.create", pr.ID, req.Driver, security.ClientIP(r))
	apierr.JSON(w, http.StatusCreated, pr)
}

// validateHost 校验打印机主机（禁止 URL scheme 与路径注入）。
func validateHost(host string) error {
	if host == "" || len(host) > 253 {
		return errBadRequest("host 长度非法")
	}
	for _, c := range host {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == ':') {
			return errBadRequest("host 含非法字符")
		}
	}
	return nil
}

type badRequestErr string

func (e badRequestErr) Error() string { return string(e) }
func errBadRequest(msg string) error  { return badRequestErr(msg) }

// handleRescan 重新枚举系统打印机并同步入库。
func (s *Server) handleRescan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	total := 0
	for _, name := range printer.Names() {
		d, err := printer.Get(name)
		if err != nil {
			continue
		}
		detected, err := d.Enumerate(r.Context())
		if err != nil {
			s.log.Warn("枚举失败", "driver", name, "err", err)
			continue
		}
		added, err := s.Printers.SyncSystemPrinters(detected, name)
		if err != nil {
			apierr.WriteAny(w, err)
			return
		}
		total += added
	}
	s.Audit.Append(p.Name, "printer.rescan", "", "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, map[string]any{"added": total})
}

// handleGetPrinter 打印机详情。
func (s *Server) handleGetPrinter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	pr, err := s.Printers.ByID(r.PathValue("id"))
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	if pr == nil {
		apierr.NotFound("打印机不存在").Write(w)
		return
	}
	if p.IsClient && !s.clientCanPrint(p, pr.ID) {
		apierr.Forbidden("无该打印机访问权限").Write(w)
		return
	}
	apierr.JSON(w, http.StatusOK, pr)
}

// handlePatchPrinter 更新打印机（启用/禁用/改名）。
func (s *Server) handlePatchPrinter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	pr, err := s.Printers.ByID(r.PathValue("id"))
	if err != nil || pr == nil {
		apierr.NotFound("打印机不存在").Write(w)
		return
	}
	var req struct {
		Name    *string `json:"name"`
		Enabled *bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	if req.Name != nil && *req.Name != "" {
		pr.Name = *req.Name
	}
	if req.Enabled != nil {
		pr.Enabled = *req.Enabled
	}
	if err := s.Printers.Upsert(pr); err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "printer.update", pr.ID, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, pr)
}

// handleDeletePrinter 删除网络打印机。
func (s *Server) handleDeletePrinter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	pr, _ := s.Printers.ByID(id)
	if pr == nil {
		apierr.NotFound("打印机不存在").Write(w)
		return
	}
	if pr.IsSystem {
		apierr.BadRequest("系统打印机不可删除，请禁用").Write(w)
		return
	}
	if err := s.Printers.Delete(id); err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "printer.delete", id, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// handleCapabilities 实时能力查询。
func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	pr, err := s.Printers.ByID(r.PathValue("id"))
	if err != nil || pr == nil {
		apierr.NotFound("打印机不存在").Write(w)
		return
	}
	d, err := printer.Get(pr.Driver)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	caps, err := d.Capabilities(r.Context(), pr)
	if err != nil {
		apierr.New(http.StatusBadGateway, apierr.CodePrinterOffline, "能力查询失败: "+err.Error()).Write(w)
		return
	}
	// 缓存能力到数据库
	pr.Capabilities = caps
	s.Printers.Upsert(pr)
	apierr.JSON(w, http.StatusOK, caps)
}

// handleTestPage 打印测试页。
func (s *Server) handleTestPage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	pr, err := s.Printers.ByID(r.PathValue("id"))
	if err != nil || pr == nil {
		apierr.NotFound("打印机不存在").Write(w)
		return
	}
	if p.IsClient && !s.clientCanPrint(p, pr.ID) {
		apierr.Forbidden("无该打印机访问权限").Write(w)
		return
	}
	pdfData, err := printer.TestPagePDF(pr)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	f, err := s.Files.Save(bytes.NewReader(pdfData), "test-page.pdf", document.MIMEPDF, int64(len(pdfData))+1)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	j := &job.Job{
		ID: newID(), PrinterID: pr.ID, Status: job.StatusQueued,
		DocumentName: "test-page.pdf", DocumentFormat: document.MIMEPDF,
		FileID: f.ID, Copies: 1,
	}
	created, err := s.Sched.Submit(j)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "printer.test_page", pr.ID, created.ID, security.ClientIP(r))
	apierr.JSON(w, http.StatusAccepted, created)
}

// handleListACL 打印机 ACL 列表。
func (s *Server) handleListACL(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	acl, err := s.Printers.ListACL(r.PathValue("id"))
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	apierr.JSON(w, http.StatusOK, acl)
}

// handleSetACL 设置客户端权限（RAW 独立授权）。
func (s *Server) handleSetACL(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		CanPrint bool `json:"can_print"`
		CanRaw   bool `json:"can_raw"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	acl := printer.ACL{
		PrinterID: r.PathValue("id"), ClientID: r.PathValue("client_id"),
		CanPrint: req.CanPrint, CanRaw: req.CanRaw,
	}
	if err := s.Printers.SetACL(acl); err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "printer.acl", acl.PrinterID+"/"+acl.ClientID, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, acl)
}

// clientCanPrint 检查客户端打印权限。
func (s *Server) clientCanPrint(p *auth.Principal, printerID string) bool {
	acl, err := s.Printers.GetACL(printerID, p.ID)
	return err == nil && acl != nil && acl.CanPrint
}

// clientCanRaw 检查客户端 RAW 权限（独立授权）。
func (s *Server) clientCanRaw(p *auth.Principal, printerID string) bool {
	acl, err := s.Printers.GetACL(printerID, p.ID)
	return err == nil && acl != nil && acl.CanRaw
}
