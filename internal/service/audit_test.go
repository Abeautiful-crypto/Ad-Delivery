package service

import (
	"context"
	"errors"
	"testing"

	"github.com/yunhesheng/ad-delivery/internal/model"
)

func auditFixture(t *testing.T) (*AuditService, context.Context, int64) {
	t.Helper()
	ctx := context.Background()
	accounts := newAccountService()
	acc, err := accounts.Register(ctx, "审核测试", "13800000020")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := accounts.Approve(ctx, acc.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, _, err := accounts.Recharge(ctx, acc.ID, mustDecimal(t, "500.0000"), "MANUAL"); err != nil {
		t.Fatalf("recharge: %v", err)
	}
	store := NewInMemoryCampaignStore()
	campaigns := NewCampaignService(store, accounts)
	campaign, err := campaigns.CreateCampaign(ctx, acc.ID, "审核计划", mustDecimal(t, "100.0000"))
	if err != nil {
		t.Fatalf("campaign: %v", err)
	}
	unit, err := campaigns.CreateUnit(ctx, campaign.ID, "单元", Targeting{}, "CPM", mustDecimal(t, "2.0000"), mustDecimal(t, "50.0000"))
	if err != nil {
		t.Fatalf("unit: %v", err)
	}
	creative, err := campaigns.CreateCreative(ctx, unit.ID, "待审素材", "creatives/x.png", "https://example.com")
	if err != nil {
		t.Fatalf("creative: %v", err)
	}
	return NewAuditService(store.(*memCampaignStore)), ctx, creative.ID
}

func TestAudit_MachineToManualToLiveWithTimeline(t *testing.T) {
	svc, ctx, id := auditFixture(t)

	got, err := svc.MachineReview(ctx, id, true)
	if err != nil {
		t.Fatalf("machine review: %v", err)
	}
	if got.AuditStatus != string(model.AuditPendingManual) {
		t.Fatalf("after machine = %s, want PENDING_MANUAL", got.AuditStatus)
	}

	got, err = svc.HumanReview(ctx, id, true, "人工确认合规", "auditor-1")
	if err != nil {
		t.Fatalf("human review: %v", err)
	}
	if got.AuditStatus != string(model.AuditLive) {
		t.Fatalf("after human = %s, want LIVE", got.AuditStatus)
	}

	entries := svc.Timelines(ctx, id)
	if len(entries) != 2 {
		t.Fatalf("timeline entries = %d, want 2", len(entries))
	}
	if entries[0].From != "PENDING_MACHINE" || entries[0].To != "PENDING_MANUAL" {
		t.Fatalf("first entry = %+v", entries[0])
	}
	if entries[1].From != "PENDING_MANUAL" || entries[1].To != "LIVE" || entries[1].Operator != "auditor-1" {
		t.Fatalf("second entry = %+v", entries[1])
	}
}

func TestAudit_IllegalTransitionRejected(t *testing.T) {
	svc, ctx, id := auditFixture(t)
	_, err := svc.HumanReview(ctx, id, true, "跳过机审", "auditor-1")
	if !errors.Is(err, model.ErrIllegalTransition) {
		t.Fatalf("error = %v, want ErrIllegalTransition", err)
	}
}

func TestAudit_RejectThenResubmitRestartsFlow(t *testing.T) {
	svc, ctx, id := auditFixture(t)
	if _, err := svc.MachineReview(ctx, id, true); err != nil {
		t.Fatalf("machine: %v", err)
	}
	rejected, err := svc.HumanReview(ctx, id, false, "素材违规", "auditor-2")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rejected.AuditStatus != string(model.AuditRejected) {
		t.Fatalf("status = %s, want REJECTED", rejected.AuditStatus)
	}
	resubmitted, err := svc.Resubmit(ctx, id, "advertiser-1")
	if err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if resubmitted.AuditStatus != string(model.AuditPendingMachine) {
		t.Fatalf("after resubmit = %s, want PENDING_MACHINE", resubmitted.AuditStatus)
	}
	if _, err := svc.MachineReview(ctx, id, true); err != nil {
		t.Fatalf("second machine review after resubmit: %v", err)
	}
	if got := len(svc.Timelines(ctx, id)); got != 4 {
		t.Fatalf("timeline entries = %d, want 4", got)
	}
}
