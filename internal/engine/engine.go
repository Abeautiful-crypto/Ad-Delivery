package engine

import (
	"sort"

	"github.com/shopspring/decimal"
)

// ContractCandidate 合约候选。
// service 层保证：只有 status=执行中 的合约才可能 Available=true；
// 达量（Lua 返回 -1）或待媒体确认的合约 Available=false（AC-13 / 铁律 3）。
type ContractCandidate struct {
	ContractID int64
	UnitID     int64
	Creative   Creative
	Available  bool
}

// StepTrace 记录六步链路每一步的处理情况，供投放诊断。
type StepTrace struct {
	Step  int
	Note  string
	Count int
}

// Winner 是竞价胜出者；合约胜出时 IsContract=true 且不做 eCPM 比价。
type Winner struct {
	ContractID int64
	UnitID     int64
	CampaignID int64
	AccountID  int64
	CreativeID int64
	ObjectKey  string
	LandingURL string
	ECPM       decimal.Decimal
	IsContract bool
}

// Result 是引擎的全部输出；第 6 步（曝光扣费）不在这里。
type Result struct {
	Winner           *Winner
	Eliminated       []Elimination
	Trace            []StepTrace
	Fallback         bool
	FallbackCreative Creative
	NoFillReason     string
}

// Chargeable 只有真实赢家才产生扣费；兜底不扣费、不写 consumption。
func (r Result) Chargeable() bool {
	return r.Winner != nil
}

// Run 执行六步链路的第 1~5 步，顺序固定不可调整：
// 1 定向过滤 → 2 底价过滤 → 3 eCPM 比价 → 4 选择赢家（先合约后竞价）→ 5 回传创意。
// 纯函数：入参即全部上下文，不读全局状态、不做 IO。
func Run(req BidRequest, slot Slot, cands []Candidate, contracts []ContractCandidate, cfg Config) Result {
	res := Result{Eliminated: []Elimination{}, Trace: []StepTrace{}}
	trace := func(step int, note string, count int) {
		res.Trace = append(res.Trace, StepTrace{Step: step, Note: note, Count: count})
	}

	// ---- 步骤 4 前置判断：合约优先池 ----
	// 命中合约时 ADX 候选不参与比价（bidding-engine.md §5），直接进入步骤 5 校验合约创意。
	for i := range contracts {
		cc := &contracts[i]
		if !cc.Available {
			res.Eliminated = append(res.Eliminated, Elimination{UnitID: cc.UnitID, Reason: ReasonContractExhausted})
			continue
		}
		if cc.Creative.Status != "LIVE" {
			res.Eliminated = append(res.Eliminated, Elimination{UnitID: cc.UnitID, Reason: ReasonNoValidCreative})
			continue
		}
		if cc.Creative.Width != slot.Width || cc.Creative.Height != slot.Height {
			res.Eliminated = append(res.Eliminated, Elimination{UnitID: cc.UnitID, Reason: ReasonSizeMismatch})
			continue
		}
		trace(1, "contract priority: adx candidates skipped", 0)
		trace(2, "floor filter skipped for contract", 0)
		trace(3, "ecpm comparison skipped for contract", 0)
		trace(4, "contract wins", 1)
		trace(5, "contract creative returned", 1)
		res.Trace = append(res.Trace, StepTrace{Step: 6, Note: "billing happens async in event pipeline", Count: 1})
		res.Winner = &Winner{
			ContractID: cc.ContractID,
			UnitID:     cc.UnitID,
			CreativeID: cc.Creative.ID,
			ObjectKey:  cc.Creative.ObjectKey,
			LandingURL: cc.Creative.LandingURL,
			IsContract: true,
		}
		return res
	}

	// ---- 步骤 1：定向过滤 ----
	survivors := make([]Candidate, 0, len(cands))
	for _, c := range cands {
		if pass, reason := Match(req, c); !pass {
			res.Eliminated = append(res.Eliminated, Elimination{UnitID: c.UnitID, Reason: reason})
			continue
		}
		survivors = append(survivors, c)
	}
	trace(1, "targeting filter", len(cands)-len(survivors))

	// ---- 步骤 2：底价过滤 ----
	floor := EffectiveFloor(cfg, slot)
	priced := make([]struct {
		c    Candidate
		ecpm decimal.Decimal
	}, 0, len(survivors))
	for _, c := range survivors {
		ecpm := c.ECPM(cfg) // 步骤 3 的换算在过滤时一并完成
		if !PassesFloor(ecpm, floor) {
			res.Eliminated = append(res.Eliminated, Elimination{UnitID: c.UnitID, Reason: ReasonBelowFloor, ECPM: ecpm})
			continue
		}
		priced = append(priced, struct {
			c    Candidate
			ecpm decimal.Decimal
		}{c, ecpm})
	}
	trace(2, "floor filter", len(survivors)-len(priced))

	// ---- 步骤 3：eCPM 比价（一价成交）----
	sort.SliceStable(priced, func(i, j int) bool {
		if !priced[i].ecpm.Equal(priced[j].ecpm) {
			return priced[i].ecpm.GreaterThan(priced[j].ecpm)
		}
		return priced[i].c.UnitID < priced[j].c.UnitID // 平级按 UnitID，保证可复现
	})
	trace(3, "ecpm ranking", len(priced))

	// ---- 步骤 4 + 5：选赢家并校验可回传创意 ----
	for _, p := range priced {
		found := false
		sizeOnly := false
		for _, cr := range p.c.Creatives {
			if cr.Status != "LIVE" {
				continue
			}
			if cr.Width != slot.Width || cr.Height != slot.Height {
				sizeOnly = true
				continue
			}
			trace(4, "winner selected by first price", 1)
			trace(5, "creative returned", 1)
			res.Trace = append(res.Trace, StepTrace{Step: 6, Note: "billing happens async in event pipeline", Count: 1})
			res.Winner = &Winner{
				UnitID:     p.c.UnitID,
				CampaignID: p.c.CampaignID,
				AccountID:  p.c.AccountID,
				CreativeID: cr.ID,
				ObjectKey:  cr.ObjectKey,
				LandingURL: cr.LandingURL,
				ECPM:       p.ecpm,
			}
			found = true
			break
		}
		if found {
			return res
		}
		reason := ReasonNoValidCreative
		if sizeOnly {
			reason = ReasonSizeMismatch
		}
		res.Eliminated = append(res.Eliminated, Elimination{UnitID: p.c.UnitID, Reason: reason, ECPM: p.ecpm})
	}
	trace(4, "no winner after creative check", 0)
	trace(5, "no creative to return", 0)

	// ---- 兜底：无赢家时不扣费 ----
	if cfg.EnableFallback {
		res.Fallback = true
		res.FallbackCreative = cfg.FallbackCreative
		res.Trace = append(res.Trace, StepTrace{Step: 6, Note: "fallback: no billing", Count: 1})
		return res
	}
	res.NoFillReason = "no_candidate"
	return res
}
