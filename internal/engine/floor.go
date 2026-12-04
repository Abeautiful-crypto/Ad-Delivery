package engine

import "github.com/shopspring/decimal"

// Elimination 是一次竞价里某个落选候选的记录，供投放诊断展示。
type Elimination struct {
	UnitID int64
	Reason EliminationReason
	ECPM   decimal.Decimal
}

// EffectiveFloor 底价 = max(平台底价, 广告位底价)，两个都必须读（铁律 7）。
func EffectiveFloor(cfg Config, slot Slot) decimal.Decimal {
	return decimal.Max(cfg.PlatformFloor, slot.FloorPrice)
}

// PassesFloor 等于底价通过（>=），小于才淘汰。
func PassesFloor(ecpm, floor decimal.Decimal) bool {
	return ecpm.GreaterThanOrEqual(floor)
}

// WaterfallSelect 瀑布流模式：按预设顺序逐个询问，第一个通过定向与底价的即胜出。
// 与 RTB 的关键差异：不做 eCPM 比价，顺序即优先级（BR-13）。
func WaterfallSelect(req BidRequest, slot Slot, order []int64, byID map[int64]Candidate, cfg Config) (*Candidate, []Elimination) {
	floor := EffectiveFloor(cfg, slot)
	eliminated := []Elimination{}
	for _, id := range order {
		c, ok := byID[id]
		if !ok {
			continue
		}
		if pass, reason := Match(req, c); !pass {
			eliminated = append(eliminated, Elimination{UnitID: c.UnitID, Reason: reason})
			continue
		}
		ecpm := c.ECPM(cfg)
		if !PassesFloor(ecpm, floor) {
			eliminated = append(eliminated, Elimination{UnitID: c.UnitID, Reason: ReasonBelowFloor, ECPM: ecpm})
			continue
		}
		winner := c
		return &winner, eliminated
	}
	return nil, eliminated
}
