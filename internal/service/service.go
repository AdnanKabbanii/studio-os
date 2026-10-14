package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/extract"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/store"
)

type Service struct {
	pool      *pgxpool.Pool
	blobs     blob.Store
	extractor *extract.Extractor
	llm       *llm.Client
	jobs      *river.Client[pgx.Tx]
	now       func() time.Time
	activity  activityThrottle
	settings  settingsCache
	chat      chatState
}

type Option func(*Service)

func WithBlobs(b blob.Store) Option {
	return func(s *Service) { s.blobs = b }
}

func WithLLM(c *llm.Client) Option {
	return func(s *Service) { s.llm = c }
}

// WithJobs is the client that queues background jobs. It only inserts; workers run from Workers.
func WithJobs(c *river.Client[pgx.Tx]) Option {
	return func(s *Service) { s.jobs = c }
}

func New(pool *pgxpool.Pool, opts ...Option) *Service {
	s := &Service{pool: pool, extractor: extract.New(), now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// reads hands a request one pooled connection for all its queries. Under load a request then waits for a
// connection once instead of once per query. Inside, use only the given queries: asking the pool for a
// second connection while holding one can deadlock a busy pool.
func (s *Service) reads(ctx context.Context) (*store.Queries, func(), error) {
	c, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("acquire database connection: %w", err)
	}
	return store.New(c), c.Release, nil
}

type auditEntry struct {
	action     string
	entityType string
	entityID   uuid.UUID
	projectID  *uuid.UUID
	before     any
	after      any
}

func record(ctx context.Context, q *store.Queries, actor domain.Actor, e auditEntry) error {
	before, err := marshalOptional(e.before)
	if err != nil {
		return err
	}
	after, err := marshalOptional(e.after)
	if err != nil {
		return err
	}
	var requestID *string
	if id, ok := reqctx.RequestID(ctx); ok {
		requestID = &id
	}
	actorID := actor.UserID
	return q.InsertAudit(ctx, store.InsertAuditParams{
		ActorID:    &actorID,
		Action:     e.action,
		EntityType: e.entityType,
		EntityID:   e.entityID,
		ProjectID:  e.projectID,
		RequestID:  requestID,
		Before:     before,
		After:      after,
	})
}

func marshalOptional(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal audit snapshot: %w", err)
	}
	return b, nil
}
