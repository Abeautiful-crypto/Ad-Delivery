package engine

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestFloor_TakesMaxOfPlatformAndSlot(t *testing.T) {
	cfg := testConfig()
	cfg.PlatformFloor = decimal.RequireFromString("2.0000")
	slot := Slot{FloorPrice: decimal.RequireFromString("5.0000")}
	if got := EffectiveFloor(cfg, slot); !got.Equal(decimal.RequireFromString("5.0000")) {
		t.Fatalf("floor = %s, want 5.0000", got)
	}
	cfg.PlatformFloor = decimal.RequireFromString("8.0000")
	if got := EffectiveFloor(cfg, slot); !got.Equal(decimal.RequireFromString("8.0000")) {
		t.Fatalf("floor = %s, want 8.0000", got)
	}
}

func TestFloor_EqualPassesBelowEliminated(t *testing.T) {
	floor := decimal.RequireFromString("5.0000")
	if !PassesFloor(decimal.RequireFromString("5.0000"), floor) {
		t.Fatal("equal to floor should pass")
	}
	if !PassesFloor(decimal.RequireFromString("5.0001"), floor) {
		t.Fatal("above floor should pass")
	}
	if PassesFloor(decimal.RequireFromString("4.9999"), floor) {
		t.Fatal("below floor should be eliminated")
	}
}

func TestFloor_WaterfallAsksInPresetOrder(t *testing.T) {
	cfg := testConfig()
	cfg.PlatformFloor = decimal.RequireFromString("1.0000")
	slot := Slot{FloorPrice: decimal.RequireFromString("1.0000")}
	req := baseRequest()

	mk := func(id int64, bid string) Candidate {
		c := baseCandidate()
		c.UnitID = id
		c.BidType = "CPM"
		c.Bid = decimal.RequireFromString(bid)
		return c
	}
	// c1 eCPM=10，c2 eCPM=20，c3 eCPM=30：比价会让 c3 赢。
	byID := map[int64]Candidate{
		1: mk(1, "10.0000"),
		2: mk(2, "20.0000"),
		3: mk(3, "30.0000"),
	}

	winner, eliminated := WaterfallSelect(req, slot, []int64{1, 2, 3}, byID, cfg)
	if winner == nil || winner.UnitID != 1 {
		t.Fatalf("waterfall should honour preset order and pick unit 1, got %+v", winner)
	}
	if len(eliminated) != 0 {
		t.Fatalf("unexpected eliminations: %+v", eliminated)
	}

	// 顺序 [3, 1]：先问 c3，c3 过底价即赢，c1 不再被询问。
	winner, eliminated = WaterfallSelect(req, slot, []int64{3, 1}, byID, cfg)
	if winner == nil || winner.UnitID != 3 {
		t.Fatalf("winner = %+v, want unit 3", winner)
	}
	if len(eliminated) != 0 {
		t.Fatalf("unexpected eliminations: %+v", eliminated)
	}

	// 顺序 [4(不存在), 1]：跳过不存在的单元。
	winner, _ = WaterfallSelect(req, slot, []int64{4, 1}, byID, cfg)
	if winner == nil || winner.UnitID != 1 {
		t.Fatalf("winner = %+v, want unit 1", winner)
	}
}

func TestFloor_WaterfallEliminatesBelowFloorAndContinues(t *testing.T) {
	cfg := testConfig()
	cfg.PlatformFloor = decimal.RequireFromString("5.0000")
	slot := Slot{FloorPrice: decimal.RequireFromString("1.0000")}
	req := baseRequest()

	low := baseCandidate()
	low.UnitID = 9
	low.BidType = "CPM"
	low.Bid = decimal.RequireFromString("3.0000")
	high := baseCandidate()
	high.UnitID = 10
	high.BidType = "CPM"
	high.Bid = decimal.RequireFromString("7.0000")
	byID := map[int64]Candidate{9: low, 10: high}

	winner, eliminated := WaterfallSelect(req, slot, []int64{9, 10}, byID, cfg)
	if winner == nil || winner.UnitID != 10 {
		t.Fatalf("winner = %+v, want unit 10", winner)
	}
	if len(eliminated) != 1 || eliminated[0].Reason != ReasonBelowFloor || eliminated[0].UnitID != 9 {
		t.Fatalf("eliminated = %+v, want unit 9 below_floor", eliminated)
	}
}
