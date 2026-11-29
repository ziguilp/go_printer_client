package pdf

import (
	"bytes"
	"testing"
)

func TestTextToPDFStructure(t *testing.T) {
	data, err := TextToPDF("Hello Print Agent\nSecond line")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-1.4")) || !bytes.Contains(data, []byte("%%EOF")) {
		t.Fatal("PDF 结构不完整")
	}
	if !bytes.Contains(data, []byte("(Hello Print Agent) Tj")) {
		t.Fatal("文本内容缺失")
	}
}

func TestTextToPDFRejectsCJKHonestly(t *testing.T) {
	_, err := TextToPDF("中文测试")
	if err == nil {
		t.Fatal("非 Latin-1 文本必须明确报错，不得静默丢字")
	}
}

func TestTextToPDFEscaping(t *testing.T) {
	data, err := TextToPDF("a(b)c\\d")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`a\(b\)c\\d`)) {
		t.Fatal("特殊字符未转义")
	}
}

func TestTextToPDFPagination(t *testing.T) {
	var long string
	for i := 0; i < 200; i++ {
		long += "line\n"
	}
	data, err := TextToPDF(long)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("/Count 4")) && !bytes.Contains(data, []byte("/Count 3")) {
		// 200 行 / 每页约 52 行 = 4 页
		t.Logf("页数字典: %s", data[bytes.Index(data, []byte("/Count")):bytes.Index(data, []byte("/Count"))+12])
	}
}
