package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/yunhesheng/ad-delivery/internal/model"
	"github.com/yunhesheng/ad-delivery/internal/service"
)

// ContractStore 是 service.ContractStore 的 MySQL 实现。
// 优先池判定只看 status='执行中' 且 delivered < lock_count，由 service 层负责，本层只如实存取。
type ContractStore struct {
	db *sql.DB
}

func NewContractStore(db *sql.DB) *ContractStore {
	return &ContractStore{db: db}
}

func (s *ContractStore) ready() error {
	if s == nil || s.db == nil {
		return errors.New("mysqlstore: contract store not initialized")
	}
	return nil
}

func (s *ContractStore) Save(ctx context.Context, c *service.Contract) error {
	if err := s.ready(); err != nil {
		return err
	}
	status := string(c.Status)
	if status == "" {
		status = "PENDING_MEDIA"
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO contract (advertiser_id, campaign_id, media_id, slot_id, lock_count, delivered, status, exhausted)
		 VALUES (?, NULL, ?, ?, ?, ?, ?, ?)`,
		c.AdvertiserID, c.MediaID, c.SlotID, c.LockCount, c.Delivered, status, c.Exhausted)
	if err != nil {
		return fmt.Errorf("insert contract: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("contract last insert id: %w", err)
	}
	c.ID = id
	c.Status = model.ContractStatus(status)
	return nil
}

func (s *ContractStore) Get(ctx context.Context, id int64) (service.Contract, error) {
	if err := s.ready(); err != nil {
		return service.Contract{}, err
	}
	var (
		c      service.Contract
		status string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, advertiser_id, media_id, slot_id, lock_count, delivered, status, exhausted
		   FROM contract WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&c.ID, &c.AdvertiserID, &c.MediaID, &c.SlotID, &c.LockCount, &c.Delivered, &status, &c.Exhausted)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Contract{}, service.ErrContractNotFound
	}
	if err != nil {
		return service.Contract{}, fmt.Errorf("query contract: %w", err)
	}
	c.Status = model.ContractStatus(status)
	return c, nil
}

func (s *ContractStore) Update(ctx context.Context, c service.Contract) error {
	if err := s.ready(); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE contract SET lock_count = ?, delivered = ?, status = ?, exhausted = ?
		  WHERE id = ? AND deleted_at IS NULL`,
		c.LockCount, c.Delivered, string(c.Status), c.Exhausted, c.ID)
	if err != nil {
		return fmt.Errorf("update contract: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("contract rows affected: %w", err)
	}
	if n == 0 {
		return service.ErrContractNotFound
	}
	return nil
}

// BySlot 接口无 error，查询失败返回空切片（与内存实现一致）。
func (s *ContractStore) BySlot(ctx context.Context, slotID int64) []service.Contract {
	if s.ready() != nil {
		return []service.Contract{}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, advertiser_id, media_id, slot_id, lock_count, delivered, status, exhausted
		   FROM contract WHERE slot_id = ? AND deleted_at IS NULL ORDER BY id`, slotID)
	if err != nil {
		return []service.Contract{}
	}
	defer func() { _ = rows.Close() }()

	out := []service.Contract{}
	for rows.Next() {
		var (
			c      service.Contract
			status string
		)
		if err := rows.Scan(&c.ID, &c.AdvertiserID, &c.MediaID, &c.SlotID, &c.LockCount, &c.Delivered, &status, &c.Exhausted); err != nil {
			return []service.Contract{}
		}
		c.Status = model.ContractStatus(status)
		out = append(out, c)
	}
	return out
}
