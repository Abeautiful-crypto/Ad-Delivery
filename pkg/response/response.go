// Package response 提供四端共用的统一响应结构与业务码。
package response

import (
	"github.com/gin-gonic/gin"
)

// 统一业务码（与 .agent/backend/constraints.md §5 一致）。
const (
	CodeOK                  = "OK"
	CodeInvalidArgument     = "INVALID_ARGUMENT"
	CodeUnauthorized        = "UNAUTHORIZED"
	CodeForbidden           = "FORBIDDEN"
	CodeNotFound            = "NOT_FOUND"
	CodeIllegalTransition   = "ILLEGAL_TRANSITION"
	CodeInsufficientBalance = "INSUFFICIENT_BALANCE"
	CodeContractExhausted   = "CONTRACT_EXHAUSTED"
	CodeInternal            = "INTERNAL"
	CodeNotImplemented      = "NOT_IMPLEMENTED"
)

// RequestIDKey 是 request_id 在 gin.Context 中的键。
const RequestIDKey = "request_id"

// RequestIDHeader 是请求追踪头。
const RequestIDHeader = "X-Request-Id"

// Response 是统一响应结构：{code, message, data, request_id}。
type Response struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"request_id"`
}

// RequestIDFrom 读取当前请求的 request_id；未注入时回退到请求头。
func RequestIDFrom(c *gin.Context) string {
	if v, ok := c.Get(RequestIDKey); ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return c.GetHeader(RequestIDHeader)
}

// OK 返回 200 成功响应。
func OK(c *gin.Context, data any) {
	c.JSON(200, Response{
		Code:      CodeOK,
		Message:   "success",
		Data:      data,
		RequestID: RequestIDFrom(c),
	})
}

// Fail 返回指定 HTTP 状态与业务码的错误响应。
func Fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, Response{
		Code:      code,
		Message:   message,
		Data:      nil,
		RequestID: RequestIDFrom(c),
	})
}
