package mysqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// 本文件实现「原型状态同步」：原型页面的数据模型是整份 ST（计划/单元/创意/广告位），
// 每次写操作后整份推送。这里用 client_id 做幂等 upsert，保证重复推送不产生重复行。
//
// 为什么不做成 REST 资源逐条接口：原型 3000+ 行业务逻辑（状态机、竞价、财务）都在前端，
// 逐条改造等于重写系统；整份同步让「提交动作 → 真实落库」成立，且不破坏现有演示逻辑。

// SyncAccount 是广告主账户快照。
type SyncAccount struct {
	Company string          `json:"company"`
	Status  string          `json:"status"` // 原型中文：未认证 / 待审核 / 已认证 / 已冻结
	Qual    string          `json:"qual"`   // 未提交 / 待审核 / 已通过 / 已拒绝
	Balance decimal.Decimal `json:"balance"`
}

// SyncPlan 是广告计划快照。
type SyncPlan struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Touch  string          `json:"touch"`
	Budget decimal.Decimal `json:"budget"`
	Start  int             `json:"start"`
	End    int             `json:"end"`
	Goal   string          `json:"goal"`
	Active bool            `json:"active"`
}

// SyncUnit 是广告单元快照。
type SyncUnit struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Plan   string          `json:"plan"`
	Mode   string          `json:"mode"`
	Bid    decimal.Decimal `json:"bid"`
	Cap    decimal.Decimal `json:"cap"`
	Target json.RawMessage `json:"target"`
}

// SyncCreative 是创意快照；image 是 data URL，不入库（素材走 MinIO object_key）。
type SyncCreative struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Size      string `json:"size"`
	URL       string `json:"url"`
	Material  string `json:"material"`
	Status    string `json:"status"`
	ObjectKey string `json:"object_key"`
	ImageURL  string `json:"image_url"`
}

// SyncContract 是保量合约快照；原型用 client_id 标识，plan 指向计划的 client_id。
type SyncContract struct {
	ID     string `json:"id"`
	Plan   string `json:"plan"`
	Media  string `json:"media"`
	Limit  int64  `json:"limit"`
	Used   int64  `json:"used"`
	Status string `json:"status"` // 待媒体确认 / 执行中 / 已暂停 / 已完成 / 已撤回
	Active bool   `json:"active"`
}

func contractStatusToDB(zh string) string {
	switch zh {
	case "执行中":
		return "EXECUTING"
	case "已完成":
		return "COMPLETED"
	case "已暂停", "已撤回":
		return "REJECTED"
	default:
		return "PENDING_CONFIRM"
	}
}

func contractStatusFromDB(v string) string {
	switch v {
	case "EXECUTING":
		return "执行中"
	case "COMPLETED":
		return "已完成"
	case "REJECTED":
		return "已撤回"
	default:
		return "待媒体确认"
	}
}

// SyncSlot 是媒体广告位快照。
type SyncSlot struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Size  string          `json:"size"`
	Floor decimal.Decimal `json:"floor"`
	Mode  string          `json:"mode"`
	Touch string          `json:"touch"`
	State string          `json:"status"` // 原型中文：已通过 / 待审核 / 已拒绝
}

// SyncPayload 是一次同步的完整负载。
type SyncPayload struct {
	Account   *SyncAccount   `json:"account,omitempty"`
	Media     *SyncMedia     `json:"media,omitempty"`
	Plans     []SyncPlan     `json:"plans"`
	Units     []SyncUnit     `json:"units"`
	Creatives []SyncCreative `json:"creatives"`
	Slots     []SyncSlot     `json:"slots"`
	Contracts []SyncContract `json:"contracts"`
	// Medias 只在管理后台的审核同步里使用（平台跨媒体审核准入）。
	Medias []SyncMedia `json:"medias"`
}

