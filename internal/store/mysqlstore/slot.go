package mysqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
	"github.com/yunhesheng/ad-delivery/internal/service"
)

// 数据库存的是行业通用枚举 AUCTION/WATERFALL，领域层用 RTB/WATERFALL，转换只在本层做。
const (
	dbModeAuction   = "AUCTION"
	dbModeWaterfall = "WATERFALL"
)

func toDBMode(m service.SlotMode) string {
	if m == service.SlotModeWaterfall {
		return dbModeWaterfall
	}
	return dbModeAuction
}

func fromDBMode(m string) service.SlotMode {
	if m == dbModeWaterfall {
		return service.SlotModeWaterfall
	}
	return service.SlotModeRTB
}

// SlotStore 是 service.SlotStore 的 MySQL 实现。
// 底价不缓存：改完立即落库，下一次竞价读到的就是新值（铁律 7）。
type SlotStore struct {
	db *sql.DB
}

func NewSlotStore(db *sql.DB) *SlotStore {
	return &SlotStore{db: db}
}

func (s *SlotStore) ready() error {
	if s == nil || s.db == nil {
		return errors.New("mysqlstore: slot store not initialized")
	}
	return nil
}

func (s *SlotStore) Save(ctx context.Context, slot *service.Slot) error {
	if err := s.ready(); err != nil {
		return err
	}
	waterfall, err := json.Marshal(slot.Waterfall)
	if err != nil {
		return fmt.Errorf("marshal waterfall: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO media_slot (media_id, name, width, height, size, floor_price, mode, status, waterfall_json, fallback_object_key)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 'ACTIVE', ?, ?)`,
		slot.MediaID, slot.Name, slot.Width, slot.Height,
		fmt.Sprintf("%dx%d", slot.Width, slot.Height),
		slot.FloorPrice, toDBMode(slot.Mode), string(waterfall), slot.FallbackObjectKey)
	if err != nil {
		return fmt.Errorf("insert media_slot: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("slot last insert id: %w", err)
	}
	slot.ID = id
	return nil
}

func (s *SlotStore) Get(ctx context.Context, id int64) (service.Slot, error) {
	if err := s.ready(); err != nil {
		return service.Slot{}, err
	}
	var (
		slot      service.Slot
		mode      string
		waterfall sql.NullString
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, media_id, name, width, height, floor_price, mode, waterfall_json, fallback_object_key
		   FROM media_slot WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&slot.ID, &slot.MediaID, &slot.Name, &slot.Width, &slot.Height,
			&slot.FloorPrice, &mode, &waterfall, &slot.FallbackObjectKey)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Slot{}, service.ErrSlotNotFound
	}
	if err != nil {
		return service.Slot{}, fmt.Errorf("query media_slot: %w", err)
	}
	slot.Mode = fromDBMode(mode)
	if waterfall.Valid && waterfall.String != "" {
		if err := json.Unmarshal([]byte(waterfall.String), &slot.Waterfall); err != nil {
			return service.Slot{}, fmt.Errorf("unmarshal waterfall: %w", err)
		}
	}
	return slot, nil
}

func (s *SlotStore) UpdateFloor(ctx context.Context, id int64, floor decimal.Decimal) error {
	if err := s.ready(); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE media_slot SET floor_price = ? WHERE id = ? AND deleted_at IS NULL`, floor, id)
	if err != nil {
		return fmt.Errorf("update floor_price: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("slot rows affected: %w", err)
	}
	if n == 0 {
		return service.ErrSlotNotFound
	}
	return nil
}

func (s *SlotStore) SetWaterfall(ctx context.Context, id int64, order []int64) error {
	if err := s.ready(); err != nil {
		return err
	}
	if order == nil {
		order = []int64{}
	}
	waterfall, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("marshal waterfall: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE media_slot SET waterfall_json = ? WHERE id = ? AND deleted_at IS NULL`, string(waterfall), id)
	if err != nil {
		return fmt.Errorf("update waterfall: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("slot rows affected: %w", err)
	}
	if n == 0 {
		return service.ErrSlotNotFound
	}
	return nil
}
