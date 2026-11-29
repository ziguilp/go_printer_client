package raw

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/print-agent/print-agent/internal/printer"
)

func TestSubmitToMockPrinter(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	received := make(chan []byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		data, _ := io.ReadAll(conn)
		received <- data
	}()

	dir := t.TempDir()
	path := filepath.Join(dir, "label.zpl")
	payload := []byte("^XA^FO50,50^ADN,36,20^FDPrintAgent^FS^XZ")
	os.WriteFile(path, payload, 0o600)

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &printer.Printer{Driver: "raw", Config: printer.PrinterConfig{Host: host, Port: port}}
	d := &Driver{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := d.Submit(ctx, p, &printer.Document{Name: "label.zpl", MIME: "application/octet-stream", Path: path}, printer.Options{Copies: 2})
	if err != nil {
		t.Fatal(err)
	}
	// RAW 无反馈：必须如实标记 unknown，不得伪造完成
	if res.State != printer.StateUnknown || res.Completed {
		t.Fatalf("RAW 提交状态必须为 unknown: %+v", res)
	}
	select {
	case got := <-received:
		want := append(append([]byte{}, payload...), payload...) // 2 份
		if !bytes.Equal(got, want) {
			t.Fatalf("份数重复发送错误: %d bytes", len(got))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("接收超时")
	}
	// 状态查询恒 unknown
	st, _ := d.JobStatus(ctx, p, "")
	if st != printer.StateUnknown {
		t.Fatal("RAW 状态必须 unknown")
	}
}
