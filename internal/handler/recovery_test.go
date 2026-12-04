package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestResponse_EnvelopeHasFourFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/ok", func(c *gin.Context) {
		c.Set(RequestIDKey, "req-123")
		OK(c, gin.H{"id": 1})
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ok", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, key := range []string{"code", "message", "data", "request_id"} {
		if _, ok := got[key]; !ok {
			t.Errorf("missing field %q in %s", key, w.Body.String())
		}
	}
	if got["code"] != CodeOK {
		t.Errorf("code = %v, want OK", got["code"])
	}
	if got["request_id"] != "req-123" {
		t.Errorf("request_id = %v, want req-123", got["request_id"])
	}
}

func TestResponse_ErrorCodeTable(t *testing.T) {
	cases := map[string]string{
		"invalid_argument":   CodeInvalidArgument,
		"unauthorized":       CodeUnauthorized,
		"forbidden":          CodeForbidden,
		"not_found":          CodeNotFound,
		"illegal_transition": CodeIllegalTransition,
		"internal":           CodeInternal,
	}
	want := map[string]string{
		"invalid_argument":   "INVALID_ARGUMENT",
		"unauthorized":       "UNAUTHORIZED",
		"forbidden":          "FORBIDDEN",
		"not_found":          "NOT_FOUND",
		"illegal_transition": "ILLEGAL_TRANSITION",
		"internal":           "INTERNAL",
	}
	for key, got := range cases {
		if got != want[key] {
			t.Errorf("%s = %q, want %q", key, got, want[key])
		}
	}
}

func TestResponse_FailKeepsEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/fail", func(c *gin.Context) {
		Fail(c, 403, CodeForbidden, "forbidden: no data changed")
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/fail", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	var got Response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Code != CodeForbidden || got.Message == "" {
		t.Fatalf("unexpected response: %+v", got)
	}
}

func TestRecover_PanicReturns500WithoutStack(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Recovery())
	r.GET("/panic", func(c *gin.Context) {
		panic("sensitive internal detail")
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	var got Response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Code != CodeInternal {
		t.Errorf("code = %q, want INTERNAL", got.Code)
	}
	body := w.Body.String()
	for _, leak := range []string{"sensitive internal detail", "goroutine", "stack", ".go:"} {
		if strings.Contains(body, leak) {
			t.Errorf("response leaked %q: %s", leak, body)
		}
	}
}
