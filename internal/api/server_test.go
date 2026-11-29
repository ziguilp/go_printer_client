package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/print-agent/print-agent/internal/audit"
	"github.com/print-agent/print-agent/internal/auth"
	"github.com/print-agent/print-agent/internal/config"
	"github.com/print-agent/print-agent/internal/event"
	"github.com/print-agent/print-agent/internal/filestore"
	"github.com/print-agent/print-agent/internal/job"
	"github.com/print-agent/print-agent/internal/pairing"
	"github.com/print-agent/print-agent/internal/printer"
	"github.com/print-agent/print-agent/internal/printer/drivers/mock"
	_ "github.com/print-agent/print-agent/internal/printer/drivers/mock"
	"github.com/print-agent/print-agent/internal/storage"
)

type testEnv struct {
	srv   *Server
	sched *job.Scheduler
	jobs  *job.Store
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.DataDir = dir
	files, err := filestore.New(filepath.Join(dir, "files"), db, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ps := printer.NewStore(db)
	js := job.NewStore(db)
	bus := event.NewBus()
	aud := audit.New(db)
	sched := job.NewScheduler(js, ps, files, bus, aud)
	sched.Backoff = func(int) time.Duration { return time.Millisecond }
	mock.Shared.Reset()
	srv := NewServer(cfg, filepath.Join(dir, "config.json"), auth.NewStore(db), ps, js, sched, files, pairing.NewManager(), bus, aud, "test")
	if err := sched.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sched.Stop(); mock.Shared.Reset() })
	return &testEnv{srv: srv, sched: sched, jobs: js}
}

// do 发送请求（Host 设为回环以通过校验）。
func (e *testEnv) do(t *testing.T, method, path, token string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	req.Host = "127.0.0.1:17890"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	e.srv.httpSrv.Handler.ServeHTTP(rec, req)
	return rec
}

func dataOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var resp struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应解析失败: %s", rec.Body.String())
	}
	return resp.Data
}

