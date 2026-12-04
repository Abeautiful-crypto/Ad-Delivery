package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

// 统一业务码（与 .agent/backend/constraints.md §5 一致）。
const (
	CodeOK                  = response.CodeOK
	CodeInvalidArgument     = response.CodeInvalidArgument
	CodeUnauthorized        = response.CodeUnauthorized
	CodeForbidden           = response.CodeForbidden
	CodeNotFound            = response.CodeNotFound
	CodeIllegalTransition   = response.CodeIllegalTransition
	CodeInsufficientBalance = response.CodeInsufficientBalance
	CodeContractExhausted   = response.CodeContractExhausted
	CodeInternal            = response.CodeInternal
	CodeNotImplemented      = response.CodeNotImplemented
)

// RequestIDKey 是 request_id 在 gin.Context 中的键。
const RequestIDKey = response.RequestIDKey

// RequestIDHeader 是请求追踪头。
const RequestIDHeader = response.RequestIDHeader

// Response 是统一响应结构：{code, message, data, request_id}。
type Response = response.Response

// RequestIDFrom 读取当前请求的 request_id；未注入时回退到请求头。
func RequestIDFrom(c *gin.Context) string { return response.RequestIDFrom(c) }

// OK 返回 200 成功响应。
func OK(c *gin.Context, data any) { response.OK(c, data) }

// Fail 返回指定 HTTP 状态与业务码的错误响应。
func Fail(c *gin.Context, status int, code, message string) {
	response.Fail(c, status, code, message)
}
