// Package pdf 提供 PDF 渲染（pdfium 子包）与轻量 PDF 生成。
// 生成能力用于：IPP 打印机不支持图片/文本时的格式转换（不伪造、不直送 RAW）。
package pdf

import (
	"bytes"
	"compress/flate"
	"fmt"
	gimage "image"
	"strings"
)

// A4 页面尺寸（PostScript 点，1/72 英寸）
const (
	A4Width  = 595.0
	A4Height = 842.0
)

// builder 构造带正确 xref 偏移的 PDF。
type builder struct {
	buf     bytes.Buffer
	offsets []int
}

func (b *builder) addObj(content string) int {
	b.offsets = append(b.offsets, b.buf.Len())
	fmt.Fprintf(&b.buf, "%d 0 obj\n%s\nendobj\n", len(b.offsets), content)
	return len(b.offsets)
}

func (b *builder) finish(rootID int) []byte {
	xref := b.buf.Len()
	fmt.Fprintf(&b.buf, "xref\n0 %d\n0000000000 65535 f \n", len(b.offsets)+1)
	for _, off := range b.offsets {
		fmt.Fprintf(&b.buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b.buf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(b.offsets)+1, rootID, xref)
	return b.buf.Bytes()
}

// ImageToPDF 将 RGBA 图像转为单页 PDF（A4 等比缩放居中，白底）。
// RGB 数据经 Flate 压缩嵌入。
func ImageToPDF(img *gimage.RGBA) ([]byte, error) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("pdf: 图像尺寸异常")
	}
	// 提取 RGB（去 alpha，白底合成）
	rgb := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			si := y*img.Stride + x*4
			di := (y*w + x) * 3
			a := uint32(img.Pix[si+3])
			// alpha 合成到白底
			rgb[di+0] = byte((uint32(img.Pix[si+0])*a + 255*(255-a)) / 255)
			rgb[di+1] = byte((uint32(img.Pix[si+1])*a + 255*(255-a)) / 255)
			rgb[di+2] = byte((uint32(img.Pix[si+2])*a + 255*(255-a)) / 255)
		}
	}
	var comp bytes.Buffer
	fw, _ := flate.NewWriter(&comp, flate.DefaultCompression)
	fw.Write(rgb)
	fw.Close()

	// 页面内绘制尺寸：A4 留 36pt 边距等比缩放
	maxW, maxH := A4Width-72, A4Height-72
	scale := maxW / float64(w)
	if s := maxH / float64(h); s < scale {
		scale = s
	}
	dw, dh := float64(w)*scale, float64(h)*scale
	dx, dy := (A4Width-dw)/2, (A4Height-dh)/2

	var b builder
	b.buf.WriteString("%PDF-1.4\n")
	catalog := b.addObj("<< /Type /Catalog /Pages 2 0 R >>")
	_ = catalog
	b.addObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.addObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>", A4Width, A4Height))
	imgDict := fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n", w, h, comp.Len())
	b.offsets = append(b.offsets, b.buf.Len())
	fmt.Fprintf(&b.buf, "4 0 obj\n%s", imgDict)
	b.buf.Write(comp.Bytes())
	b.buf.WriteString("\nendstream\nendobj\n")
	content := fmt.Sprintf("q %.2f 0 0 %.2f %.2f %.2f cm /Im0 Do Q", dw, dh, dx, dy)
	b.addObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	return b.finish(1), nil
}

// JPEGToPDF 将原始 JPEG 字节直接嵌入 PDF（DCTDecode，无重编码损失）。
func JPEGToPDF(jpegData []byte, w, h int) ([]byte, error) {
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("pdf: 图像尺寸异常")
	}
	maxW, maxH := A4Width-72, A4Height-72
	scale := maxW / float64(w)
	if s := maxH / float64(h); s < scale {
		scale = s
	}
	dw, dh := float64(w)*scale, float64(h)*scale
	dx, dy := (A4Width-dw)/2, (A4Height-dh)/2

	var b builder
	b.buf.WriteString("%PDF-1.4\n")
	b.addObj("<< /Type /Catalog /Pages 2 0 R >>")
	b.addObj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.addObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /XObject << /Im0 4 0 R >> >> /Contents 5 0 R >>", A4Width, A4Height))
	b.offsets = append(b.offsets, b.buf.Len())
	fmt.Fprintf(&b.buf, "4 0 obj\n<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", w, h, len(jpegData))
	b.buf.Write(jpegData)
	b.buf.WriteString("\nendstream\nendobj\n")
	content := fmt.Sprintf("q %.2f 0 0 %.2f %.2f %.2f cm /Im0 Do Q", dw, dh, dx, dy)
	b.addObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	return b.finish(1), nil
}

// TextToPDF 将纯文本转为 PDF（Helvetica 11pt，A4 自动分页）。
// 仅支持 Latin-1 字符集；中文等超出字符集时返回明确错误（建议改用 PDF/图片），
// 绝不静默丢字或伪造内容。macOS/Linux 的 CUPS 驱动可直接处理 UTF-8 文本。
func TextToPDF(text string) ([]byte, error) {
	for _, r := range text {
		if r > 0xFF && r != '\n' && r != '\r' && r != '\t' {
			return nil, fmt.Errorf("pdf: 文本含非 Latin-1 字符 %q，该打印机不支持 UTF-8 文本直印，请转换为 PDF 或图片", r)
		}
	}
	const (
		fontSize = 11.0
		leading  = 15.0
		margin   = 50.0
		maxChars = 90
	)
	// 分行：保留原换行 + 超长行按字符折行
	var lines []string
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		raw = strings.ReplaceAll(raw, "\t", "    ")
		for len([]rune(raw)) > maxChars {
			lines = append(lines, string([]rune(raw)[:maxChars]))
			raw = string([]rune(raw)[maxChars:])
		}
		lines = append(lines, raw)
	}
	avail := A4Height - 2*margin
	perPage := int(avail / leading)
	if perPage < 1 {
		perPage = 1
	}

	var b builder
	b.buf.WriteString("%PDF-1.4\n")
	b.addObj("<< /Type /Catalog /Pages 2 0 R >>")
	pageCount := (len(lines) + perPage - 1) / perPage
	if pageCount == 0 {
		pageCount = 1
	}
	var kids []string
	for i := 0; i < pageCount; i++ {
		kids = append(kids, fmt.Sprintf("%d 0 R", 4+i*2))
	}
	b.addObj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pageCount))
	b.addObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	for i := 0; i < pageCount; i++ {
		start := i * perPage
		end := start + perPage
		if end > len(lines) {
			end = len(lines)
		}
		var content strings.Builder
		content.WriteString(fmt.Sprintf("BT /F1 %.0f Tf %.0f %.0f Td %.0f TL\n", fontSize, margin, A4Height-margin, leading))
		for _, line := range lines[start:end] {
			content.WriteString("(" + escapePDFString(line) + ") Tj T*\n")
		}
		content.WriteString("ET")
		cs := content.String()
		b.addObj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>",
			A4Width, A4Height, 5+i*2))
		b.addObj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(cs), cs))
	}
	return b.finish(1), nil
}

// escapePDFString 转义 PDF 字符串特殊字符。
func escapePDFString(s string) string {
	var out strings.Builder
	for _, r := range s {
		switch r {
		case '(', ')', '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		default:
			if r <= 0xFF {
				out.WriteRune(r)
			}
		}
	}
	return out.String()
}
