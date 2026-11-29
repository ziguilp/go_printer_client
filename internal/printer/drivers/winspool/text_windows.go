//go:build windows

package winspool

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procCreateFontW           = gdi32.NewProc("CreateFontW")
	procSelectObject          = gdi32.NewProc("SelectObject")
	procDeleteObject          = gdi32.NewProc("DeleteObject")
	procTextOutW              = gdi32.NewProc("TextOutW")
	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	procSetTextAlign          = gdi32.NewProc("SetTextAlign")
)

// TextOptions 控制 GDI 文本打印。
type TextOptions struct {
	FontName  string  // 字体名（默认 Microsoft YaHei，CJK 友好；GDI 自动字体链接）
	PointSize float64 // 字号（默认 11）
}

type size struct{ X, Y int32 }

// PrintText 通过 GDI 直接绘制文本（静默打印，系统字体渲染，原生支持 CJK）。
// 自动按可打印区域折行与分页。
func PrintText(printerName, docName, text string, opts TextOptions) error {
	if opts.FontName == "" {
		opts.FontName = "Microsoft YaHei"
	}
	if opts.PointSize <= 0 {
		opts.PointSize = 11
	}
	namePtr, err := windows.UTF16PtrFromString(printerName)
	if err != nil {
		return err
	}
	driverPtr, _ := windows.UTF16PtrFromString("WINSPOOL")
	hdc, _, e := procCreateDCW.Call(uintptr(unsafe.Pointer(driverPtr)), uintptr(unsafe.Pointer(namePtr)), 0, 0)
	if hdc == 0 {
		return fmt.Errorf("winspool: CreateDC(%s) 失败: %w", printerName, e)
	}
	defer procDeleteDC.Call(hdc)

	dpiY := getCap(hdc, logPixelsY)
	if dpiY <= 0 {
		dpiY = 96
	}
	// 负高度 = 字符高度（而非单元格高度）
	height := -int32(opts.PointSize * float64(dpiY) / 72.0)
	face, _ := windows.UTF16PtrFromString(opts.FontName)
	hfont, _, e := procCreateFontW.Call(
		uintptr(height), 0, 0, 0, 400 /*FW_NORMAL*/, 0, 0, 0,
		1 /*DEFAULT_CHARSET*/, 0, 0, 4 /*PROOF_QUALITY*/, 0,
		uintptr(unsafe.Pointer(face)))
	if hfont == 0 {
		return fmt.Errorf("winspool: CreateFont 失败: %w", e)
	}
	defer procDeleteObject.Call(hfont)
	old, _, _ := procSelectObject.Call(hdc, hfont)
	defer procSelectObject.Call(hdc, old)

	printW := getCap(hdc, horzRes)
	printH := getCap(hdc, vertRes)
	offX := getCap(hdc, physicalOffsetX)
	offY := getCap(hdc, physicalOffsetY)
	margin := int32(float64(dpiY) * 0.5) // 0.5 英寸边距
	left := offX + margin
	top := offY + margin
	maxW := printW - 2*margin
	maxH := printH - 2*margin
	if maxW <= 0 || maxH <= 0 {
		return fmt.Errorf("winspool: 可打印区域异常")
	}

	lines := wrapText(hdc, text, maxW)
	// 行高
	var lineHeight size
	s, _ := windows.UTF16PtrFromString("Ag")
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(s)), 2, uintptr(unsafe.Pointer(&lineHeight)))
	leading := lineHeight.Y + lineHeight.Y/4
	if leading <= 0 {
		leading = int32(float64(dpiY) * opts.PointSize / 72.0 * 1.3)
	}
	perPage := int(maxH / leading)
	if perPage < 1 {
		perPage = 1
	}

	doc, _ := windows.UTF16PtrFromString(docName)
	di := docInfoW{CbSize: int32(unsafe.Sizeof(docInfoW{})), DocName: doc}
	if r, _, e := procStartDocW.Call(hdc, uintptr(unsafe.Pointer(&di))); r <= 0 {
		return fmt.Errorf("winspool: StartDoc 失败: %w", e)
	}
	// TA_TOP|TA_LEFT = 0
	procSetTextAlign.Call(hdc, 0)

	for start := 0; start < len(lines) || start == 0; start += perPage {
		if r, _, e := procStartPage.Call(hdc); r <= 0 {
			procAbortDoc.Call(hdc)
			return fmt.Errorf("winspool: StartPage 失败: %w", e)
		}
		end := start + perPage
		if end > len(lines) {
			end = len(lines)
		}
		y := top
		for _, line := range lines[start:end] {
			if line != "" {
				lp, _ := windows.UTF16PtrFromString(line)
				// TextOutW 长度参数为 UTF-16 码元数（非 rune 数）
				n := len(utf16.Encode([]rune(line)))
				if r, _, e := procTextOutW.Call(hdc, uintptr(left), uintptr(y),
					uintptr(unsafe.Pointer(lp)), uintptr(n)); r == 0 {
					procAbortDoc.Call(hdc)
					return fmt.Errorf("winspool: TextOut 失败: %w", e)
				}
			}
			y += leading
		}
		if r, _, e := procEndPage.Call(hdc); r <= 0 {
			procAbortDoc.Call(hdc)
			return fmt.Errorf("winspool: EndPage 失败: %w", e)
		}
		if end >= len(lines) {
			break
		}
	}
	if r, _, e := procEndDoc.Call(hdc); r <= 0 {
		return fmt.Errorf("winspool: EndDoc 失败: %w", e)
	}
	return nil
}

// wrapText 按像素宽度贪心折行（逐字符测量，CJK 友好），保留原换行。
func wrapText(hdc uintptr, text string, maxW int32) []string {
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		runes := []rune(para)
		lineStart := 0
		for lineStart < len(runes) {
			// 二分查找当前行可容纳的字符数
			lo, hi := 1, len(runes)-lineStart
			best := 1
			for lo <= hi {
				mid := (lo + hi) / 2
				if measureWidth(hdc, string(runes[lineStart:lineStart+mid])) <= maxW {
					best = mid
					lo = mid + 1
				} else {
					hi = mid - 1
				}
			}
			out = append(out, string(runes[lineStart:lineStart+best]))
			lineStart += best
		}
	}
	return out
}

func measureWidth(hdc uintptr, s string) int32 {
	if s == "" {
		return 0
	}
	p, _ := windows.UTF16PtrFromString(s)
	var sz size
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(p)), uintptr(len(utf16.Encode([]rune(s)))), uintptr(unsafe.Pointer(&sz)))
	return sz.X
}
