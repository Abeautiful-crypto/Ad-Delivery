package service

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/shopspring/decimal"
)

var (
	ErrSlotNotFound    = errors.New("slot not found")
	ErrInvalidSlotMode = errors.New("slot mode must be RTB or WATERFALL")
	ErrInvalidSlotSize = errors.New("slot size must be positive")
	ErrNegativeFloor   = errors.New("floor price must be >= 0")
	ErrNotWaterfall    = errors.New("waterfall order only applies to WATERFALL slots")
)

// SlotMode 广告位流量模式：竞价（RTB）或瀑布流（WATERFALL），不允许第三种。
type SlotMode string

const (
	SlotModeRTB       SlotMode = "RTB"
	SlotModeWaterfall SlotMode = "WATERFALL"
)

// Slot 是媒体侧广告位：尺寸、底价、模式三要素齐备（FR-M02 / FR-M04）。
type Slot struct {
	ID                int64
	MediaID           int64
	Name              string
	Width             int
	Height            int
	FloorPrice        decimal.Decimal
	Mode              SlotMode
	Waterfall         []int64 // 瀑布流预设询问顺序（单元 ID），按序询问而非比价
	FallbackObjectKey string  // 公益兜底创意
}

// SlotStore 抽象广告位持久化。
type SlotStore interface {
	Save(ctx context.Context, slot *Slot) error
	Get(ctx context.Context, id int64) (Slot, error)
	UpdateFloor(ctx context.Context, id int64, floor decimal.Decimal) error
	SetWaterfall(ctx context.Context, id int64, order []int64) error
}

type memSlotStore struct {
	mu    sync.Mutex
	slots map[int64]Slot
	next  int64
}

func NewInMemorySlotStore() SlotStore {
	return &memSlotStore{slots: map[int64]Slot{}}
}

func (m *memSlotStore) Save(ctx context.Context, slot *Slot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	slot.ID = m.next
	m.slots[slot.ID] = *slot
	return nil
}

func (m *memSlotStore) Get(ctx context.Context, id int64) (Slot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	slot, ok := m.slots[id]
	if !ok {
		return Slot{}, ErrSlotNotFound
	}
	return slot, nil
}

func (m *memSlotStore) UpdateFloor(ctx context.Context, id int64, floor decimal.Decimal) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	slot, ok := m.slots[id]
	if !ok {
		return ErrSlotNotFound
	}
	slot.FloorPrice = floor
	m.slots[id] = slot
	return nil
}

func (m *memSlotStore) SetWaterfall(ctx context.Context, id int64, order []int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	slot, ok := m.slots[id]
	if !ok {
		return ErrSlotNotFound
	}
	slot.Waterfall = append([]int64(nil), order...)
	m.slots[id] = slot
	return nil
}

// SlotService 编排广告位注册与底价调整。
// 底价不缓存：改完立即落库，下一次竞价读取到的就是新值（铁律 7 / AC-06）。
type SlotService struct {
	store SlotStore
}

func NewSlotService(store SlotStore) *SlotService {
	return &SlotService{store: store}
}

func (s *SlotService) Create(ctx context.Context, mediaID int64, name string, width, height int, floor decimal.Decimal, mode SlotMode) (Slot, error) {
	if width <= 0 || height <= 0 {
		return Slot{}, ErrInvalidSlotSize
	}
	if floor.IsNegative() {
		return Slot{}, ErrNegativeFloor
	}
	switch mode {
	case SlotModeRTB, SlotModeWaterfall:
	default:
		return Slot{}, ErrInvalidSlotMode
	}
	slot := Slot{
		MediaID:    mediaID,
		Name:       name,
		Width:      width,
		Height:     height,
		FloorPrice: floor,
		Mode:       mode,
	}
	if err := s.store.Save(ctx, &slot); err != nil {
		return Slot{}, err
	}
	return slot, nil
}

// UpdateFloorPrice 调整底价：写入即生效，不存在缓存延迟。
func (s *SlotService) UpdateFloorPrice(ctx context.Context, id int64, floor decimal.Decimal) error {
	if floor.IsNegative() {
		return ErrNegativeFloor
	}
	return s.store.UpdateFloor(ctx, id, floor)
}

// SetWaterfallOrder 仅为瀑布流模式广告位设置预设询问顺序。
func (s *SlotService) SetWaterfallOrder(ctx context.Context, id int64, order []int64) error {
	slot, err := s.store.Get(ctx, id)
	if err != nil {
		return err
	}
	if slot.Mode != SlotModeWaterfall {
		return ErrNotWaterfall
	}
	return s.store.SetWaterfall(ctx, id, order)
}

func (s *SlotService) Get(ctx context.Context, id int64) (Slot, error) {
	slot, err := s.store.Get(ctx, id)
	if err != nil {
		return Slot{}, fmt.Errorf("slot %d: %w", id, err)
	}
	return slot, nil
}
