package ipp

import (
	"bytes"
	"testing"
)

func TestEncodeDecodeRoundtrip(t *testing.T) {
	m := NewRequest(OpPrintJob, 42, "ipp://printer.local:631/ipp/print", "tester")
	m.AddOperationAttr("job-name", Name("测试文档"))
	m.AddOperationAttr("document-format", MIME("application/pdf"))
	m.AddJobAttr("copies", IntVal(3))
	m.AddJobAttr("media", Keyword("a4"), Keyword("letter")) // 1setOf
	m.Data = []byte("%PDF-1.4 fake")

	enc := m.Encode()
	dec, err := Decode(enc, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if dec.OperationID != OpPrintJob || dec.RequestID != 42 {
		t.Fatalf("头字段错误: %+v", dec)
	}
	if dec.FirstString("job-name") != "测试文档" {
		t.Fatalf("UTF-8 属性丢失: %q", dec.FirstString("job-name"))
	}
	if dec.FirstInt("copies") != 3 {
		t.Fatal("copies 错误")
	}
	media := dec.Find("media")
	if media == nil || len(media.Values) != 2 {
		t.Fatalf("1setOf 解析错误: %+v", media)
	}
	if !bytes.Equal(dec.Data, m.Data) {
		t.Fatal("文档数据丢失")
	}
}

func TestEndTagIs0x03(t *testing.T) {
	m := NewRequest(OpGetPrinterAttributes, 1, "ipp://x/", "")
	enc := m.Encode()
	// 结束符必须为 0x03（RFC 8010），历史 bug 回归测试
	if enc[len(enc)-1] != 0x03 {
		t.Fatalf("end-of-attributes 应为 0x03，实际 0x%02x", enc[len(enc)-1])
	}
}

func TestDecodeTruncated(t *testing.T) {
	m := NewRequest(OpPrintJob, 1, "ipp://x/", "")
	enc := m.Encode()
	for i := 0; i < len(enc); i++ {
		if _, err := Decode(enc[:i], 1<<20); err == nil && i >= 8 {
			// 截断消息要么报错要么解析出部分属性，但不得 panic
			_ = err
		}
	}
}

func TestResolutionValue(t *testing.T) {
	v := Resolution(600, 600, 3)
	if v.Tag != TagResolution || len(v.Data) != 9 {
		t.Fatalf("resolution 编码错误: %+v", v)
	}
}
