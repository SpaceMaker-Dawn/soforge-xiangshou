package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// T8（docs/待办清单 T8 / 《后端DDD架构》§7）：Outbox 第 4 步——把已落库的 PENDING 事件投递到
// Redis Streams，并按事件类型分发给消费者。拓扑：
//
//	业务事务 → outbox_events(PENDING) → worker Relay（标记 PUBLISHED）→ StreamPublisher
//	   → Redis Stream `guardcare:events` → StreamConsumer 按类型路由 → 幂等消费
//
// event_key 幂等沿用支付回调同款口径：Event.ID 全局唯一（ULID），消费侧以它去重。
// Streams 的 XACK 语义：消费者组确认后不再重投；处理失败时留在 PEL 由下次 pending 扫描重试。

// DefaultStreamName is the single event stream of the modular monolith (首版单流，按类型路由).
const DefaultStreamName = "guardcare:events"

// DefaultConsumerGroup 与实例名：多 worker 副本同组竞争消费（每事件只被一个实例处理）。
const (
	DefaultConsumerGroup = "worker"
	DefaultConsumerName  = "worker-1"
)

// StreamPublisher relays one claimed outbox event into the Redis Stream. 交给 Relay 的 Handler
// 组合使用：先投递（成功才标记 PUBLISHED），保证「业务行已提交 → 事件必达 Streams」的投递语义。
type StreamPublisher struct {
	RDB    *redis.Client
	Stream string
	// MaxLen caps the stream length (approximate trim) so a hot day cannot grow it unbounded.
	MaxLen int64
}

func NewStreamPublisher(rdb *redis.Client) *StreamPublisher {
	return &StreamPublisher{RDB: rdb, Stream: DefaultStreamName, MaxLen: 100_000}
}

// Publish marshals the event as stream fields. Returns the stream entry id.
func (p *StreamPublisher) Publish(ctx context.Context, ev *Event) (string, error) {
	stream := p.Stream
	if stream == "" {
		stream = DefaultStreamName
	}
	maxLen := p.MaxLen
	if maxLen <= 0 {
		maxLen = 100_000
	}
	return p.RDB.XAdd(ctx, &redis.XAddArgs{
		Stream: stream,
		MaxLen: maxLen,
		Approx: true,
		Values: map[string]any{
			"id":            ev.ID,
			"aggregateType": ev.AggregateType,
			"aggregateId":   ev.AggregateID,
			"eventType":     ev.EventType,
			"payload":       string(ev.Payload),
			"createdAt":     fmt.Sprintf("%d", ev.CreatedAt),
		},
	}).Result()
}

// EventHandler dispatches one event by type. 未知类型返回 nil（PUBLISHED）：
// outbox 是全模块共享总线，消费者只认领自己关心的类型，不因陌生类型阻塞流。
type EventHandler func(ctx context.Context, ev *Event) error

// StreamConsumer consumes the stream through a consumer group with per-type routing.
type StreamConsumer struct {
	RDB      *redis.Client
	Stream   string
	Group    string
	Consumer string
	// Handlers routes event types to consumers. Missing type → logged and acked.
	Handlers map[string]EventHandler
	// Batch is the XREADGROUP count per tick (default 50).
	Batch int64
	// BlockMs is the XREADGROUP block per tick (default 2s; 0 → no block).
	BlockMs int64
}

func NewStreamConsumer(rdb *redis.Client, handlers map[string]EventHandler) *StreamConsumer {
	return &StreamConsumer{RDB: rdb, Stream: DefaultStreamName, Group: DefaultConsumerGroup,
		Consumer: DefaultConsumerName, Handlers: handlers, Batch: 50, BlockMs: 2000}
}

// EnsureGroup creates the consumer group idempotently (BUSYGROUP is fine). Start at the stream
// head (not 0) so a fresh deploy does not replay the whole history.
func (c *StreamConsumer) EnsureGroup(ctx context.Context) error {
	err := c.RDB.XGroupCreateMkStream(ctx, c.stream(), c.group(), "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return err
	}
	return nil
}

