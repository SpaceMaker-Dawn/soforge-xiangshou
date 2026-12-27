package outbox

import (
	"testing"

	"github.com/redis/go-redis/v9"
)

// T8 单测：Streams 投递载荷与解析往返（不连 Redis，纯函数部分）。

func TestStreamMessageRoundTrip(t *testing.T) {
	ev, err := New("order", "01ORDER", EventTypePaymentSucceeded, map[string]any{"orderId": "01ORDER"}, 1700000000000)
	if err != nil {
		t.Fatalf("new event: %v", err)
	}
	msg := redis.XMessage{
		ID: "1700000000000-0",
		Values: map[string]any{
			"id": ev.ID, "aggregateType": ev.AggregateType, "aggregateId": ev.AggregateID,
			"eventType": ev.EventType, "payload": string(ev.Payload), "createdAt": "1700000000000",
		},
	}
	got, err := parseStreamMessage(msg)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.ID != ev.ID || got.EventType != ev.EventType || got.AggregateID != ev.AggregateID {
		t.Fatalf("round trip mismatch: %+v vs %+v", got, ev)
	}
}

func TestParseStreamMessageRejectsMalformed(t *testing.T) {
	if _, err := parseStreamMessage(redis.XMessage{ID: "1-1", Values: map[string]any{"eventType": "x"}}); err == nil {
		t.Fatalf("missing id must error")
	}
	if _, err := parseStreamMessage(redis.XMessage{ID: "1-1", Values: map[string]any{"id": "a", "eventType": "x", "payload": "{not-json"}}); err == nil {
		t.Fatalf("non-json payload must error")
	}
}

func TestStreamDefaultsArePinned(t *testing.T) {
	p := NewStreamPublisher(nil)
	if p.Stream != DefaultStreamName || p.MaxLen != 100_000 {
		t.Fatalf("publisher defaults = %s/%d", p.Stream, p.MaxLen)
	}
	c := NewStreamConsumer(nil, map[string]EventHandler{})
	if c.Stream != DefaultStreamName || c.Group != DefaultConsumerGroup || c.Consumer != DefaultConsumerName {
		t.Fatalf("consumer defaults drifted: %s/%s/%s", c.Stream, c.Group, c.Consumer)
	}
	if c.batch() != 50 || c.blockMs() != 2000 {
		t.Fatalf("consumer batch/block defaults = %d/%d", c.batch(), c.blockMs())
	}
}
