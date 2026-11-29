package pdfium

import (
	"testing"

	pdfdoc "github.com/print-agent/print-agent/internal/document/pdf"
)

// TestRenderGeneratedPDF 用 pdfium 渲染本程序生成的 PDF（端到端自洽验证）。
// 原生库不存在时跳过（CI 会下载库后执行）。
func TestRenderGeneratedPDF(t *testing.T) {
	lib, err := Open("")
	if err != nil {
		t.Skipf("pdfium 库不可用，跳过: %v", err)
	}
	defer lib.Close()

	data, err := pdfdoc.TextToPDF("Print Agent render test\n12345")
	if err != nil {
		t.Fatal(err)
	}
	n, err := lib.PageCount(data)
	if err != nil || n != 1 {
		t.Fatalf("页数=%d err=%v", n, err)
	}
	pages, err := lib.Render(data, 100)
	if err != nil {
		t.Fatal(err)
	}
	img := pages[0]
	nonWhite := 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		if img.Pix[i] < 200 {
			nonWhite++
		}
	}
	if nonWhite < 20 {
		t.Fatalf("渲染疑似空白: %d 非白像素", nonWhite)
	}
	// 白底验证：角落像素应为白
	if img.Pix[0] != 255 || img.Pix[1] != 255 || img.Pix[2] != 255 {
		t.Fatal("背景应为白色")
	}
}
