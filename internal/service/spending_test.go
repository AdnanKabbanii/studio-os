package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
)

func spent(t *testing.T, e *chatEnv, actor domain.Actor, cost string, at time.Time) {
	t.Helper()
	_, err := e.pool.Exec(context.Background(), `
		INSERT INTO llm_calls (occurred_at, route, model, prompt_hash, input_tokens, output_tokens, cost_usd, latency_ms, stop_reason, actor_id)
		VALUES ($1, 'chat.answer', 'claude-sonnet-5-5', $2, 100, 10, $3, 900, 'end_turn', $4)`,
		at, strings.Repeat("a", 64), cost, actor.UserID)
	if err != nil {
		t.Fatal(err)
	}
}

func usd(s string) *decimal.Decimal {
	d := decimal.RequireFromString(s)
	return &d
}

func TestSpendingCapStopsNewCallsAtTheLimit(t *testing.T) {
	ctx := context.Background()
	e := newChatEnv(t)
	member := e.other
	ask := func() error {
		_, _, err := e.svc.SendMessage(ctx, member, service.SendMessage{Content: "What is Phase 01?"})
		return err
	}

	sp, err := e.svc.Spending(ctx, member.UserID)
	now := time.Now().UTC()
	if err != nil || sp.Cap == nil || !sp.Cap.Equal(decimal.NewFromInt(50)) || sp.OwnCap ||
		!sp.MonthFrom.Equal(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("everyone starts on the $50 organisation default, counted from the 1st in UTC: %+v %v", sp, err)
	}

	spent(t, e, member, "120", sp.MonthFrom.Add(-time.Minute))
	spent(t, e, member, "49.99", time.Now())
	if err := ask(); err != nil {
		t.Fatalf("under the limit, and last month doesn't count: %v", err)
	}
	conv, _, err := e.svc.SendMessage(ctx, member, service.SendMessage{Content: "And Phase 02?"})
	if err != nil {
		t.Fatal(err)
	}
	spent(t, e, member, "0.01", time.Now())
	if err := ask(); !errors.Is(err, service.ErrSpendingCapReached) {
		t.Errorf("a new question at the limit: %v", err)
	}
	if res := e.svc.Reply(ctx, member, conv.ID, func(string) error { return nil }); !errors.Is(res.Err, service.ErrSpendingCapReached) {
		t.Errorf("an answer at the limit: %v", res.Err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{Content: "Hello"}); err != nil {
		t.Errorf("one person's limit doesn't stop anyone else: %v", err)
	}

	if _, err := e.svc.SetUserSpendingCap(ctx, member, member.UserID, usd("500")); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("people can't raise their own limit: %v", err)
	}
	for _, bad := range []string{"0", "-5", "10000.01", "12.345"} {
		if _, err := e.svc.SetUserSpendingCap(ctx, e.admin, member.UserID, usd(bad)); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("limit %s: %v", bad, err)
		}
	}
	if _, err := e.svc.SetUserSpendingCap(ctx, e.admin, member.UserID, usd("80")); err != nil {
		t.Fatal(err)
	}
	if err := ask(); err != nil {
		t.Errorf("an admin raised this person's limit: %v", err)
	}
	if sp, _ := e.svc.Spending(ctx, member.UserID); !sp.OwnCap || !sp.Cap.Equal(decimal.NewFromInt(80)) || !sp.Spent.Equal(decimal.NewFromInt(50)) {
		t.Errorf("own limit and this month's spend: %+v", sp)
	}

	if _, err := e.svc.SetUserSpendingCap(ctx, e.admin, member.UserID, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SetDefaultSpendingCap(ctx, e.admin, nil); err != nil {
		t.Fatal(err)
	}
	if sp, _ := e.svc.Spending(ctx, member.UserID); sp.Cap != nil || sp.Reached() {
		t.Errorf("no default and no own limit means no limit: %+v", sp)
	}
	if err := e.svc.SetDefaultSpendingCap(ctx, member, usd("1")); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("only admins set the default: %v", err)
	}

	caps, err := e.svc.SpendingCaps(ctx, e.admin)
	if err != nil || caps.DefaultCap != nil || len(caps.People) != 2 {
		t.Fatalf("admin view = %+v %v", caps, err)
	}
	for _, p := range caps.People {
		if p.User.ID == member.UserID && !p.Spent.Equal(decimal.NewFromInt(50)) {
			t.Errorf("admin view shows this month's spend only: %s", p.Spent)
		}
	}
	if _, err := e.svc.SpendingCaps(ctx, member); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("only admins see everyone's spend: %v", err)
	}

	var audits int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE action IN ('user.spending_cap_changed', 'settings.spending_cap_changed')").Scan(&audits); err != nil || audits != 3 {
		t.Errorf("limit changes are audited: %d %v", audits, err)
	}
	if _, err := e.pool.Exec(ctx, "DELETE FROM ai_settings"); err == nil {
		t.Error("the settings row can't be deleted")
	}
	if _, err := store.New(e.pool).SetUserMonthlyCap(ctx, store.SetUserMonthlyCapParams{ID: member.UserID, CapUsd: usd("0")}); !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("the database refuses a zero limit too: %v", err)
	}
}