// ConsumeOnce reads one batch, dispatches each event, acks on success. Returns the handled count.
func (c *StreamConsumer) ConsumeOnce(ctx context.Context) (int, error) {
	if err := c.EnsureGroup(ctx); err != nil {
		return 0, err
	}
	res, err := c.RDB.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    c.group(),
		Consumer: c.consumer(),
		Streams:  []string{c.stream(), ">"},
		Count:    c.batch(),
		Block:    time.Duration(c.blockMs()) * time.Millisecond,
	}).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	handled := 0
	for _, stream := range res {
		for _, msg := range stream.Messages {
			ev, perr := parseStreamMessage(msg)
			if perr != nil {
				// A malformed entry cannot be retried into shape: log loudly and ack so it never
				// wedges the group. Producers are in-process, so this is a code bug, not a retryable fault.
				log.Printf("[worker] stream: malformed event %s: %v", msg.ID, perr)
				_ = c.RDB.XAck(ctx, c.stream(), c.group(), msg.ID).Err()
				continue
			}
			if derr := c.dispatch(ctx, ev); derr != nil {
				// Do NOT ack: the entry stays in the PEL and is retried on the next sweep.
				log.Printf("[worker] stream: handler %s failed (will retry in PEL): %v", ev.EventType, derr)
				continue
			}
			_ = c.RDB.XAck(ctx, c.stream(), c.group(), msg.ID).Err()
			handled++
		}
	}
	return handled, nil
}

// ReclaimPending re-reads entries delivered to this consumer but never acked (crash window).
func (c *StreamConsumer) ReclaimPending(ctx context.Context) (int, error) {
	res, err := c.RDB.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    c.group(),
		Consumer: c.consumer(),
		Streams:  []string{c.stream(), "0"},
		Count:    c.batch(),
	}).Result()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	handled := 0
	for _, stream := range res {
		for _, msg := range stream.Messages {
			ev, perr := parseStreamMessage(msg)
			if perr != nil {
				_ = c.RDB.XAck(ctx, c.stream(), c.group(), msg.ID).Err()
				continue
			}
			if derr := c.dispatch(ctx, ev); derr != nil {
				log.Printf("[worker] stream: pending handler %s still failing: %v", ev.EventType, derr)
				continue
			}
			_ = c.RDB.XAck(ctx, c.stream(), c.group(), msg.ID).Err()
			handled++
		}
	}
	return handled, nil
}

func (c *StreamConsumer) dispatch(ctx context.Context, ev *Event) error {
	h, ok := c.Handlers[ev.EventType]
	if !ok {
		log.Printf("[worker] stream: no consumer for %s (acked, no-op)", ev.EventType)
		return nil
	}
	return h(ctx, ev)
}

func (c *StreamConsumer) stream() string {
	if c.Stream == "" {
		return DefaultStreamName
	}
	return c.Stream
}

func (c *StreamConsumer) group() string {
	if c.Group == "" {
		return DefaultConsumerGroup
	}
	return c.Group
}

func (c *StreamConsumer) consumer() string {
	if c.Consumer == "" {
		return DefaultConsumerName
	}
	return c.Consumer
}

func (c *StreamConsumer) batch() int64 {
	if c.Batch <= 0 {
		return 50
	}
	return c.Batch
}

func (c *StreamConsumer) blockMs() int64 {
	if c.BlockMs < 0 {
		return 0
	}
	return c.BlockMs
}

// parseStreamMessage rebuilds an Event from stream fields; malformed rows error out.
func parseStreamMessage(msg redis.XMessage) (*Event, error) {
	get := func(k string) string {
		if v, ok := msg.Values[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	id := get("id")
	eventType := get("eventType")
	if id == "" || eventType == "" {
		return nil, fmt.Errorf("stream entry missing id/eventType")
	}
	var createdAt int64
	_, _ = fmt.Sscanf(get("createdAt"), "%d", &createdAt)
	payload := []byte(get("payload"))
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	// sanity: payload must be valid JSON
	var probe json.RawMessage
	if err := json.Unmarshal(payload, &probe); err != nil {
		return nil, fmt.Errorf("payload not json: %w", err)
	}
	return &Event{
		ID: id, AggregateType: get("aggregateType"), AggregateID: get("aggregateId"),
		EventType: eventType, Payload: payload, Status: StatusPublished, CreatedAt: createdAt,
	}, nil
}
