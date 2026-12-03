package printer

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/print-agent/print-agent/internal/storage"
)

// Store 是打印机持久化仓储（系统打印机与网络打印机统一管理）。
type Store struct {
	db *storage.DB
}

func NewStore(db *storage.DB) *Store { return &Store{db: db} }

// Upsert 创建或更新打印机。
func (s *Store) Upsert(p *Printer) error {
	cfg, _ := json.Marshal(p.Config)
	caps, _ := json.Marshal(p.Capabilities)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(`INSERT INTO printers (id, name, driver, uri, config, capabilities, is_system, enabled, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, driver=excluded.driver, uri=excluded.uri,
		config=excluded.config, capabilities=excluded.capabilities, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		p.ID, p.Name, p.Driver, p.URI, string(cfg), string(caps), boolInt(p.IsSystem), boolInt(p.Enabled), now, now)
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ByID 查询打印机。
func (s *Store) ByID(id string) (*Printer, error) {
	row := s.db.QueryRow(`SELECT id, name, driver, uri, config, capabilities, is_system, enabled FROM printers WHERE id=?`, id)
	return scanPrinter(row)
}

// ByName 按名称与驱动查询（系统打印机去重用）。
func (s *Store) ByName(driver, name string) (*Printer, error) {
	row := s.db.QueryRow(`SELECT id, name, driver, uri, config, capabilities, is_system, enabled FROM printers WHERE driver=? AND name=?`, driver, name)
	return scanPrinter(row)
}

type scanner interface{ Scan(...any) error }

func scanPrinter(row scanner) (*Printer, error) {
	var p Printer
	var cfg, caps string
	var isSys, enabled int
	err := row.Scan(&p.ID, &p.Name, &p.Driver, &p.URI, &cfg, &caps, &isSys, &enabled)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(cfg), &p.Config)
	json.Unmarshal([]byte(caps), &p.Capabilities)
	p.IsSystem, p.Enabled = isSys == 1, enabled == 1
	return &p, nil
}

// List 返回全部打印机。
func (s *Store) List() ([]*Printer, error) {
	rows, err := s.db.Query(`SELECT id, name, driver, uri, config, capabilities, is_system, enabled FROM printers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Printer
	for rows.Next() {
		p, err := scanPrinter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Delete 删除打印机（仅网络打印机；系统打印机应禁用而非删除）。
func (s *Store) Delete(id string) error {
	_, err := s.db.Exec(`DELETE FROM printers WHERE id=? AND is_system=0`, id)
	return err
}

// ACL 是客户端对打印机的访问权限。
type ACL struct {
	PrinterID string `json:"printer_id"`
	ClientID  string `json:"client_id"`
	CanPrint  bool   `json:"can_print"`
	CanRaw    bool   `json:"can_raw"` // RAW 独立授权（prod.md 安全要求）
}

// SetACL 设置客户端权限。
func (s *Store) SetACL(a ACL) error {
	_, err := s.db.Exec(`INSERT INTO printer_acl (printer_id, client_id, can_print, can_raw) VALUES(?,?,?,?)
		ON CONFLICT(printer_id, client_id) DO UPDATE SET can_print=excluded.can_print, can_raw=excluded.can_raw`,
		a.PrinterID, a.ClientID, boolInt(a.CanPrint), boolInt(a.CanRaw))
	return err
}

// GetACL 查询权限（不存在返回 nil）。
func (s *Store) GetACL(printerID, clientID string) (*ACL, error) {
	var a ACL
	var cp, cr int
	err := s.db.QueryRow(`SELECT printer_id, client_id, can_print, can_raw FROM printer_acl WHERE printer_id=? AND client_id=?`,
		printerID, clientID).Scan(&a.PrinterID, &a.ClientID, &cp, &cr)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.CanPrint, a.CanRaw = cp == 1, cr == 1
	return &a, nil
}

// ListACL 返回打印机的全部 ACL。
func (s *Store) ListACL(printerID string) ([]ACL, error) {
	rows, err := s.db.Query(`SELECT printer_id, client_id, can_print, can_raw FROM printer_acl WHERE printer_id=?`, printerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ACL
	for rows.Next() {
		var a ACL
		var cp, cr int
		if err := rows.Scan(&a.PrinterID, &a.ClientID, &cp, &cr); err != nil {
			return nil, err
		}
		a.CanPrint, a.CanRaw = cp == 1, cr == 1
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteClientACL 撤销客户端全部权限（客户端撤销时级联）。
func (s *Store) DeleteClientACL(clientID string) error {
	_, err := s.db.Exec(`DELETE FROM printer_acl WHERE client_id=?`, clientID)
	return err
}

// SyncSystemPrinters 将驱动枚举结果同步入库：新增/更新系统打印机，
// 已消失的系统打印机标记禁用（保留历史任务引用）。
func (s *Store) SyncSystemPrinters(detected []DetectedPrinter, driverName string) (added int, err error) {
	seen := map[string]bool{}
	for _, d := range detected {
		id := "sys:" + driverName + ":" + d.Name
		seen[id] = true
		existing, err := s.ByID(id)
		if err != nil {
			return 0, err
		}
		p := &Printer{
			ID: id, Name: d.Name, Driver: driverName, URI: d.DeviceURI,
			IsSystem: true, Enabled: true,
			Config: PrinterConfig{DeviceURI: d.DeviceURI},
		}
		if existing != nil {
			p.Capabilities = existing.Capabilities
		} else {
			added++
		}
		// 每次同步刷新实时状态（其余能力保留缓存，避免枚举开销）。
		// 驱动未提供状态时不覆盖，禁止伪造。
		if d.State != "" {
			p.Capabilities.State = d.State
			p.Capabilities.StateReason = d.StateReason
			if d.Accepting != nil {
				p.Capabilities.Accepting = *d.Accepting
			}
		}
		if err := s.Upsert(p); err != nil {
			return 0, fmt.Errorf("printer: 同步 %s 失败: %w", d.Name, err)
		}
	}
	// 标记消失的系统打印机为禁用
	existing, err := s.List()
	if err != nil {
		return 0, err
	}
	for _, p := range existing {
		if p.IsSystem && p.Driver == driverName && !seen[p.ID] && p.Enabled {
			p.Enabled = false
			if err := s.Upsert(p); err != nil {
				return 0, err
			}
		}
	}
	return added, nil
}
