package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/yunhesheng/ad-delivery/internal/model"
	"github.com/yunhesheng/ad-delivery/internal/store"
)

func contractFixture(t *testing.T) (*ContractService, context.Context, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	counter, err := store.NewContractCounter(context.Background(), client)
	if err != nil {
		t.Fatalf("counter: %v", err)
	}
	return NewContractService(NewInMemoryContractStore(), counter), context.Background(), mr
}

func TestContract_AdvertiserCreatesPendingConfirm(t *testing.T) {
	svc, ctx, _ := contractFixture(t)
	c, err := svc.Create(ctx, "ADVERTISER", 1, 2, 3, 100)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if c.Status != model.ContractPendingConfirm {
		t.Fatalf("status = %s, want PENDING_CONFIRM", c.Status)
	}
	// 待媒体确认不占流量。
	avail, err := svc.Available(ctx, c.ID)
	if err != nil {
		t.Fatalf("available: %v", err)
	}
	if avail {
		t.Fatal("pending contract must not enter priority pool")
	}
	if _, err := svc.DeliverOnce(ctx, c.ID); !errors.Is(err, ErrContractNotActive) {
		t.Fatalf("deliver error = %v, want ErrContractNotActive", err)
	}
}

func TestContract_PlatformCannotCreate(t *testing.T) {
	svc, ctx, _ := contractFixture(t)
	for _, role := range []string{"ADMIN", "MEDIA", ""} {
		if _, err := svc.Create(ctx, role, 1, 2, 3, 10); !errors.Is(err, ErrForbiddenRole) {
			t.Fatalf("role %q error = %v, want ErrForbiddenRole", role, err)
		}
	}
}

func TestContract_MediaConfirmActivatesPool(t *testing.T) {
	svc, ctx, _ := contractFixture(t)
	c, _ := svc.Create(ctx, "ADVERTISER", 1, 2, 3, 10)

	// 其他媒体不能确认。
	if _, err := svc.Confirm(ctx, c.ID, 999); !errors.Is(err, ErrForbiddenRole) {
		t.Fatalf("cross-media confirm error = %v, want ErrForbiddenRole", err)
	}
	confirmed, err := svc.Confirm(ctx, c.ID, 2)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Status != model.ContractExecuting {
		t.Fatalf("status = %s, want EXECUTING", confirmed.Status)
	}
	avail, _ := svc.Available(ctx, c.ID)
	if !avail {
		t.Fatal("confirmed contract should be available")
	}
	// 重复确认是非法迁移。
	if _, err := svc.Confirm(ctx, c.ID, 2); !errors.Is(err, model.ErrIllegalTransition) {
		t.Fatalf("double confirm error = %v, want ErrIllegalTransition", err)
	}
}

func TestContract_100ConcurrentNeverExceedsLockCount(t *testing.T) {
	svc, ctx, _ := contractFixture(t)
	c, _ := svc.Create(ctx, "ADVERTISER", 1, 2, 3, 100)
	if _, err := svc.Confirm(ctx, c.ID, 2); err != nil {
		t.Fatalf("confirm: %v", err)
	}

	var okCount, denyCount int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			n, err := svc.DeliverOnce(ctx, c.ID)
			if err == nil && n > 0 {
				atomic.AddInt64(&okCount, 1)
			} else {
				atomic.AddInt64(&denyCount, 1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if okCount != 100 || denyCount != 0 {
		t.Fatalf("ok = %d deny = %d, want 100/0", okCount, denyCount)
	}
	got, _ := svc.Get(ctx, c.ID)
	if got.Delivered != 100 {
		t.Fatalf("delivered = %d, want exactly 100", got.Delivered)
	}

	// 第 101 次：达量，释放回 ADX。
	if _, err := svc.DeliverOnce(ctx, c.ID); !errors.Is(err, ErrContractExhausted) {
		t.Fatalf("error = %v, want ErrContractExhausted", err)
	}
	avail, _ := svc.Available(ctx, c.ID)
	if avail {
		t.Fatal("exhausted contract must leave priority pool")
	}
	got, _ = svc.Get(ctx, c.ID)
	if got.Delivered != 100 {
		t.Fatalf("delivered drifted to %d, want 100", got.Delivered)
	}
}

func TestContract_DeliverRequiresExecutingStatus(t *testing.T) {
	svc, ctx, _ := contractFixture(t)
	c, _ := svc.Create(ctx, "ADVERTISER", 1, 2, 3, 10)
	if _, err := svc.DeliverOnce(ctx, c.ID); !errors.Is(err, ErrContractNotActive) {
		t.Fatalf("error = %v, want ErrContractNotActive", err)
	}
}
