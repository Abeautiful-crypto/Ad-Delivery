package mysqlstore

import (
	"context"
	"encoding/json"
	"fmt"
)

// OpenFeed 是 C 端可展示的投放结构快照：已通过广告位 + 投放中计划 + 已上线创意。
// 只读、无需登录（C 端没有身份），但只暴露投放所需字段，不含账户与财务信息。
type OpenFeed struct {
	Plans     []SyncPlan     `json:"plans"`
	Units     []SyncUnit     `json:"units"`
	Creatives []SyncCreative `json:"creatives"`
	Slots     []SyncSlot     `json:"slots"`
}

// Feed 读取可投放数据。过滤条件与竞价前置一致：
// 广告位 ACTIVE、计划 active=1、创意 LIVE、单元未删。
func (s *StateStore) Feed(ctx context.Context) (OpenFeed, error) {
	out := OpenFeed{Plans: []SyncPlan{}, Units: []SyncUnit{}, Creatives: []SyncCreative{}, Slots: []SyncSlot{}}

	rows, err := s.db.QueryContext(ctx,
		`SELECT client_id, name, touch, budget, start_hour, end_hour, goal, active
		   FROM campaign WHERE deleted_at IS NULL AND client_id IS NOT NULL AND active = 1 AND status = 'ACTIVE'
		  ORDER BY id`)
	if err != nil {
		return out, fmt.Errorf("feed plans: %w", err)
	}
	for rows.Next() {
		var p SyncPlan
		if err := rows.Scan(&p.ID, &p.Name, &p.Touch, &p.Budget, &p.Start, &p.End, &p.Goal, &p.Active); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan feed plan: %w", err)
		}
		out.Plans = append(out.Plans, p)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT u.client_id, u.name, c.client_id, u.bid_type, u.bid, u.daily_cap, COALESCE(u.targeting_json, '{}')
		   FROM ad_unit u JOIN campaign c ON u.campaign_id = c.id
		  WHERE u.deleted_at IS NULL AND c.deleted_at IS NULL AND c.active = 1 AND c.status = 'ACTIVE'
		    AND u.client_id IS NOT NULL AND c.client_id IS NOT NULL
		  ORDER BY u.id`)
	if err != nil {
		return out, fmt.Errorf("feed units: %w", err)
	}
	for rows.Next() {
		var (
			u      SyncUnit
			target string
		)
		if err := rows.Scan(&u.ID, &u.Name, &u.Plan, &u.Mode, &u.Bid, &u.Cap, &target); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan feed unit: %w", err)
		}
		u.Target = json.RawMessage(target)
		out.Units = append(out.Units, u)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT cr.client_id, cr.name, u.client_id, COALESCE(cr.size, ''), COALESCE(cr.landing_url, ''),
		        COALESCE(cr.material, ''), COALESCE(cr.object_key, ''), COALESCE(cr.image_url, '')
		   FROM creative cr JOIN ad_unit u ON cr.unit_id = u.id JOIN campaign c ON u.campaign_id = c.id
		  WHERE cr.deleted_at IS NULL AND u.deleted_at IS NULL AND c.deleted_at IS NULL
		    AND cr.audit_status = 'LIVE' AND cr.client_id IS NOT NULL
		  ORDER BY cr.id`)
	if err != nil {
		return out, fmt.Errorf("feed creatives: %w", err)
	}
	for rows.Next() {
		var (
			cr   SyncCreative
			unit string
		)
		if err := rows.Scan(&cr.ID, &cr.Name, &unit, &cr.Size, &cr.URL, &cr.Material, &cr.ObjectKey, &cr.ImageURL); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan feed creative: %w", err)
		}
		cr.Unit = unit
		cr.Status = "已上线"
		out.Creatives = append(out.Creatives, cr)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT client_id, name, touch, size, floor_price, mode
		   FROM media_slot WHERE deleted_at IS NULL AND client_id IS NOT NULL AND status = 'ACTIVE'
		  ORDER BY id`)
	if err != nil {
		return out, fmt.Errorf("feed slots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			sl   SyncSlot
			mode string
		)
		if err := rows.Scan(&sl.ID, &sl.Name, &sl.Touch, &sl.Size, &sl.Floor, &mode); err != nil {
			return out, fmt.Errorf("scan feed slot: %w", err)
		}
		sl.Mode = slotModeFromDB(mode)
		sl.State = "已通过"
		out.Slots = append(out.Slots, sl)
	}
	return out, nil
}
