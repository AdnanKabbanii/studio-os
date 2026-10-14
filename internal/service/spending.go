package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

// ErrSpendingCapReached stops new Claude calls for a person who has used their monthly limit.
// What they already have stays readable.
var ErrSpendingCapReached = errors.New("you've reached your monthly AI spending limit")

var maxMonthlyCap = decimal.NewFromInt(10_000)

// Spending is a person's Claude spend this calendar month in the organisation's time zone, against the limit that applies to them:
// their own if an admin set one, otherwise the organisation default. No limit at all leaves Cap nil.
type Spending struct {
	Spent     decimal.Decimal
	Cap       *decimal.Decimal
	OwnCap    bool
	MonthFrom time.Time
}

func (sp Spending) Reached() bool {
	return sp.Cap != nil && sp.Spent.GreaterThanOrEqual(*sp.Cap)
}

func monthStart(now time.Time, loc *time.Location) time.Time {
	t := now.In(loc)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
}

func (s *Service) Spending(ctx context.Context, userID uuid.UUID) (Spending, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return Spending{}, err
	}
	from := monthStart(s.now(), settings.Location())
	row, err := store.New(s.pool).GetSpendingStatus(ctx, store.GetSpendingStatusParams{UserID: userID, Since: from})
	if err != nil {
		return Spending{}, store.Classify(err)
	}
	sp := Spending{Spent: row.SpentUsd, Cap: row.DefaultCapUsd, MonthFrom: from}
	if row.OwnCapUsd != nil {
		sp.Cap, sp.OwnCap = row.OwnCapUsd, true
	}
	return sp, nil
}

// checkSpending runs before anything a person starts that calls Claude. A call already running finishes,
// so a person can go slightly over: the limit stops the next call, not the current one.
func (s *Service) checkSpending(ctx context.Context, actor domain.Actor) error {
	sp, err := s.Spending(ctx, actor.UserID)
	if err != nil {
		return err
	}
	if sp.Reached() {
		return ErrSpendingCapReached
	}
	return nil
}

func cleanCap(limit *decimal.Decimal) (*decimal.Decimal, error) {
	if limit == nil {
		return nil, nil
	}
	if !limit.IsPositive() || limit.GreaterThan(maxMonthlyCap) || !limit.Equal(limit.Round(2)) {
		return nil, &domain.FieldError{Field: "cap_usd", Reason: "enter an amount above 0 and up to 10,000, in dollars and cents"}
	}
	return limit, nil
}

type SpendingCaps struct {
	DefaultCap *decimal.Decimal
	MonthFrom  time.Time
	People     []PersonSpending
}

type PersonSpending struct {
	User  store.User
	Spent decimal.Decimal
}

// SpendingCaps is the admin view: the default, and every active person's limit and spend this month.
func (s *Service) SpendingCaps(ctx context.Context, actor domain.Actor) (SpendingCaps, error) {
	if err := requireAdmin(actor); err != nil {
		return SpendingCaps{}, err
	}
	q, release, err := s.reads(ctx)
	if err != nil {
		return SpendingCaps{}, err
	}
	defer release()
	org, err := s.Settings(ctx)
	if err != nil {
		return SpendingCaps{}, err
	}
	from := monthStart(s.now(), org.Location())
	settings, err := q.GetAISettings(ctx)
	if err != nil {
		return SpendingCaps{}, store.Classify(err)
	}
	users, err := q.ListUsers(ctx)
	if err != nil {
		return SpendingCaps{}, store.Classify(err)
	}
	spend, err := q.ListMonthlySpend(ctx, from)
	if err != nil {
		return SpendingCaps{}, store.Classify(err)
	}
	spent := make(map[uuid.UUID]decimal.Decimal, len(spend))
	for _, r := range spend {
		spent[r.UserID] = r.SpentUsd
	}
	out := SpendingCaps{DefaultCap: settings.DefaultMonthlyCapUsd, MonthFrom: from, People: []PersonSpending{}}
	for _, u := range users {
		if u.DeactivatedAt == nil {
			out.People = append(out.People, PersonSpending{User: u, Spent: spent[u.ID]})
		}
	}
	return out, nil
}

func (s *Service) SetDefaultSpendingCap(ctx context.Context, actor domain.Actor, limit *decimal.Decimal) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	limit, err := cleanCap(limit)
	if err != nil {
		return err
	}
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.GetAISettings(ctx)
		if err != nil {
			return err
		}
		after, err := q.SetDefaultMonthlyCap(ctx, store.SetDefaultMonthlyCapParams{CapUsd: limit, UpdatedBy: &actor.UserID})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "settings.spending_cap_changed", entityType: "ai_settings", entityID: after.ID,
			before: map[string]any{"default_monthly_cap_usd": before.DefaultMonthlyCapUsd},
			after:  map[string]any{"default_monthly_cap_usd": after.DefaultMonthlyCapUsd},
		})
	})
	return store.Classify(err)
}

// SetUserSpendingCap gives one person their own limit; nil puts them back on the company default.
func (s *Service) SetUserSpendingCap(ctx context.Context, actor domain.Actor, userID uuid.UUID, limit *decimal.Decimal) (store.User, error) {
	if err := requireAdmin(actor); err != nil {
		return store.User{}, err
	}
	limit, err := cleanCap(limit)
	if err != nil {
		return store.User{}, err
	}
	var after store.User
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockUser(ctx, userID)
		if err != nil {
			return err
		}
		after, err = q.SetUserMonthlyCap(ctx, store.SetUserMonthlyCapParams{ID: userID, CapUsd: limit})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "user.spending_cap_changed", entityType: "user", entityID: userID,
			before: map[string]any{"monthly_ai_cap_usd": before.MonthlyAiCapUsd},
			after:  map[string]any{"monthly_ai_cap_usd": after.MonthlyAiCapUsd},
		})
	})
	if err != nil {
		return store.User{}, store.Classify(err)
	}
	return after, nil
}
