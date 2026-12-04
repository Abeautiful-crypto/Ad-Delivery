package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestResponse_OKEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/ok", nil)
	c.Request.Header.Set(RequestIDHeader, "req-1")
	OK(c, map[string]any{"id": 1})

	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["code"] != CodeOK {
		t.Fatalf("code = %v, want OK", got["code"])
	}
	if got["request_id"] != "req-1" {
		t.Fatalf("request_id = %v, want req-1", got["request_id"])
	}
	for _, key := range []string{"code", "message", "data", "request_id"} {
		if _, ok := got[key]; !ok {
			t.Errorf("missing field %q", key)
		}
	}
}

func TestResponse_FailKeepsCodeAndMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/x", nil)
	c.Set(RequestIDKey, "req-2")
	Fail(c, 403, CodeForbidden, "forbidden: no data changed")

	if w.Code != 403 {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	var got Response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Code != CodeForbidden || got.Message != "forbidden: no data changed" {
		t.Fatalf("unexpected response: %+v", got)
	}
	// gin.Context 的值优先于请求头。
	if got.RequestID != "req-2" {
		t.Fatalf("request_id = %q, want req-2", got.RequestID)
	}
}

func TestResponse_RequestIDFromFallsBackToHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/x", nil)
	if got := RequestIDFrom(c); got != "" {
		t.Fatalf("request_id = %q, want empty", got)
	}
	c.Request.Header.Set(RequestIDHeader, "hdr-id")
	if got := RequestIDFrom(c); got != "hdr-id" {
		t.Fatalf("request_id = %q, want hdr-id", got)
	}
}