// SyncMedia 是媒体准入快照；原型用 mediaStatus 控制 SDK 是否可用。
type SyncMedia struct {
	ID      int64           `json:"id,omitempty"`
	Status  string          `json:"status"` // 未提交 / 待审核 / 已通过
	Quality string          `json:"quality"`
	Share   decimal.Decimal `json:"share"`
}

func mediaStatusToDB(zh string) string {
	switch zh {
	case "已通过":
		return "ACTIVE"
	case "待审核":
		return "PENDING"
	default:
		return "PENDING_SUBMIT"
	}
}

func mediaStatusFromDB(v string) string {
	switch v {
	case "ACTIVE":
		return "已通过"
	case "PENDING":
		return "待审核"
	default:
		return "未提交"
	}
}

// StateStore 提供整份状态同步能力。
type StateStore struct {
	db *sql.DB
}

func NewStateStore(db *sql.DB) *StateStore {
	return &StateStore{db: db}
}

// ---- 状态映射：原型中文 ⇄ 数据库枚举 ----

func accountStatusToDB(zh string) string {
	switch zh {
	case "已认证":
		return "NORMAL"
	case "待审核":
		return "PENDING_REVIEW"
	case "已冻结":
		return "FROZEN"
	case "已拒绝":
		return "REJECTED"
	default:
		return "PENDING_SUBMIT"
	}
}

func accountStatusFromDB(v string) string {
	switch v {
	case "NORMAL":
		return "已认证"
	case "PENDING_REVIEW":
		return "待审核"
	case "FROZEN":
		return "已冻结"
	case "REJECTED":
		return "已拒绝"
	default:
		return "未认证"
	}
}

func auditStatusToDB(zh string) string {
	switch zh {
	case "已上线":
		return "LIVE"
	case "待人工复核":
		return "PENDING_MANUAL"
	case "已拒绝":
		return "REJECTED"
	default:
		return "PENDING_MACHINE"
	}
}

func auditStatusFromDB(v string) string {
	switch v {
	case "LIVE":
		return "已上线"
	case "PENDING_MANUAL":
		return "待人工复核"
	case "REJECTED":
		return "已拒绝"
	default:
		return "待机审"
	}
}

func slotStatusToDB(zh string) string {
	switch zh {
	case "已通过":
		return "ACTIVE"
	case "已拒绝":
		return "REJECTED"
	default:
		return "PENDING"
	}
}

func slotStatusFromDB(v string) string {
	switch v {
	case "ACTIVE":
		return "已通过"
	case "REJECTED":
		return "已拒绝"
	default:
		return "待审核"
	}
}

func campaignStatus(active bool) string {
	if active {
		return "ACTIVE"
	}
	return "PAUSED"
}

// parseSize 把 "750 × 360" / "750x360" 解析成宽高。
func parseSize(s string) (int, int) {
	clean := strings.NewReplacer("×", "x", " ", "").Replace(s)
	parts := strings.SplitN(clean, "x", 2)
	if len(parts) != 2 {
		return 0, 0
	}
	w, _ := strconv.Atoi(parts[0])
	h, _ := strconv.Atoi(parts[1])
	return w, h
}

// ---- 写入 ----

