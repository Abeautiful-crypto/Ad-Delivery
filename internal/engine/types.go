package engine

import "github.com/shopspring/decimal"

// EliminationReason 淘汰原因枚举（bidding-engine.md §6），不允许自由文本。
type EliminationReason string

const (
	ReasonTargetingMismatch   EliminationReason = "targeting_mismatch"
	ReasonOutsideSchedule     EliminationReason = "outside_schedule"
	ReasonAccountInactive     EliminationReason = "account_inactive"
	ReasonInsufficientBalance EliminationReason = "insufficient_balance"
	ReasonBelowFloor          EliminationReason = "below_floor"
	ReasonNoValidCreative     EliminationReason = "no_valid_creative"
	ReasonSizeMismatch        EliminationReason = "size_mismatch"
	ReasonDailyCapReached     EliminationReason = "daily_cap_reached"
	ReasonMediaBlacklisted    EliminationReason = "media_blacklisted"
	ReasonContractExhausted   EliminationReason = "contract_exhausted"
)

// Valid 校验原因是否在固定枚举内。
func (r EliminationReason) Valid() bool {
	switch r {
	case ReasonTargetingMismatch, ReasonOutsideSchedule, ReasonAccountInactive,
		ReasonInsufficientBalance, ReasonBelowFloor, ReasonNoValidCreative,
		ReasonSizeMismatch, ReasonDailyCapReached, ReasonMediaBlacklisted,
		ReasonContractExhausted:
		return true
	}
	return false
}

// Targeting 六维定向；空维度表示不限。
type Targeting struct {
	Region    []string `json:"region"`
	TimeSlots []string `json:"time_slots"`
	Audience  []string `json:"audience"`
	Interest  []string `json:"interest"`
	Device    []string `json:"device"`
	Network   []string `json:"network"`
}

// Creative 引擎内创意快照，只关心能否回传。
type Creative struct {
	ID         int64
	Status     string // 仅 LIVE 可回传
	Width      int
	Height     int
	ObjectKey  string
	LandingURL string
}

// Candidate 是 service 层查好塞进来的候选，入参即全部上下文。
type Candidate struct {
	UnitID     int64
	CampaignID int64
	AccountID  int64
	BidType    string // CPM / CPC / oCPX
	Bid        decimal.Decimal

	Targeting Targeting

	AccountStatus  string // NORMAL 才可投
	AccountFrozen  bool
	AccountBalance decimal.Decimal

	DailyCap   decimal.Decimal
	DailySpent decimal.Decimal

	MediaBlacklisted bool

	Creatives []Creative
}

// BidRequest 是 C 端流量请求快照。
type BidRequest struct {
	SlotID   int64
	Region   string
	Time     string // "HH:MM"
	Device   string
	Network  string
	Interest string
	Audience string
}

// Slot 是广告位快照（engine 不感知 service 层类型）。
type Slot struct {
	ID         int64
	Width      int
	Height     int
	Mode       string // RTB / WATERFALL
	FloorPrice decimal.Decimal
}
