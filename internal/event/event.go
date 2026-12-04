// Package event 是事件消费管道：Kafka 生产/消费、幂等去重与位点管理。
//
// 硬规则（tech-stack.md §3.2 / 铁律 5）：
//   - 分区键必须是 request_id；
//   - 同一 (request_id, event_type) 只允许扣费一次；
//   - 落库成功后才允许 commit 位点；
//   - 消费失败进 DLQ，不允许静默丢弃。
package event

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// Event 与 handler.Event 同构，但独立定义以保持模块边界。
type Event struct {
	RequestID  string `json:"request_id"`
	EventType  string `json:"event_type"`
	UnitID     int64  `json:"unit_id"`
	CreativeID int64  `json:"creative_id"`
	Amount     string `json:"amount"`
}

// Message 是 Kafka 消息抽象；Key 即分区键。
type Message struct {
	Topic     string
	Key       string
	Headers   map[string]string
	Payload   []byte
	Partition int
	Offset    int64
}

// Producer 抽象 Kafka 生产者。
type Producer interface {
	Publish(ctx context.Context, msg Message) error
}

// OffsetCommitter 抽象位点提交；落库成功后才能调用。
type OffsetCommitter interface {
	Commit(ctx context.Context, topic string, partition int, offset int64) error
}

// Deduper 幂等去重：key = request_id:event_type。
type Deduper interface {
	Seen(ctx context.Context, key string) (bool, error)
	Mark(ctx context.Context, key string) error
}

// Persister 消费流水落库（consumption 表，只增不改）。
type Persister interface {
	Persist(ctx context.Context, e Event) error
}

// MemDedupe 内存去重实现，供单测与演示；生产实现走 Redis SETNX + TTL。
type MemDedupe struct {
	mu   sync.Mutex
	seen map[string]bool
}

func NewMemDedupe() *MemDedupe {
	return &MemDedupe{seen: map[string]bool{}}
}

func (d *MemDedupe) Seen(ctx context.Context, key string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.seen[key], nil
}

func (d *MemDedupe) Mark(ctx context.Context, key string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seen[key] = true
	return nil
}

// DedupeKey 返回幂等键：request_id + event_type（铁律 5）。
func DedupeKey(e Event) string {
	return e.RequestID + ":" + e.EventType
}

// Pipeline 编排生产与消费。
type Pipeline struct {
	topic    string
	dlqTopic string
	producer Producer
	dedupe   Deduper
	persist  Persister
	commit   OffsetCommitter
}

func NewPipeline(topic, dlqTopic string, producer Producer, dedupe Deduper, persist Persister, commit OffsetCommitter) *Pipeline {
	return &Pipeline{topic: topic, dlqTopic: dlqTopic, producer: producer, dedupe: dedupe, persist: persist, commit: commit}
}

// Publish 发布事件：分区键 = request_id，request_id 同时写入消息头。
func (p *Pipeline) Publish(ctx context.Context, e Event) error {
	payload, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("event: marshal: %w", err)
	}
	return p.producer.Publish(ctx, Message{
		Topic:   p.topic,
		Key:     e.RequestID,
		Headers: map[string]string{"request_id": e.RequestID, "event_type": e.EventType},
		Payload: payload,
	})
}

// Consume 处理一条消息：去重 → 落库 → 标记 → commit。
// 任何失败都不 commit，并转发 DLQ；重投由上游负责。
func (p *Pipeline) Consume(ctx context.Context, msg Message) error {
	var e Event
	if err := json.Unmarshal(msg.Payload, &e); err != nil {
		p.toDLQ(ctx, msg, "unmarshal: "+err.Error())
		return fmt.Errorf("event: unmarshal payload: %w", err)
	}
	key := DedupeKey(e)

	seen, err := p.dedupe.Seen(ctx, key)
	if err != nil {
		p.toDLQ(ctx, msg, "dedupe: "+err.Error())
		return err
	}
	if seen {
		// 重投：不重复扣费，但位点仍要推进，避免无限重放。
		return p.commit.Commit(ctx, msg.Topic, msg.Partition, msg.Offset)
	}

	if err := p.persist.Persist(ctx, e); err != nil {
		p.toDLQ(ctx, msg, "persist: "+err.Error())
		return err // 不 commit：位点不动，等待修复后重放
	}
	if err := p.dedupe.Mark(ctx, key); err != nil {
		p.toDLQ(ctx, msg, "mark: "+err.Error())
		return err
	}
	return p.commit.Commit(ctx, msg.Topic, msg.Partition, msg.Offset)
}

// toDLQ 失败进死信队列，保留 request_id 便于排查，绝不静默丢弃。
func (p *Pipeline) toDLQ(ctx context.Context, msg Message, reason string) {
	_ = p.producer.Publish(ctx, Message{
		Topic:   p.dlqTopic,
		Key:     msg.Key,
		Headers: map[string]string{"request_id": msg.Key, "dlq_reason": reason},
		Payload: msg.Payload,
	})
}
