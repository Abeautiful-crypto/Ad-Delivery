package service

import (
	"context"
	"time"

	"github.com/yunhesheng/ad-delivery/internal/model"
)

// Timeline 是审核留痕：from/to/操作人/原因/时间（AC-08）。
type Timeline struct {
	ID         int64
	CreativeID int64
	From       string
	To         string
	Reason     string
	Operator   string
	At         time.Time
}

// AuditStore 提供审核所需的创意读写与时间线追加。
type AuditStore interface {
	GetCreative(ctx context.Context, id int64) (Creative, error)
	SetCreativeStatus(ctx context.Context, id int64, status model.AuditStatus) error
	AppendTimeline(ctx context.Context, entry Timeline) error
	Timelines(ctx context.Context, creativeID int64) []Timeline
}

func (m *memCampaignStore) GetCreative(ctx context.Context, id int64) (Creative, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.creatives[id]
	if !ok {
		return Creative{}, ErrCreativeNotFound
	}
	return c, nil
}

func (m *memCampaignStore) SetCreativeStatus(ctx context.Context, id int64, status model.AuditStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.creatives[id]
	if !ok {
		return ErrCreativeNotFound
	}
	c.AuditStatus = string(status)
	m.creatives[id] = c
	return nil
}

func (m *memCampaignStore) AppendTimeline(ctx context.Context, entry Timeline) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry.ID = int64(len(m.timelines) + 1)
	entry.At = time.Now().UTC()
	m.timelines = append(m.timelines, entry)
	return nil
}

func (m *memCampaignStore) Timelines(ctx context.Context, creativeID int64) []Timeline {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Timeline{}
	for _, t := range m.timelines {
		if t.CreativeID == creativeID {
			out = append(out, t)
		}
	}
	return out
}

// AuditService 编排机审、人工复核与重提，并写完整时间线。
type AuditService struct {
	store AuditStore
}

func NewAuditService(store AuditStore) *AuditService {
	return &AuditService{store: store}
}

func (s *AuditService) transition(ctx context.Context, id int64, to model.AuditStatus, reason, operator string) (Creative, error) {
	creative, err := s.store.GetCreative(ctx, id)
	if err != nil {
		return Creative{}, err
	}
	from := model.AuditStatus(creative.AuditStatus)
	if err := model.TransitionAudit(from, to); err != nil {
		return Creative{}, err
	}
	if err := s.store.SetCreativeStatus(ctx, id, to); err != nil {
		return Creative{}, err
	}
	if err := s.store.AppendTimeline(ctx, Timeline{
		CreativeID: id,
		From:       string(from),
		To:         string(to),
		Reason:     reason,
		Operator:   operator,
	}); err != nil {
		return Creative{}, err
	}
	creative.AuditStatus = string(to)
	return creative, nil
}

// MachineReview 命中极限词进「待人工复核」，否则直接上线。
func (s *AuditService) MachineReview(ctx context.Context, id int64, hitExtremeWord bool) (Creative, error) {
	if hitExtremeWord {
		return s.transition(ctx, id, model.AuditPendingManual, "命中广告法绝对化用语", "machine")
	}
	return s.transition(ctx, id, model.AuditLive, "机审通过", "machine")
}

// HumanReview 人工通过→已上线；拒绝→已拒绝。
func (s *AuditService) HumanReview(ctx context.Context, id int64, approve bool, reason, operator string) (Creative, error) {
	creative, err := s.store.GetCreative(ctx, id)
	if err != nil {
		return Creative{}, err
	}
	if model.AuditStatus(creative.AuditStatus) != model.AuditPendingManual {
		return Creative{}, model.ErrIllegalTransition
	}
	if approve {
		return s.transition(ctx, id, model.AuditLive, reason, operator)
	}
	return s.transition(ctx, id, model.AuditRejected, reason, operator)
}

// Resubmit 驳回后修改重提：回到待机审，重新走完整流程（铁律 8）。
func (s *AuditService) Resubmit(ctx context.Context, id int64, operator string) (Creative, error) {
	return s.transition(ctx, id, model.AuditPendingMachine, "驳回后修改重提", operator)
}

func (s *AuditService) Timelines(ctx context.Context, id int64) []Timeline {
	return s.store.Timelines(ctx, id)
}
