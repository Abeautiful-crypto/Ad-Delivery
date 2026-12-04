package service

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/shopspring/decimal"
)

var (
	ErrCampaignNotFound = errors.New("campaign not found")
	ErrUnitNotFound     = errors.New("unit not found")
	ErrCreativeNotFound = errors.New("creative not found")
	ErrInvalidBidType   = errors.New("bid type must be CPM, CPC or oCPX")
	ErrInvalidDailyCap  = errors.New("daily cap must be greater than zero")
)

// Campaign 只管预算 / 时段 / 目标，不掺定向（FR-A04）。
type Campaign struct {
	ID           int64
	AdvertiserID int64
	Name         string
	Budget       decimal.Decimal
	Target       string
	Status       string
}

// Targeting 是六维定向；任意一维不匹配即淘汰（FR-A07 / BR-03）。
type Targeting struct {
	Region    []string `json:"region"`
	TimeSlots []string `json:"time_slots"`
	Audience  []string `json:"audience"`
	Interest  []string `json:"interest"`
	Device    []string `json:"device"`
	Network   []string `json:"network"`
}

// AdUnit 是竞价最小单位（FR-A05 / A08）。
type AdUnit struct {
	ID         int64
	CampaignID int64
	Name       string
	Targeting  Targeting
	BidType    string
	Bid        decimal.Decimal
	DailyCap   decimal.Decimal
}

// Creative 是审核与展示的最小素材单位（FR-A06）。
type Creative struct {
	ID          int64
	UnitID      int64
	Name        string
	ObjectKey   string
	LandingURL  string
	AuditStatus string
}

// CampaignStore 抽象投放结构持久化。
type CampaignStore interface {
	SaveCampaign(ctx context.Context, c Campaign) (Campaign, error)
	GetCampaign(ctx context.Context, id int64) (Campaign, error)
	DeleteCampaign(ctx context.Context, id int64) error
	SaveUnit(ctx context.Context, u AdUnit) (AdUnit, error)
	GetUnit(ctx context.Context, id int64) (AdUnit, error)
	UnitsByCampaign(ctx context.Context, campaignID int64) []AdUnit
	SaveCreative(ctx context.Context, c Creative) (Creative, error)
	CreativesByUnit(ctx context.Context, unitID int64) []Creative
}

type memCampaignStore struct {
	mu        sync.Mutex
	campaigns map[int64]Campaign
	units     map[int64]AdUnit
	creatives map[int64]Creative
	nextC     int64
	nextU     int64
	nextR     int64
	timelines []Timeline
}

func NewInMemoryCampaignStore() CampaignStore {
	return &memCampaignStore{
		campaigns: map[int64]Campaign{},
		units:     map[int64]AdUnit{},
		creatives: map[int64]Creative{},
	}
}

func (m *memCampaignStore) SaveCampaign(ctx context.Context, c Campaign) (Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextC++
	c.ID = m.nextC
	m.campaigns[c.ID] = c
	return c, nil
}

func (m *memCampaignStore) GetCampaign(ctx context.Context, id int64) (Campaign, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.campaigns[id]
	if !ok {
		return Campaign{}, ErrCampaignNotFound
	}
	return c, nil
}

func (m *memCampaignStore) DeleteCampaign(ctx context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.campaigns[id]; !ok {
		return ErrCampaignNotFound
	}
	delete(m.campaigns, id)
	for uid, unit := range m.units {
		if unit.CampaignID != id {
			continue
		}
		delete(m.units, uid)
		for cid, creative := range m.creatives {
			if creative.UnitID == uid {
				delete(m.creatives, cid)
			}
		}
	}
	return nil
}

func (m *memCampaignStore) SaveUnit(ctx context.Context, u AdUnit) (AdUnit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextU++
	u.ID = m.nextU
	m.units[u.ID] = u
	return u, nil
}

func (m *memCampaignStore) GetUnit(ctx context.Context, id int64) (AdUnit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.units[id]
	if !ok {
		return AdUnit{}, ErrUnitNotFound
	}
	return u, nil
}

