package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/yunhesheng/ad-delivery/internal/middleware"
	"github.com/yunhesheng/ad-delivery/internal/model"
	"github.com/yunhesheng/ad-delivery/internal/service"
	"github.com/yunhesheng/ad-delivery/internal/store"
)

type permFixture struct {
	r         *gin.Engine
	tokens    *middleware.TokenService
	contracts *service.ContractService
}

func newPermFixture(t *testing.T) permFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx := context.Background()

	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	counter, err := store.NewContractCounter(ctx, client)
	if err != nil {
		t.Fatalf("counter: %v", err)
	}
	contracts := service.NewContractService(service.NewInMemoryContractStore(), counter)
	campaigns := service.NewCampaignService(service.NewInMemoryCampaignStore(), nil)
	tokens := middleware.NewTokenService("perm-secret", time.Hour)

	r := NewRouter(Deps{
		AuthRequired: tokens.AuthRequired(),
		RequireRole:  middleware.RequireRole,
		Tokens:       tokens,
		Contracts:    contracts,
		Campaigns:    campaigns,
	})
	return permFixture{r: r, tokens: tokens, contracts: contracts}
}

func (f permFixture) token(id int64, role string) string {
	tok, err := f.tokens.Issue(id, role)
	if err != nil {
		panic(err)
	}
	return tok
}

func (f permFixture) do(method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	return w
}

func TestPermission_AdvertiserCannotConfirmContract(t *testing.T) {
	f := newPermFixture(t)
	ctx := context.Background()
	contract, err := f.contracts.Create(ctx, "ADVERTISER", 1, 2, 3, 10)
	if err != nil {
		t.Fatalf("create contract: %v", err)
	}

	adv := f.token(1, "ADVERTISER")
	w := f.do(http.MethodPost, "/api/v1/media/contracts/"+itoa(contract.ID)+"/confirm", adv, "")
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
	// 越权请求没有产生任何状态变化。
	got, _ := f.contracts.Get(ctx, contract.ID)
	if got.Status != model.ContractPendingConfirm {
		t.Fatalf("status changed to %s, want PENDING_CONFIRM", got.Status)
	}

	// 合法媒体确认后才进入执行中。
	media := f.token(2, "MEDIA")
	w = f.do(http.MethodPost, "/api/v1/media/contracts/"+itoa(contract.ID)+"/confirm", media, "")
	if w.Code != http.StatusOK {
		t.Fatalf("media confirm status = %d, want 200: %s", w.Code, w.Body.String())
	}
}

func TestPermission_MediaCannotCreateCampaign(t *testing.T) {
	f := newPermFixture(t)
	adv := f.token(1, "ADVERTISER")

	// 广告主先建一个计划，占用 ID=1。
	w := f.do(http.MethodPost, "/api/v1/advertiser/campaigns", adv,
		`{"name":"合法计划","budget":"100.0000"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("advertiser create = %d, want 200: %s", w.Code, w.Body.String())
	}

	// 媒体创建计划：403 且不消耗任何存储状态。
	media := f.token(2, "MEDIA")
	w = f.do(http.MethodPost, "/api/v1/advertiser/campaigns", media,
		`{"name":"越权计划","budget":"100.0000"}`)
	if w.Code != http.StatusForbidden {
		t.Fatalf("media create = %d, want 403", w.Code)
	}

	// 若媒体请求真正执行过，这里会返回 ID=2 之后的新 ID；必须是 2 说明越权请求未落库。
	w = f.do(http.MethodPost, "/api/v1/advertiser/campaigns", adv,
		`{"name":"第二个计划","budget":"100.0000"}`)
	var resp Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data := resp.Data.(map[string]any)
	if data["ID"].(float64) != 2 {
		t.Fatalf("next campaign ID = %v, want 2 (越权请求不得产生副作用)", data["ID"])
	}
}

func TestPermission_PlatformHasNoContractCreationRoute(t *testing.T) {
	f := newPermFixture(t)
	admin := f.token(3, "ADMIN")
	w := f.do(http.MethodPost, "/api/v1/admin/contracts", admin, `{"media_id":1}`)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (平台无发起合约接口)", w.Code)
	}
	// 即便走广告主路由，admin 也会被 RBAC 挡下。
	w = f.do(http.MethodPost, "/api/v1/advertiser/contracts", admin, `{"media_id":1,"slot_id":1,"lock_count":5}`)
	if w.Code != http.StatusForbidden {
		t.Fatalf("admin via advertiser route = %d, want 403", w.Code)
	}
}

func TestPermission_CrossAccountReadReturns404(t *testing.T) {
	f := newPermFixture(t)
	advA := f.token(1, "ADVERTISER")
	advB := f.token(2, "ADVERTISER")

	w := f.do(http.MethodPost, "/api/v1/advertiser/campaigns", advA,
		`{"name":"A 的计划","budget":"100.0000"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("create = %d, want 200", w.Code)
	}
	var resp Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	campaignID := int64(resp.Data.(map[string]any)["ID"].(float64))

	// A 自己可见。
	w = f.do(http.MethodGet, "/api/v1/advertiser/campaigns/"+itoa(campaignID), advA, "")
	if w.Code != http.StatusOK {
		t.Fatalf("owner read = %d, want 200", w.Code)
	}
	// B 查 A 的资源：404，不泄露存在性。
	w = f.do(http.MethodGet, "/api/v1/advertiser/campaigns/"+itoa(campaignID), advB, "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("cross-account read = %d, want 404", w.Code)
	}
	var errResp Response
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if errResp.Code != CodeNotFound {
		t.Fatalf("code = %q, want NOT_FOUND", errResp.Code)
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
