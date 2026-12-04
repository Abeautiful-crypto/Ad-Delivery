package service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func reportFixture(t *testing.T) (*ReportService, *BillingService, context.Context) {
	t.Helper()
	ctx := context.Background()
	billing := NewBillingService(NewInMemoryBillingStore(), func(ctx context.Context) (ShareRatio, error) {
		return ratio("0.7000", "0.2000", "0.1000"), nil
	})
	unitOwner := map[string]map[int64]int64{
		DimAdvertiser: {1: 1, 2: 2}, // unit → advertiser
		DimMedia:      {1: 7, 2: 8}, // unit → media
		DimCampaign:   {1: 11, 2: 12},
		DimUnit:       {1: 1, 2: 2},
	}
	owner := func(ctx context.Context, dimension string, unitID int64) (int64, error) {
		m, ok := unitOwner[dimension]
		if !ok {
			return 0, ErrForbiddenDimension
		}
		key, ok := m[unitID]
		if !ok {
			return 0, ErrUnitNotMapped
		}
		return key, nil
	}
	return NewReportService(billing, owner), billing, ctx
}

func TestReport_SumMatchesFlows(t *testing.T) {
	svc, billing, ctx := reportFixture(t)

	// 账户 1：3 笔 × 10；账户 2：1 笔 × 4。
	for i := 0; i < 3; i++ {
		if _, err := billing.Charge(ctx, "rid-a", "IMPRESSION", 1, 1, mustDecimal(t, "10.0000")); err != nil {
			t.Fatalf("charge: %v", err)
		}
	}
	if _, err := billing.Charge(ctx, "rid-b", "CLICK", 2, 2, mustDecimal(t, "4.0000")); err != nil {
		t.Fatalf("charge: %v", err)
	}

	rows, err := svc.Query(ctx, DimAdvertiser, 1, "ADMIN", 0)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if !rows[0].Charge.Equal(mustDecimal(t, "30.0000")) {
		t.Fatalf("charge = %s, want 30.0000", rows[0].Charge)
	}
	if rows[0].Impressions != 3 {
		t.Fatalf("impressions = %d, want 3", rows[0].Impressions)
	}
	// 报表求和 = 全部流水总和。
	all := decimal.Zero
	for _, row := range billing.Rows(ctx) {
		all = all.Add(row.Charge)
	}
	both, err := svc.Query(ctx, DimAdvertiser, 1, "ADMIN", 0)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !both[0].Charge.Add(mustDecimal(t, "4.0000")).Equal(all) {
		t.Fatalf("report sum + other account != flow total: %s vs %s", both[0].Charge, all)
	}
}

func TestReport_FourSidesSeeOnlyTheirScope(t *testing.T) {
	svc, billing, ctx := reportFixture(t)
	if _, err := billing.Charge(ctx, "rid-1", "IMPRESSION", 1, 1, mustDecimal(t, "10.0000")); err != nil {
		t.Fatalf("charge: %v", err)
	}

	cases := []struct {
		name      string
		dim       string
		key       int64
		role      string
		requester int64
		wantErr   bool
	}{
		{"advertiser own data", DimAdvertiser, 1, "ADVERTISER", 1, false},
		{"advertiser other account", DimAdvertiser, 2, "ADVERTISER", 1, true},
		{"advertiser reads media dim", DimMedia, 7, "ADVERTISER", 1, true},
		{"media own data", DimMedia, 7, "MEDIA", 7, false},
		{"media other media", DimMedia, 8, "MEDIA", 7, true},
		{"media reads advertiser dim", DimAdvertiser, 1, "MEDIA", 7, true},
		{"admin any dimension", DimCampaign, 11, "ADMIN", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Query(ctx, tc.dim, tc.key, tc.role, tc.requester)
			if tc.wantErr && !errors.Is(err, ErrForbiddenDimension) {
				t.Fatalf("error = %v, want ErrForbiddenDimension", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestReport_ROIAndCTRNoInfWhenDenominatorZero(t *testing.T) {
	gain := mustDecimal(t, "100.0000")
	if got := ComputeROI(gain, decimal.Zero); !got.IsZero() {
		t.Fatalf("roi = %s, want 0 (no Inf)", got)
	}
	if got := ComputeCTR(0, 0); !got.IsZero() {
		t.Fatalf("ctr = %s, want 0", got)
	}
	if got := ComputeROI(gain, mustDecimal(t, "50.0000")); !got.Equal(mustDecimal(t, "2.0000")) {
		t.Fatalf("roi = %s, want 2.0000", got)
	}
}
