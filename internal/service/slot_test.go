package service

import (
	"context"
	"errors"
	"testing"
)

func TestSlot_CreateCarriesSizeFloorAndMode(t *testing.T) {
	svc := NewSlotService(NewInMemorySlotStore())
	slot, err := svc.Create(context.Background(), 7, "开屏位", 1080, 1920, mustDecimal(t, "3.0000"), SlotModeRTB)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if slot.Width != 1080 || slot.Height != 1920 {
		t.Fatalf("size = %dx%d, want 1080x1920", slot.Width, slot.Height)
	}
	if !slot.FloorPrice.Equal(mustDecimal(t, "3.0000")) {
		t.Fatalf("floor = %s, want 3.0000", slot.FloorPrice)
	}
	if slot.Mode != SlotModeRTB {
		t.Fatalf("mode = %s, want RTB", slot.Mode)
	}
}

func TestSlot_FloorPriceTakesEffectImmediately(t *testing.T) {
	ctx := context.Background()
	svc := NewSlotService(NewInMemorySlotStore())
	slot, err := svc.Create(ctx, 7, "信息流", 640, 360, mustDecimal(t, "1.0000"), SlotModeRTB)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.UpdateFloorPrice(ctx, slot.ID, mustDecimal(t, "5.0000")); err != nil {
		t.Fatalf("update floor: %v", err)
	}
	// 不存在缓存：连续两次读取都拿到新底价。
	for i := 0; i < 2; i++ {
		got, err := svc.Get(ctx, slot.ID)
		if err != nil {
			t.Fatalf("get #%d: %v", i, err)
		}
		if !got.FloorPrice.Equal(mustDecimal(t, "5.0000")) {
			t.Fatalf("floor read #%d = %s, want 5.0000", i, got.FloorPrice)
		}
	}
	if err := svc.UpdateFloorPrice(ctx, slot.ID, mustDecimal(t, "-0.1000")); !errors.Is(err, ErrNegativeFloor) {
		t.Fatalf("negative floor error = %v, want ErrNegativeFloor", err)
	}
}

func TestSlot_ModeLimitedToRTBOrWaterfall(t *testing.T) {
	svc := NewSlotService(NewInMemorySlotStore())
	cases := []struct {
		mode SlotMode
		ok   bool
	}{
		{SlotModeRTB, true},
		{SlotModeWaterfall, true},
		{"PMP", false},
		{"", false},
		{"rtb", false},
	}
	for _, tc := range cases {
		_, err := svc.Create(context.Background(), 7, "模式校验", 100, 100, mustDecimal(t, "1.0000"), tc.mode)
		if tc.ok && err != nil {
			t.Errorf("mode %q should be accepted, got %v", tc.mode, err)
		}
		if !tc.ok && !errors.Is(err, ErrInvalidSlotMode) {
			t.Errorf("mode %q error = %v, want ErrInvalidSlotMode", tc.mode, err)
		}
	}
}

func TestSlot_WaterfallOrderOnlyForWaterfallMode(t *testing.T) {
	ctx := context.Background()
	svc := NewSlotService(NewInMemorySlotStore())
	rtb, _ := svc.Create(ctx, 7, "竞价位", 100, 100, mustDecimal(t, "1.0000"), SlotModeRTB)
	if err := svc.SetWaterfallOrder(ctx, rtb.ID, []int64{1, 2}); !errors.Is(err, ErrNotWaterfall) {
		t.Fatalf("error = %v, want ErrNotWaterfall", err)
	}
	wf, _ := svc.Create(ctx, 7, "瀑布位", 100, 100, mustDecimal(t, "1.0000"), SlotModeWaterfall)
	if err := svc.SetWaterfallOrder(ctx, wf.ID, []int64{2, 1}); err != nil {
		t.Fatalf("set waterfall: %v", err)
	}
	got, _ := svc.Get(ctx, wf.ID)
	if len(got.Waterfall) != 2 || got.Waterfall[0] != 2 {
		t.Fatalf("waterfall = %v, want [2 1]", got.Waterfall)
	}
}
