package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/yunhesheng/ad-delivery/internal/engine"
	"github.com/yunhesheng/ad-delivery/internal/model"
)

var (
	ErrForbiddenRole     = errors.New("role not allowed for this contract action")
	ErrContractNotFound  = errors.New("contract not found")
	ErrInvalidLockCount  = errors.New("lock count must be positive")
	ErrContractNotActive = errors.New("contract not executing or exhausted")
	ErrContractExhausted = errors.New("contract lock count reached")
)

// Contract 是三方合约：广告主发起、媒体确认、平台监督（FR-A12 / FR-M06 / FR-P04）。
type Contract struct {
	ID           int64
	AdvertiserID int64
	MediaID      int64
	SlotID       int64
	LockCount    int64
	Delivered    int64
	Status       model.ContractStatus
	Exhausted    bool // 当日达量后置位，流量释放回 ADX
}

// DeliverCounter 抽象 Redis Lua 计数（internal/store.ContractCounter 满足该接口）。
type DeliverCounter interface {
	Deliver(ctx context.Context, contractID string, lockCount int64, ttl time.Duration) (int64, error)
}

// ContractStore 抽象合约持久化。
type ContractStore interface {
	Save(ctx context.Context, c *Contract) error
	Get(ctx context.Context, id int64) (Contract, error)
	Update(ctx context.Context, c Contract) error
	BySlot(ctx context.Context, slotID int64) []Contract
}

type memContractStore struct {
	mu    sync.Mutex
	items map[int64]Contract
	next  int64
}

func NewInMemoryContractStore() ContractStore {
	return &memContractStore{items: map[int64]Contract{}}
}

func (m *memContractStore) Save(ctx context.Context, c *Contract) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	c.ID = m.next
	m.items[c.ID] = *c
	return nil
}

func (m *memContractStore) Get(ctx context.Context, id int64) (Contract, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.items[id]
	if !ok {
		return Contract{}, ErrContractNotFound
	}
	return c, nil
}

func (m *memContractStore) Update(ctx context.Context, c Contract) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.items[c.ID]; !ok {
		return ErrContractNotFound
	}
	m.items[c.ID] = c
	return nil
}

func (m *memContractStore) BySlot(ctx context.Context, slotID int64) []Contract {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Contract{}
	for _, c := range m.items {
		if c.SlotID == slotID {
			out = append(out, c)
		}
	}
	return out
}

// ContractService 编排合约创建、媒体确认与优先池交付计数。
type ContractService struct {
	store   ContractStore
	counter DeliverCounter
	ttl     time.Duration
}

func NewContractService(store ContractStore, counter DeliverCounter) *ContractService {
	return &ContractService{store: store, counter: counter, ttl: 24 * time.Hour}
}

// Create 由广告主发起合约：初始状态待媒体确认，不占用任何流量（AC-13）。
// 平台没有发起合约的入口：role 必须是 ADVERTISER。
func (s *ContractService) Create(ctx context.Context, role string, advertiserID, mediaID, slotID, lockCount int64) (Contract, error) {
	if role != "ADVERTISER" {
		return Contract{}, ErrForbiddenRole
	}
	if lockCount <= 0 {
		return Contract{}, ErrInvalidLockCount
	}
	c := Contract{
		AdvertiserID: advertiserID,
		MediaID:      mediaID,
		SlotID:       slotID,
		LockCount:    lockCount,
		Status:       model.ContractPendingConfirm,
	}
	if err := s.store.Save(ctx, &c); err != nil {
		return Contract{}, err
	}
	return c, nil
}

// Confirm 媒体确认合约：待确认 → 执行中，进入优先流量池。
func (s *ContractService) Confirm(ctx context.Context, contractID, mediaID int64) (Contract, error) {
	c, err := s.store.Get(ctx, contractID)
	if err != nil {
		return Contract{}, err
	}
	if c.MediaID != mediaID {
		return Contract{}, ErrForbiddenRole
	}
	if err := model.TransitionContract(c.Status, model.ContractExecuting); err != nil {
		return Contract{}, err
	}
	c.Status = model.ContractExecuting
	c.Exhausted = false
	if err := s.store.Update(ctx, c); err != nil {
		return Contract{}, err
	}
	return c, nil
}

// DeliverOnce 尝试占用一次合约交付额度。
// 余量判断与递增在同一个 Lua 脚本里完成；达量返回 ErrContractExhausted 并置位释放回 ADX。
func (s *ContractService) DeliverOnce(ctx context.Context, contractID int64) (int64, error) {
	c, err := s.store.Get(ctx, contractID)
	if err != nil {
		return 0, err
	}
	if c.Status != model.ContractExecuting || c.Exhausted {
		return -1, ErrContractNotActive
	}
	n, err := s.counter.Deliver(ctx, strconv.FormatInt(contractID, 10), c.LockCount, s.ttl)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		c.Exhausted = true // 达量：立即释放回 ADX，不重试不等待
		if err := s.store.Update(ctx, c); err != nil {
			return 0, err
		}
		return -1, ErrContractExhausted
	}
	c.Delivered = n
	if err := s.store.Update(ctx, c); err != nil {
		return 0, err
	}
	return n, nil
}

// Available 合约是否可进优先池：执行中且未达量。待媒体确认的合约一条流量都不占。
func (s *ContractService) Available(ctx context.Context, contractID int64) (bool, error) {
	c, err := s.store.Get(ctx, contractID)
	if err != nil {
		return false, err
	}
	return c.Status == model.ContractExecuting && !c.Exhausted, nil
}

// EngineCandidates 把某个广告位下的执行中合约转成引擎入参。
func (s *ContractService) EngineCandidates(ctx context.Context, slotID int64, creative func(Contract) engine.Creative) ([]engine.ContractCandidate, error) {
	contracts := s.store.BySlot(ctx, slotID)
	out := make([]engine.ContractCandidate, 0, len(contracts))
	for _, c := range contracts {
		avail := c.Status == model.ContractExecuting && !c.Exhausted
		out = append(out, engine.ContractCandidate{
			ContractID: c.ID,
			UnitID:     c.ID, // 合约候选在引擎内以合约 ID 标识
			Creative:   creative(c),
			Available:  avail,
		})
	}
	return out, nil
}

func (s *ContractService) Get(ctx context.Context, id int64) (Contract, error) {
	c, err := s.store.Get(ctx, id)
	if err != nil {
		return Contract{}, fmt.Errorf("contract %d: %w", id, err)
	}
	return c, nil
}