func (m *memCampaignStore) UnitsByCampaign(ctx context.Context, campaignID int64) []AdUnit {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []AdUnit{}
	for _, u := range m.units {
		if u.CampaignID == campaignID {
			out = append(out, u)
		}
	}
	return out
}

func (m *memCampaignStore) SaveCreative(ctx context.Context, c Creative) (Creative, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextR++
	c.ID = m.nextR
	m.creatives[c.ID] = c
	return c, nil
}

func (m *memCampaignStore) CreativesByUnit(ctx context.Context, unitID int64) []Creative {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Creative{}
	for _, c := range m.creatives {
		if c.UnitID == unitID {
			out = append(out, c)
		}
	}
	return out
}

// CampaignService 编排计划 / 单元 / 创意，并保证父子关系完整。
type CampaignService struct {
	store    CampaignStore
	accounts *AccountService
}

func NewCampaignService(store CampaignStore, accounts *AccountService) *CampaignService {
	return &CampaignService{store: store, accounts: accounts}
}

// CreateCampaign 校验预算与广告主余额后才创建（余额不足被拒）。
func (s *CampaignService) CreateCampaign(ctx context.Context, advertiserID int64, name string, budget decimal.Decimal) (Campaign, error) {
	if !budget.IsPositive() {
		return Campaign{}, ErrInvalidAmount
	}
	if s.accounts != nil {
		if err := s.accounts.CheckBudget(ctx, advertiserID, budget); err != nil {
			return Campaign{}, err
		}
	}
	return s.store.SaveCampaign(ctx, Campaign{
		AdvertiserID: advertiserID,
		Name:         name,
		Budget:       budget,
		Status:       "DRAFT",
	})
}

// CreateUnit 只在计划存在时创建单元。
func (s *CampaignService) CreateUnit(ctx context.Context, campaignID int64, name string, targeting Targeting, bidType string, bid, dailyCap decimal.Decimal) (AdUnit, error) {
	if _, err := s.store.GetCampaign(ctx, campaignID); err != nil {
		return AdUnit{}, err
	}
	switch bidType {
	case "CPM", "CPC", "oCPX":
	default:
		return AdUnit{}, ErrInvalidBidType
	}
	if !dailyCap.IsPositive() {
		return AdUnit{}, ErrInvalidDailyCap
	}
	return s.store.SaveUnit(ctx, AdUnit{
		CampaignID: campaignID,
		Name:       name,
		Targeting:  targeting,
		BidType:    bidType,
		Bid:        bid,
		DailyCap:   dailyCap,
	})
}

// CreateCreative 只在单元存在时创建创意。
func (s *CampaignService) CreateCreative(ctx context.Context, unitID int64, name, objectKey, landingURL string) (Creative, error) {
	if _, err := s.store.GetUnit(ctx, unitID); err != nil {
		return Creative{}, err
	}
	return s.store.SaveCreative(ctx, Creative{
		UnitID:      unitID,
		Name:        name,
		ObjectKey:   objectKey,
		LandingURL:  landingURL,
		AuditStatus: "PENDING_MACHINE",
	})
}

// Get 读取计划（供 handler 做归属校验）。
func (s *CampaignService) Get(ctx context.Context, id int64) (Campaign, error) {
	return s.store.GetCampaign(ctx, id)
}

// DeleteCampaign 级联删除单元与创意，避免孤儿资源。
func (s *CampaignService) DeleteCampaign(ctx context.Context, id int64) error {
	return s.store.DeleteCampaign(ctx, id)
}

// EnsureNoOrphans 返回计划下仍存在的单元/创意数，用于级联一致性断言。
func (s *CampaignService) EnsureNoOrphans(ctx context.Context, campaignID int64) (int, int, error) {
	if _, err := s.store.GetCampaign(ctx, campaignID); err != nil {
		return 0, 0, err
	}
	units := s.store.UnitsByCampaign(ctx, campaignID)
	creatives := 0
	for _, u := range units {
		creatives += len(s.store.CreativesByUnit(ctx, u.ID))
	}
	return len(units), creatives, nil
}

// String 辅助错误展示。
func (c Campaign) String() string {
	return fmt.Sprintf("campaign#%d %s", c.ID, c.Name)
}
