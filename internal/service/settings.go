package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

// Settings are read on almost every request, so they're kept for a short time and dropped on every save.
const settingsTTL = 30 * time.Second

type settingsCache struct {
	mu      sync.Mutex
	value   domain.Settings
	expires time.Time
}

func (c *settingsCache) get() (domain.Settings, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value, time.Now().Before(c.expires)
}

func (c *settingsCache) set(v domain.Settings) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value, c.expires = v, time.Now().Add(settingsTTL)
}

func (c *settingsCache) drop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expires = time.Time{}
}

type SettingsInput struct {
	OrganisationName  string
	ProjectCodePrefix string
	Timezone          string
	WorkingDays       []int64
}

func settingsFromRow(r store.OrgSetting) domain.Settings {
	s, err := domain.NewSettings(r.OrganisationName, r.ProjectCodePrefix, r.Timezone, r.WorkingDays)
	if err != nil {
		return domain.DefaultSettings()
	}
	return s
}

// Settings returns the organisation's settings, or the defaults until an admin saves them.
func (s *Service) Settings(ctx context.Context) (domain.Settings, error) {
	if v, ok := s.settings.get(); ok {
		return v, nil
	}
	row, err := store.New(s.pool).GetOrgSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		def := domain.DefaultSettings()
		s.settings.set(def)
		return def, nil
	}
	if err != nil {
		return domain.Settings{}, store.Classify(err)
	}
	v := settingsFromRow(row)
	s.settings.set(v)
	return v, nil
}

func (s *Service) UpdateSettings(ctx context.Context, actor domain.Actor, in SettingsInput) (domain.Settings, error) {
	if err := requireAdmin(actor); err != nil {
		return domain.Settings{}, err
	}
	next, err := domain.NewSettings(in.OrganisationName, in.ProjectCodePrefix, in.Timezone, in.WorkingDays)
	if err != nil {
		return domain.Settings{}, err
	}
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		var before any
		if row, err := q.GetOrgSettings(ctx); err == nil {
			before = row
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		after, err := q.UpsertOrgSettings(ctx, store.UpsertOrgSettingsParams{
			OrganisationName:  next.OrganisationName,
			ProjectCodePrefix: next.ProjectCodePrefix,
			Timezone:          next.Timezone,
			WorkingDays:       next.ISOWorkingDays(),
			UpdatedBy:         &actor.UserID,
		})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "settings.updated", entityType: "org_settings", entityID: after.ID, before: before, after: after,
		})
	})
	s.settings.drop()
	if err != nil {
		return domain.Settings{}, store.Classify(err)
	}
	return next, nil
}