// PushAdvertiser 覆盖式写入某广告主的计划/单元/创意与账户快照。
func (s *StateStore) PushAdvertiser(ctx context.Context, advertiserID int64, p SyncPayload) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin advertiser sync: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if p.Account != nil {
		// 注意：余额只允许由充值接口变更，同步接口不回写 balance，
		// 否则前端一份过期的余额快照就能覆盖服务端账务（铁律：钱只能走流水）。
		if _, err := tx.ExecContext(ctx,
			`UPDATE advertiser SET company = ?, account_status = ?, qual_status = ?
			  WHERE id = ? AND deleted_at IS NULL`,
			nullIfEmpty(p.Account.Company), accountStatusToDB(p.Account.Status),
			qualToDB(p.Account.Qual), advertiserID); err != nil {
			return fmt.Errorf("sync account: %w", err)
		}
	}

	planIDs := make([]string, 0, len(p.Plans))
	for _, pl := range p.Plans {
		if pl.ID == "" {
			continue
		}
		planIDs = append(planIDs, pl.ID)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO campaign (client_id, advertiser_id, name, touch, budget, start_hour, end_hour, target, goal, status, active)
			 VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?) AS n
			 ON DUPLICATE KEY UPDATE name = n.name, touch = n.touch, budget = n.budget,
			   start_hour = n.start_hour, end_hour = n.end_hour, goal = n.goal,
			   status = n.status, active = n.active, deleted_at = NULL`,
			pl.ID, advertiserID, pl.Name, pl.Touch, pl.Budget, pl.Start, pl.End,
			pl.Goal, campaignStatus(pl.Active), pl.Active); err != nil {
			return fmt.Errorf("sync plan %s: %w", pl.ID, err)
		}
	}
	unitIDs := make([]string, 0, len(p.Units))
	for _, u := range p.Units {
		if u.ID == "" || u.Plan == "" {
			continue
		}
		var campaignDBID int64
		if err := tx.QueryRowContext(ctx,
			`SELECT id FROM campaign WHERE client_id = ? AND deleted_at IS NULL`, u.Plan).Scan(&campaignDBID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue // 单元指向不存在的计划，跳过而不是让整次同步失败
			}
			return fmt.Errorf("resolve plan %s: %w", u.Plan, err)
		}
		target := u.Target
		if len(target) == 0 {
			target = json.RawMessage(`{}`)
		}
		unitIDs = append(unitIDs, u.ID)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO ad_unit (client_id, campaign_id, name, targeting_json, bid_type, bid, daily_cap, status)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 'ACTIVE') AS n
			 ON DUPLICATE KEY UPDATE campaign_id = n.campaign_id, name = n.name,
			   targeting_json = n.targeting_json, bid_type = n.bid_type, bid = n.bid,
			   daily_cap = n.daily_cap, deleted_at = NULL`,
			u.ID, campaignDBID, u.Name, string(target), orDefault(u.Mode, "CPM"), u.Bid, u.Cap); err != nil {
			return fmt.Errorf("sync unit %s: %w", u.ID, err)
		}
	}
	creativeIDs := make([]string, 0, len(p.Creatives))
	for _, cr := range p.Creatives {
		if cr.ID == "" || cr.Unit == "" {
			continue
		}
		var unitDBID int64
		if err := tx.QueryRowContext(ctx,
			`SELECT id FROM ad_unit WHERE client_id = ? AND deleted_at IS NULL`, cr.Unit).Scan(&unitDBID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return fmt.Errorf("resolve unit %s: %w", cr.Unit, err)
		}
		creativeIDs = append(creativeIDs, cr.ID)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO creative (client_id, unit_id, name, object_key, landing_url, audit_status, size, material, image_url)
			 VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, NULLIF(?, ''), ?, NULLIF(?, '')) AS n
			 ON DUPLICATE KEY UPDATE unit_id = n.unit_id, name = n.name, object_key = n.object_key,
			   landing_url = n.landing_url, audit_status = n.audit_status, size = n.size,
			   material = n.material, image_url = n.image_url, deleted_at = NULL`,
			cr.ID, unitDBID, cr.Name, cr.ObjectKey, cr.URL, auditStatusToDB(cr.Status), cr.Size, cr.Material, cr.ImageURL); err != nil {
			return fmt.Errorf("sync creative %s: %w", cr.ID, err)
		}
	}
	// 合约：原型按计划发起，媒体确认后才执行；演示环境只有一个媒体实体。
	var demoMediaID int64
	_ = tx.QueryRowContext(ctx, `SELECT id FROM media WHERE deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&demoMediaID)
	contractIDs := make([]string, 0, len(p.Contracts))
	for _, ct := range p.Contracts {
		if ct.ID == "" {
			continue
		}
		contractIDs = append(contractIDs, ct.ID)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO contract (client_id, plan_client_id, advertiser_id, campaign_id, media_id, slot_id, lock_count, delivered, status, exhausted)
			 VALUES (?, ?, ?, NULL, ?, 0, ?, ?, ?, 0) AS n
			 ON DUPLICATE KEY UPDATE plan_client_id = n.plan_client_id, media_id = n.media_id,
			   lock_count = n.lock_count, delivered = n.delivered, status = n.status, deleted_at = NULL`,
			ct.ID, ct.Plan, advertiserID, demoMediaID, ct.Limit, ct.Used, contractStatusToDB(ct.Status)); err != nil {
			return fmt.Errorf("sync contract %s: %w", ct.ID, err)
		}
	}
	return tx.Commit()
}

// PushMedia 覆盖式写入某媒体的广告位。
func (s *StateStore) PushMedia(ctx context.Context, mediaID int64, p SyncPayload) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin media sync: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if p.Media != nil {
		if _, err := tx.ExecContext(ctx,
			`UPDATE media SET status = ?, quality = ?, share_ratio = ? WHERE id = ? AND deleted_at IS NULL`,
			mediaStatusToDB(p.Media.Status), orDefault(p.Media.Quality, "A"), p.Media.Share, mediaID); err != nil {
			return fmt.Errorf("sync media status: %w", err)
		}
	}

	ids := make([]string, 0, len(p.Slots))
	for _, sl := range p.Slots {
		if sl.ID == "" {
			continue
		}
		w, h := parseSize(sl.Size)
		ids = append(ids, sl.ID)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO media_slot (client_id, media_id, name, touch, width, height, size, floor_price, mode, status)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) AS n
			 ON DUPLICATE KEY UPDATE name = n.name, touch = n.touch, width = n.width, height = n.height,
			   size = n.size, floor_price = n.floor_price, mode = n.mode, status = n.status, deleted_at = NULL`,
			sl.ID, mediaID, sl.Name, sl.Touch, w, h, orDefault(sl.Size, "0x0"), sl.Floor,
			slotModeToDB(sl.Mode), slotStatusToDB(sl.State)); err != nil {
			return fmt.Errorf("sync slot %s: %w", sl.ID, err)
		}
	}
	// 媒体确认合约：把状态写回 contract 表，广告主下次拉取即可见。
	for _, ct := range p.Contracts {
		if ct.ID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE contract SET status = ?, delivered = ? WHERE client_id = ? AND deleted_at IS NULL`,
			contractStatusToDB(ct.Status), ct.Used, ct.ID); err != nil {
			return fmt.Errorf("sync contract status %s: %w", ct.ID, err)
		}
	}

	return tx.Commit()
}

// PushAdmin 只更新审核相关状态：创意审核结论、广告位审核结论。
func (s *StateStore) PushAdmin(ctx context.Context, p SyncPayload) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin admin sync: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, cr := range p.Creatives {
		if cr.ID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE creative SET audit_status = ? WHERE client_id = ? AND deleted_at IS NULL`,
			auditStatusToDB(cr.Status), cr.ID); err != nil {
			return fmt.Errorf("sync creative audit %s: %w", cr.ID, err)
		}
	}
	for _, sl := range p.Slots {
		if sl.ID == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE media_slot SET status = ? WHERE client_id = ? AND deleted_at IS NULL`,
			slotStatusToDB(sl.State), sl.ID); err != nil {
			return fmt.Errorf("sync slot status %s: %w", sl.ID, err)
		}
	}
	// 平台对媒体准入的审核结论：按 media.id 更新，媒体端下次拉取即可见。
	for _, m := range p.Medias {
		if m.ID <= 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE media SET status = ?, quality = ?, share_ratio = ? WHERE id = ? AND deleted_at IS NULL`,
			mediaStatusToDB(m.Status), orDefault(m.Quality, "A"), m.Share, m.ID); err != nil {
			return fmt.Errorf("sync media %d: %w", m.ID, err)
		}
	}
	return tx.Commit()
}

