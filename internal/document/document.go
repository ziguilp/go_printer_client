// Package document 提供文档类型检测与打印前处理。
// 核心规则（prod.md）：禁止将不支持的文档格式直接作为 RAW 数据发送。
package document

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
)

// 支持的 MIME 类型
const (
	MIMEPDF  = "application/pdf"
	MIMEPNG  = "image/png"
	MIMEJPEG = "image/jpeg"
	MIMEText = "text/plain"
	MIMERaw  = "application/octet-stream"
)

// magic 文件头签名。
var magic = []struct {
	prefix []byte
	mime   string
}{
	{[]byte("%PDF-"), MIMEPDF},
	{[]byte("\x89PNG\r\n\x1a\n"), MIMEPNG},
	{[]byte("\xff\xd8\xff"), MIMEJPEG},
}

// extMap 扩展名兜底映射（仅对无签名的文本/指令类文件）。
var extMap = map[string]string{
	".txt":    MIMEText,
	".text":   MIMEText,
	".log":    MIMEText,
	".md":     MIMEText,
	".csv":    MIMEText,
	".zpl":    MIMERaw,
	".tspl":   MIMERaw,
	".escpos": MIMERaw,
	".bin":    MIMERaw,
	".raw":    MIMERaw,
	".prn":    MIMERaw,
}

// Detect 通过文件头签名 + 扩展名检测 MIME。head 为文件前 512 字节。
// 无法识别时返回空串（调用方必须拒绝，不得猜测后直送 RAW）。
func Detect(name string, head []byte) string {
	for _, m := range magic {
		if bytes.HasPrefix(head, m.prefix) {
			return m.mime
		}
	}
	ext := strings.ToLower(filepath.Ext(name))
	if mime, ok := extMap[ext]; ok {
		return mime
	}
	// 无签名且扩展名未知：若内容全部为可打印文本（含 UTF-8），按文本处理
	if isText(head) {
		return MIMEText
	}
	return ""
}

// isText 粗略判断是否为文本（允许 UTF-8 多字节与常见空白）。
func isText(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c == '\n' || c == '\r' || c == '\t' {
			continue
		}
		if c < 0x20 && c != 0x1b { // 允许 ESC（ESC/POS 指令按扩展名识别）
			return false
		}
	}
	return true
}

// ValidateForPrint 校验文档是否可打印。
// raw=true 时仅接受 octet-stream；否则必须为已识别的可渲染格式。
func ValidateForPrint(mime string, raw bool) error {
	if raw {
		if mime != MIMERaw {
			return fmt.Errorf("document: RAW 通道仅接受原始指令（octet-stream），当前 %q", mime)
		}
		return nil
	}
	switch mime {
	case MIMEPDF, MIMEPNG, MIMEJPEG, MIMEText:
		return nil
	case MIMERaw:
		return fmt.Errorf("document: 原始指令必须启用 RAW 模式（需独立授权）")
	default:
		return fmt.Errorf("document: 不支持的文档格式 %q", mime)
	}
}
