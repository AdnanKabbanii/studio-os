package service_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

type team struct {
	pool                         *pgxpool.Pool
	svc                          *service.Service
	admin, leadA, memberA, leadB domain.Actor
	design, media                uuid.UUID
}

func newTeam(t *testing.T) team {
	t.Helper()
	pool := testdb.New(t)
	q := store.New(pool)
	unitA, _ := testdb.Unit(t, pool, "Unit A", "Intake")
	unitB, _ := testdb.Unit(t, pool, "Unit B", "Intake")
	person := func(email string, role domain.Role, unit *uuid.UUID) domain.Actor {
		t.Helper()
		u, err := q.UpsertUserByEmail(context.Background(), store.UpsertUserByEmailParams{
			Email: email, DisplayName: strings.Split(email, "@")[0], Role: role,
		})
		if err != nil {
			t.Fatal(err)
		}
		if unit != nil {
			if _, err := pool.Exec(context.Background(), "UPDATE users SET unit_id = $1 WHERE id = $2", *unit, u.ID); err != nil {
				t.Fatal(err)
			}
		}
		return domain.Actor{UserID: u.ID, Role: role}
	}
	tm := team{
		pool:    pool,
		svc:     service.New(pool),
		admin:   person("owner@example.test", domain.RoleAdmin, nil),
		leadA:   person("alice@example.test", domain.RoleLead, &unitA),
		memberA: person("bob@example.test", domain.RoleMember, &unitA),
		leadB:   person("carol@example.test", domain.RoleLead, &unitB),
	}
	tm.design = tm.department(t, "Design (test)", tm.leadA, tm.leadA, tm.memberA)
	tm.media = tm.department(t, "Media (test)", tm.leadB, tm.leadB)
	return tm
}

func (tm team) department(t *testing.T, name string, head domain.Actor, members ...domain.Actor) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	d, err := tm.svc.CreateDepartment(ctx, tm.admin, service.DepartmentInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	if err := tm.svc.SetDepartmentHeads(ctx, tm.admin, d.ID, []uuid.UUID{head.UserID}); err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if _, err := tm.svc.SetUserDepartment(ctx, tm.admin, m.UserID, &d.ID); err != nil {
			t.Fatal(err)
		}
	}
	return d.ID
}

func (tm team) spend(t *testing.T, actor *domain.Actor, cost string) {
	t.Helper()
	stop := "end_turn"
	p := store.InsertLLMCallParams{
		Route: "brief.extract", Model: "claude-sonnet-5-5", PromptHash: strings.Repeat("e", 64),
		InputTokens: 1000, OutputTokens: 100, ThinkingTokens: 40, CostUsd: decimal.RequireFromString(cost),
		LatencyMs: 900, StopReason: &stop,
	}
	if actor != nil {
		p.ActorID = &actor.UserID
	}
	if _, err := store.New(tm.pool).InsertLLMCall(context.Background(), p); err != nil {
		t.Fatal(err)
	}
}

