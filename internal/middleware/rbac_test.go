package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

func rbacEngine(guard gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(guard)
	r.GET("/only-admin", func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})
	return r
}

func TestRBAC_RoleMismatchReturns403(t *testing.T) {
	r := rbacEngine(func(c *gin.Context) {
		c.Set(RoleKey, "ADVERTISER")
		RequireRole("ADMIN")(c)
	})
	// 广告主不能确认合约：此处以 ADMIN-only 路由模拟越权调用。
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/only-admin", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	if got := decodeEnvelope(t, w.Body.Bytes()); got.Code != response.CodeForbidden {
		t.Fatalf("code = %q, want FORBIDDEN", got.Code)
	}
}

func TestRBAC_AllowedRolePasses(t *testing.T) {
	r := rbacEngine(func(c *gin.Context) {
		c.Set(RoleKey, "ADMIN")
		RequireRole("ADMIN", "OPERATOR")(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/only-admin", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestRBAC_NoClaimReturns403(t *testing.T) {
	r := rbacEngine(RequireRole("ADMIN"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/only-admin", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
}
