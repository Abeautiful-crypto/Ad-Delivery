package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/internal/middleware"
)

func TestLogin_ReturnsJWTWithRoleClaim(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := middleware.NewTokenService("login-test-secret", time.Hour)
	r := NewRouter(Deps{Tokens: tokens})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"adv_demo","password":"demo1234"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	var resp Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("data shape = %T", resp.Data)
	}
	token, ok := data["token"].(string)
	if !ok || token == "" {
		t.Fatal("empty token")
	}
	claims, err := tokens.Parse(token)
	if err != nil {
		t.Fatalf("parse issued token: %v", err)
	}
	if claims.Role != RoleAdvertiser {
		t.Fatalf("role claim = %q, want ADVERTISER", claims.Role)
	}
}

func TestLogin_WrongPasswordReturns401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tokens := middleware.NewTokenService("login-test-secret", time.Hour)
	r := NewRouter(Deps{Tokens: tokens})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"adv_demo","password":"wrong"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}
