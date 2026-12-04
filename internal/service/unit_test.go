package service

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestUnit_TargetingSerializesSixDimensions(t *testing.T) {
	targeting := Targeting{
		Region:    []string{"310000"},
		TimeSlots: []string{"07:00-09:00", "17:00-19:00"},
		Audience:  []string{"new_user"},
		Interest:  []string{"beauty"},
		Device:    []string{"ios", "android"},
		Network:   []string{"wifi", "4g"},
	}
	b, err := json.Marshal(targeting)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"region", "time_slots", "audience", "interest", "device", "network"} {
		if _, ok := got[key]; !ok {
			t.Errorf("missing targeting dimension %q", key)
		}
	}
}

func TestUnit_BidTypeMustBeInEnum(t *testing.T) {
	svc, ctx := fundedCampaignService(t)
	campaign, err := svc.CreateCampaign(ctx, 1, "出价校验", mustDecimal(t, "100.0000"))
	if err != nil {
		t.Fatalf("campaign: %v", err)
	}
	_, err = svc.CreateUnit(ctx, campaign.ID, "非法出价", Targeting{}, "CPA", mustDecimal(t, "1.0000"), mustDecimal(t, "10.0000"))
	if !errors.Is(err, ErrInvalidBidType) {
		t.Fatalf("error = %v, want ErrInvalidBidType", err)
	}
}

func TestUnit_DailyCapMustBePositive(t *testing.T) {
	svc, ctx := fundedCampaignService(t)
	campaign, err := svc.CreateCampaign(ctx, 1, "限额校验", mustDecimal(t, "100.0000"))
	if err != nil {
		t.Fatalf("campaign: %v", err)
	}
	_, err = svc.CreateUnit(ctx, campaign.ID, "零限额", Targeting{}, "CPC", mustDecimal(t, "1.0000"), mustDecimal(t, "0.0000"))
	if !errors.Is(err, ErrInvalidDailyCap) {
		t.Fatalf("error = %v, want ErrInvalidDailyCap", err)
	}
}

func TestUnit_UnknownCampaignRejected(t *testing.T) {
	svc, ctx := fundedCampaignService(t)
	_, err := svc.CreateUnit(ctx, 9999, "孤儿单元", Targeting{}, "CPM", mustDecimal(t, "1.0000"), mustDecimal(t, "10.0000"))
	if !errors.Is(err, ErrCampaignNotFound) {
		t.Fatalf("error = %v, want ErrCampaignNotFound", err)
	}
}
