package event

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
)

type captureProducer struct {
	mu       sync.Mutex
	messages []Message
}

func (p *captureProducer) Publish(ctx context.Context, msg Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages = append(p.messages, msg)
	return nil
}

func (p *captureProducer) all() []Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Message(nil), p.messages...)
}

type memCommitter struct {
	mu     sync.Mutex
	offset int64
	calls  int
}

func (c *memCommitter) Commit(ctx context.Context, topic string, partition int, offset int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset = offset
	c.calls++
	return nil
}

type stubPersister struct {
	mu     sync.Mutex
	events []Event
	failN  int // 前 N 次调用返回错误
	calls  int
}

func (s *stubPersister) Persist(ctx context.Context, e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.calls <= s.failN {
		return fmt.Errorf("db down (call %d)", s.calls)
	}
	s.events = append(s.events, e)
	return nil
}

type orderLog struct {
	mu    sync.Mutex
	steps []string
}

func (l *orderLog) add(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.steps = append(l.steps, s)
}

type loggingPersister struct {
	inner *stubPersister
	log   *orderLog
}

func (p *loggingPersister) Persist(ctx context.Context, e Event) error {
	p.log.add("persist")
	return p.inner.Persist(ctx, e)
}

type loggingCommitter struct {
	inner *memCommitter
	log   *orderLog
}

func (c *loggingCommitter) Commit(ctx context.Context, topic string, partition int, offset int64) error {
	c.log.add("commit")
	return c.inner.Commit(ctx, topic, partition, offset)
}

func msg(t *testing.T, e Event, offset int64) Message {
	t.Helper()
	payload, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return Message{Topic: "ad.events", Key: e.RequestID, Partition: 0, Offset: offset, Payload: payload}
}

func TestEvent_PartitionKeyIsRequestID(t *testing.T) {
	producer := &captureProducer{}
	p := NewPipeline("ad.events", "ad.events.dlq", producer, NewMemDedupe(), &stubPersister{}, &memCommitter{})

	e := Event{RequestID: "rid-42", EventType: "IMPRESSION", Amount: "0.0200"}
	if err := p.Publish(context.Background(), e); err != nil {
		t.Fatalf("publish: %v", err)
	}
	sent := producer.all()
	if len(sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(sent))
	}
	if sent[0].Key != "rid-42" {
		t.Fatalf("partition key = %q, want rid-42", sent[0].Key)
	}
	if sent[0].Headers["request_id"] != "rid-42" {
		t.Fatalf("headers = %+v, want request_id", sent[0].Headers)
	}
}

func TestEvent_DuplicateDeliveryNotChargedTwice(t *testing.T) {
	persist := &stubPersister{}
	p := NewPipeline("ad.events", "ad.events.dlq", &captureProducer{}, NewMemDedupe(), persist, &memCommitter{})
	ctx := context.Background()
	e := Event{RequestID: "rid-dup", EventType: "CLICK", Amount: "1.5000"}
	m := msg(t, e, 1)

	if err := p.Consume(ctx, m); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if err := p.Consume(ctx, m); err != nil {
		t.Fatalf("duplicate consume: %v", err)
	}
	if len(persist.events) != 1 {
		t.Fatalf("persisted = %d, want 1 (duplicate must not charge again)", len(persist.events))
	}
}

func TestEvent_CommitOnlyAfterPersistSuccess(t *testing.T) {
	log := &orderLog{}
	persist := &stubPersister{failN: 1}
	commit := &memCommitter{}
	p := NewPipeline("ad.events", "ad.events.dlq", &captureProducer{},
		NewMemDedupe(), &loggingPersister{inner: persist, log: log}, &loggingCommitter{inner: commit, log: log})
	ctx := context.Background()
	e := Event{RequestID: "rid-order", EventType: "CONVERSION", Amount: "9.0000"}
	m := msg(t, e, 7)

	// 第一次：落库失败 → 不 commit。
	if err := p.Consume(ctx, m); err == nil {
		t.Fatal("first consume should fail")
	}
	if commit.calls != 0 {
		t.Fatalf("commit called %d times after persist failure, want 0", commit.calls)
	}

	// 修复后重放：先 persist 后 commit。
	persist.failN = 0
	if err := p.Consume(ctx, m); err != nil {
		t.Fatalf("retry consume: %v", err)
	}
	if commit.offset != 7 {
		t.Fatalf("committed offset = %d, want 7", commit.offset)
	}
	if len(log.steps) < 2 || log.steps[len(log.steps)-2] != "persist" || log.steps[len(log.steps)-1] != "commit" {
		t.Fatalf("order = %v, want persist before commit", log.steps)
	}
}

func TestEvent_FailureGoesToDLQNotSilentlyDropped(t *testing.T) {
	producer := &captureProducer{}
	persist := &stubPersister{failN: 1}
	p := NewPipeline("ad.events", "ad.events.dlq", producer, NewMemDedupe(), persist, &memCommitter{})
	ctx := context.Background()
	e := Event{RequestID: "rid-dlq", EventType: "IMPRESSION", Amount: "0.0200"}

	err := p.Consume(ctx, msg(t, e, 3))
	if err == nil || !errors.Is(err, err) {
		t.Fatalf("consume should fail: %v", err)
	}
	dlq := []Message{}
	for _, m := range producer.all() {
		if m.Topic == "ad.events.dlq" {
			dlq = append(dlq, m)
		}
	}
	if len(dlq) != 1 {
		t.Fatalf("dlq messages = %d, want 1", len(dlq))
	}
	if dlq[0].Headers["request_id"] != "rid-dlq" {
		t.Fatalf("dlq headers = %+v, want request_id", dlq[0].Headers)
	}
	if dlq[0].Headers["dlq_reason"] == "" {
		t.Fatal("dlq message must carry a reason")
	}
}
