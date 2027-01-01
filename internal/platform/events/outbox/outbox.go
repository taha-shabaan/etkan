// Package outbox implements the transactional outbox seam between Bounded Contexts (ADR-0008).
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/etkan/server/internal/platform/database"
	"github.com/etkan/server/internal/shared/contracts/bus"
	"github.com/etkan/server/internal/shared/domain/event"
	"github.com/google/uuid"
)

// Record represents a persisted domain event awaiting dispatch.
type Record struct {
	ID            uuid.UUID
	OrgID         *uuid.UUID
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       []byte
	OccurredAt    time.Time
	PublishedAt   *time.Time
	Attempts      int
	// Raw holds the original in-process event when using MemoryStore.
	Raw event.Event
}

// Writer appends uncommitted Aggregate events atomically within the current DB transaction.
type Writer interface {
	Append(ctx context.Context, aggregateType string, events ...event.Event) error
}

// Store extends Writer with polling and publication tracking for the outbox dispatcher.
type Store interface {
	Writer
	FetchPending(ctx context.Context, limit int) ([]Record, error)
	MarkPublished(ctx context.Context, id uuid.UUID, publishedAt time.Time) error
}

func prepareRecord(aggregateType string, evt event.Event) (Record, error) {
	payload, err := json.Marshal(evt)
	if err != nil {
		return Record{}, fmt.Errorf("marshal outbox event %s: %w", evt.EventType(), err)
	}
	var orgPtr *uuid.UUID
	if tid := evt.TenantID(); tid != uuid.Nil {
		tidCopy := tid
		orgPtr = &tidCopy
	}
	return Record{
		ID:            evt.EventID(),
		OrgID:         orgPtr,
		AggregateType: aggregateType,
		AggregateID:   evt.AggregateID().String(),
		EventType:     evt.EventType(),
		Payload:       payload,
		OccurredAt:    evt.OccurredAt(),
		Raw:           evt,
	}, nil
}

// MemoryStore is an in-memory Outbox Store for fast unit & HTTP tests.
type MemoryStore struct {
	mu      sync.Mutex
	records []Record
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{}
}

func (s *MemoryStore) Append(_ context.Context, aggregateType string, events ...event.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, evt := range events {
		if evt == nil {
			continue
		}
		rec, err := prepareRecord(aggregateType, evt)
		if err != nil {
			return err
		}
		s.records = append(s.records, rec)
	}
	return nil
}

func (s *MemoryStore) FetchPending(_ context.Context, limit int) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, r := range s.records {
		if r.PublishedAt == nil {
			out = append(out, r)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (s *MemoryStore) MarkPublished(_ context.Context, id uuid.UUID, publishedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.records {
		if s.records[i].ID == id {
			ts := publishedAt.UTC()
			s.records[i].PublishedAt = &ts
			return nil
		}
	}
	return nil
}

// All returns a snapshot of all recorded outbox entries (for test assertions).
func (s *MemoryStore) All() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Record, len(s.records))
	copy(out, s.records)
	return out
}

// PostgresStore persists domain events into outbox_events using the active transaction in ctx.
type PostgresStore struct {
	pool *database.Pool
}

func NewPostgresStore(pool *database.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) Append(ctx context.Context, aggregateType string, events ...event.Event) error {
	const q = `
		INSERT INTO outbox_events (id, org_id, aggregate_type, aggregate_id, event_type, payload, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	for _, evt := range events {
		if evt == nil {
			continue
		}
		rec, err := prepareRecord(aggregateType, evt)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, q,
			rec.ID, rec.OrgID, rec.AggregateType, rec.AggregateID, rec.EventType, rec.Payload, rec.OccurredAt,
		); err != nil {
			return fmt.Errorf("insert outbox_events: %w", err)
		}
	}
	return nil
}

func (s *PostgresStore) FetchPending(ctx context.Context, limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 50
	}
	const q = `
		SELECT id, org_id, aggregate_type, aggregate_id, event_type, payload, occurred_at, attempts
		FROM outbox_events
		WHERE published_at IS NULL
		ORDER BY occurred_at ASC
		LIMIT $1
	`
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Record
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.ID, &r.OrgID, &r.AggregateType, &r.AggregateID, &r.EventType, &r.Payload, &r.OccurredAt, &r.Attempts); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PostgresStore) MarkPublished(ctx context.Context, id uuid.UUID, publishedAt time.Time) error {
	const q = `UPDATE outbox_events SET published_at = $2, attempts = attempts + 1 WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, id, publishedAt.UTC())
	return err
}

// Envelope wraps a raw serialized outbox record as an event.Event when replayed from PostgreSQL.
type Envelope struct {
	event.Base
	Payload []byte
}

// Dispatcher relays pending outbox records to the in-process EventBus.
type Dispatcher struct {
	store  Store
	bus    bus.EventBus
	logger *slog.Logger
}

func NewDispatcher(store Store, eventBus bus.EventBus, logger ...*slog.Logger) *Dispatcher {
	var log *slog.Logger
	if len(logger) > 0 {
		log = logger[0]
	}
	return &Dispatcher{store: store, bus: eventBus, logger: log}
}

// DispatchOnce flushes up to limit pending outbox records through the EventBus.
func (d *Dispatcher) DispatchOnce(ctx context.Context, limit int) (int, error) {
	pending, err := d.store.FetchPending(ctx, limit)
	if err != nil {
		return 0, err
	}
	dispatched := 0
	for _, rec := range pending {
		evt := rec.Raw
		if evt == nil {
			aggID, _ := uuid.Parse(rec.AggregateID)
			var tid uuid.UUID
			if rec.OrgID != nil {
				tid = *rec.OrgID
			}
			evt = Envelope{
				Base: event.Base{
					ID:          rec.ID,
					Type:        rec.EventType,
					Timestamp:   rec.OccurredAt,
					AggregateId: aggID,
					TenantId:    tid,
				},
				Payload: rec.Payload,
			}
		}
		if d.bus != nil {
			if err := d.bus.Publish(ctx, evt); err != nil {
				return dispatched, err
			}
		}
		if err := d.store.MarkPublished(ctx, rec.ID, time.Now().UTC()); err != nil {
			return dispatched, err
		}
		dispatched++
	}
	return dispatched, nil
}

// Run polls and dispatches pending outbox events until ctx is cancelled.
func (d *Dispatcher) Run(ctx context.Context, interval time.Duration, batchSize int) {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	if batchSize <= 0 {
		batchSize = 50
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := d.DispatchOnce(ctx, batchSize); err != nil && ctx.Err() == nil && d.logger != nil {
				d.logger.Warn("outbox dispatch cycle failed", "error", err)
			}
		}
	}
}
