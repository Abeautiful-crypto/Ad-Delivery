package handler

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// MySQLEventSink 把曝光/点击/转化写入 consumption 表。
// 幂等由表上的 uk_consumption_request_event (request_id, event_type) 保证：
// 重复上报走 ON DUPLICATE KEY UPDATE id = id，不会产生第二条流水（铁律 5）。
type MySQLEventSink struct {
	db *sql.DB
}

func NewMySQLEventSink(db *sql.DB) *MySQLEventSink {
	return &MySQLEventSink{db: db}
}

func (s *MySQLEventSink) Record(ctx context.Context, e Event) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("mysql event sink not initialized")
	}
	amount := decimal.Zero
	if strings.TrimSpace(e.Amount) != "" {
		parsed, err := decimal.NewFromString(e.Amount)
		if err != nil {
			return fmt.Errorf("invalid event amount %q: %w", e.Amount, err)
		}
		amount = parsed
	}

	// 归因：unit → campaign → advertiser。查不到就记 0，不让上报失败。
	var advertiserID int64
	if e.UnitID > 0 {
		_ = s.db.QueryRowContext(ctx,
			`SELECT c.advertiser_id FROM ad_unit u JOIN campaign c ON u.campaign_id = c.id
			  WHERE u.id = ? AND u.deleted_at IS NULL AND c.deleted_at IS NULL`, e.UnitID).Scan(&advertiserID)
	}

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO consumption (request_id, event_type, unit_id, creative_id, advertiser_id, media_id, amount, share_ratio)
		 VALUES (?, ?, ?, ?, ?, 0, ?, 0)
		 ON DUPLICATE KEY UPDATE id = id`,
		e.RequestID, strings.ToUpper(e.EventType), e.UnitID, e.CreativeID, advertiserID, amount)
	if err != nil {
		return fmt.Errorf("insert consumption: %w", err)
	}
	return nil
}
