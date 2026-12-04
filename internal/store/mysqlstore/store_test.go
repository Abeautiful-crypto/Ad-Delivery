package mysqlstore

import (
	"context"
	"os"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/yunhesheng/ad-delivery/internal/service"
)

func TestToDBModeRoundTrip(t *testing.T) {
	cases := []struct {
		in   service.SlotMode
		db   string
		back service.SlotMode
	}{
		{service.SlotModeRTB, dbModeAuction, service.SlotModeRTB},
		{service.SlotModeWaterfall, dbModeWaterfall, service.SlotModeWaterfall},
		{"", dbModeAuction, service.SlotModeRTB},
	}
	for _, c := range cases {
		if got := toDBMode(c.in); got != c.db {
			t.Fatalf("toDBMode(%q) = %q, want %q", c.in, got, c.db)
		}
		if got := fromDBMode(c.db); got != c.back {
			t.Fatalf("fromDBMode(%q) = %q, want %q", c.db, got, c.back)
		}
	}
}

func TestOpenRejectsEmptyDSN(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Fatal("Open(\"\") must fail, otherwise misconfiguration would silently pass")
	}
}

// TestIntegrationAgainstMySQL 只有在显式提供 MYSQL_TEST_DSN 时才跑，
// 用于验证真实落库链路：账户 → 计划 → 单元 → 创意 → 读回 → 删除级联。
func TestIntegrationAgainstMySQL(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("set MYSQL_TEST_DSN to run MySQL integration test")
	}
	db, err := Open(dsn)
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	accounts := NewAccountStore(db)
	acc := &service.Account{Company: "单测广告主", ContactPhone: "13800000009", Balance: decimal.Zero}
	if err := accounts.Create(ctx, acc); err != nil {
		t.Fatalf("create account: %v", err)
	}
	rec, after, err := accounts.Recharge(ctx, acc.ID, decimal.NewFromInt(500), "TEST")
	if err != nil {
		t.Fatalf("recharge: %v", err)
	}
	if !rec.BalanceAfter.Equal(decimal.NewFromInt(500)) || !after.Balance.Equal(decimal.NewFromInt(500)) {
		t.Fatalf("recharge balance = %s / %s, want 500", rec.BalanceAfter, after.Balance)
	}

	campaigns := NewCampaignStore(db)
	c, err := campaigns.SaveCampaign(ctx, service.Campaign{
		AdvertiserID: acc.ID, Name: "单测计划", Budget: decimal.NewFromInt(1000), Target: "品牌曝光", Status: "ACTIVE",
	})
	if err != nil {
		t.Fatalf("save campaign: %v", err)
	}
	got, err := campaigns.GetCampaign(ctx, c.ID)
	if err != nil || got.Name != "单测计划" || !got.Budget.Equal(decimal.NewFromInt(1000)) {
		t.Fatalf("get campaign = %+v, err = %v", got, err)
	}

	u, err := campaigns.SaveUnit(ctx, service.AdUnit{
		CampaignID: c.ID, Name: "单测单元", BidType: "CPM",
		Bid: decimal.NewFromInt(30), DailyCap: decimal.NewFromInt(1000),
		Targeting: service.Targeting{Region: []string{"北京"}},
	})
	if err != nil {
		t.Fatalf("save unit: %v", err)
	}
	units := campaigns.UnitsByCampaign(ctx, c.ID)
	if len(units) != 1 || units[0].ID != u.ID || len(units[0].Targeting.Region) != 1 {
		t.Fatalf("units = %+v", units)
	}

	cr, err := campaigns.SaveCreative(ctx, service.Creative{
		UnitID: u.ID, Name: "单测创意", ObjectKey: "k/1.png", LandingURL: "https://example.com",
	})
	if err != nil {
		t.Fatalf("save creative: %v", err)
	}
	if cr.AuditStatus != "PENDING_MACHINE" {
		t.Fatalf("creative audit status = %q", cr.AuditStatus)
	}

	if err := campaigns.DeleteCampaign(ctx, c.ID); err != nil {
		t.Fatalf("delete campaign: %v", err)
	}
	if _, err := campaigns.GetCampaign(ctx, c.ID); err != service.ErrCampaignNotFound {
		t.Fatalf("after delete err = %v, want ErrCampaignNotFound", err)
	}
	if len(campaigns.UnitsByCampaign(ctx, c.ID)) != 0 || len(campaigns.CreativesByUnit(ctx, u.ID)) != 0 {
		t.Fatal("cascade soft delete did not take effect")
	}
}
