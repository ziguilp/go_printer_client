// Package auth 实现管理员初始化、API Token、客户端认证与权限模型。
//
// 凭证设计：
//   - 管理员密码：bcrypt 哈希存储；
//   - Token：32 字节随机数（hex 展示），数据库仅存 SHA-256 哈希；
//   - 认证方式：Authorization: Bearer <token>（无 Cookie，天然免疫传统 CSRF）。
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/print-agent/print-agent/internal/storage"
)

// 角色常量
const (
	RoleAdmin    = "admin"    // 管理员：全部权限
	RoleOperator = "operator" // API Token：打印与查询，管理操作受限
	RoleClient   = "client"   // 配对客户端：按打印机 ACL 授权
)

// Principal 是已认证主体。
type Principal struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	RawAllowed bool   `json:"raw_allowed"` // Token 级 RAW 授权（客户端另查 ACL）
	IsClient   bool   `json:"is_client"`
}

// Store 认证持久化。
type Store struct {
	db *storage.DB
}

func NewStore(db *storage.DB) *Store { return &Store{db: db} }

// Initialized 是否已完成管理员初始化。
func (s *Store) Initialized() (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM admin WHERE id=1`).Scan(&n)
	return n > 0, err
}

// InitAdmin 首次启动初始化（仅允许一次）。
func (s *Store) InitAdmin(username, password string) error {
	if len(username) < 3 || len(password) < 8 {
		return fmt.Errorf("auth: 用户名至少 3 字符，密码至少 8 字符")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`INSERT INTO admin (id, username, password_hash, created_at) VALUES(1,?,?,?)`,
		username, string(hash), time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("auth: 管理员已存在或写入失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("auth: 管理员已存在")
	}
	return nil
}

// VerifyAdmin 校验管理员密码。
func (s *Store) VerifyAdmin(username, password string) (bool, error) {
	var storedUser, hash string
	err := s.db.QueryRow(`SELECT username, password_hash FROM admin WHERE id=1`).Scan(&storedUser, &hash)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if username != storedUser {
		return false, nil
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil, nil
}

// NewToken 生成随机 Token（明文仅此次返回）。
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashToken 计算 Token 哈希（存储用）。
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateToken 创建 API Token / 管理员会话 Token。
func (s *Store) CreateToken(id, name, role string, rawAllowed bool, ttl time.Duration) (plain string, err error) {
	plain, err = NewToken()
	if err != nil {
		return "", err
	}
	var expires any
	if ttl > 0 {
		expires = time.Now().UTC().Add(ttl).Format(time.RFC3339Nano)
	}
	_, err = s.db.Exec(`INSERT INTO tokens (id, name, token_hash, role, created_at, expires_at, raw_allowed) VALUES(?,?,?,?,?,?,?)`,
		id, name, HashToken(plain), role, time.Now().UTC().Format(time.RFC3339Nano), expires, boolInt(rawAllowed))
	if err != nil {
		return "", err
	}
	return plain, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TokenInfo Token 元数据（不含哈希）。
type TokenInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	CreatedAt  string `json:"created_at"`
	LastUsedAt string `json:"last_used_at,omitempty"`
	ExpiresAt  string `json:"expires_at,omitempty"`
	RawAllowed bool   `json:"raw_allowed"`
	Revoked    bool   `json:"revoked"`
}

// ListTokens 列出全部 Token。
func (s *Store) ListTokens() ([]TokenInfo, error) {
	rows, err := s.db.Query(`SELECT id, name, role, created_at, last_used_at, expires_at, raw_allowed, revoked FROM tokens ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TokenInfo
	for rows.Next() {
		var t TokenInfo
		var last, expires sql.NullString
		var raw, revoked int
		if err := rows.Scan(&t.ID, &t.Name, &t.Role, &t.CreatedAt, &last, &expires, &raw, &revoked); err != nil {
			return nil, err
		}
		t.LastUsedAt, t.ExpiresAt = last.String, expires.String
		t.RawAllowed, t.Revoked = raw == 1, revoked == 1
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken 撤销 Token。
func (s *Store) RevokeToken(id string) error {
	_, err := s.db.Exec(`UPDATE tokens SET revoked=1 WHERE id=?`, id)
	return err
}

// Authenticate 按明文 Token 认证（先查 tokens，再查 clients）。
func (s *Store) Authenticate(token string) (*Principal, error) {
	h := HashToken(token)
	var id, name, role string
	var raw int
	var expires sql.NullString
	err := s.db.QueryRow(`SELECT id, name, role, raw_allowed, expires_at FROM tokens WHERE token_hash=? AND revoked=0`, h).
		Scan(&id, &name, &role, &raw, &expires)
	if err == nil {
		if expires.Valid {
			t, _ := time.Parse(time.RFC3339Nano, expires.String)
			if time.Now().After(t) {
				return nil, fmt.Errorf("auth: token 已过期")
			}
		}
		s.db.Exec(`UPDATE tokens SET last_used_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339Nano), id)
		return &Principal{ID: id, Name: name, Role: role, RawAllowed: raw == 1}, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	// 客户端 Token
	var clientID, clientName string
	var cExpires sql.NullString
	err = s.db.QueryRow(`SELECT id, name, expires_at FROM clients WHERE token_hash=? AND revoked=0`, h).
		Scan(&clientID, &clientName, &cExpires)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("auth: 无效凭证")
	}
	if err != nil {
		return nil, err
	}
	if cExpires.Valid {
		t, _ := time.Parse(time.RFC3339Nano, cExpires.String)
		if time.Now().After(t) {
			return nil, fmt.Errorf("auth: 客户端凭证已过期")
		}
	}
	s.db.Exec(`UPDATE clients SET last_seen_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339Nano), clientID)
	return &Principal{ID: clientID, Name: clientName, Role: RoleClient, IsClient: true}, nil
}

// ClientInfo 配对客户端元数据。
type ClientInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PairedAt   string `json:"paired_at"`
	ExpiresAt  string `json:"expires_at,omitempty"`
	LastSeenAt string `json:"last_seen_at,omitempty"`
	Revoked    bool   `json:"revoked"`
}

// CreateClient 创建配对客户端。
func (s *Store) CreateClient(id, name string, ttl time.Duration) (plain string, err error) {
	plain, err = NewToken()
	if err != nil {
		return "", err
	}
	var expires any
	if ttl > 0 {
		expires = time.Now().UTC().Add(ttl).Format(time.RFC3339Nano)
	}
	_, err = s.db.Exec(`INSERT INTO clients (id, name, token_hash, paired_at, expires_at) VALUES(?,?,?,?,?)`,
		id, name, HashToken(plain), time.Now().UTC().Format(time.RFC3339Nano), expires)
	return plain, err
}

// ListClients 列出客户端。
func (s *Store) ListClients() ([]ClientInfo, error) {
	rows, err := s.db.Query(`SELECT id, name, paired_at, expires_at, last_seen_at, revoked FROM clients ORDER BY paired_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ClientInfo
	for rows.Next() {
		var c ClientInfo
		var expires, last sql.NullString
		var revoked int
		if err := rows.Scan(&c.ID, &c.Name, &c.PairedAt, &expires, &last, &revoked); err != nil {
			return nil, err
		}
		c.ExpiresAt, c.LastSeenAt, c.Revoked = expires.String, last.String, revoked == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

// RevokeClient 撤销客户端。
func (s *Store) RevokeClient(id string) error {
	_, err := s.db.Exec(`UPDATE clients SET revoked=1 WHERE id=?`, id)
	return err
}
