package service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/yunhesheng/ad-delivery/internal/model"
)

func newAccountService() *AccountService {
	return NewAccountService(NewInMemoryAccountStore())
}

func mustDecimal(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(s)
	if err != nil {
		t.Fatalf("decimal %q: %v", s, err)
	}
	return d
}

func TestAccount_RegisterStartsPendingReview(t *testing.T) {
	svc := newAccountService()
	acc, err := svc.Register(context.Background(), "云合生品牌旗舰店", "13800000000")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if acc.Status != model.AccountPendingReview {
		t.Fatalf("status = %s, want PENDING_REVIEW", acc.Status)
	}
	if acc.QualStatus != "PENDING" {
		t.Fatalf("qual status = %s, want PENDING", acc.QualStatus)
	}
	if !acc.Balance.Equal(decimal.Zero) {
		t.Fatalf("balance = %s, want 0", acc.Balance)
	}
}

func TestAccount_RechargeKeepsDecimalPrecision(t *testing.T) {
	svc := newAccountService()
	acc, err := svc.Register(context.Background(), "精度测试", "13800000001")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	ctx := context.Background()
	cent := mustDecimal(t, "0.0001")
	for i := 0; i < 1000; i++ {
		if _, _, err := svc.Recharge(ctx, acc.ID, cent, "MANUAL"); err != nil {
			t.Fatalf("recharge #%d: %v", i, err)
		}
	}
	got, err := svc.store.Get(ctx, acc.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !got.Balance.Equal(mustDecimal(t, "0.1000")) {
		t.Fatalf("balance = %s, want 0.1000", got.Balance)
	}
}

func TestAccount_RechargeFlowOnlyAppends(t *testing.T) {
	ctx := context.Background()
	svc := newAccountService()
	acc, _ := svc.Register(ctx, "流水测试", "13800000002")

	if _, _, err := svc.Recharge(ctx, acc.ID, mustDecimal(t, "100.0000"), "MANUAL"); err != nil {
		t.Fatalf("recharge 1: %v", err)
	}
	if _, _, err := svc.Recharge(ctx, acc.ID, mustDecimal(t, "50.0000"), "MANUAL"); err != nil {
		t.Fatalf("recharge 2: %v", err)
	}
	flows := svc.Recharges(ctx, acc.ID)
	if len(flows) != 2 {
		t.Fatalf("flow count = %d, want 2", len(flows))
	}

	// 返回的流水是副本；修改它不应影响已落库流水。
	flows[0].Amount = decimal.Zero
	again := svc.Recharges(ctx, acc.ID)
	if !again[0].Amount.Equal(mustDecimal(t, "100.0000")) {
		t.Fatalf("immutable flow changed: %s", again[0].Amount)
	}
	bal, _ := svc.store.Get(ctx, acc.ID)
	if !bal.Balance.Equal(mustDecimal(t, "150.0000")) {
		t.Fatalf("balance = %s, want 150.0000", bal.Balance)
	}
}

func TestAccount_InsufficientBalanceRejectsCampaign(t *testing.T) {
	ctx := context.Background()
	svc := newAccountService()
	acc, _ := svc.Register(ctx, "预算测试", "13800000003")
	if _, err := svc.Approve(ctx, acc.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}

	err := svc.CheckBudget(ctx, acc.ID, mustDecimal(t, "1.0000"))
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("error = %v, want ErrInsufficientBalance", err)
	}

	if _, _, err := svc.Recharge(ctx, acc.ID, mustDecimal(t, "100.0000"), "MANUAL"); err != nil {
		t.Fatalf("recharge: %v", err)
	}
	if err := svc.CheckBudget(ctx, acc.ID, mustDecimal(t, "99.9999")); err != nil {
		t.Fatalf("budget check after recharge: %v", err)
	}
}
