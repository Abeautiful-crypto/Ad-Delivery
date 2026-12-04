package store

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// newTestCounter 用 miniredis 构造一个真实执行 Lua 的计数器。
func newTestCounter(t *testing.T) (*ContractCounter, *redis.Client, context.Context) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	t.Cleanup(mr.Close)

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	counter, err := NewContractCounter(context.Background(), client)
	if err != nil {
		t.Fatalf("new counter: %v", err)
	}
	return counter, client, context.Background()
}

// TestLua_ContractCount 验证 P0 硬出口的三条断言：
//  1. 100 并发递增后值精确等于 100；
//  2. 超过 lock_count 时返回 -1 且不超量；
//  3. 首次递增设置 TTL。
func TestLua_ContractCount(t *testing.T) {
	const concurrency = 100

	t.Run("100 concurrent increments equal 100", func(t *testing.T) {
		counter, client, ctx := newTestCounter(t)
		const contractID = "contract-100"
		lockCount := int64(concurrency)

		results := make([]int64, concurrency)
		errs := make([]error, concurrency)

		var wg sync.WaitGroup
		wg.Add(concurrency)
		for i := 0; i < concurrency; i++ {
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = counter.Deliver(ctx, contractID, lockCount, time.Hour)
			}(i)
		}
		wg.Wait()

		seen := make(map[int64]struct{}, concurrency)
		for i := 0; i < concurrency; i++ {
			if errs[i] != nil {
				t.Fatalf("deliver #%d failed: %v", i, errs[i])
			}
			v := results[i]
			if v < 1 || v > lockCount {
				t.Fatalf("deliver #%d returned %d, want 1..%d", i, v, lockCount)
			}
			if _, dup := seen[v]; dup {
				t.Fatalf("duplicate delivered value %d", v)
			}
			seen[v] = struct{}{}
		}
		if len(seen) != concurrency {
			t.Fatalf("distinct values = %d, want %d", len(seen), concurrency)
		}

		got, err := client.Get(ctx, ContractDeliveredKey(contractID)).Int64()
		if err != nil {
			t.Fatalf("read counter: %v", err)
		}
		if got != concurrency {
			t.Fatalf("final delivered = %d, want %d", got, concurrency)
		}
	})

	t.Run("never exceeds lock_count", func(t *testing.T) {
		counter, client, ctx := newTestCounter(t)
		const contractID = "contract-limit"
		const lockCount = int64(10)

		results := make([]int64, concurrency)
		errs := make([]error, concurrency)
		var wg sync.WaitGroup
		wg.Add(concurrency)
		for i := 0; i < concurrency; i++ {
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = counter.Deliver(ctx, contractID, lockCount, time.Hour)
			}(i)
		}
		wg.Wait()

		var success, exhausted int
		var maxDelivered int64
		for i := 0; i < concurrency; i++ {
			if errs[i] != nil {
				t.Fatalf("deliver #%d failed: %v", i, errs[i])
			}
			switch v := results[i]; {
			case v == -1:
				exhausted++
			case v > 0:
				success++
				if v > maxDelivered {
					maxDelivered = v
				}
			default:
				t.Fatalf("deliver #%d returned unexpected %d", i, v)
			}
		}

		if success != int(lockCount) {
			t.Fatalf("success = %d, want %d", success, lockCount)
		}
		if exhausted != concurrency-int(lockCount) {
			t.Fatalf("exhausted = %d, want %d", exhausted, concurrency-int(lockCount))
		}
		if maxDelivered > lockCount {
			t.Fatalf("max delivered = %d, exceeds lock_count %d", maxDelivered, lockCount)
		}

		got, err := client.Get(ctx, ContractDeliveredKey(contractID)).Int64()
		if err != nil {
			t.Fatalf("read counter: %v", err)
		}
		if got != lockCount {
			t.Fatalf("final delivered = %d, want %d", got, lockCount)
		}
	})

	t.Run("first increment sets ttl", func(t *testing.T) {
		counter, client, ctx := newTestCounter(t)
		const contractID = "contract-ttl"
		const ttl = 2 * time.Hour

		v, err := counter.Deliver(ctx, contractID, 5, ttl)
		if err != nil {
			t.Fatalf("deliver: %v", err)
		}
		if v != 1 {
			t.Fatalf("first delivered = %d, want 1", v)
		}

		gotTTL, err := client.TTL(ctx, ContractDeliveredKey(contractID)).Result()
		if err != nil {
			t.Fatalf("read ttl: %v", err)
		}
		if gotTTL <= 0 {
			t.Fatalf("ttl = %v, want > 0", gotTTL)
		}
		if gotTTL > ttl {
			t.Fatalf("ttl = %v, want <= %v", gotTTL, ttl)
		}
	})
}