// initAdmin 完成初始化并返回管理员 Token。
func (e *testEnv) initAdmin(t *testing.T) string {
	t.Helper()
	rec := e.do(t, "POST", "/api/v1/setup/init", "", strings.NewReader(`{"username":"admin","password":"password123"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("初始化失败: %d %s", rec.Code, rec.Body.String())
	}
	return dataOf(t, rec)["token"].(string)
}

func TestFullFlow(t *testing.T) {
	e := newTestEnv(t)

	// 未初始化状态
	rec := e.do(t, "GET", "/api/v1/setup/status", "", nil, "")
	if dataOf(t, rec)["initialized"] != false {
		t.Fatal("初始应为未初始化")
	}
	// 未认证访问拒绝
	rec = e.do(t, "GET", "/api/v1/printers", "", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未认证应 401: %d", rec.Code)
	}

	token := e.initAdmin(t)

	// 重复初始化拒绝
	rec = e.do(t, "POST", "/api/v1/setup/init", "", strings.NewReader(`{"username":"x","password":"password123"}`), "application/json")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("重复初始化应 403: %d", rec.Code)
	}

	// 创建 mock 打印机
	rec = e.do(t, "POST", "/api/v1/printers", token, strings.NewReader(`{"name":"测试打印机","driver":"mock"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("创建打印机失败: %d %s", rec.Code, rec.Body.String())
	}
	printerID := dataOf(t, rec)["id"].(string)

	// 提交打印任务（multipart）
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("printer_id", printerID)
	mw.WriteField("options", `{"copies":1}`)
	mw.WriteField("idempotency_key", "order-001")
	fw, _ := mw.CreateFormFile("file", "hello.txt")
	fw.Write([]byte("hello print agent"))
	mw.Close()
	rec = e.do(t, "POST", "/api/v1/jobs", token, &buf, mw.FormDataContentType())
	if rec.Code != http.StatusAccepted {
		t.Fatalf("提交任务失败: %d %s", rec.Code, rec.Body.String())
	}
	jobID := dataOf(t, rec)["id"].(string)

	// 等待完成
	deadline := time.Now().Add(5 * time.Second)
	for {
		rec = e.do(t, "GET", "/api/v1/jobs/"+jobID, token, nil, "")
		st := dataOf(t, rec)["status"].(string)
		if st == "COMPLETED" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("任务未完成: %s", rec.Body.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(mock.Shared.Jobs()) != 1 {
		t.Fatal("mock 应收到 1 个任务")
	}

	// 幂等：相同键返回同一任务
	var buf2 bytes.Buffer
	mw2 := multipart.NewWriter(&buf2)
	mw2.WriteField("printer_id", printerID)
	mw2.WriteField("idempotency_key", "order-001")
	fw2, _ := mw2.CreateFormFile("file", "hello.txt")
	fw2.Write([]byte("hello print agent"))
	mw2.Close()
	rec = e.do(t, "POST", "/api/v1/jobs", token, &buf2, mw2.FormDataContentType())
	if dataOf(t, rec)["id"].(string) != jobID {
		t.Fatal("幂等键应返回同一任务")
	}
}

func TestPairingAndACL(t *testing.T) {
	e := newTestEnv(t)
	token := e.initAdmin(t)
	rec := e.do(t, "POST", "/api/v1/printers", token, strings.NewReader(`{"name":"P1","driver":"mock"}`), "application/json")
	printerID := dataOf(t, rec)["id"].(string)

	// 生成配对码（不含 RAW）
	rec = e.do(t, "POST", "/api/v1/clients/pairing-code", token, strings.NewReader(`{"printers":["*"],"raw":false}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("配对码生成失败: %s", rec.Body.String())
	}
	code := dataOf(t, rec)["code"].(string)

	// 配对
	rec = e.do(t, "POST", "/api/v1/auth/pair", "", strings.NewReader(fmt.Sprintf(`{"code":%q,"name":"iPhone"}`, code)), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("配对失败: %s", rec.Body.String())
	}
	clientToken := dataOf(t, rec)["token"].(string)

	// 配对码一次性
	rec = e.do(t, "POST", "/api/v1/auth/pair", "", strings.NewReader(fmt.Sprintf(`{"code":%q,"name":"x"}`, code)), "application/json")
	if rec.Code != http.StatusUnauthorized {
		t.Fatal("配对码必须一次性")
	}

	// 客户端可见打印机
	rec = e.do(t, "GET", "/api/v1/printers", clientToken, nil, "")
	list := rec.Body.String()
	if !strings.Contains(list, printerID) {
		t.Fatal("客户端应看到已授权打印机")
	}

	// 客户端普通打印允许
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("printer_id", printerID)
	fw, _ := mw.CreateFormFile("file", "a.txt")
	fw.Write([]byte("client print"))
	mw.Close()
	rec = e.do(t, "POST", "/api/v1/jobs", clientToken, &buf, mw.FormDataContentType())
	if rec.Code != http.StatusAccepted {
		t.Fatalf("客户端打印应允许: %d %s", rec.Code, rec.Body.String())
	}

	// RAW 未授权拒绝
	var buf2 bytes.Buffer
	mw2 := multipart.NewWriter(&buf2)
	mw2.WriteField("printer_id", printerID)
	mw2.WriteField("options", `{"raw":true}`)
	fw2, _ := mw2.CreateFormFile("file", "label.zpl")
	fw2.Write([]byte("^XA^FDtest^FS^XZ"))
	mw2.Close()
	rec = e.do(t, "POST", "/api/v1/jobs", clientToken, &buf2, mw2.FormDataContentType())
	if rec.Code != http.StatusForbidden {
		t.Fatalf("RAW 未授权应 403: %d", rec.Code)
	}

	// 撤销客户端后凭证失效
	rec = e.do(t, "GET", "/api/v1/clients", token, nil, "")
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Data) == 0 {
		t.Fatal("应有客户端记录")
	}
	rec = e.do(t, "DELETE", "/api/v1/clients/"+resp.Data[0].ID, token, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatal("撤销失败")
	}
	rec = e.do(t, "GET", "/api/v1/printers", clientToken, nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatal("撤销后凭证必须失效")
	}
}

func TestSameOriginCORS(t *testing.T) {
	e := newTestEnv(t)
	// 浏览器同源 POST 携带 Origin：必须放行（初始化/登录回归测试）
	req := httptest.NewRequest("POST", "/api/v1/setup/init", strings.NewReader(`{"username":"admin","password":"password123"}`))
	req.Host = "127.0.0.1:17890"
	req.Header.Set("Origin", "http://127.0.0.1:17890")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.srv.httpSrv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("同源初始化应成功: %d %s", rec.Code, rec.Body.String())
	}
	// 跨站写请求仍拒绝
	req2 := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"password123"}`))
	req2.Host = "127.0.0.1:17890"
	req2.Header.Set("Origin", "http://evil.example.com")
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	e.srv.httpSrv.Handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("跨站写应 403: %d", rec2.Code)
	}
}

func TestHostValidation(t *testing.T) {
	e := newTestEnv(t)
	req := httptest.NewRequest("GET", "/api/v1/health", nil)
	req.Host = "evil.example.com" // DNS Rebinding 模拟
	rec := httptest.NewRecorder()
	e.srv.httpSrv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("非法 Host 应 421: %d", rec.Code)
	}
}

func TestUnsupportedFormatRejected(t *testing.T) {
	e := newTestEnv(t)
	token := e.initAdmin(t)
	rec := e.do(t, "POST", "/api/v1/printers", token, strings.NewReader(`{"name":"P","driver":"mock"}`), "application/json")
	printerID := dataOf(t, rec)["id"].(string)

	// 可执行文件伪装 .txt（含二进制头）必须拒绝
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("printer_id", printerID)
	fw, _ := mw.CreateFormFile("file", "evil.bin")
	fw.Write([]byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00})
	mw.Close()
	rec = e.do(t, "POST", "/api/v1/jobs", token, &buf, mw.FormDataContentType())
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("未识别格式应 415: %d %s", rec.Code, rec.Body.String())
	}

	// PDF 未经 RAW 授权不得走 raw 选项
	var buf2 bytes.Buffer
	mw2 := multipart.NewWriter(&buf2)
	mw2.WriteField("printer_id", printerID)
	mw2.WriteField("options", `{"raw":true}`)
	fw2, _ := mw2.CreateFormFile("file", "doc.pdf")
	fw2.Write([]byte("%PDF-1.4 test"))
	mw2.Close()
	rec = e.do(t, "POST", "/api/v1/jobs", token, &buf2, mw2.FormDataContentType())
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("RAW 模式 PDF 应 415: %d", rec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newTestEnv(t)
	e.initAdmin(t)
	limited := false
	for i := 0; i < 15; i++ {
		rec := e.do(t, "POST", "/api/v1/auth/login", "", strings.NewReader(`{"username":"admin","password":"wrongpass"}`), "application/json")
		if rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("登录爆破必须触发限流")
	}
}

func TestWebSocketEvents(t *testing.T) {
	e := newTestEnv(t)
	token := e.initAdmin(t)
	rec := e.do(t, "POST", "/api/v1/printers", token, strings.NewReader(`{"name":"WS","driver":"mock"}`), "application/json")
	printerID := dataOf(t, rec)["id"].(string)

	ts := httptest.NewServer(e.srv.httpSrv.Handler)
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/v1/events?token=" + token
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// 连接确认
	var hello map[string]any
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := conn.ReadJSON(&hello); err != nil || hello["type"] != "connected" {
		t.Fatalf("连接确认失败: %v %v", hello, err)
	}

	// 提交任务，应收到状态事件
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("printer_id", printerID)
	fw, _ := mw.CreateFormFile("file", "ws.txt")
	fw.Write([]byte("ws test"))
	mw.Close()
	rec = e.do(t, "POST", "/api/v1/jobs", token, &buf, mw.FormDataContentType())
	if rec.Code != http.StatusAccepted {
		t.Fatalf("提交失败: %s", rec.Body.String())
	}
	gotCompleted := false
	for i := 0; i < 20; i++ {
		var ev map[string]any
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if err := conn.ReadJSON(&ev); err != nil {
			break
		}
		if ev["type"] == "job.status" && ev["status"] == "COMPLETED" {
			gotCompleted = true
			break
		}
	}
	if !gotCompleted {
		t.Fatal("应收到 COMPLETED 事件")
	}
}

func TestModeSwitchAutoHost(t *testing.T) {
	e := newTestEnv(t)
	token := e.initAdmin(t)
	// 切换到 LAN：未显式指定 host 时自动设为 0.0.0.0
	rec := e.do(t, "PATCH", "/api/v1/settings", token, strings.NewReader(`{"mode":"lan"}`), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("切换失败: %s", rec.Body.String())
	}
	cfgData, _ := os.ReadFile(e.srv.CfgPath)
	var cfg struct {
		Mode string `json:"mode"`
		Host string `json:"host"`
	}
	json.Unmarshal(cfgData, &cfg)
	if cfg.Mode != "lan" || cfg.Host != "0.0.0.0" {
		t.Fatalf("LAN 模式应自动设 host=0.0.0.0: %+v", cfg)
	}
	// 切回 local：自动 127.0.0.1
	e.do(t, "PATCH", "/api/v1/settings", token, strings.NewReader(`{"mode":"local"}`), "application/json")
	cfgData, _ = os.ReadFile(e.srv.CfgPath)
	json.Unmarshal(cfgData, &cfg)
	if cfg.Mode != "local" || cfg.Host != "127.0.0.1" {
		t.Fatalf("local 模式应自动设 host=127.0.0.1: %+v", cfg)
	}
	// 显式 host 优先
	e.do(t, "PATCH", "/api/v1/settings", token, strings.NewReader(`{"mode":"lan","host":"192.168.1.50"}`), "application/json")
	cfgData, _ = os.ReadFile(e.srv.CfgPath)
	json.Unmarshal(cfgData, &cfg)
	if cfg.Host != "192.168.1.50" {
		t.Fatalf("显式 host 应优先: %+v", cfg)
	}
}

func TestQRWithPairCode(t *testing.T) {
	e := newTestEnv(t)
	token := e.initAdmin(t)
	rec := e.do(t, "GET", "/api/v1/connect/qr?pair=123456", token, nil, "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("携带配对码的二维码应返回 PNG: %d", rec.Code)
	}
	rec = e.do(t, "GET", "/api/v1/connect/qr?pair=abc", token, nil, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatal("非法 pair 参数应 400")
	}
}

func TestSettingsPatchAndRestart(t *testing.T) {
	e := newTestEnv(t)
	token := e.initAdmin(t)
	restarted := make(chan struct{}, 1)
	e.srv.OnSettingsChange = func() { restarted <- struct{}{} }
	rec := e.do(t, "PATCH", "/api/v1/settings", token, strings.NewReader(`{"mode":"lan","host":"0.0.0.0"}`), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("设置修改失败: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-restarted:
	case <-time.After(2 * time.Second):
		t.Fatal("设置变更应触发重启回调")
	}
	// local 模式非法 host 拒绝
	rec = e.do(t, "PATCH", "/api/v1/settings", token, strings.NewReader(`{"mode":"local","host":"0.0.0.0"}`), "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Fatal("local 模式非回环必须拒绝")
	}
}
