package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

func eventRouter(sink EventSink) *gin.Engine {
	gin.SetMode(gin.TestMode)
	return NewRouter(Deps{Events: sink})
}

func postEvent(r *gin.Engine, body string, requestID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/open/events", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if requestID != "" {
		req.Header.Set(response.RequestIDHeader, requestID)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func waitForEvents(t *testing.T, sink *InMemoryEventSink, n int) []Event {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sink.Len() >= n {
			return sink.Events()
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %d events, got %d", n, sink.Len())
	return nil
}

func TestEvent_MissingRequestIDReturns400(t *testing.T) {
	r := eventRouter(NewInMemoryEventSink())
	w := postEvent(r, `{"event_type":"IMPRESSION"}`, "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	var got Response
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Code != CodeInvalidArgument {
		t.Fatalf("code = %q, want INVALID_ARGUMENT", got.Code)
	}
}

func TestEvent_InvalidEventTypeReturns400(t *testing.T) {
	r := eventRouter(NewInMemoryEventSink())
	w := postEvent(r, `{"event_type":"SHARE"}`, "rid-1")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestEvent_ThreeTypesRecordedSeparately(t *testing.T) {
	sink := NewInMemoryEventSink()
	r := eventRouter(sink)

	cases := []struct {
		typ    string
		amount string
	}{
		{EventImpression, "0.0200"},
		{EventClick, "1.5000"},
		{EventConversion, "12.0000"},
	}
	for i, tc := range cases {
		body := `{"event_type":"` + tc.typ + `","unit_id":1,"creative_id":2,"amount":"` + tc.amount + `"}`
		w := postEvent(r, body, "rid-"+tc.typ)
		if w.Code != http.StatusOK {
			t.Fatalf("case %d status = %d, want 200: %s", i, w.Code, w.Body.String())
		}
	}

	events := waitForEvents(t, sink, 3)
	got := map[string]Event{}
	for _, e := range events {
		got[e.EventType] = e
	}
	for _, tc := range cases {
		e, ok := got[tc.typ]
		if !ok {
			t.Fatalf("event type %s missing", tc.typ)
		}
		if e.Amount != tc.amount {
			t.Fatalf("%s amount = %q, want %q", tc.typ, e.Amount, tc.amount)
		}
		if e.RequestID != "rid-"+tc.typ {
			t.Fatalf("%s request_id = %q", tc.typ, e.RequestID)
		}
	}
}

type slowSink struct {
	inner  *InMemoryEventSink
	notify chan struct{}
}

func (s *slowSink) Record(ctx context.Context, e Event) error {
	time.Sleep(150 * time.Millisecond)
	err := s.inner.Record(ctx, e)
	select {
	case s.notify <- struct{}{}:
	default:
	}
	return err
}

func TestEvent_ReportDoesNotBlockCaller(t *testing.T) {
	sink := &slowSink{inner: NewInMemoryEventSink(), notify: make(chan struct{}, 8)}
	r := eventRouter(sink)

	start := time.Now()
	w := postEvent(r, `{"event_type":"IMPRESSION","unit_id":1,"creative_id":2,"amount":"0.0200"}`, "rid-slow")
	elapsed := time.Since(start)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	// 异步落库：响应不能等待 150ms 的落库耗时。
	if elapsed > 100*time.Millisecond {
		t.Fatalf("report blocked for %v, want < 100ms", elapsed)
	}
	select {
	case <-sink.notify:
	case <-time.After(2 * time.Second):
		t.Fatal("event never recorded")
	}
}