// ---- 读取 ----

// PullAdvertiser 读回某广告主的完整投放结构。
func (s *StateStore) PullAdvertiser(ctx context.Context, advertiserID int64) (SyncPayload, error) {
	out := SyncPayload{Plans: []SyncPlan{}, Units: []SyncUnit{}, Creatives: []SyncCreative{}}

	var (
		company, accStatus, qual string
		balance                  decimal.Decimal
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT company, account_status, qual_status, balance FROM advertiser WHERE id = ? AND deleted_at IS NULL`,
		advertiserID).Scan(&company, &accStatus, &qual, &balance)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("pull account: %w", err)
	}
	if err == nil {
		out.Account = &SyncAccount{Company: company, Status: accountStatusFromDB(accStatus), Qual: qualToZH(qual), Balance: balance}
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT client_id, name, touch, budget, start_hour, end_hour, goal, active
		   FROM campaign WHERE advertiser_id = ? AND deleted_at IS NULL AND client_id IS NOT NULL ORDER BY id`, advertiserID)
	if err != nil {
		return out, fmt.Errorf("pull plans: %w", err)
	}
	for rows.Next() {
		var (
			p     SyncPlan
			name  sql.NullString
			touch string
			goal  string
		)
		if err := rows.Scan(&p.ID, &name, &touch, &p.Budget, &p.Start, &p.End, &goal, &p.Active); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan plan: %w", err)
		}
		p.Name = name.String
		p.Touch = touch
		p.Goal = goal
		out.Plans = append(out.Plans, p)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT u.client_id, u.name, c.client_id, u.bid_type, u.bid, u.daily_cap, COALESCE(u.targeting_json, '{}')
		   FROM ad_unit u JOIN campaign c ON u.campaign_id = c.id
		  WHERE c.advertiser_id = ? AND u.deleted_at IS NULL AND c.deleted_at IS NULL
		    AND u.client_id IS NOT NULL ORDER BY u.id`, advertiserID)
	if err != nil {
		return out, fmt.Errorf("pull units: %w", err)
	}
	for rows.Next() {
		var (
			u      SyncUnit
			plan   sql.NullString
			target string
		)
		if err := rows.Scan(&u.ID, &u.Name, &plan, &u.Mode, &u.Bid, &u.Cap, &target); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan unit: %w", err)
		}
		u.Plan = plan.String
		u.Target = json.RawMessage(target)
		out.Units = append(out.Units, u)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT cr.client_id, cr.name, u.client_id, COALESCE(cr.size, ''), COALESCE(cr.landing_url, ''),
		        COALESCE(cr.material, ''), cr.audit_status, COALESCE(cr.object_key, ''), COALESCE(cr.image_url, '')
		   FROM creative cr JOIN ad_unit u ON cr.unit_id = u.id JOIN campaign c ON u.campaign_id = c.id
		  WHERE c.advertiser_id = ? AND cr.deleted_at IS NULL AND u.deleted_at IS NULL AND c.deleted_at IS NULL
		    AND cr.client_id IS NOT NULL ORDER BY cr.id`, advertiserID)
	if err != nil {
		return out, fmt.Errorf("pull creatives: %w", err)
	}
	for rows.Next() {
		var (
			cr     SyncCreative
			unit   sql.NullString
			status string
		)
		if err := rows.Scan(&cr.ID, &cr.Name, &unit, &cr.Size, &cr.URL, &cr.Material, &status, &cr.ObjectKey, &cr.ImageURL); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan creative: %w", err)
		}
		cr.Unit = unit.String
		cr.Status = auditStatusFromDB(status)
		out.Creatives = append(out.Creatives, cr)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT client_id, plan_client_id, lock_count, delivered, status
		   FROM contract WHERE advertiser_id = ? AND deleted_at IS NULL AND client_id IS NOT NULL ORDER BY id`, advertiserID)
	if err != nil {
		return out, fmt.Errorf("pull contracts: %w", err)
	}
	for rows.Next() {
		var (
			ct     SyncContract
			status string
		)
		if err := rows.Scan(&ct.ID, &ct.Plan, &ct.Limit, &ct.Used, &status); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan contract: %w", err)
		}
		ct.Status = contractStatusFromDB(status)
		out.Contracts = append(out.Contracts, ct)
	}
	_ = rows.Close()

	return out, nil
}

// PullMedia 读回某媒体的广告位。
func (s *StateStore) PullMedia(ctx context.Context, mediaID int64) (SyncPayload, error) {
	out := SyncPayload{Plans: []SyncPlan{}, Units: []SyncUnit{}, Creatives: []SyncCreative{}, Slots: []SyncSlot{}}

	var (
		status, quality string
		share           decimal.Decimal
	)
	if err := s.db.QueryRowContext(ctx,
		`SELECT status, COALESCE(quality, 'A'), share_ratio FROM media WHERE id = ? AND deleted_at IS NULL`,
		mediaID).Scan(&status, &quality, &share); err == nil {
		out.Media = &SyncMedia{Status: mediaStatusFromDB(status), Quality: quality, Share: share}
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT client_id, name, touch, size, floor_price, mode, status
		   FROM media_slot WHERE media_id = ? AND deleted_at IS NULL AND client_id IS NOT NULL ORDER BY id`, mediaID)
	if err != nil {
		return out, fmt.Errorf("pull slots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			sl    SyncSlot
			mode  string
			state string
		)
		if err := rows.Scan(&sl.ID, &sl.Name, &sl.Touch, &sl.Size, &sl.Floor, &mode, &state); err != nil {
			return out, fmt.Errorf("scan slot: %w", err)
		}
		sl.Mode = slotModeFromDB(mode)
		sl.State = slotStatusFromDB(state)
		out.Slots = append(out.Slots, sl)
	}
	_ = rows.Close()

	// 媒体名下的合约：确认履约需要看到它。
	ctRows, err := s.db.QueryContext(ctx,
		`SELECT client_id, plan_client_id, lock_count, delivered, status
		   FROM contract WHERE media_id = ? AND deleted_at IS NULL AND client_id IS NOT NULL ORDER BY id`, mediaID)
	if err != nil {
		return out, fmt.Errorf("pull media contracts: %w", err)
	}
	for ctRows.Next() {
		var (
			ct     SyncContract
			status string
		)
		if err := ctRows.Scan(&ct.ID, &ct.Plan, &ct.Limit, &ct.Used, &status); err != nil {
			_ = ctRows.Close()
			return out, fmt.Errorf("scan media contract: %w", err)
		}
		ct.Status = contractStatusFromDB(status)
		out.Contracts = append(out.Contracts, ct)
	}
	_ = ctRows.Close()

	return out, nil
}

