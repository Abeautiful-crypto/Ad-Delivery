package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

func TestRequestID_GeneratedWhenMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/ping", func(c *gin.Context) {
		v, _ := c.Get(response.RequestIDKey)
		c.JSON(200, gin.H{"request_id": v})
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	rid := w.Header().Get(response.RequestIDHeader)
	if rid == "" {
		t.Fatal("request_id header is empty")
	}
	if !strings.Contains(w.Body.String(), rid) {
		t.Fatalf("handler did not see request_id %q: %s", rid, w.Body.String())
	}
}

func TestRequestID_PreservesProvided(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/ping", func(c *gin.Context) { c.Status(200) })
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(response.RequestIDHeader, "client-provided-id")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if got := w.Header().Get(response.RequestIDHeader); got != "client-provided-id" {
		t.Fatalf("request_id = %q, want client-provided-id", got)
	}
}

func TestRequestID_LogsStructuredKeyValueFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	r := gin.New()
	r.Use(RequestID(), StructuredLogging(logger))
	r.GET("/ping", func(c *gin.Context) { c.Status(200) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(response.RequestIDHeader, "trace-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	logLine := buf.String()
	for _, field := range []string{"request_id=trace-1", "method=GET", "path=/ping", "status=200"} {
		if !strings.Contains(logLine, field) {
			t.Errorf("log missing %q: %s", field, logLine)
		}
	}
}

func TestRequestID_ReachesResponseEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID())
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, gin.H{"ok": true})
	})
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(response.RequestIDHeader, "env-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), `"request_id":"env-1"`) {
		t.Fatalf("envelope missing request_id: %s", w.Body.String())
	}
}
