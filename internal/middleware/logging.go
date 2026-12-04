package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

// RequestID 为每个请求生成或透传 request_id，并写入响应头与 gin.Context。
// 该值随后会进入日志、下游调用与 Kafka 消息头。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := c.GetHeader(response.RequestIDHeader)
		if rid == "" {
			rid = newRequestID()
		}
		c.Set(response.RequestIDKey, rid)
		c.Header(response.RequestIDHeader, rid)
		c.Next()
	}
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// StructuredLogging 输出结构化 key=value 日志，包含 request_id、方法、路径、状态与耗时。
func StructuredLogging(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if logger == nil {
			return
		}
		rid, _ := c.Get(response.RequestIDKey)
		logger.Info("http_request",
			"request_id", rid,
			"method", c.Request.Method,
			"path", c.FullPath(),
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}
}
