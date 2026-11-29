// Phase 0 技术可行性验证探针。
// 运行：go run ./tests/probes/phase0
// 验证项：RAW TCP 9100、IPP 协议（mock + 本机 CUPS）、pdfium 动态加载渲染。
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/print-agent/print-agent/internal/document/pdf/pdfium"
	"github.com/print-agent/print-agent/internal/printer/drivers/ipp"
)

func main() {
	fail := 0
	check := func(name string, err error) {
		if err != nil {
			fmt.Printf("[FAIL] %s: %v\n", name, err)
			fail++
		} else {
			fmt.Printf("[PASS] %s\n", name)
		}
	}

	check("RAW TCP 9100 端到端", probeRAW())
	check("IPP mock Print-Job 端到端", probeIPPMock())
	check("IPP 本机 CUPS Get-Printer-Attributes", probeCUPS())
	check("pdfium 动态加载与渲染", probePDFium())

	if fail > 0 {
		fmt.Printf("\n%d 项失败\n", fail)
		os.Exit(1)
	}
	fmt.Println("\n全部探针通过")
}

// probeRAW 启动本地 mock 9100 服务端，发送 ESC/POS 指令并校验接收。
func probeRAW() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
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

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 3*time.Second)
	if err != nil {
		return err
	}
	payload := []byte("\x1b\x40Hello Print Agent\x1d\x56\x00") // ESC @ 初始化 + 文本 + GS V 切纸
	if _, err := conn.Write(payload); err != nil {
		return err
	}
	conn.Close()
	select {
	case got := <-received:
		if !bytes.Equal(got, payload) {
			return fmt.Errorf("数据不一致: %q", got)
		}
	case <-time.After(3 * time.Second):
		return fmt.Errorf("接收超时")
	}
	return nil
}

// probeIPPMock 启动本地 mock IPP 服务端，完成 Print-Job 请求/响应往返。
func probeIPPMock() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := ipp.DecodeReader(r.Body, 1<<20)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		resp := &ipp.Message{VersionMajor: 1, VersionMinor: 1, OperationID: 0x0000, RequestID: req.RequestID}
		g := ipp.Group{Tag: ipp.TagOperationAttributes, Attributes: []ipp.Attribute{
			{Name: "attributes-charset", Values: []ipp.Value{ipp.Charset("utf-8")}},
			{Name: "attributes-natural-language", Values: []ipp.Value{ipp.NaturalLanguage("en")}},
		}}
		resp.Groups = append(resp.Groups, g, ipp.Group{Tag: ipp.TagJobAttributes, Attributes: []ipp.Attribute{
			{Name: "job-id", Values: []ipp.Value{ipp.IntVal(42)}},
			{Name: "job-state", Values: []ipp.Value{ipp.Enum(ipp.JobPending)}},
			{Name: "job-uri", Values: []ipp.Value{ipp.URI("ipp://mock/jobs/42")}},
		}})
		w.Header().Set("Content-Type", "application/ipp")
		w.Write(resp.Encode())
	})}
	go srv.Serve(ln)
	defer srv.Close()

	c, err := ipp.NewClient("ipp://"+ln.Addr().String()+"/printers/mock", "probe", 5*time.Second, false)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := c.PrintJob(ctx, "probe", "application/octet-stream", []byte("\x1b\x40test"),
		[]ipp.Attribute{{Name: "copies", Values: []ipp.Value{ipp.IntVal(1)}}})
	if err != nil {
		return err
	}
	if resp.FirstInt("job-id") != 42 || resp.FirstInt("job-state") != ipp.JobPending {
		return fmt.Errorf("响应字段异常: job-id=%d state=%d", resp.FirstInt("job-id"), resp.FirstInt("job-state"))
	}
	return nil
}

// probeCUPS 向本机 CUPS 查询真实打印机属性（IPP over HTTP）。
// 实测：macOS cupsd 按需启动，TCP 631 监听可能不存在；
// Unix domain socket /private/var/run/cupsd 由 launchd 常驻，是可靠通道。
func probeCUPS() error {
	c, err := ipp.NewClient("ipp://localhost:631/printers/HP_LaserJet_M1522nf_MFP", "probe", 5*time.Second, false)
	if err != nil {
		return err
	}
	if _, err := os.Stat("/private/var/run/cupsd"); err == nil {
		c.SetUnixSocket("/private/var/run/cupsd")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := c.PrinterAttributes(ctx, nil)
	if err != nil {
		return err
	}
	state := resp.FirstInt("printer-state")
	model := resp.FirstString("printer-make-and-model")
	formats := resp.Strings("document-format-supported")
	if state == 0 || model == "" || len(formats) == 0 {
		return fmt.Errorf("属性缺失: state=%d model=%q formats=%d", state, model, len(formats))
	}
	fmt.Printf("       CUPS 实测: state=%d model=%q formats=%d 种\n", state, model, len(formats))
	return nil
}

// probePDFium 动态加载 pdfium 渲染一个最小 PDF，校验输出像素。
func probePDFium() error {
	lib, err := pdfium.Open("")
	if err != nil {
		return err
	}
	defer lib.Close()
	pdf := minimalPDF()
	pages, err := lib.Render(pdf, 150)
	if err != nil {
		return err
	}
	if len(pages) != 1 {
		return fmt.Errorf("页数=%d", len(pages))
	}
	img := pages[0]
	// 校验存在非白像素（渲染出了文字）
	nonWhite := 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		if img.Pix[i] < 200 || img.Pix[i+1] < 200 || img.Pix[i+2] < 200 {
			nonWhite++
		}
	}
	if nonWhite < 50 {
		return fmt.Errorf("渲染结果疑似空白（非白像素 %d）", nonWhite)
	}
	fmt.Printf("       pdfium 实测: %dx%d px, 非白像素 %d\n", img.Bounds().Dx(), img.Bounds().Dy(), nonWhite)
	return nil
}

// minimalPDF 手工构造一个含文本的单页 PDF（避免引入额外依赖）。
func minimalPDF() []byte {
	content := "BT /F1 24 Tf 72 720 Td (Print Agent Phase0) Tj ET"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, o := range objs {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return buf.Bytes()
}
