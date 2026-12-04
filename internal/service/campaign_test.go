package service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func fundedCampaignService(t *testing.T) (*CampaignService, context.Context) {
	t.Helper()
	ctx := context.Background()
	accounts := newAccountService()
	acc, err := accounts.Register(ctx, "投放父子关系测试", "13800000010")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := accounts.Approve(ctx, acc.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, _, err := accounts.Recharge(ctx, acc.ID, mustDecimal(t, "1000.0000"), "MANUAL"); err != nil {
		t.Fatalf("recharge: %v", err)
	}
	return NewCampaignService(NewInMemoryCampaignStore(), accounts), ctx
}

func TestCampaign_HierarchyAndCascadeDelete(t *testing.T) {
	svc, ctx := fundedCampaignService(t)

	campaign, err := svc.CreateCampaign(ctx, 1, "品牌推广", mustDecimal(t, "100.0000"))
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	unit, err := svc.CreateUnit(ctx, campaign.ID, "单元一", Targeting{Region: []string{"310000"}}, "CPM", mustDecimal(t, "2.0000"), mustDecimal(t, "50.0000"))
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	creative, err := svc.CreateCreative(ctx, unit.ID, "素材一", "creatives/a.png", "https://example.com/landing")
	if err != nil {
		t.Fatalf("create creative: %v", err)
	}
	if unit.CampaignID != campaign.ID {
		t.Fatalf("unit campaign = %d, want %d", unit.CampaignID, campaign.ID)
	}
	if creative.UnitID != unit.ID {
		t.Fatalf("creative unit = %d, want %d", creative.UnitID, unit.ID)
	}

	units, creatives, err := svc.EnsureNoOrphans(ctx, campaign.ID)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if units != 1 || creatives != 1 {
		t.Fatalf("before delete units=%d creatives=%d, want 1/1", units, creatives)
	}

	if err := svc.DeleteCampaign(ctx, campaign.ID); err != nil {
		t.Fatalf("delete campaign: %v", err)
	}
	if _, err := svc.store.GetCampaign(ctx, campaign.ID); !errors.Is(err, ErrCampaignNotFound) {
		t.Fatalf("campaign still present: %v", err)
	}
	if got := len(svc.store.UnitsByCampaign(ctx, campaign.ID)); got != 0 {
		t.Fatalf("orphan units = %d, want 0", got)
	}
	if got := len(svc.store.CreativesByUnit(ctx, unit.ID)); got != 0 {
		t.Fatalf("orphan creatives = %d, want 0", got)
	}
}

func TestCampaign_BudgetIsDecimal(t *testing.T) {
	svc, ctx := fundedCampaignService(t)
	campaign, err := svc.CreateCampaign(ctx, 1, "精度计划", mustDecimal(t, "123.4567"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !campaign.Budget.Equal(decimal.RequireFromString("123.4567")) {
		t.Fatalf("budget = %s, want 123.4567", campaign.Budget)
	}
}

func TestCampaign_InsufficientBalanceRejectsCreation(t *testing.T) {
	ctx := context.Background()
	accounts := newAccountService()
	acc, _ := accounts.Register(ctx, "余额测试", "13800000011")
	if _, err := accounts.Approve(ctx, acc.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	svc := NewCampaignService(NewInMemoryCampaignStore(), accounts)
	_, err := svc.CreateCampaign(ctx, acc.ID, "超额计划", mustDecimal(t, "1.0000"))
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("error = %v, want ErrInsufficientBalance", err)
	}
}
