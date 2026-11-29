package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/print-agent/print-agent/internal/api/apierr"
	"github.com/print-agent/print-agent/internal/auth"
	"github.com/print-agent/print-agent/internal/document"
	"github.com/print-agent/print-agent/internal/job"
	"github.com/print-agent/print-agent/internal/security"
)

// handleCreateJob 创建打印任务（multipart/form-data）。
//
// 字段：
//   - file: 文档文件（必填）
//   - printer_id: 目标打印机（必填）
//   - options: JSON 打印参数（copies/media/sides/color/resolution/fit_page/raw/hold）
//   - idempotency_key: 幂等键（可选，也可用 Idempotency-Key 头）
//
// 安全：RAW 需独立授权；MIME 签名检测；大小限制；禁止不支持格式直送。
func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	maxBytes := int64(s.Cfg.MaxUploadMB) << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		apierr.New(http.StatusRequestEntityTooLarge, apierr.CodePayloadTooLarge, "上传超过大小限制或格式错误").Write(w)
		return
	}
	defer r.MultipartForm.RemoveAll()

	printerID := r.FormValue("printer_id")
	if printerID == "" {
		apierr.BadRequest("printer_id 必填").Write(w)
		return
	}
	pr, err := s.Printers.ByID(printerID)
	if err != nil || pr == nil {
		apierr.NotFound("打印机不存在").Write(w)
		return
	}
	if !pr.Enabled {
		apierr.Conflict("打印机已禁用").Write(w)
		return
	}

	var opts job.Options
	if raw := r.FormValue("options"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &opts); err != nil {
			apierr.BadRequest("options 不是合法 JSON").Write(w)
			return
		}
	}
	copies := 1
	if c := r.FormValue("copies"); c != "" {
		if n, err := strconv.Atoi(c); err == nil && n > 0 {
			copies = n
		}
	}
	if copies > 999 {
		apierr.BadRequest("copies 超过上限 999").Write(w)
		return
	}

	// 权限检查：客户端按 ACL；RAW 独立授权
	if p.IsClient {
		if !s.clientCanPrint(p, printerID) {
			apierr.Forbidden("无该打印机打印权限").Write(w)
			return
		}
		if opts.Raw && !s.clientCanRaw(p, printerID) {
			apierr.Forbidden("RAW 打印需要独立授权").Write(w)
			return
		}
	} else if opts.Raw && p.Role != auth.RoleAdmin && !p.RawAllowed {
		apierr.Forbidden("该 Token 未授予 RAW 打印权限").Write(w)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		apierr.BadRequest("file 字段必填").Write(w)
		return
	}
	defer file.Close()

	// MIME 检测：读取头部签名
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		apierr.WriteAny(w, err)
		return
	}
	mime := document.Detect(header.Filename, head)
	if mime == "" {
		apierr.New(http.StatusUnsupportedMediaType, apierr.CodeUnsupportedMedia, "无法识别的文档格式").Write(w)
		return
	}
	if err := document.ValidateForPrint(mime, opts.Raw); err != nil {
		apierr.New(http.StatusUnsupportedMediaType, apierr.CodeUnsupportedMedia, err.Error()).Write(w)
		return
	}

	f, err := s.Files.Save(file, header.Filename, mime, maxBytes)
	if err != nil {
		apierr.BadRequest(err.Error()).Write(w)
		return
	}

	idem := r.FormValue("idempotency_key")
	if idem == "" {
		idem = r.Header.Get("Idempotency-Key")
	}
	j := &job.Job{
		ID: newID(), PrinterID: printerID, IdempotencyKey: idem,
		Status: job.StatusQueued, DocumentName: header.Filename, DocumentFormat: mime,
		FileID: f.ID, Options: opts, Copies: copies,
	}
	created, err := s.Sched.Submit(j)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "job.create", created.ID, printerID+" "+mime, security.ClientIP(r))
	apierr.JSON(w, http.StatusAccepted, created)
}

// handleListJobs 任务列表。
func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil {
			limit = n
		}
	}
	list, err := s.Jobs.List(r.URL.Query().Get("status"), r.URL.Query().Get("printer_id"), limit)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	apierr.JSON(w, http.StatusOK, list)
}

// handleGetJob 任务详情。
func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	j, err := s.Jobs.ByID(r.PathValue("id"))
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	if j == nil {
		apierr.NotFound("任务不存在").Write(w)
		return
	}
	apierr.JSON(w, http.StatusOK, j)
}

// handleCancelJob 取消任务。
func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	j, err := s.Sched.Cancel(id)
	if err != nil {
		apierr.Conflict(err.Error()).Write(w)
		return
	}
	s.Audit.Append(p.Name, "job.cancel", id, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, j)
}
