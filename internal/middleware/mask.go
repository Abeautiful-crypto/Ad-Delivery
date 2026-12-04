package middleware

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

// MaskPhone 手机号脱敏：保留前 3 位与后 4 位，中间 4 位替换为 ****（FR-P10）。
func MaskPhone(phone string) string {
	if len(phone) != 11 {
		return phone
	}
	return phone[0:3] + "****" + phone[7:11]
}

// AuditLog 是一次管理操作的留痕字段（FR-P09）。
type AuditLog struct {
	Operator  string
	IP        string
	Action    string
	RequestID string
}

// LogAudit 输出结构化操作日志：操作人 / IP / 动作 / request_id 全部可检索。
func LogAudit(logger *slog.Logger, c *gin.Context, operator, action string) {
	if logger == nil {
		return
	}
	rid, _ := c.Get(response.RequestIDKey)
	logger.LogAttrs(context.Background(), slog.LevelInfo, "audit",
		slog.String("operator", operator),
		slog.String("ip", c.ClientIP()),
		slog.String("action", action),
		slog.String("request_id", toString(rid)),
	)
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
