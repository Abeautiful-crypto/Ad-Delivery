package engine

import "github.com/shopspring/decimal"

// Config 是引擎的全部可调参数，由 service 层装配后传入。
// pCTR/pCVR 必须来自这里（需求 §8.2 待确认口径），禁止写死在函数内。
type Config struct {
	PCTR             decimal.Decimal // 预估点击率
	PCVR             decimal.Decimal // 预估转化率
	PlatformFloor    decimal.Decimal // 平台底价
	EnableFallback   bool
	FallbackCreative Creative // 公益兜底创意
}

var thousand = decimal.NewFromInt(1000)

// ECPM 把三种计费方式归一到 eCPM（bidding-engine.md §3 / BR-14）。
// 未知计费类型返回 0，不 panic；结果保留 4 位小数。
func (c Candidate) ECPM(cfg Config) decimal.Decimal {
	var v decimal.Decimal
	switch c.BidType {
	case "CPM":
		v = c.Bid
	case "CPC":
		v = c.Bid.Mul(cfg.PCTR).Mul(thousand)
	case "oCPX":
		v = c.Bid.Mul(cfg.PCTR).Mul(cfg.PCVR).Mul(thousand)
	default:
		return decimal.Zero
	}
	return v.Round(4)
}
