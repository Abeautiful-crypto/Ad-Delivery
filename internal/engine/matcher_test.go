package engine

import (
	"testing"

	"github.com/shopspring/decimal"
)

func baseCandidate() Candidate {
	return Candidate{
		UnitID:         1,
		AccountStatus:  "NORMAL",
		AccountBalance: decimal.RequireFromString("1000.0000"),
		Bid:            decimal.RequireFromString("2.0000"),
	}
}

func baseRequest() BidRequest {
	return BidRequest{
		SlotID:   1,
		Region:   "310000",
		Time:     "12:00",
		Device:   "ios",
		Network:  "wifi",
		Interest: "beauty",
		Audience: "new_user",
	}
}

func TestMatcher_AnyDimensionMismatchEliminates(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Candidate)
		want   EliminationReason
	}{
		{"region", func(c *Candidate) { c.Targeting.Region = []string{"110000"} }, ReasonTargetingMismatch},
		{"device", func(c *Candidate) { c.Targeting.Device = []string{"android"} }, ReasonTargetingMismatch},
		{"network", func(c *Candidate) { c.Targeting.Network = []string{"4g"} }, ReasonTargetingMismatch},
		{"interest", func(c *Candidate) { c.Targeting.Interest = []string{"game"} }, ReasonTargetingMismatch},
		{"audience", func(c *Candidate) { c.Targeting.Audience = []string{"vip"} }, ReasonTargetingMismatch},
		{"time", func(c *Candidate) { c.Targeting.TimeSlots = []string{"00:00-06:00"} }, ReasonOutsideSchedule},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := baseCandidate()
			tc.mutate(&c)
			ok, reason := Match(baseRequest(), c)
			if ok {
				t.Fatalf("candidate should be eliminated")
			}
			if reason != tc.want {
				t.Fatalf("reason = %s, want %s", reason, tc.want)
			}
		})
	}
}

func TestMatcher_ScheduleBoundaryInclusive(t *testing.T) {
	c := baseCandidate()
	c.Targeting.TimeSlots = []string{"07:00-09:00"}
	for _, tm := range []string{"07:00", "08:30", "09:00"} {
		req := baseRequest()
		req.Time = tm
		if ok, reason := Match(req, c); !ok {
			t.Fatalf("time %s should pass, got %s", tm, reason)
		}
	}
	for _, tm := range []string{"06:59", "09:01", "23:59"} {
		req := baseRequest()
		req.Time = tm
		if ok, reason := Match(req, c); ok {
			t.Fatalf("time %s should be eliminated, reason=%s", tm, reason)
		}
	}
}

func TestMatcher_AccountAndBalanceEliminated(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Candidate)
		want   EliminationReason
	}{
		{"frozen", func(c *Candidate) { c.AccountFrozen = true }, ReasonAccountInactive},
		{"pending review", func(c *Candidate) { c.AccountStatus = "PENDING_REVIEW" }, ReasonAccountInactive},
		{"zero balance", func(c *Candidate) { c.AccountBalance = decimal.Zero }, ReasonInsufficientBalance},
		{"balance below bid", func(c *Candidate) { c.AccountBalance = decimal.RequireFromString("1.9999") }, ReasonInsufficientBalance},
		{"daily cap reached", func(c *Candidate) {
			c.DailyCap = decimal.RequireFromString("50.0000")
			c.DailySpent = decimal.RequireFromString("50.0000")
		}, ReasonDailyCapReached},
		{"blacklisted media", func(c *Candidate) { c.MediaBlacklisted = true }, ReasonMediaBlacklisted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := baseCandidate()
			tc.mutate(&c)
			ok, reason := Match(baseRequest(), c)
			if ok {
				t.Fatalf("candidate should be eliminated")
			}
			if reason != tc.want {
				t.Fatalf("reason = %s, want %s", reason, tc.want)
			}
		})
	}
}

func TestMatcher_AllReasonsStayInEnum(t *testing.T) {
	scenarios := []Candidate{}
	for _, fn := range []func(*Candidate){
		func(c *Candidate) { c.MediaBlacklisted = true },
		func(c *Candidate) { c.AccountFrozen = true },
		func(c *Candidate) { c.AccountBalance = decimal.Zero },
		func(c *Candidate) { c.Targeting.Region = []string{"000000"} },
		func(c *Candidate) { c.Targeting.TimeSlots = []string{"00:00-01:00"} },
	} {
		c := baseCandidate()
		fn(&c)
		scenarios = append(scenarios, c)
	}
	for i, c := range scenarios {
		_, reason := Match(baseRequest(), c)
		if !reason.Valid() {
			t.Errorf("scenario %d reason %q not in enum", i, reason)
		}
	}
	if ok, reason := Match(baseRequest(), baseCandidate()); !ok || reason != "" {
		t.Fatalf("healthy candidate should pass, got %q", reason)
	}
}
