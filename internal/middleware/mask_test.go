package middleware

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/internal/service"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

func TestMask_PhoneMiddleFourMasked(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"13812340000", "138****0000"},
		{"15987654321", "159****4321"},
		{"12345", "12345"}, // 非 11 位不处理，避免破坏数据
		{"", ""},
	}
	for _, tc := range cases {
		if got := MaskPhone(tc.in); got != tc.want {
			t.Errorf("MaskPhone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if strings.Contains(MaskPhone("13812340000"), "1234") {
		t.Fatal("middle four digits must be hidden")
	}
}

func TestMask_AuditLogContainsOperatorIPAndAction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	r := gin.New()
	r.Use(RequestID())
	r.POST("/admin/action", func(c *gin.Context) {
		LogAudit(logger, c, "admin_demo", "audit.approve")
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPost, "/admin/action", nil)
	req.Header.Set(response.RequestIDHeader, "rid-audit")
	req.Header.Set("X-Forwarded-For", "10.1.2.3")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	line := buf.String()
	for _, field := range []string{"operator=admin_demo", "action=audit.approve", "request_id=rid-audit"} {
		if !strings.Contains(line, field) {
			t.Errorf("audit log missing %q: %s", field, line)
		}
	}
	if !strings.Contains(line, "ip=") {
		t.Errorf("audit log missing ip field: %s", line)
	}
}

func TestMask_BlacklistedMediaRejected(t *testing.T) {
	ctx := context.Background()
	risk := service.NewRiskService([]int64{666})

	if err := risk.CheckMedia(ctx, 666); err == nil {
		t.Fatal("blacklisted media should be rejected")
	}
	if !risk.MediaAllowed(ctx, 100) {
		t.Fatal("normal media should pass")
	}

	// 拉黑后立即生效。
	if err := risk.BlockMedia(ctx, 100); err != nil {
		t.Fatalf("block: %v", err)
	}
	if err := risk.CheckMedia(ctx, 100); err == nil {
		t.Fatal("newly blocked media should be rejected immediately")
	}
	if err := risk.UnblockMedia(ctx, 100); err != nil {
		t.Fatalf("unblock: %v", err)
	}
	if err := risk.CheckMedia(ctx, 100); err != nil {
		t.Fatalf("unblocked media rejected: %v", err)
	}
}
