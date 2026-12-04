package engine

import (
	"reflect"
	"testing"

	"github.com/shopspring/decimal"
)

func mkCand(id int64, bidType, bid string, creative Creative) Candidate {
	c := baseCandidate()
	c.UnitID = id
	c.CampaignID = id * 10
	c.BidType = bidType
	c.Bid = decimal.RequireFromString(bid)
	c.Creatives = []Creative{creative}
	return c
}

func liveCreative(id int64) Creative {
	return Creative{ID: id, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/a.png", LandingURL: "https://example.com"}
}

func engineSlot() Slot {
	return Slot{ID: 1, Width: 640, Height: 360, Mode: "RTB", FloorPrice: decimal.RequireFromString("1.0000")}
}

func TestEngine_StepOrderFixed(t *testing.T) {
	cfg := testConfig()
	req := baseRequest()
	off := mkCand(1, "CPM", "10.0000", liveCreative(1))
	off.Targeting.Region = []string{"000000"}
	below := mkCand(2, "CPM", "0.5000", liveCreative(2))
	good := mkCand(3, "CPM", "9.0000", liveCreative(3))

	res := Run(req, engineSlot(), []Candidate{off, below, good}, nil, cfg)

	wantSteps := []int{1, 2, 3, 4, 5, 6}
	if len(res.Trace) != len(wantSteps) {
		t.Fatalf("trace length = %d, want %d: %+v", len(res.Trace), len(wantSteps), res.Trace)
	}
	for i, step := range wantSteps {
		if res.Trace[i].Step != step {
			t.Fatalf("trace[%d].step = %d, want %d", i, res.Trace[i].Step, step)
		}
	}
}

func TestEngine_WinnerNoReasonLosersEnumReasons(t *testing.T) {
	cfg := testConfig()
	res := Run(baseRequest(), engineSlot(), []Candidate{
		mkCand(1, "CPM", "3.0000", liveCreative(1)),
		mkCand(2, "CPM", "9.0000", liveCreative(2)),
		mkCand(3, "CPM", "5.0000", liveCreative(3)),
	}, nil, cfg)

	if res.Winner == nil || res.Winner.UnitID != 2 {
		t.Fatalf("winner = %+v, want unit 2", res.Winner)
	}
	for _, e := range res.Eliminated {
		if !e.Reason.Valid() {
			t.Fatalf("eliminated %+v reason not in enum", e)
		}
	}
}

func TestEngine_ContractWinsBeforeBidding(t *testing.T) {
	cfg := testConfig()
	contracts := []ContractCandidate{{
		ContractID: 77,
		UnitID:     1,
		Creative:   liveCreative(1),
		Available:  true,
	}}
	// ADX 候选出价远高于合约创意价值，但合约优先，不参与比价。
	adx := mkCand(2, "CPM", "99.0000", liveCreative(2))
	res := Run(baseRequest(), engineSlot(), []Candidate{adx}, contracts, cfg)

	if res.Winner == nil || !res.Winner.IsContract || res.Winner.ContractID != 77 {
		t.Fatalf("winner = %+v, want contract 77", res.Winner)
	}
	// ADX 候选未参与：既不是赢家，也不在淘汰列表里。
	for _, e := range res.Eliminated {
		if e.UnitID == adx.UnitID {
			t.Fatalf("adx candidate should be skipped, got %+v", e)
		}
	}
	if res.Winner.ECPM.IsPositive() {
		t.Fatalf("contract winner must not carry ecpm price, got %s", res.Winner.ECPM)
	}
}

func TestEngine_ContractExhaustedReleasesToADX(t *testing.T) {
	cfg := testConfig()
	contracts := []ContractCandidate{{ContractID: 77, UnitID: 1, Creative: liveCreative(1), Available: false}}
	res := Run(baseRequest(), engineSlot(), []Candidate{mkCand(2, "CPM", "9.0000", liveCreative(2))}, contracts, cfg)

	if res.Winner == nil || res.Winner.IsContract {
		t.Fatalf("winner should come from ADX, got %+v", res.Winner)
	}
	found := false
	for _, e := range res.Eliminated {
		if e.UnitID == 1 && e.Reason == ReasonContractExhausted {
			found = true
		}
	}
	if !found {
		t.Fatalf("exhausted contract should be eliminated with contract_exhausted: %+v", res.Eliminated)
	}
}

func TestEngine_NoWinnerFallsBackWithoutBilling(t *testing.T) {
	cfg := testConfig()
	cfg.EnableFallback = true
	cfg.FallbackCreative = Creative{ID: 999, Status: "LIVE", ObjectKey: "creatives/psa.png"}
	all := mkCand(1, "CPM", "10.0000", liveCreative(1))
	all.Targeting.Region = []string{"000000"}

	res := Run(baseRequest(), engineSlot(), []Candidate{all}, nil, cfg)
	if res.Winner != nil {
		t.Fatalf("no winner expected, got %+v", res.Winner)
	}
	if !res.Fallback {
		t.Fatal("fallback expected")
	}
	if res.Chargeable() {
		t.Fatal("fallback must not be chargeable")
	}
}

func TestEngine_FallbackDisabledReturnsNoFillNotError(t *testing.T) {
	cfg := testConfig() // EnableFallback=false
	dead := mkCand(1, "CPM", "10.0000", liveCreative(1))
	dead.Targeting.Region = []string{"000000"}

	res := Run(baseRequest(), engineSlot(), []Candidate{dead}, nil, cfg)
	if res.Fallback || res.Winner != nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.NoFillReason == "" {
		t.Fatal("no-fill must carry an explicit reason, not an error")
	}
	if res.Chargeable() {
		t.Fatal("no-fill must not be chargeable")
	}
}

func TestEngine_SameInputSameOutput(t *testing.T) {
	cfg := testConfig()
	req := baseRequest()
	cands := []Candidate{
		mkCand(1, "CPC", "2.0000", liveCreative(1)),
		mkCand(2, "CPM", "9.0000", liveCreative(2)),
		mkCand(3, "oCPX", "2.0000", liveCreative(3)),
	}
	contracts := []ContractCandidate{{ContractID: 5, UnitID: 4, Creative: liveCreative(4), Available: false}}

	a := Run(req, engineSlot(), cands, contracts, cfg)
	b := Run(req, engineSlot(), cands, contracts, cfg)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("engine must be deterministic: same input twice gave different results")
	}
}

func TestEngine_SizeMismatchMovesToNextCandidate(t *testing.T) {
	cfg := testConfig()
	wrong := mkCand(1, "CPM", "9.0000", Creative{ID: 1, Status: "LIVE", Width: 1080, Height: 1920, ObjectKey: "creatives/w.png"})
	right := mkCand(2, "CPM", "5.0000", liveCreative(2))

	res := Run(baseRequest(), engineSlot(), []Candidate{wrong, right}, nil, cfg)
	if res.Winner == nil || res.Winner.UnitID != 2 {
		t.Fatalf("winner = %+v, want unit 2", res.Winner)
	}
	found := false
	for _, e := range res.Eliminated {
		if e.UnitID == 1 && e.Reason == ReasonSizeMismatch {
			found = true
		}
	}
	if !found {
		t.Fatalf("size-mismatch candidate should be eliminated: %+v", res.Eliminated)
	}
}
