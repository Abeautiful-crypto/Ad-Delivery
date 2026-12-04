package middleware

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

func testTokenService() *TokenService {
	return NewTokenService("unit-test-secret", time.Hour)
}

func authEngine(ts *TokenService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ts.AuthRequired())
	echo := func(c *gin.Context) {
		role, _ := c.Get(RoleKey)
		sub, _ := c.Get(SubjectIDKey)
		c.JSON(200, gin.H{"role": role, "subject_id": sub})
	}
	r.GET("/protected", echo)
	r.POST("/protected", echo)
	return r
}

func decodeEnvelope(t *testing.T, body []byte) response.Response {
	t.Helper()
	var got response.Response
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, string(body))
	}
	return got
}

func TestAuth_NoTokenReturns401(t *testing.T) {
	r := authEngine(testTokenService())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/protected", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if got := decodeEnvelope(t, w.Body.Bytes()); got.Code != response.CodeUnauthorized {
		t.Fatalf("code = %q, want %q", got.Code, response.CodeUnauthorized)
	}
}

func TestAuth_InvalidTokenReturns401(t *testing.T) {
	r := authEngine(testTokenService())
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer not-a-jwt")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}

func TestAuth_TamperedRoleRejected(t *testing.T) {
	ts := testTokenService()
	token, err := ts.Issue(1, "ADVERTISER")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected token shape: %d parts", len(parts))
	}

	// 攻击者把 payload 里的 role 改成 ADMIN，但不重新签名。
	forged := map[string]any{
		"subject_id": 1,
		"role":       "ADMIN",
		"iss":        "ad-delivery",
		"exp":        time.Now().Add(time.Hour).Unix(),
	}
	payload, _ := json.Marshal(forged)
	parts[1] = base64.RawURLEncoding.EncodeToString(payload)
	tampered := strings.Join(parts, ".")

	r := authEngine(ts)
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tampered)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("tampered token status = %d, want 401", w.Code)
	}
}

func TestAuth_ValidTokenSetsClaim(t *testing.T) {
	ts := testTokenService()
	token, err := ts.Issue(42, "ADVERTISER")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	r := authEngine(ts)
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var got struct {
		Role      string  `json:"role"`
		SubjectID float64 `json:"subject_id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Role != "ADVERTISER" {
		t.Fatalf("role = %q, want ADVERTISER", got.Role)
	}
	if got.SubjectID != 42 {
		t.Fatalf("subject_id = %v, want 42", got.SubjectID)
	}
}

func TestAuth_RoleFromBodyIgnored(t *testing.T) {
	ts := testTokenService()
	token, err := ts.Issue(7, "ADVERTISER")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	r := authEngine(ts)
	req := httptest.NewRequest(http.MethodPost, "/protected", strings.NewReader(`{"role":"ADMIN"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var got struct {
		Role string `json:"role"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Role != "ADVERTISER" {
		t.Fatalf("role = %q, want ADVERTISER (claim wins over body)", got.Role)
	}
}