// PullAdmin 读回全平台创意与广告位（审核台需要跨广告主/媒体）。
func (s *StateStore) PullAdmin(ctx context.Context) (SyncPayload, error) {
	out := SyncPayload{Plans: []SyncPlan{}, Units: []SyncUnit{}, Creatives: []SyncCreative{}, Slots: []SyncSlot{}, Medias: []SyncMedia{}}

	mediaRows, err := s.db.QueryContext(ctx,
		`SELECT id, status, COALESCE(quality, 'A'), share_ratio FROM media WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return out, fmt.Errorf("pull medias: %w", err)
	}
	for mediaRows.Next() {
		var (
			m               SyncMedia
			status, quality string
		)
		if err := mediaRows.Scan(&m.ID, &status, &quality, &m.Share); err != nil {
			_ = mediaRows.Close()
			return out, fmt.Errorf("scan media: %w", err)
		}
		m.Status = mediaStatusFromDB(status)
		m.Quality = quality
		out.Medias = append(out.Medias, m)
	}
	_ = mediaRows.Close()

	rows, err := s.db.QueryContext(ctx,
		`SELECT cr.client_id, cr.name, COALESCE(cr.size, ''), COALESCE(cr.landing_url, ''),
		        COALESCE(cr.material, ''), cr.audit_status, COALESCE(cr.object_key, ''), COALESCE(cr.image_url, '')
		   FROM creative cr WHERE cr.deleted_at IS NULL AND cr.client_id IS NOT NULL ORDER BY cr.id`)
	if err != nil {
		return out, fmt.Errorf("pull creatives: %w", err)
	}
	for rows.Next() {
		var (
			cr     SyncCreative
			status string
		)
		if err := rows.Scan(&cr.ID, &cr.Name, &cr.Size, &cr.URL, &cr.Material, &status, &cr.ObjectKey, &cr.ImageURL); err != nil {
			_ = rows.Close()
			return out, fmt.Errorf("scan creative: %w", err)
		}
		cr.Status = auditStatusFromDB(status)
		out.Creatives = append(out.Creatives, cr)
	}
	_ = rows.Close()

	rows, err = s.db.QueryContext(ctx,
		`SELECT client_id, name, touch, size, floor_price, mode, status
		   FROM media_slot WHERE deleted_at IS NULL AND client_id IS NOT NULL ORDER BY id`)
	if err != nil {
		return out, fmt.Errorf("pull slots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			sl    SyncSlot
			mode  string
			state string
		)
		if err := rows.Scan(&sl.ID, &sl.Name, &sl.Touch, &sl.Size, &sl.Floor, &mode, &state); err != nil {
			return out, fmt.Errorf("scan slot: %w", err)
		}
		sl.Mode = slotModeFromDB(mode)
		sl.State = slotStatusFromDB(state)
		out.Slots = append(out.Slots, sl)
	}
	return out, nil
}

// ---- 辅助 ----

// softDeleteMissing 软删 payload 中已不存在的行。
//
// 注意：同步流程**不再调用**它。整份同步是「单端视角」，一端只要本地状态不完整
// （换浏览器、清缓存、pull 未完成就提交），就会把其他端建的数据整批软删。
// 删除必须走显式 DELETE 接口，不能靠差集推断。

func softDeleteMissing(ctx context.Context, tx *sql.Tx, table, where string, arg any, keep []string) error {
	if len(keep) == 0 {
		_, err := tx.ExecContext(ctx,
			`UPDATE `+table+` SET deleted_at = NOW(3) WHERE `+where+` AND deleted_at IS NULL AND client_id IS NOT NULL`, arg)
		return err
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(keep)), ",")
	args := make([]any, 0, len(keep)+1)
	args = append(args, arg)
	for _, k := range keep {
		args = append(args, k)
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE `+table+` SET deleted_at = NOW(3) WHERE `+where+` AND deleted_at IS NULL
		  AND client_id IS NOT NULL AND client_id NOT IN (`+placeholders+`)`, args...)
	return err
}

func qualToDB(zh string) string {
	switch zh {
	case "已通过":
		return "APPROVED"
	case "待审核":
		return "PENDING"
	case "已拒绝":
		return "REJECTED"
	default:
		return "PENDING"
	}
}

func qualToZH(v string) string {
	switch v {
	case "APPROVED":
		return "已通过"
	case "REJECTED":
		return "已拒绝"
	default:
		return "待审核"
	}
}

func slotModeToDB(m string) string {
	if m == "瀑布流" || m == "WATERFALL" {
		return dbModeWaterfall
	}
	return dbModeAuction
}

func slotModeFromDB(v string) string {
	if v == dbModeWaterfall {
		return "瀑布流"
	}
	return "竞价"
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func nullIfEmpty(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}
