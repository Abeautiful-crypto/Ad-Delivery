package service

import (
	"context"
	"errors"
	"sync"
)

var ErrMediaBlacklisted = errors.New("media is blacklisted")

// RiskService 风控合规：媒体黑名单拒绝投放与结算（FR-P09）。
type RiskService struct {
	mu        sync.RWMutex
	blacklist map[int64]bool
}

func NewRiskService(blacklist []int64) *RiskService {
	s := &RiskService{blacklist: map[int64]bool{}}
	for _, id := range blacklist {
		s.blacklist[id] = true
	}
	return s
}

// CheckMedia 命中黑名单返回 ErrMediaBlacklisted。
func (s *RiskService) CheckMedia(ctx context.Context, mediaID int64) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.blacklist[mediaID] {
		return ErrMediaBlacklisted
	}
	return nil
}

func (s *RiskService) MediaAllowed(ctx context.Context, mediaID int64) bool {
	return s.CheckMedia(ctx, mediaID) == nil
}

// BlockMedia 拉黑：立即生效，下一次校验即被拒。
func (s *RiskService) BlockMedia(ctx context.Context, mediaID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blacklist[mediaID] = true
	return nil
}

func (s *RiskService) UnblockMedia(ctx context.Context, mediaID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.blacklist, mediaID)
	return nil
}
