// Package apierr 定义统一 API 错误模型。
// 所有 HTTP 接口错误响应格式：{"error":{"code":"...","message":"..."}}
package apierr

import (
	"encoding/json"
	"net/http"
)

// 错误码常量（客户端可依赖的稳定标识）
const (
	CodeBadRequest       = "bad_request"
	CodeUnauthorized     = "unauthorized"
	CodeForbidden        = "forbidden"
	CodeNotFound         = "not_found"
	CodeConflict         = "conflict"
	CodeRateLimited      = "rate_limited"
	CodePayloadTooLarge  = "payload_too_large"
	CodeUnsupportedMedia = "unsupported_media"
	CodeInternal         = "internal"
	CodePrinterOffline   = "printer_offline"
	CodeNotCancellable   = "not_cancellable"
	CodeNotInitialized   = "not_initialized"
	CodeCSRF             = "csrf_failed"
	CodeHostInvalid      = "host_invalid"
)

// Error 是带 HTTP 状态与稳定错误码的错误。
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// New 构造错误。
func New(status int, code, message string) *Error {
	return &Error{Code: code, Message: message, Status: status}
}

// 常用构造器
func BadRequest(msg string) *Error   { return New(http.StatusBadRequest, CodeBadRequest, msg) }
func Unauthorized(msg string) *Error { return New(http.StatusUnauthorized, CodeUnauthorized, msg) }
func Forbidden(msg string) *Error    { return New(http.StatusForbidden, CodeForbidden, msg) }
func NotFound(msg string) *Error     { return New(http.StatusNotFound, CodeNotFound, msg) }
func Conflict(msg string) *Error     { return New(http.StatusConflict, CodeConflict, msg) }
func Internal(msg string) *Error     { return New(http.StatusInternalServerError, CodeInternal, msg) }

// Write 将错误写入 HTTP 响应。
func (e *Error) Write(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(e.Status)
	json.NewEncoder(w).Encode(map[string]any{"error": e})
}

// WriteAny 将任意错误转换为统一响应（未识别错误按 500 处理，不泄露内部细节）。
func WriteAny(w http.ResponseWriter, err error) {
	if e, ok := err.(*Error); ok {
		e.Write(w)
		return
	}
	Internal("服务内部错误").Write(w)
}

// JSON 输出成功响应：{"data": ...}
func JSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"data": data})
}
