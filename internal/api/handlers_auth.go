package api

import (
	"net/http"
	"time"

	"github.com/print-agent/print-agent/internal/api/apierr"
	"github.com/print-agent/print-agent/internal/auth"
	"github.com/print-agent/print-agent/internal/filestore"
	"github.com/print-agent/print-agent/internal/pairing"
	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/security"
)

// handleSetupStatus 查询初始化状态（公开）。
func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	init, err := s.Auth.Initialized()
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	apierr.JSON(w, http.StatusOK, map[string]any{"initialized": init})
}

// handleSetupInit 首次启动管理员初始化（仅未初始化时可用）。
func (s *Server) handleSetupInit(w http.ResponseWriter, r *http.Request) {
	init, err := s.Auth.Initialized()
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	if init {
		apierr.Forbidden("服务已完成初始化").Write(w)
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	if err := s.Auth.InitAdmin(req.Username, req.Password); err != nil {
		apierr.BadRequest(err.Error()).Write(w)
		return
	}
	// 初始化成功直接颁发管理员会话 Token（7 天）
	token, err := s.Auth.CreateToken(newID(), "admin-session", auth.RoleAdmin, true, 7*24*time.Hour)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(req.Username, "admin.init", "admin", "首次初始化", security.ClientIP(r))
	apierr.JSON(w, http.StatusCreated, map[string]any{"token": token, "role": auth.RoleAdmin})
}

// handleLogin 管理员登录。
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	ok, err := s.Auth.VerifyAdmin(req.Username, req.Password)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	if !ok {
		s.Audit.Append(req.Username, "auth.login_failed", "admin", "", security.ClientIP(r))
		apierr.Unauthorized("用户名或密码错误").Write(w)
		return
	}
	token, err := s.Auth.CreateToken(newID(), "admin-session", auth.RoleAdmin, true, 7*24*time.Hour)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(req.Username, "auth.login", "admin", "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, map[string]any{"token": token, "role": auth.RoleAdmin})
}

// handlePair 客户端配对（配对码换取客户端 Token）。
func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	scope, err := s.Pairing.Consume(req.Code)
	if err != nil {
		apierr.Unauthorized(err.Error()).Write(w)
		return
	}
	if req.Name == "" {
		req.Name = "移动客户端"
	}
	clientID := newID()
	token, err := s.Auth.CreateClient(clientID, req.Name, time.Duration(scope.TTLHours)*time.Hour)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	// 按配对范围写入打印机 ACL
	printers, err := s.Printers.List()
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	all := len(scope.Printers) == 1 && scope.Printers[0] == "*"
	granted := map[string]bool{}
	for _, id := range scope.Printers {
		granted[id] = true
	}
	for _, p := range printers {
		if all || granted[p.ID] {
			s.Printers.SetACL(printer.ACL{PrinterID: p.ID, ClientID: clientID, CanPrint: true, CanRaw: scope.Raw})
		}
	}
	s.Audit.Append(req.Name, "client.pair", clientID, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusCreated, map[string]any{
		"token": token, "client_id": clientID, "role": auth.RoleClient,
		"expires_in_hours": scope.TTLHours,
	})
}

// handleListClients 客户端列表。
func (s *Server) handleListClients(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	clients, err := s.Auth.ListClients()
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	apierr.JSON(w, http.StatusOK, clients)
}

// handlePairingCode 生成配对码（管理员）。
func (s *Server) handlePairingCode(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Printers []string `json:"printers"`
		Raw      bool     `json:"raw"`
		TTLHours int      `json:"ttl_hours"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	if len(req.Printers) == 0 {
		req.Printers = []string{"*"}
	}
	code, err := s.Pairing.Generate(pairing.Scope{Printers: req.Printers, Raw: req.Raw, TTLHours: req.TTLHours})
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "pairing.create", code.Code, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusCreated, code)
}

// handleRevokeClient 撤销客户端（级联清理 ACL）。
func (s *Server) handleRevokeClient(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	if err := s.Auth.RevokeClient(id); err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Printers.DeleteClientACL(id)
	s.Audit.Append(p.Name, "client.revoke", id, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, map[string]any{"revoked": true})
}

// handleListTokens Token 列表。
func (s *Server) handleListTokens(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tokens, err := s.Auth.ListTokens()
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	apierr.JSON(w, http.StatusOK, tokens)
}

// handleCreateToken 创建 API Token。
func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var req struct {
		Name       string `json:"name"`
		Role       string `json:"role"`
		RawAllowed bool   `json:"raw_allowed"`
		TTLHours   int    `json:"ttl_hours"`
	}
	if err := decodeJSON(r, &req); err != nil {
		apierr.BadRequest("请求体格式错误").Write(w)
		return
	}
	if req.Name == "" {
		apierr.BadRequest("name 必填").Write(w)
		return
	}
	if req.Role == "" {
		req.Role = auth.RoleOperator
	}
	if req.Role != auth.RoleOperator && req.Role != auth.RoleAdmin {
		apierr.BadRequest("role 仅支持 operator/admin").Write(w)
		return
	}
	var ttl time.Duration
	if req.TTLHours > 0 {
		ttl = time.Duration(req.TTLHours) * time.Hour
	}
	token, err := s.Auth.CreateToken(newID(), req.Name, req.Role, req.RawAllowed, ttl)
	if err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "token.create", req.Name, "role="+req.Role, security.ClientIP(r))
	apierr.JSON(w, http.StatusCreated, map[string]any{"token": token, "name": req.Name, "role": req.Role})
}

// handleRevokeToken 撤销 Token。
func (s *Server) handleRevokeToken(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	id := r.PathValue("id")
	if err := s.Auth.RevokeToken(id); err != nil {
		apierr.WriteAny(w, err)
		return
	}
	s.Audit.Append(p.Name, "token.revoke", id, "", security.ClientIP(r))
	apierr.JSON(w, http.StatusOK, map[string]any{"revoked": true})
}

// newID 生成资源 ID（复用 filestore UUID 生成器）。
func newID() string { return filestore.NewUUID() }