func (tm team) report(t *testing.T, viewer domain.Actor) service.UsageReport {
	t.Helper()
	ctx := context.Background()
	scope, err := tm.svc.UsageScopeFor(ctx, viewer)
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().In(time.UTC)
	r, err := tm.svc.Usage(ctx, scope, today.AddDate(0, 0, -2), today)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func people(r service.UsageReport) []string {
	var names []string
	for _, u := range r.ByUser {
		names = append(names, u.DisplayName)
	}
	slices.Sort(names)
	return names
}

func TestUsageVisibilityFollowsRole(t *testing.T) {
	tm := newTeam(t)
	tm.spend(t, &tm.leadA, "0.50")
	tm.spend(t, &tm.memberA, "0.25")
	tm.spend(t, &tm.memberA, "0.25")
	tm.spend(t, &tm.leadB, "1.00")
	tm.spend(t, nil, "0.10")

	tests := []struct {
		name   string
		viewer domain.Actor
		scope  service.UsageScopeKind
		cost   string
		calls  int64
		people []string
	}{
		{"admin sees everyone and automated calls", tm.admin, service.UsageScopeAll, "2.1", 5, []string{"alice", "bob", "carol", "owner"}},
		{"lead sees the departments they head", tm.leadA, service.UsageScopeDepartment, "1", 3, []string{"alice", "bob"}},
		{"member sees only themselves", tm.memberA, service.UsageScopeSelf, "0.5", 2, []string{"bob"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := tm.report(t, tt.viewer)
			if r.Scope.Kind != tt.scope {
				t.Errorf("scope = %s, want %s", r.Scope.Kind, tt.scope)
			}
			if !r.Totals.CostUsd.Equal(decimal.RequireFromString(tt.cost)) || r.Totals.Calls != tt.calls {
				t.Errorf("totals = $%s over %d calls, want $%s over %d", r.Totals.CostUsd, r.Totals.Calls, tt.cost, tt.calls)
			}
			if got := people(r); !slices.Equal(got, tt.people) {
				t.Errorf("people = %v, want %v", got, tt.people)
			}
		})
	}

	all := tm.report(t, tm.admin)
	if all.Totals.AutomatedCalls != 1 || !all.Totals.AutomatedCostUsd.Equal(decimal.RequireFromString("0.1")) {
		t.Errorf("automated = %d / $%s", all.Totals.AutomatedCalls, all.Totals.AutomatedCostUsd)
	}
	if all.Totals.ThinkingTokens != 200 || len(all.ByRoute) != 1 || all.ByRoute[0].Calls != 5 {
		t.Errorf("thinking = %d, routes = %+v", all.Totals.ThinkingTokens, all.ByRoute)
	}
	if len(all.ByDay) == 0 || len(all.ByUnit) == 0 {
		t.Errorf("days = %v, units = %v", all.ByDay, all.ByUnit)
	}
	costByDept := map[string]string{}
	for _, d := range all.ByDepartment {
		name := "none"
		if d.DepartmentName != nil {
			name = *d.DepartmentName
		}
		costByDept[name] = d.CostUsd.String()
	}
	if costByDept["Design (test)"] != "1" || costByDept["Media (test)"] != "1" || costByDept["none"] != "0.1" {
		t.Errorf("cost by department = %v", costByDept)
	}
}

func TestActivePeopleAndCostPerPerson(t *testing.T) {
	tm := newTeam(t)
	ctx := context.Background()
	for _, a := range []domain.Actor{tm.leadA, tm.memberA, tm.memberA} {
		if err := tm.svc.RecordActivity(ctx, a.UserID); err != nil {
			t.Fatal(err)
		}
	}
	tm.spend(t, &tm.leadA, "3.00")
	tm.spend(t, nil, "1.00")

	r := tm.report(t, tm.admin)
	if r.ActiveUsers != 2 {
		t.Errorf("active people = %d, want 2", r.ActiveUsers)
	}
	if want := decimal.RequireFromString("1.5"); !r.CostPerActiveUserUSD.Equal(want) {
		t.Errorf("cost per active person = %s, want %s (automated calls excluded)", r.CostPerActiveUserUSD, want)
	}
	if !r.ProjectedCostUSD.Equal(r.Totals.CostUsd) {
		t.Errorf("a range ending today projects to what was spent: %s vs %s", r.ProjectedCostUSD, r.Totals.CostUsd)
	}
	for _, u := range r.ByUser {
		if u.UserID == tm.memberA.UserID && (u.ActiveDays != 1 || u.Calls != 0 || u.LastSeenAt == nil) {
			t.Errorf("an active person without AI calls must still be listed: %+v", u)
		}
	}
	var rows int
	if err := tm.pool.QueryRow(ctx, "SELECT count(*) FROM user_activity").Scan(&rows); err != nil || rows != 2 {
		t.Errorf("activity rows = %d (%v), want one per person per day", rows, err)
	}
}

func TestLeadWithoutDepartmentsSeesOnlyThemselves(t *testing.T) {
	tm := newTeam(t)
	if err := tm.svc.SetDepartmentHeads(context.Background(), tm.admin, tm.design, nil); err != nil {
		t.Fatal(err)
	}
	scope, err := tm.svc.UsageScopeFor(context.Background(), tm.leadA)
	if err != nil {
		t.Fatal(err)
	}
	if scope.Kind != service.UsageScopeSelf || !slices.Equal(scope.ActorIDs, []uuid.UUID{tm.leadA.UserID}) {
		t.Errorf("scope = %+v", scope)
	}
}

func TestUsageRangeIsValidated(t *testing.T) {
	tm := newTeam(t)
	day := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for name, r := range map[string][2]time.Time{
		"to before from":   {day("2026-10-10"), day("2026-10-01")},
		"longer than year": {day("2025-01-01"), day("2026-10-01")},
	} {
		_, err := tm.svc.Usage(context.Background(), service.AllUsage(), r[0], r[1])
		var fe *domain.FieldError
		if !errors.As(err, &fe) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
