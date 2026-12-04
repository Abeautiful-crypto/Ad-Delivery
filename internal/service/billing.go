package service

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/shopspring/decimal"
)

var ErrInvalidRatio = errors.New("share ratios must sum to exactly 1")

// ShareRatio 分账比例快照：扣费瞬间固化，之后改比例不影响历史流水（铁律 6、12）。
type ShareRatio struct {
	AdvertiserShare decimal.Decimal
	PlatformShare   decimal.Decimal
	MediaShare      decimal.Decimal
}

func (r ShareRatio) Validate() error {
	one := decimal.NewFromInt(1)
	sum := r.AdvertiserShare.Add(r.PlatformShare).Add(r.MediaShare)
	if !sum.Equal(one) {
		return ErrInvalidRatio
	}
	return nil
}

// Consumption 是消费流水：只增不改，无 UPDATE / DELETE 路径。
type Consumption struct {
	ID               int64
	RequestID        string
	EventType        string
	UnitID           int64
	CreativeID       int64
	Charge           decimal.Decimal
	RatioSnapshot    ShareRatio
	AdvertiserAmount decimal.Decimal
	PlatformAmount   decimal.Decimal
	MediaAmount      decimal.Decimal
}

// BillingStore 抽象只增流水存储。
type BillingStore interface {
	Append(ctx context.Context, c *Consumption) error
	List(ctx context.Context) []Consumption
}

type memBillingStore struct {
	mu   sync.Mutex
	rows []Consumption
	next int64
}

func NewInMemoryBillingStore() BillingStore {
	return &memBillingStore{}
}

func (m *memBillingStore) Append(ctx context.Context, c *Consumption) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	c.ID = m.next
	m.rows = append(m.rows, *c)
	return nil
}

func (m *memBillingStore) List(ctx context.Context) []Consumption {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Consumption, len(m.rows))
	copy(out, m.rows)
	return out
}

// RatioProvider 在扣费瞬间读取当前生效的分账比例。
type RatioProvider func(ctx context.Context) (ShareRatio, error)

// BillingService 消费扣费与三方分账。
type BillingService struct {
	store BillingStore
	ratio RatioProvider
}

func NewBillingService(store BillingStore, ratio RatioProvider) *BillingService {
	return &BillingService{store: store, ratio: ratio}
}

// Charge 扣费并在同一瞬间固化分账快照。
func (s *BillingService) Charge(ctx context.Context, requestID, eventType string, unitID, creativeID int64, charge decimal.Decimal) (Consumption, error) {
	if charge.IsNegative() {
		return Consumption{}, ErrInvalidAmount
	}
	ratio, err := s.ratio(ctx)
	if err != nil {
		return Consumption{}, err
	}
	if err := ratio.Validate(); err != nil {
		return Consumption{}, err
	}
	row := Consumption{
		RequestID:        requestID,
		EventType:        eventType,
		UnitID:           unitID,
		CreativeID:       creativeID,
		Charge:           charge,
		RatioSnapshot:    ratio,
		AdvertiserAmount: charge.Mul(ratio.AdvertiserShare),
		PlatformAmount:   charge.Mul(ratio.PlatformShare),
		MediaAmount:      charge.Mul(ratio.MediaShare),
	}
	if err := s.store.Append(ctx, &row); err != nil {
		return Consumption{}, err
	}
	return row, nil
}

// SumBy 返回各分账列的总和，供结算与报表核对。
func (s *BillingService) SumBy(ctx context.Context, pick func(Consumption) decimal.Decimal) decimal.Decimal {
	sum := decimal.Zero
	for _, row := range s.store.List(ctx) {
		sum = sum.Add(pick(row))
	}
	return sum
}

func (s *BillingService) Rows(ctx context.Context) []Consumption {
	return s.store.List(ctx)
}

func (c Consumption) String() string {
	return fmt.Sprintf("consumption#%d %s %s", c.ID, c.RequestID, c.Charge)
}
