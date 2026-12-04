package mysqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/yunhesheng/ad-delivery/internal/service"
)

// CampaignStore 是 service.CampaignStore 的 MySQL 实现。
type CampaignStore struct {
	db *sql.DB
}

// NewCampaignStore 注入连接池；db 为 nil 时所有方法返回错误而非 panic。
func NewCampaignStore(db *sql.DB) *CampaignStore {
	return &CampaignStore{db: db}
}

func (s *CampaignStore) ready() error {
	if s == nil || s.db == nil {
		return errors.New("mysqlstore: campaign store not initialized")
	}
	return nil
}

func (s *CampaignStore) SaveCampaign(ctx context.Context, c service.Campaign) (service.Campaign, error) {
	if err := s.ready(); err != nil {
		return service.Campaign{}, err
	}
	status := c.Status
	if status == "" {
		status = "DRAFT"
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO campaign (advertiser_id, name, budget, target, status) VALUES (?, ?, ?, NULLIF(?, ''), ?)`,
		c.AdvertiserID, c.Name, c.Budget, c.Target, status)
	if err != nil {
		return service.Campaign{}, fmt.Errorf("insert campaign: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return service.Campaign{}, fmt.Errorf("campaign last insert id: %w", err)
	}
	c.ID = id
	c.Status = status
	return c, nil
}

func (s *CampaignStore) GetCampaign(ctx context.Context, id int64) (service.Campaign, error) {
	if err := s.ready(); err != nil {
		return service.Campaign{}, err
	}
	var (
		c      service.Campaign
		target sql.NullString
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, advertiser_id, name, budget, target, status
		   FROM campaign WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&c.ID, &c.AdvertiserID, &c.Name, &c.Budget, &target, &c.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Campaign{}, service.ErrCampaignNotFound
	}
	if err != nil {
		return service.Campaign{}, fmt.Errorf("query campaign: %w", err)
	}
	c.Target = target.String
	return c, nil
}

// DeleteCampaign 软删除计划，并级联软删除其单元与创意（与内存实现语义一致）。
func (s *CampaignStore) DeleteCampaign(ctx context.Context, id int64) error {
	if err := s.ready(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete campaign: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var got int64
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM campaign WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&got)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrCampaignNotFound
	}
	if err != nil {
		return fmt.Errorf("lock campaign: %w", err)
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE creative c JOIN ad_unit u ON c.unit_id = u.id
		    SET c.deleted_at = NOW(3)
		  WHERE u.campaign_id = ? AND c.deleted_at IS NULL`, id); err != nil {
		return fmt.Errorf("soft delete creatives: %w", err)
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE ad_unit SET deleted_at = NOW(3) WHERE campaign_id = ? AND deleted_at IS NULL`, id); err != nil {
		return fmt.Errorf("soft delete units: %w", err)
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE campaign SET deleted_at = NOW(3) WHERE id = ?`, id); err != nil {
		return fmt.Errorf("soft delete campaign: %w", err)
	}
	return tx.Commit()
}

func (s *CampaignStore) SaveUnit(ctx context.Context, u service.AdUnit) (service.AdUnit, error) {
	if err := s.ready(); err != nil {
		return service.AdUnit{}, err
	}
	targeting, err := json.Marshal(u.Targeting)
	if err != nil {
		return service.AdUnit{}, fmt.Errorf("marshal targeting: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO ad_unit (campaign_id, name, targeting_json, bid_type, bid, daily_cap, status)
		 VALUES (?, ?, ?, ?, ?, ?, 'ACTIVE')`,
		u.CampaignID, u.Name, string(targeting), u.BidType, u.Bid, u.DailyCap)
	if err != nil {
		return service.AdUnit{}, fmt.Errorf("insert ad_unit: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return service.AdUnit{}, fmt.Errorf("unit last insert id: %w", err)
	}
	u.ID = id
	return u, nil
}

func (s *CampaignStore) GetUnit(ctx context.Context, id int64) (service.AdUnit, error) {
	if err := s.ready(); err != nil {
		return service.AdUnit{}, err
	}
	var (
		u         service.AdUnit
		targeting sql.NullString
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, campaign_id, name, targeting_json, bid_type, bid, daily_cap
		   FROM ad_unit WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&u.ID, &u.CampaignID, &u.Name, &targeting, &u.BidType, &u.Bid, &u.DailyCap)
	if errors.Is(err, sql.ErrNoRows) {
		return service.AdUnit{}, service.ErrUnitNotFound
	}
	if err != nil {
		return service.AdUnit{}, fmt.Errorf("query ad_unit: %w", err)
	}
	if targeting.Valid && targeting.String != "" {
		if err := json.Unmarshal([]byte(targeting.String), &u.Targeting); err != nil {
			return service.AdUnit{}, fmt.Errorf("unmarshal targeting: %w", err)
		}
	}
	return u, nil
}

// UnitsByCampaign 的接口签名不返回 error，查询失败时返回空切片（与内存实现一致）。
func (s *CampaignStore) UnitsByCampaign(ctx context.Context, campaignID int64) []service.AdUnit {
	if s.ready() != nil {
		return []service.AdUnit{}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, campaign_id, name, targeting_json, bid_type, bid, daily_cap
		   FROM ad_unit WHERE campaign_id = ? AND deleted_at IS NULL ORDER BY id`, campaignID)
	if err != nil {
		return []service.AdUnit{}
	}
	defer func() { _ = rows.Close() }()

	out := []service.AdUnit{}
	for rows.Next() {
		var (
			u         service.AdUnit
			targeting sql.NullString
		)
		if err := rows.Scan(&u.ID, &u.CampaignID, &u.Name, &targeting, &u.BidType, &u.Bid, &u.DailyCap); err != nil {
			return []service.AdUnit{}
		}
		if targeting.Valid && targeting.String != "" {
			_ = json.Unmarshal([]byte(targeting.String), &u.Targeting)
		}
		out = append(out, u)
	}
	return out
}

func (s *CampaignStore) SaveCreative(ctx context.Context, c service.Creative) (service.Creative, error) {
	if err := s.ready(); err != nil {
		return service.Creative{}, err
	}
	audit := c.AuditStatus
	if audit == "" {
		audit = "PENDING_MACHINE"
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO creative (unit_id, name, object_key, landing_url, audit_status)
		 VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), ?)`,
		c.UnitID, c.Name, c.ObjectKey, c.LandingURL, audit)
	if err != nil {
		return service.Creative{}, fmt.Errorf("insert creative: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return service.Creative{}, fmt.Errorf("creative last insert id: %w", err)
	}
	c.ID = id
	c.AuditStatus = audit
	return c, nil
}

// CreativesByUnit 同 UnitsByCampaign：接口无 error，失败返回空切片。
func (s *CampaignStore) CreativesByUnit(ctx context.Context, unitID int64) []service.Creative {
	if s.ready() != nil {
		return []service.Creative{}
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, unit_id, name, COALESCE(object_key, ''), COALESCE(landing_url, ''), audit_status
		   FROM creative WHERE unit_id = ? AND deleted_at IS NULL ORDER BY id`, unitID)
	if err != nil {
		return []service.Creative{}
	}
	defer func() { _ = rows.Close() }()

	out := []service.Creative{}
	for rows.Next() {
		var c service.Creative
		if err := rows.Scan(&c.ID, &c.UnitID, &c.Name, &c.ObjectKey, &c.LandingURL, &c.AuditStatus); err != nil {
			return []service.Creative{}
		}
		out = append(out, c)
	}
	return out
}
