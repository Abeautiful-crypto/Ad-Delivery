package handler

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// TestRouter_Groups 验证四端路由分组互不串、健康检查可用、engine 不依赖 store/service。
func TestRouter_Groups(t *testing.T) {
	r := NewRouter(Deps{})

	t.Run("health check is available", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET /healthz = %d, want 200", w.Code)
		}
	})

	routes := make(map[string]struct{}, len(r.Routes()))
	for _, ri := range r.Routes() {
		routes[ri.Method+" "+ri.Path] = struct{}{}
	}

	t.Run("four groups declare expected routes", func(t *testing.T) {
		expected := []string{
			"POST /api/v1/auth/login",
			"GET /api/v1/auth/me",
			"POST /api/v1/advertiser/accounts",
			"POST /api/v1/advertiser/accounts/:id/recharge",
			"POST /api/v1/advertiser/campaigns",
			"POST /api/v1/advertiser/units",
			"POST /api/v1/advertiser/creatives",
			"POST /api/v1/advertiser/contracts",
			"POST /api/v1/advertiser/contracts/:id/withdraw",
			"POST /api/v1/media/slots",
			"POST /api/v1/media/contracts/:id/confirm",
			"POST /api/v1/admin/audits/:creativeId/decision",
			"POST /api/v1/open/bid",
			"POST /api/v1/open/events",
		}
		for _, e := range expected {
			if _, ok := routes[e]; !ok {
				t.Errorf("missing route %q", e)
			}
		}
	})

	t.Run("groups do not leak into each other", func(t *testing.T) {
		// 平台无发起合约；媒体无计划创建与账户；广告主无媒体广告位与合约确认。
		forbidden := []string{
			"POST /api/v1/admin/contracts",
			"POST /api/v1/media/campaigns",
			"POST /api/v1/media/accounts",
			"POST /api/v1/advertiser/slots",
			"POST /api/v1/advertiser/contracts/:id/confirm",
			"POST /api/v1/media/units",
			"POST /api/v1/admin/campaigns",
		}
		for _, f := range forbidden {
			if _, ok := routes[f]; ok {
				t.Errorf("group leak: unexpected route %q", f)
			}
		}
	})

	t.Run("unknown route returns 404", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/not-exist", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("unknown route = %d, want 404", w.Code)
		}
	})

	t.Run("engine package does not depend on store or service", func(t *testing.T) {
		files, err := filepath.Glob(filepath.Join("..", "engine", "*.go"))
		if err != nil {
			t.Fatalf("glob engine files: %v", err)
		}
		if len(files) == 0 {
			t.Fatal("internal/engine has no source files")
		}
		fset := token.NewFileSet()
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			parsed, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", file, err)
			}
			assertNoForbiddenImports(t, file, parsed)
		}
	})
}

func assertNoForbiddenImports(t *testing.T, file string, parsed *ast.File) {
	t.Helper()
	for _, imp := range parsed.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if strings.Contains(p, "internal/store") || strings.Contains(p, "internal/service") {
			t.Errorf("%s imports forbidden package %q", file, p)
		}
	}
}
