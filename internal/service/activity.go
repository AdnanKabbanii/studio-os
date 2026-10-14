package service

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"studioos/platform/internal/store"
)

const activityInterval = 5 * time.Minute

type activityThrottle struct {
	mu   sync.Mutex
	last map[uuid.UUID]time.Time
}

// due reports whether this user's activity should be written now: once per interval, and always on a new day in loc.
func (a *activityThrottle) due(id uuid.UUID, now time.Time, loc *time.Location) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == nil {
		a.last = map[uuid.UUID]time.Time{}
	}
	last, seen := a.last[id]
	sameDay := day(last.In(loc)).Equal(day(now.In(loc)))
	if seen && sameDay && now.Sub(last) < activityInterval {
		return false
	}
	a.last[id] = now
	return true
}

func (a *activityThrottle) forget(id uuid.UUID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.last, id)
}

// RecordActivity marks the user active today. It writes at most once every few minutes per user.
func (s *Service) RecordActivity(ctx context.Context, userID uuid.UUID) error {
	settings, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	if !s.activity.due(userID, s.now(), settings.Location()) {
		return nil
	}
	if err := store.New(s.pool).RecordUserActivity(ctx, store.RecordUserActivityParams{UserID: userID, Timezone: settings.Timezone}); err != nil {
		s.activity.forget(userID)
		return store.Classify(err)
	}
	return nil
}
