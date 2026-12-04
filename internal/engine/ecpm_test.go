package engine

import (
	"testing"

	"github.com/shopspring/decimal"
)

func testConfig() Config {
	return Config{
		PCTR:          decimal.RequireFromString("0.0200"),
		PCVR:          decimal.RequireFromString("0.1000"),
		PlatformFloor: decimal.RequireFromString("1.0000"),
	}
}

func TestECPM_CPMEqualsBid(t *testing.T) {
	c := baseCandidate()
	c.BidType = "CPM"
	c.Bid = decimal.RequireFromString("12.3456")
	if got := c.ECPM(testConfig()); !got.Equal(decimal.RequireFromString("12.3456")) {
		t.Fatalf("ecpm = %s, want 12.3456", got)
	}
}

func TestECPM_CPCUsesPCTRFromConfig(t *testing.T) {
	c := baseCandidate()
	c.BidType = "CPC"
	c.Bid = decimal.RequireFromString("2.0000")

	cfg := testConfig()
	if got := c.ECPM(cfg); !got.Equal(decimal.RequireFromString("40.0000")) {
		t.Fatalf("ecpm = %s, want 40.0000", got)
	}

	// pCTR 来自 Config：换一个值结果随之变化，证明没有写死。
	cfg.PCTR = decimal.RequireFromString("0.0400")
	if got := c.ECPM(cfg); !got.Equal(decimal.RequireFromString("80.0000")) {
		t.Fatalf("ecpm with pCTR=0.04 = %s, want 80.0000", got)
	}
}

func TestECPM_OCPXUsesPCTRAndPCVR(t *testing.T) {
	c := baseCandidate()
	c.BidType = "oCPX"
	c.Bid = decimal.RequireFromString("2.0000")
	if got := c.ECPM(testConfig()); !got.Equal(decimal.RequireFromString("4.0000")) {
		t.Fatalf("ecpm = %s, want 4.0000", got)
	}
}

func TestECPM_UnknownBidTypeReturnsZero(t *testing.T) {
	c := baseCandidate()
	c.BidType = "CPA"
	if got := c.ECPM(testConfig()); !got.IsZero() {
		t.Fatalf("ecpm = %s, want 0", got)
	}
}

func TestECPM_ZeroPCTRDoesNotPanic(t *testing.T) {
	c := baseCandidate()
	c.BidType = "CPC"
	c.Bid = decimal.RequireFromString("2.0000")
	cfg := testConfig()
	cfg.PCTR = decimal.Zero
	if got := c.ECPM(cfg); !got.IsZero() {
		t.Fatalf("ecpm = %s, want 0", got)
	}
}

func TestECPM_ExactDecimalNoFloatDrift(t *testing.T) {
	c := baseCandidate()
	c.BidType = "CPC"
	c.Bid = decimal.RequireFromString("1.0001")
	cfg := testConfig()
	cfg.PCTR = decimal.RequireFromString("0.1000")
	// 1.0001 × 0.1000 × 1000 = 100.0100；float64 会出现 100.01000000000001 类漂移。
	if got := c.ECPM(cfg); !got.Equal(decimal.RequireFromString("100.0100")) {
		t.Fatalf("ecpm = %s, want exact 100.0100", got)
	}
}
