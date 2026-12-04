package store

import (
	"context"
	"sync"
	"time"
)

// MemContractCounter 是 DeliverCounter 的内存实现：无 Redis 时供演示/测试使用。
// 语义与 Redis Lua 版一致：递增不超过 lockCount，超量返回 -1。
type MemContractCounter struct {
	mu    sync.Mutex
	count map[string]int64
	ttl   map[string]time.Time
}

func NewMemContractCounter() *MemContractCounter {
	return &MemContractCounter{count: map[string]int64{}, ttl: map[string]time.Time{}}
}

func (m *MemContractCounter) Deliver(ctx context.Context, contractID string, lockCount int64, ttl time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if exp, ok := m.ttl[contractID]; ok && time.Now().After(exp) {
		delete(m.count, contractID)
		delete(m.ttl, contractID)
	}
	cur := m.count[contractID]
	if cur >= lockCount {
		return -1, nil
	}
	m.count[contractID] = cur + 1
	if cur == 0 {
		m.ttl[contractID] = time.Now().Add(ttl)
	}
	return cur + 1, nil
}
