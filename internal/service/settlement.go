package service

import (
	"context"
	"errors"
	"sync"

	"github.com/shopspring/decimal"
)

var (
	ErrUnitNotMapped      = errors.New("unit not mapped to media")
	ErrSettlementNotFound = errors.New("settlement not found")
)

// Settlement 是媒体结算单：同 media_id + period 唯一（UNIQUE 约束，铁律 11）。
type Settlement struct {
	ID               int64
	MediaID          int64
	Period           string // 如 "2026-12-04"
	MediaAmount      decimal.Decimal
	PlatformAmount   decimal.Decimal
	ConsumptionCount int64
}

// SettlementStore 抽象结算单持久化，唯一键 (media_id, period)。
type SettlementStore interface {
	Save(ctx context.Context, s *Settlement) (bool, error) // 返回 false 表示已存在（唯一键冲突）
	Exists(ctx context.Context, mediaID int64, period string) (bool, error)
	Get(ctx context.Context, mediaID int64, period string) (Settlement, error)
}

type memSettlementStore struct {
	mu   sync.Mutex
	rows []Settlement
	next int64
}

func NewInMemorySettlementStore() SettlementStore {
	return &memSettlementStore{}
}

func (m *memSettlementStore) Save(ctx context.Context, s *Settlement) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range m.rows {
		if row.MediaID == s.MediaID && row.Period == s.Period {
			*s = row
			return false, nil // 唯一键冲突：不产出第二张
		}
	}
	m.next++
	s.ID = m.next
	m.rows = append(m.rows, *s)
	return true, nil
}

func (m *memSettlementStore) Exists(ctx context.Context, mediaID int64, period string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range m.rows {
		if row.MediaID == mediaID && row.Period == period {
			return true, nil
		}
	}
	return false, nil
}

func (m *memSettlementStore) Get(ctx context.Context, mediaID int64, period string) (Settlement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range m.rows {
		if row.MediaID == mediaID && row.Period == period {
			return row, nil
		}
	}
	return Settlement{}, ErrSettlementNotFound
}

// MediaResolver 把消费流水中的单元映射到媒体（unit → media 归属）。
type MediaResolver func(ctx context.Context, unitID int64) (int64, error)

// SettlementService 定时生成结算单：金额 = Σ(消费 × 扣费瞬间快照比例)。
type SettlementService struct {
	store    SettlementStore
	billing  *BillingService
	resolver MediaResolver
}

func NewSettlementService(store SettlementStore, billing *BillingService, resolver MediaResolver) *SettlementService {
	return &SettlementService{store: store, billing: billing, resolver: resolver}
}

// RunPeriod 对指定周期生成/复取结算单；重跑幂等：已存在则直接返回第一张。
func (s *SettlementService) RunPeriod(ctx context.Context, period string) ([]Settlement, error) {
	amounts := map[int64]*struct {
		media    decimal.Decimal
		platform decimal.Decimal
		count    int64
	}{}

	for _, row := range s.billing.Rows(ctx) {
		mediaID, err := s.resolver(ctx, row.UnitID)
		if err != nil {
			return nil, err
		}
		agg, ok := amounts[mediaID]
		if !ok {
			agg = &struct {
				media    decimal.Decimal
				platform decimal.Decimal
				count    int64
			}{media: decimal.Zero, platform: decimal.Zero}
			amounts[mediaID] = agg
		}
		agg.media = agg.media.Add(row.MediaAmount)
		agg.platform = agg.platform.Add(row.PlatformAmount)
		agg.count++
	}

	out := []Settlement{}
	for mediaID, agg := range amounts {
		exists, err := s.store.Exists(ctx, mediaID, period)
		if err != nil {
			return nil, err
		}
		if exists {
			row, err := s.store.Get(ctx, mediaID, period)
			if err != nil {
				return nil, err
			}
			out = append(out, row)
			continue
		}
		settlement := Settlement{
			MediaID:          mediaID,
			Period:           period,
			MediaAmount:      agg.media,
			PlatformAmount:   agg.platform,
			ConsumptionCount: agg.count,
		}
		created, err := s.store.Save(ctx, &settlement)
		if err != nil {
			return nil, err
		}
		_ = created // false 说明并发下另一任务已生成，Save 已回填既有行
		out = append(out, settlement)
	}
	return out, nil
}
