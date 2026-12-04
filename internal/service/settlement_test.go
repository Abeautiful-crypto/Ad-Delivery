package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

func settlementFixture(t *testing.T) (*SettlementService, *BillingService, context.Context, map[int64]int64) {
	t.Helper()
	ctx := context.Background()
	current := ratio("0.7000", "0.2000", "0.1000")
	billing := NewBillingService(NewInMemoryBillingStore(), func(ctx context.Context) (ShareRatio, error) {
		return current, nil
	})
	mediaMap := map[int64]int64{1: 7, 2: 8} // unit → media
	resolver := func(ctx context.Context, unitID int64) (int64, error) {
		m, ok := mediaMap[unitID]
		if !ok {
			return 0, ErrUnitNotMapped
		}
		return m, nil
	}
	svc := NewSettlementService(NewInMemorySettlementStore(), billing, resolver)
	return svc, billing, ctx, mediaMap
}

func TestSettlement_EqualsSumOfSnapshotSplits(t *testing.T) {
	svc, billing, ctx, _ := settlementFixture(t)

	// 单元 1（媒体 7）：3 笔消费，媒体分成各 1.0000 → 合计 3.0000。
	for i := 0; i < 3; i++ {
		if _, err := billing.Charge(ctx, "rid-a", "IMPRESSION", 1, 1, mustDecimal(t, "10.0000")); err != nil {
			t.Fatalf("charge: %v", err)
		}
	}
	// 单元 2（媒体 8）：1 笔消费，媒体分成 1.0000。
	if _, err := billing.Charge(ctx, "rid-b", "CLICK", 2, 2, mustDecimal(t, "10.0000")); err != nil {
		t.Fatalf("charge: %v", err)
	}

	rows, err := svc.RunPeriod(ctx, "2026-12-04")
	if err != nil {
		t.Fatalf("run period: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("settlements = %d, want 2", len(rows))
	}
	byMedia := map[int64]Settlement{}
	for _, row := range rows {
		byMedia[row.MediaID] = row
	}
	m7 := byMedia[7]
	if !m7.MediaAmount.Equal(mustDecimal(t, "3.0000")) {
		t.Fatalf("media 7 amount = %s, want 3.0000", m7.MediaAmount)
	}
	if !m7.PlatformAmount.Equal(mustDecimal(t, "6.0000")) {
		t.Fatalf("media 7 platform = %s, want 6.0000", m7.PlatformAmount)
	}
	if m7.ConsumptionCount != 3 {
		t.Fatalf("media 7 count = %d, want 3", m7.ConsumptionCount)
	}
	if !byMedia[8].MediaAmount.Equal(mustDecimal(t, "1.0000")) {
		t.Fatalf("media 8 amount = %s, want 1.0000", byMedia[8].MediaAmount)
	}
}

func TestSettlement_OnePerMediaPeriod(t *testing.T) {
	svc, billing, ctx, _ := settlementFixture(t)
	if _, err := billing.Charge(ctx, "rid-1", "IMPRESSION", 1, 1, mustDecimal(t, "10.0000")); err != nil {
		t.Fatalf("charge: %v", err)
	}
	first, err := svc.RunPeriod(ctx, "2026-12-04")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	second, err := svc.RunPeriod(ctx, "2026-12-04")
	if err != nil {
		t.Fatalf("rerun: %v", err)
	}
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("settlements = %d / %d, want 1 / 1", len(first), len(second))
	}
	if first[0].ID != second[0].ID || !first[0].MediaAmount.Equal(second[0].MediaAmount) {
		t.Fatalf("rerun produced a different settlement: %+v vs %+v", first[0], second[0])
	}
}

func TestSettlement_RerunAfterNewChargesStaysIdempotent(t *testing.T) {
	svc, billing, ctx, _ := settlementFixture(t)
	if _, err := billing.Charge(ctx, "rid-1", "IMPRESSION", 1, 1, mustDecimal(t, "10.0000")); err != nil {
		t.Fatalf("charge: %v", err)
	}
	first, err := svc.RunPeriod(ctx, "2026-12-04")
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	// 周期内新增消费后重跑：不允许产出第二张或金额翻倍。
	if _, err := billing.Charge(ctx, "rid-2", "CLICK", 1, 1, mustDecimal(t, "10.0000")); err != nil {
		t.Fatalf("charge 2: %v", err)
	}
	second, err := svc.RunPeriod(ctx, "2026-12-04")
	if err != nil {
		t.Fatalf("rerun: %v", err)
	}
	if len(second) != 1 {
		t.Fatalf("rerun settlements = %d, want 1", len(second))
	}
	if second[0].ID != first[0].ID || !second[0].MediaAmount.Equal(first[0].MediaAmount) {
		t.Fatalf("rerun mutated settlement: %+v vs %+v", first[0], second[0])
	}
}

func TestSettlement_DecimalAccumulationNoDrift(t *testing.T) {
	svc, billing, ctx, _ := settlementFixture(t)
	cent := mustDecimal(t, "0.0001")
	for i := 0; i < 1000; i++ {
		if _, err := billing.Charge(ctx, "rid-c", "IMPRESSION", 1, 1, cent); err != nil {
			t.Fatalf("charge #%d: %v", i, err)
		}
	}
	rows, err := svc.RunPeriod(ctx, "2026-12-04")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	// 1000 × 0.0001 × 0.1 = 0.0100 精确，float64 会有 0.009999999... 漂移。
	if !rows[0].MediaAmount.Equal(mustDecimal(t, "0.0100")) {
		t.Fatalf("media sum = %s, want 0.0100", rows[0].MediaAmount)
	}
	if !rows[0].PlatformAmount.Equal(decimal.RequireFromString("0.02")) {
		t.Fatalf("platform sum = %s, want 0.02", rows[0].PlatformAmount)
	}
}
