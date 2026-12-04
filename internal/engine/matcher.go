package engine

import "github.com/shopspring/decimal"

// Match 执行六步链路的第 1 步：定向过滤。
// 顺序：黑名单 → 账户状态 → 余额 → 日限额 → 六维定向。
// 任意一维不匹配即整体淘汰（BR-03），淘汰原因必须落在枚举内。
func Match(req BidRequest, c Candidate) (bool, EliminationReason) {
	if c.MediaBlacklisted {
		return false, ReasonMediaBlacklisted
	}
	if c.AccountFrozen || c.AccountStatus != "NORMAL" {
		return false, ReasonAccountInactive
	}
	if c.AccountBalance.LessThanOrEqual(decimal.Zero) || c.AccountBalance.LessThan(c.Bid) {
		return false, ReasonInsufficientBalance
	}
	if c.DailyCap.IsPositive() && c.DailySpent.GreaterThanOrEqual(c.DailyCap) {
		return false, ReasonDailyCapReached
	}
	if len(c.Targeting.Region) > 0 && !containsString(c.Targeting.Region, req.Region) {
		return false, ReasonTargetingMismatch
	}
	if len(c.Targeting.Device) > 0 && !containsString(c.Targeting.Device, req.Device) {
		return false, ReasonTargetingMismatch
	}
	if len(c.Targeting.Network) > 0 && !containsString(c.Targeting.Network, req.Network) {
		return false, ReasonTargetingMismatch
	}
	if len(c.Targeting.Interest) > 0 && !containsString(c.Targeting.Interest, req.Interest) {
		return false, ReasonTargetingMismatch
	}
	if len(c.Targeting.Audience) > 0 && !containsString(c.Targeting.Audience, req.Audience) {
		return false, ReasonTargetingMismatch
	}
	if len(c.Targeting.TimeSlots) > 0 && !inSchedule(c.Targeting.TimeSlots, req.Time) {
		return false, ReasonOutsideSchedule
	}
	return true, ""
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// inSchedule 判断 "HH:MM" 是否落在任一 "HH:MM-HH:MM" 时段内，边界包含起止。
// 解析失败的时段直接跳过，解析失败的请求时间视为不匹配。
func inSchedule(slots []string, now string) bool {
	cur, ok := parseClock(now)
	if !ok {
		return false
	}
	for _, s := range slots {
		start, end, ok := parseRange(s)
		if !ok {
			continue
		}
		if cur >= start && cur <= end {
			return true
		}
	}
	return false
}

func parseClock(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	h, ok1 := atoi2(s[0:2])
	m, ok2 := atoi2(s[3:5])
	if !ok1 || !ok2 || h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func parseRange(s string) (int, int, bool) {
	if len(s) != 11 || s[5] != '-' {
		return 0, 0, false
	}
	start, ok1 := parseClock(s[0:5])
	end, ok2 := parseClock(s[6:11])
	if !ok1 || !ok2 || end < start {
		return 0, 0, false
	}
	return start, end, true
}

func atoi2(s string) (int, bool) {
	if s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, false
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), true
}
