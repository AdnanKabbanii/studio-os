package service

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
)

const maxUsageDays = 366

type UsageScopeKind string

const (
	UsageScopeAll        UsageScopeKind = "all"
	UsageScopeDepartment UsageScopeKind = "department"
	UsageScopeSelf       UsageScopeKind = "self"
)

func AllUsageScopeKinds() []UsageScopeKind {
	return []UsageScopeKind{UsageScopeAll, UsageScopeDepartment, UsageScopeSelf}
}

type UsageScope struct {
	Kind        UsageScopeKind
	Departments []store.ListHeadedDepartmentsRow
	ActorIDs    []uuid.UUID
}

func AllUsage() UsageScope {
	return UsageScope{Kind: UsageScopeAll}
}

type UsageReport struct {
	Scope                UsageScope
	From, To             time.Time
	Totals               store.UsageTotalsRow
	ActiveUsers          int64
	CostPerActiveUserUSD decimal.Decimal
	ProjectedCostUSD     decimal.Decimal
	ByUser               []store.UsageByUserRow
	ByRoute              []store.UsageByRouteRow
	ByDay                []store.UsageByDayRow
	ByUnit               []store.UsageByUnitRow
	ByDepartment         []store.UsageByDepartmentRow
}

// Admins see everyone; leads see the people in the departments they head; members see only themselves.
func (s *Service) UsageScopeFor(ctx context.Context, actor domain.Actor) (UsageScope, error) {
	self := UsageScope{Kind: UsageScopeSelf, ActorIDs: []uuid.UUID{actor.UserID}}
	switch actor.Role {
	case domain.RoleAdmin:
		return AllUsage(), nil
	case domain.RoleMember:
		return self, nil
	case domain.RoleLead:
		q := store.New(s.pool)
		depts, err := q.ListHeadedDepartments(ctx, actor.UserID)
		if err != nil {
			return UsageScope{}, store.Classify(err)
		}
		if len(depts) == 0 {
			return self, nil
		}
		deptIDs := make([]uuid.UUID, len(depts))
		for i, d := range depts {
			deptIDs[i] = d.ID
		}
		ids, err := q.ListUserIDsInDepartments(ctx, deptIDs)
		if err != nil {
			return UsageScope{}, store.Classify(err)
		}
		if !slices.Contains(ids, actor.UserID) {
			ids = append(ids, actor.UserID)
		}
		return UsageScope{Kind: UsageScopeDepartment, Departments: depts, ActorIDs: ids}, nil
	}
	return self, nil
}

// From and to are calendar days in the organisation's time zone, both included.
func (s *Service) Usage(ctx context.Context, scope UsageScope, from, to time.Time) (UsageReport, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return UsageReport{}, err
	}
	loc := settings.Location()
	from, to = day(from), day(to)
	if to.Before(from) {
		return UsageReport{}, &domain.FieldError{Field: "to", Reason: "must not be before from"}
	}
	if days(from, to) > maxUsageDays {
		return UsageReport{}, &domain.FieldError{Field: "from", Reason: "the range can't be longer than a year"}
	}
	fromAt := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, loc)
	toAt := time.Date(to.Year(), to.Month(), to.Day()+1, 0, 0, 0, 0, loc)
	all := scope.Kind == UsageScopeAll
	ids := scope.ActorIDs
	if ids == nil {
		ids = []uuid.UUID{}
	}

	r := UsageReport{Scope: scope, From: from, To: to}
	// The breakdowns are independent scans of llm_calls, so they run side by side, each on its own
	// connection: the page takes as long as the slowest breakdown, not all of them added up.
	g, gctx := errgroup.WithContext(ctx)
	q := store.New(s.pool)
	g.Go(func() (err error) {
		r.Totals, err = q.UsageTotals(gctx, store.UsageTotalsParams{FromAt: fromAt, ToAt: toAt, ScopeAll: all, ActorIds: ids})
		return err
	})
	g.Go(func() (err error) {
		r.ActiveUsers, err = q.CountActiveUsers(gctx, store.CountActiveUsersParams{FromOn: from, ToOn: to, ScopeAll: all, ActorIds: ids})
		return err
	})
	g.Go(func() (err error) {
		r.ByUser, err = q.UsageByUser(gctx, store.UsageByUserParams{FromAt: fromAt, ToAt: toAt, FromOn: from, ToOn: to, ScopeAll: all, ActorIds: ids})
		return err
	})
	g.Go(func() error {
		// The median latency sorts every call in the period; with the default 4 MB that sort spills to disk.
		return pgx.BeginFunc(gctx, s.pool, func(tx pgx.Tx) (err error) {
			if _, err := tx.Exec(gctx, "SET LOCAL work_mem = '64MB'"); err != nil {
				return err
			}
			r.ByRoute, err = store.New(tx).UsageByRoute(gctx, store.UsageByRouteParams{FromAt: fromAt, ToAt: toAt, ScopeAll: all, ActorIds: ids})
			return err
		})
	})
	g.Go(func() (err error) {
		r.ByDay, err = q.UsageByDay(gctx, store.UsageByDayParams{FromAt: fromAt, ToAt: toAt, Timezone: settings.Timezone, ScopeAll: all, ActorIds: ids})
		return err
	})
	g.Go(func() (err error) {
		r.ByUnit, err = q.UsageByUnit(gctx, store.UsageByUnitParams{FromAt: fromAt, ToAt: toAt, ScopeAll: all, ActorIds: ids})
		return err
	})
	g.Go(func() (err error) {
		r.ByDepartment, err = q.UsageByDepartment(gctx, store.UsageByDepartmentParams{FromAt: fromAt, ToAt: toAt, ScopeAll: all, ActorIds: ids})
		return err
	})
	if err := g.Wait(); err != nil {
		return UsageReport{}, store.Classify(err)
	}

	interactive := r.Totals.CostUsd.Sub(r.Totals.AutomatedCostUsd)
	if r.ActiveUsers > 0 {
		r.CostPerActiveUserUSD = interactive.Div(decimal.NewFromInt(r.ActiveUsers)).Round(6)
	}
	r.ProjectedCostUSD = projectCost(r.Totals.CostUsd, from, to, day(s.now().In(loc)))
	return r, nil
}

// Straight-line projection of spend so far across the whole range.
func projectCost(spent decimal.Decimal, from, to, today time.Time) decimal.Decimal {
	switch {
	case today.Before(from):
		return decimal.Zero
	case today.After(to):
		return spent
	}
	elapsed := decimal.NewFromInt(int64(days(from, today)))
	total := decimal.NewFromInt(int64(days(from, to)))
	return spent.Mul(total).Div(elapsed).Round(6)
}

func day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func days(from, to time.Time) int {
	return int(day(to).Sub(day(from)).Hours()/24) + 1
}
