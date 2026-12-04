package service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func ratio(a, p, m string) ShareRatio {
	return ShareRatio{
		AdvertiserShare: decimal.RequireFromString(a),
		PlatformShare:   decimal.RequireFromString(p),
		MediaShare:      decimal.RequireFromString(m),
	}
}

func TestBilling_SnapshotTakenAtChargeTime(t *testing.T) {
	ctx := context.Background()
	current := ratio("0.7000", "0.2000", "0.1000")
	svc := NewBillingService(NewInMemoryBillingStore(), func(ctx context.Context) (ShareRatio, error) {
		return current, nil
	})

	row, err := svc.Charge(ctx, "rid-1", "IMPRESSION", 1, 2, mustDecimal(t, "10.0000"))
	if err != nil {
		t.Fatalf("charge: %v", err)
	}
	if !row.AdvertiserAmount.Equal(mustDecimal(t, "7.0000")) {
		t.Fatalf("advertiser = %s, want 7.0000", row.AdvertiserAmount)
	}
	if !row.PlatformAmount.Equal(mustDecimal(t, "2.0000")) {
		t.Fatalf("platform = %s, want 2.0000", row.PlatformAmount)
	}
	if !row.MediaAmount.Equal(mustDecimal(t, "1.0000")) {
		t.Fatalf("media = %s, want 1.0000", row.MediaAmount)
	}
	if !row.RatioSnapshot.AdvertiserShare.Equal(mustDecimal(t, "0.7000")) {
		t.Fatalf("snapshot = %s, want 0.7000", row.RatioSnapshot.AdvertiserShare)
	}
}

func TestBilling_RatioChangeDoesNotAffectHistory(t *testing.T) {
	ctx := context.Background()
	current := ratio("0.7000", "0.2000", "0.1000")
	svc := NewBillingService(NewInMemoryBillingStore(), func(ctx context.Context) (ShareRatio, error) {
		return current, nil
	})

	first, err := svc.Charge(ctx, "rid-1", "IMPRESSION", 1, 2, mustDecimal(t, "10.0000"))
	if err != nil {
		t.Fatalf("charge 1: %v", err)
	}

	// 修改生效比例：历史流水的快照与金额不能变。
	current = ratio("0.5000", "0.3000", "0.2000")
	second, err := svc.Charge(ctx, "rid-2", "CLICK", 1, 2, mustDecimal(t, "10.0000"))
	if err != nil {
		t.Fatalf("charge 2: %v", err)
	}
	if !second.AdvertiserAmount.Equal(mustDecimal(t, "5.0000")) {
		t.Fatalf("new charge advertiser = %s, want 5.0000", second.AdvertiserAmount)
	}

	rows := svc.Rows(ctx)
	if !rows[0].AdvertiserAmount.Equal(first.AdvertiserAmount) {
		t.Fatalf("history changed: %s -> %s", first.AdvertiserAmount, rows[0].AdvertiserAmount)
	}
	if !rows[0].RatioSnapshot.AdvertiserShare.Equal(mustDecimal(t, "0.7000")) {
		t.Fatalf("history snapshot changed: %s", rows[0].RatioSnapshot.AdvertiserShare)
	}
}

func TestBilling_FlowIsAppendOnly(t *testing.T) {
	ctx := context.Background()
	svc := NewBillingService(NewInMemoryBillingStore(), func(ctx context.Context) (ShareRatio, error) {
		return ratio("0.6000", "0.2500", "0.1500"), nil
	})
	if _, err := svc.Charge(ctx, "rid-1", "IMPRESSION", 1, 2, mustDecimal(t, "1.0000")); err != nil {
		t.Fatalf("charge: %v", err)
	}

	// 返回副本：修改它不影响已落库流水，且没有任何更新/删除入口。
	rows := svc.Rows(ctx)
	rows[0].Charge = decimal.Zero
	again := svc.Rows(ctx)
	if !again[0].Charge.Equal(mustDecimal(t, "1.0000")) {
		t.Fatalf("stored flow mutated: %s", again[0].Charge)
	}
	if len(again) != 1 {
		t.Fatalf("rows = %d, want 1", len(again))
	}
}

func TestBilling_DecimalAccumulationExactAfter1000Charges(t *testing.T) {
	ctx := context.Background()
	svc := NewBillingService(NewInMemoryBillingStore(), func(ctx context.Context) (ShareRatio, error) {
		return ratio("0.5000", "0.3000", "0.2000"), nil
	})
	cent := mustDecimal(t, "0.0001")
	for i := 0; i < 1000; i++ {
		if _, err := svc.Charge(ctx, "rid-"+string(rune('a'+i%26)), "IMPRESSION", 1, 2, cent); err != nil {
			t.Fatalf("charge #%d: %v", i, err)
		}
	}
	// 1000 × 0.0001 × 0.5 = 0.0500 精确无漂移；float64 会得到 0.04999999...
	if got := svc.SumBy(ctx, func(c Consumption) decimal.Decimal { return c.AdvertiserAmount }); !got.Equal(mustDecimal(t, "0.0500")) {
		t.Fatalf("advertiser sum = %s, want 0.0500", got)
	}
	if got := svc.SumBy(ctx, func(c Consumption) decimal.Decimal { return c.PlatformAmount }); !got.Equal(mustDecimal(t, "0.0300")) {
		t.Fatalf("platform sum = %s, want 0.0300", got)
	}
}

func TestBilling_InvalidRatioRejected(t *testing.T) {
	ctx := context.Background()
	svc := NewBillingService(NewInMemoryBillingStore(), func(ctx context.Context) (ShareRatio, error) {
		return ratio("0.5000", "0.3000", "0.1000"), nil // 合计 0.9
	})
	_, err := svc.Charge(ctx, "rid-bad", "IMPRESSION", 1, 2, mustDecimal(t, "1.0000"))
	if !errors.Is(err, ErrInvalidRatio) {
		t.Fatalf("error = %v, want ErrInvalidRatio", err)
	}
}
