package document

import "testing"

func TestDetectMagic(t *testing.T) {
	cases := []struct {
		name string
		head []byte
		want string
	}{
		{"a.pdf", []byte("%PDF-1.7 ..."), MIMEPDF},
		{"a.png", []byte("\x89PNG\r\n\x1a\n...."), MIMEPNG},
		{"a.jpg", []byte("\xff\xd8\xff\xe0...."), MIMEJPEG},
		{"a.txt", []byte("hello world"), MIMEText},
		{"a.zpl", []byte("^XA^FO10,10^FDtest^FS^XZ"), MIMERaw},
		{"a.escpos", []byte("\x1b\x40hello"), MIMERaw},
		{"a.unknown", []byte{0x00, 0x01, 0x02}, ""},
	}
	for _, c := range cases {
		if got := Detect(c.name, c.head); got != c.want {
			t.Errorf("Detect(%s)=%q, want %q", c.name, got, c.want)
		}
	}
}

func TestValidateForPrint(t *testing.T) {
	// 普通模式禁止 RAW 直送
	if err := ValidateForPrint(MIMERaw, false); err == nil {
		t.Fatal("RAW 格式必须要求显式 RAW 模式")
	}
	// RAW 模式禁止 PDF 等可渲染格式伪装
	if err := ValidateForPrint(MIMEPDF, true); err == nil {
		t.Fatal("RAW 模式仅接受 octet-stream")
	}
	if err := ValidateForPrint(MIMEPDF, false); err != nil {
		t.Fatal(err)
	}
	if err := ValidateForPrint("", false); err == nil {
		t.Fatal("未识别格式必须拒绝")
	}
}
