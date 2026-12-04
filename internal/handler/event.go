package handler

import (
	"context"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

// 事件类型枚举（FR-C02~C04）。
const (
	EventImpression = "IMPRESSION"
	EventClick      = "CLICK"
	EventConversion = "CONVERSION"
)

// Event 是一次曝光/点击/转化上报的最小快照；金额为 decimal 字符串（铁律 1）。
type Event struct {
	RequestID  string
	EventType  string
	UnitID     int64
	CreativeID int64
	Amount     string
}

// EventSink 抽象事件落库；幂等去重与扣费由 internal/event 管道负责（F3.8）。
type EventSink interface {
	Record(ctx context.Context, e Event) error
}

// InMemoryEventSink 提供零依赖的落库实现，供单测与本地演示。
type InMemoryEventSink struct {
	mu     sync.Mutex
	events []Event
}

func NewInMemoryEventSink() *InMemoryEventSink {
	return &InMemoryEventSink{}
}

func (s *InMemoryEventSink) Record(ctx context.Context, e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, e)
	return nil
}

func (s *InMemoryEventSink) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, len(s.events))
	copy(out, s.events)
	return out
}

func (s *InMemoryEventSink) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

// reportEvent 上报接口：缺 request_id 直接 400；落库异步进行，不阻塞调用方。
func (d Deps) reportEvent(c *gin.Context) {
	rid := c.GetHeader(response.RequestIDHeader)
	if rid == "" {
		Fail(c, 400, CodeInvalidArgument, "missing request_id header")
		return
	}
	var req struct {
		EventType  string `json:"event_type"`
		UnitID     int64  `json:"unit_id"`
		CreativeID int64  `json:"creative_id"`
		Amount     string `json:"amount"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid event body")
		return
	}
	switch req.EventType {
	case EventImpression, EventClick, EventConversion:
	default:
		Fail(c, 400, CodeInvalidArgument, "event_type must be IMPRESSION, CLICK or CONVERSION")
		return
	}
	if d.Events == nil {
		Fail(c, 500, CodeInternal, "event sink not configured")
		return
	}
	ev := Event{
		RequestID:  rid,
		EventType:  req.EventType,
		UnitID:     req.UnitID,
		CreativeID: req.CreativeID,
		Amount:     req.Amount,
	}
	// 与请求生命周期解耦：响应返回后仍继续落库（不阻塞竞价链路）。
	ctx := context.WithoutCancel(c.Request.Context())
	go func() { _ = d.Events.Record(ctx, ev) }()

	OK(c, gin.H{"accepted": true})
}
