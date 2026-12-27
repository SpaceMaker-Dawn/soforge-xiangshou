package outbox

import (
	"context"
	"errors"
	"testing"
)

// memStore is an in-memory Store used to test the relay's retry / FAILED / purge semantics without a DB.
type memStore struct {
	rows      []*Event
	failTimes int            // fail every event this many times before success
	failOnce  map[string]int // per-event failures before success
	failCount map[string]int
}

func newMemStore() *memStore { return &memStore{failCount: map[string]int{}, failOnce: map[string]int{}} }

func (m *memStore) Enqueue(_ context.Context, ev *Event) error {
	m.rows = append(m.rows, ev)
	return nil
}

func (m *memStore) EnqueueTx(_ any, ev *Event) error { return m.Enqueue(context.Background(), ev) }

// Relay mirrors the SQL semantics: claim PENDING available <= now, call handle, on error bump
// attempts and backoff or move to FAILED at MaxAttempts; on success mark PUBLISHED.
func (m *memStore) Relay(_ context.Context, nowMs int64, limit int, handle Handler) (int, error) {
	processed := 0
	for _, ev := range m.rows {
		if ev.Status != StatusPending || ev.AvailableAt > nowMs || processed >= limit {
			continue
		}
		processed++
		budget := m.failTimes
		if n, ok := m.failOnce[ev.ID]; ok {
			budget = n
		}
		if m.failCount[ev.ID] < budget {
			m.failCount[ev.ID]++
			ev.Attempts++
			if ev.Attempts >= MaxAttempts {
				ev.Status = StatusFailed
			} else {
				ev.AvailableAt = nowMs + int64(1<<uint(ev.Attempts-1))*30000
			}
			continue
		}
		if err := handle(context.Background(), ev); err != nil {
			ev.Attempts++
			if ev.Attempts >= MaxAttempts {
				ev.Status = StatusFailed
			} else {
				ev.AvailableAt = nowMs + int64(1<<uint(ev.Attempts-1))*30000
			}
			continue
		}
		ev.Status = StatusPublished
		ev.Attempts++
		ev.PublishedAt = nowMs
	}
	return processed, nil
}

func (m *memStore) PurgePublished(_ context.Context, cutoffMs int64) (int64, error) {
	var kept []*Event
	var removed int64
	for _, ev := range m.rows {
		if ev.Status == StatusPublished && ev.CreatedAt < cutoffMs {
			removed++
			continue
		}
		kept = append(kept, ev)
	}
	m.rows = kept
	return removed, nil
}

func TestNewEventDefaults(t *testing.T) {
	ev, err := New("order", "o-1", "ORDER_PAID", map[string]any{"amountCents": 100}, 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if ev.ID == "" || len(ev.ID) != 26 || ev.Status != StatusPending || ev.Attempts != 0 || ev.CreatedAt == 0 {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if string(ev.Payload) != `{"amountCents":100}` {
		t.Fatalf("payload = %s", ev.Payload)
	}
	if _, err := New("", "o-1", "X", nil, 1); err == nil {
		t.Fatalf("missing aggregate type must fail")
	}
	if ev, err := New("order", "o-2", "X", nil, 5); err != nil || string(ev.Payload) != "{}" || ev.AvailableAt != 5 {
		t.Fatalf("nil payload: %+v %v", ev, err)
	}
}

func TestRelayServicePublishesAndRetries(t *testing.T) {
	store := newMemStore()
	ctx := context.Background()
	okEv, _ := New("order", "o-1", "ORDER_PAID", nil, 1000)
	badEv, _ := New("order", "o-2", "ORDER_PAID", nil, 1000)
	_ = store.Enqueue(ctx, okEv)
	_ = store.Enqueue(ctx, badEv)
	// exactly one failed attempt: the store fails badEv's first claim, then everything succeeds
	store.failOnce = map[string]int{badEv.ID: 1}

	svc := NewRelayService(store, func(_ context.Context, _ *Event) error { return nil })
	svc.SetClock(func() int64 { return 1000 })

	n, err := svc.RunOnce(ctx)
	if err != nil || n != 2 {
		t.Fatalf("RunOnce = %d,%v", n, err)
	}
	if okEv.Status != StatusPublished || okEv.Attempts != 1 {
		t.Fatalf("ok event = %+v", okEv)
	}
	if badEv.Status != StatusPending || badEv.Attempts != 1 || badEv.AvailableAt <= 1000 {
		t.Fatalf("failed event must stay PENDING with backoff: %+v", badEv)
	}
	// before backoff elapses, nothing is claimed
	if n, _ := svc.RunOnce(ctx); n != 0 {
		t.Fatalf("backoff not respected: processed %d", n)
	}
	// after backoff, it is retried and succeeds
	svc.SetClock(func() int64 { return badEv.AvailableAt + 1 })
	if n, _ := svc.RunOnce(ctx); n != 1 || badEv.Status != StatusPublished || badEv.Attempts != 2 {
		t.Fatalf("retry: n=%d ev=%+v", n, badEv)
	}
}

func TestRelayServiceMovesToFailedAfterMaxAttempts(t *testing.T) {
	store := newMemStore()
	ctx := context.Background()
	ev, _ := New("order", "o-1", "X", nil, 1000)
	_ = store.Enqueue(ctx, ev)
	store.failTimes = MaxAttempts

	svc := NewRelayService(store, func(context.Context, *Event) error { return errors.New("always") })
	now := int64(1000)
	svc.SetClock(func() int64 { return now })
	for i := 0; i < MaxAttempts; i++ {
		if _, err := svc.RunOnce(ctx); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		now = ev.AvailableAt + 1
	}
	if ev.Status != StatusFailed || ev.Attempts != MaxAttempts {
		t.Fatalf("event must be FAILED after %d attempts: %+v", MaxAttempts, ev)
	}
}

func TestPurgeAndNoStoreNoop(t *testing.T) {
	store := newMemStore()
	ctx := context.Background()
	oldEv, _ := New("order", "o-1", "X", nil, 1000)
	oldEv.Status = StatusPublished
	oldEv.CreatedAt = 1000
	freshEv, _ := New("order", "o-2", "X", nil, 5000)
	freshEv.Status = StatusPublished
	pendingEv, _ := New("order", "o-3", "X", nil, 1000)
	store.rows = []*Event{oldEv, freshEv, pendingEv}

	svc := NewRelayService(store, func(context.Context, *Event) error { return nil })
	svc.SetClock(func() int64 { return 1000 + DefaultPublishedRetention + 1 })
	removed, err := svc.Purge(ctx)
	if err != nil || removed != 1 {
		t.Fatalf("Purge = %d,%v", removed, err)
	}
	if len(store.rows) != 2 {
		t.Fatalf("rows left = %d", len(store.rows))
	}
	// a relay service without a store is a safe no-op
	empty := &RelayService{}
	if n, err := empty.RunOnce(ctx); n != 0 || err != nil {
		t.Fatalf("empty RunOnce = %d,%v", n, err)
	}
	if n, err := empty.Purge(ctx); n != 0 || err != nil {
		t.Fatalf("empty Purge = %d,%v", n, err)
	}
}
