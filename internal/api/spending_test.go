package api_test

import (
	"context"
	"net/http"
	"testing"

	"studioos/platform/internal/auth"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func TestSpendingCapsAPI(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	admin, err := service.New(pool).EnsureDevUser(ctx, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	member, err := store.New(pool).UpsertUserByEmail(ctx, store.UpsertUserByEmailParams{
		Email: "member@example.test", DisplayName: "Member", Role: domain.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	asAdmin := newServerOn(t, pool, &auth.Dev{Actor: admin}).URL + "/api"
	asMember := newServerOn(t, pool, &auth.Dev{Actor: domain.Actor{UserID: member.ID, Role: member.Role}}).URL + "/api"

	status, me := call(t, http.MethodGet, asMember+"/me", nil)
	sp, _ := me["ai_spending"].(map[string]any)
	if status != http.StatusOK || sp["cap_usd"] != "50.00" || sp["spent_usd"] != "0.000000" || sp["reached"] != false || sp["own_cap"] != false {
		t.Fatalf("me = %d %v", status, me["ai_spending"])
	}
	if status, _ := call(t, http.MethodGet, asMember+"/spending-caps", nil); status != http.StatusForbidden {
		t.Errorf("a member reading everyone's spend: %d", status)
	}
	if status, body := call(t, http.MethodPut, asAdmin+"/spending-caps/default", map[string]any{"cap_usd": "0"}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_cap_usd" {
		t.Errorf("a zero default: %d %v", status, body)
	}
	if status, _ := call(t, http.MethodPut, asAdmin+"/spending-caps/default", map[string]any{"cap_usd": "fifty"}); status != http.StatusUnprocessableEntity {
		t.Errorf("a limit that isn't a number: %d", status)
	}
	status, caps := call(t, http.MethodPut, asAdmin+"/users/"+member.ID.String()+"/spending-cap", map[string]any{"cap_usd": "12.5"})
	people, _ := caps["people"].([]any)
	if status != http.StatusOK || caps["default_cap_usd"] != "50.00" || len(people) != 2 {
		t.Fatalf("set a person's limit = %d %v", status, caps)
	}
	for _, p := range people {
		if row := p.(map[string]any); row["user_id"] == member.ID.String() && row["cap_usd"] != "12.50" {
			t.Errorf("person's limit = %v", row)
		}
	}
	status, caps = call(t, http.MethodPut, asAdmin+"/spending-caps/default", map[string]any{})
	if _, has := caps["default_cap_usd"]; status != http.StatusOK || has {
		t.Errorf("removing the default = %d %v", status, caps)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO llm_calls (route, model, prompt_hash, cost_usd, latency_ms, stop_reason, actor_id)
		VALUES ('chat.answer', 'claude-sonnet-5-5', repeat('a', 64), 13, 900, 'end_turn', $1)`, member.ID); err != nil {
		t.Fatal(err)
	}
	if status, body := call(t, http.MethodPost, asMember+"/chat/messages", map[string]any{"content": "Hi"}); status != http.StatusTooManyRequests || body["code"] != "spending_cap_reached" {
		t.Errorf("over the limit: %d %v", status, body)
	}
}
