package llm_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

var update = flag.Bool("update", false, "rewrite golden files")

var pingRoute = llm.Route{
	Name:      "test.ping",
	System:    "Reply with one word.",
	Effort:    domain.EffortLow,
	MaxTokens: 1024,
}

type reply struct {
	status int
	header map[string]string
	body   string
}

type fakeAPI struct {
	mu      sync.Mutex
	replies []reply
	bodies  [][]byte
	headers []http.Header
	counted [][]byte
}

func newFake(t *testing.T, replies ...reply) (*fakeAPI, string) {
	t.Helper()
	f := &fakeAPI{replies: replies}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/v1/messages/count_tokens" {
			f.mu.Lock()
			f.counted = append(f.counted, body)
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"input_tokens":37}`)
			return
		}
		f.mu.Lock()
		n := len(f.bodies)
		f.bodies = append(f.bodies, body)
		f.headers = append(f.headers, r.Header.Clone())
		rep := f.replies[min(n, len(f.replies)-1)]
		f.mu.Unlock()
		if r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		for k, v := range rep.header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(rep.status)
		_, _ = io.WriteString(w, rep.body)
	}))
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeAPI) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.bodies)
}

func (f *fakeAPI) body(t *testing.T, i int) map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var m map[string]any
	if err := json.Unmarshal(f.bodies[i], &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func messageJSON(stopReason, text, stopDetails string) string {
	content, _ := json.Marshal(text)
	return `{"id":"msg_01","type":"message","role":"assistant","model":"claude-sonnet-5-5",
		"content":[{"type":"thinking","thinking":"","signature":"sig"},{"type":"text","text":` + string(content) + `}],
		"stop_reason":"` + stopReason + `","stop_sequence":null,"stop_details":` + stopDetails + `,
		"usage":{"input_tokens":100,"output_tokens":20,"cache_creation_input_tokens":1000,"cache_read_input_tokens":0,
			"cache_creation":{"ephemeral_5m_input_tokens":1000,"ephemeral_1h_input_tokens":0},
			"output_tokens_details":{"thinking_tokens":12},"inference_geo":"global","service_tier":"standard"}}`
}

func ok(text string) reply {
	return reply{status: http.StatusOK, header: map[string]string{"request-id": "req_ok"}, body: messageJSON("end_turn", text, "null")}
}

func apiError(status int, errType string) reply {
	return reply{
		status: status,
		header: map[string]string{"request-id": "req_err", "retry-after-ms": "1"},
		body:   `{"type":"error","error":{"type":"` + errType + `","message":"test"},"request_id":"req_err"}`,
	}
}

func newClient(t *testing.T, url string, pool *pgxpool.Pool, configure func(*llm.Config)) *llm.Client {
	t.Helper()
	cfg := llm.Config{APIKey: "test-key", BaseURL: url, Model: "claude-sonnet-5-5", Timeout: 10 * time.Second}
	if configure != nil {
		configure(&cfg)
	}
	c, err := llm.New(cfg, pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ping() llm.Request {
	return llm.Request{Route: pingRoute, Turns: []llm.Turn{llm.UserTurn("ping")}}
}

type callRow struct {
	Route, Model, Effort, PromptHash                                         string
	InputTokens, OutputTokens, Thinking, CacheWrite, CacheWrite1h, CacheRead int64
	Latency                                                                  int64
	Cost                                                                     decimal.Decimal
	StopReason, Refusal, ErrorCode, AnthropicID, RequestID                   *string
	InferenceGeo, ServiceTier                                                *string
	UnitID                                                                   *uuid.UUID
	ProjectID, ActorID                                                       *uuid.UUID
	Estimated                                                                bool
}

func loadCall(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) callRow {
	t.Helper()
	var r callRow
	err := pool.QueryRow(context.Background(), `
		SELECT route, model, effort, prompt_hash, input_tokens, output_tokens, thinking_tokens,
			cache_write_5m_tokens, cache_write_1h_tokens, cache_read_tokens, latency_ms, cost_usd,
			stop_reason, refusal_category, error_code, anthropic_request_id, request_id,
			inference_geo, service_tier, unit_id, project_id, actor_id, usage_estimated
		FROM llm_calls WHERE id = $1`, id).Scan(
		&r.Route, &r.Model, &r.Effort, &r.PromptHash, &r.InputTokens, &r.OutputTokens, &r.Thinking,
		&r.CacheWrite, &r.CacheWrite1h, &r.CacheRead, &r.Latency, &r.Cost,
		&r.StopReason, &r.Refusal, &r.ErrorCode, &r.AnthropicID, &r.RequestID,
		&r.InferenceGeo, &r.ServiceTier, &r.UnitID, &r.ProjectID, &r.ActorID, &r.Estimated)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func countCalls(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM llm_calls").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestCompleteFollowsSonnetRulesAndRecordsCost(t *testing.T) {
	pool := testdb.New(t)
	q := store.New(pool)
	user, err := q.UpsertUserByEmail(context.Background(), store.UpsertUserByEmailParams{
		Email: "llm@example.test", DisplayName: "LLM Test", Role: domain.RoleAdmin,
	})
	if err != nil {
		t.Fatal(err)
	}
	unit, phases := testdb.Unit(t, pool, "Studio", "Intake")
	project, err := q.CreateProject(context.Background(), store.CreateProjectParams{
		Code: "PRJ-2026-001", UnitID: unit, Title: "Booth", PhaseID: phases[0],
	})
	if err != nil {
		t.Fatal(err)
	}
	fake, url := newFake(t, ok("pong"))
	c := newClient(t, url, pool, nil)

	ctx := reqctx.WithActor(context.Background(), domain.Actor{UserID: user.ID, Role: user.Role})
	ctx = reqctx.WithRequestID(ctx, "req-local-1")
	res, err := c.Complete(ctx, llm.Request{
		Route:     pingRoute,
		Reference: []llm.Document{{Title: "File naming standard", Text: "PROJECT-CODE_PHASE_ASSET-TYPE_VERSION_DATE_AUTHOR.ext"}},
		Turns:     []llm.Turn{llm.UserTurn("Check this brief.", llm.Document{Title: "Client brief", Text: "Booth, 6x9 m."})},
		ProjectID: &project.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	wantCost := decimal.RequireFromString("0.0029")
	if res.Text != "pong" || res.StopReason != "end_turn" || res.RequestID != "req_ok" || !res.CostUSD.Equal(wantCost) {
		t.Errorf("result = %+v", res)
	}
	if res.Usage.CacheWrite5mTokens != 1000 || res.Usage.InputTokens != 100 || res.Usage.OutputTokens != 20 || res.Usage.ThinkingTokens != 12 {
		t.Errorf("usage = %+v", res.Usage)
	}

	if got := fake.headers[0].Get("X-Api-Key"); got != "test-key" {
		t.Errorf("x-api-key = %q", got)
	}
	sent := fake.body(t, 0)
	for _, forbidden := range []string{"temperature", "top_p", "top_k", "thinking", "tool_choice"} {
		if _, found := sent[forbidden]; found {
			t.Errorf("request must not set %q for Sonnet 5.5", forbidden)
		}
	}
	golden(t, "complete_request.json", bytes.ReplaceAll(fake.bodies[0], []byte(user.ID.String()), []byte("ACTOR_ID")))

	row := loadCall(t, pool, res.CallID)
	if row.Route != "test.ping" || row.Model != "claude-sonnet-5-5" || row.Effort != "low" || len(row.PromptHash) != 64 {
		t.Errorf("row identity = %+v", row)
	}
	if row.InputTokens != 100 || row.OutputTokens != 20 || row.CacheWrite != 1000 || row.CacheRead != 0 || !row.Cost.Equal(wantCost) {
		t.Errorf("row usage = %+v", row)
	}
	if deref(row.StopReason) != "end_turn" || row.ErrorCode != nil || deref(row.AnthropicID) != "req_ok" || deref(row.RequestID) != "req-local-1" {
		t.Errorf("row outcome = %+v", row)
	}
	if row.ActorID == nil || *row.ActorID != user.ID || row.ProjectID == nil || *row.ProjectID != project.ID {
		t.Errorf("row actor/project = %v/%v", row.ActorID, row.ProjectID)
	}
	if row.Thinking != 12 || deref(row.InferenceGeo) != "global" || deref(row.ServiceTier) != "standard" || row.UnitID == nil || *row.UnitID != unit {
		t.Errorf("row detail = thinking %d, geo %v, tier %v, unit %v", row.Thinking, deref(row.InferenceGeo), deref(row.ServiceTier), row.UnitID)
	}
}

func TestCostCentreIsFixedWhenTheCallHappens(t *testing.T) {
	pool := testdb.New(t)
	q := store.New(pool)
	projectUnit, projectPhases := testdb.Unit(t, pool, "Projects", "Intake")
	homeUnit, _ := testdb.Unit(t, pool, "Home", "Intake")
	user, err := q.UpsertUserByEmail(context.Background(), store.UpsertUserByEmailParams{
		Email: "editor@example.test", DisplayName: "Editor", Role: domain.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	var media uuid.UUID
	if err := pool.QueryRow(context.Background(), "INSERT INTO departments (name) VALUES ('Media') RETURNING id").Scan(&media); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE users SET unit_id = $1, department_id = $2 WHERE id = $3", homeUnit, media, user.ID); err != nil {
		t.Fatal(err)
	}
	project, err := q.CreateProject(context.Background(), store.CreateProjectParams{
		Code: "PRJ-2026-001", UnitID: projectUnit, Title: "Booth", PhaseID: projectPhases[0],
	})
	if err != nil {
		t.Fatal(err)
	}
	_, url := newFake(t, ok("pong"))
	c := newClient(t, url, pool, nil)
	asUser := reqctx.WithActor(context.Background(), domain.Actor{UserID: user.ID, Role: domain.RoleMember})

	unitOf := func(ctx context.Context, projectID *uuid.UUID) uuid.UUID {
		t.Helper()
		req := ping()
		req.ProjectID = projectID
		res, err := c.Complete(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if id := loadCall(t, pool, res.CallID).UnitID; id != nil {
			return *id
		}
		return uuid.Nil
	}
	if got := unitOf(asUser, &project.ID); got != projectUnit {
		t.Errorf("a call on a project is that unit's cost, got %s", got)
	}
	if got := unitOf(asUser, nil); got != homeUnit {
		t.Errorf("a call outside a project is the caller's unit, got %s", got)
	}
	if got := unitOf(context.Background(), nil); got != uuid.Nil {
		t.Errorf("an automated call outside a project has no unit, got %s", got)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE users SET unit_id = $1 WHERE id = $2", projectUnit, user.ID); err != nil {
		t.Fatal(err)
	}
	var stillHome, inMedia int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FILTER (WHERE project_id IS NULL AND unit_id = $2), count(*) FILTER (WHERE department_id = $3) FROM llm_calls WHERE actor_id = $1",
		user.ID, homeUnit, media,
	).Scan(&stillHome, &inMedia); err != nil || stillHome != 1 || inMedia != 2 {
		t.Errorf("past calls keep the unit and department they were made in: home %d, media %d, %v", stillHome, inMedia, err)
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, got, "", "  "); err != nil {
		t.Fatal(err)
	}
	pretty.WriteByte('\n')
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, pretty.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/llm -update to create it)", err)
	}
	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), pretty.Bytes()) {
		t.Errorf("request JSON changed; review the diff, then run go test ./internal/llm -update\n got:\n%s", pretty.String())
	}
}

func TestPromptHashTracksSystemPromptAndSchema(t *testing.T) {
	pool := testdb.New(t)
	_, url := newFake(t, ok(`{"ok":true}`))
	c := newClient(t, url, pool, nil)
	hashOf := func(route llm.Route) string {
		t.Helper()
		res, err := c.Complete(context.Background(), llm.Request{Route: route, Turns: []llm.Turn{llm.UserTurn("ping")}})
		if err != nil {
			t.Fatal(err)
		}
		return loadCall(t, pool, res.CallID).PromptHash
	}
	base := hashOf(pingRoute)
	if again := hashOf(pingRoute); again != base {
		t.Error("the same prompt must hash the same")
	}
	changed := pingRoute
	changed.System += " Be brief."
	if hashOf(changed) == base {
		t.Error("changing the system prompt must change the hash")
	}
	withSchema := pingRoute
	withSchema.Schema = map[string]any{"type": "object"}
	if hashOf(withSchema) == base {
		t.Error("adding a schema must change the hash")
	}
}

func TestStructuredOutput(t *testing.T) {
	route := pingRoute
	route.Name = "test.extract"
	route.Schema = map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"complete": map[string]any{"type": "boolean"}},
		"required":             []string{"complete"},
		"additionalProperties": false,
	}
	req := llm.Request{Route: route, Turns: []llm.Turn{llm.UserTurn("Is it complete?")}}

	t.Run("valid json", func(t *testing.T) {
		pool := testdb.New(t)
		fake, url := newFake(t, ok(`{"complete":true}`))
		res, err := newClient(t, url, pool, nil).Complete(context.Background(), req)
		if err != nil || res.Text != `{"complete":true}` {
			t.Fatalf("res = %+v, err = %v", res, err)
		}
		format, _ := fake.body(t, 0)["output_config"].(map[string]any)["format"].(map[string]any)
		if format["type"] != "json_schema" || format["schema"] == nil {
			t.Errorf("output_config.format = %v", format)
		}
	})

	t.Run("invalid json is rejected but recorded", func(t *testing.T) {
		pool := testdb.New(t)
		_, url := newFake(t, ok("not json"))
		res, err := newClient(t, url, pool, nil).Complete(context.Background(), req)
		if !errors.Is(err, llm.ErrInvalidOutput) {
			t.Fatalf("err = %v", err)
		}
		if row := loadCall(t, pool, res.CallID); deref(row.StopReason) != "end_turn" {
			t.Errorf("row = %+v", row)
		}
	})
}

func TestEveryStopReasonIsHandled(t *testing.T) {
	refusal := `{"type":"refusal","category":"cyber","explanation":"test"}`
	tests := []struct {
		stop, details string
		check         func(error) bool
		refusal       string
	}{
		{"end_turn", "null", func(err error) bool { return err == nil }, ""},
		{"stop_sequence", "null", func(err error) bool { return err == nil }, ""},
		{"refusal", refusal, func(err error) bool {
			var r *llm.RefusalError
			return errors.As(err, &r) && r.Category == "cyber"
		}, "cyber"},
		{"max_tokens", "null", func(err error) bool { return errors.Is(err, llm.ErrTruncated) }, ""},
		{"model_context_window_exceeded", "null", func(err error) bool { return errors.Is(err, llm.ErrTruncated) }, ""},
		{"tool_use", "null", func(err error) bool { return errors.Is(err, llm.ErrUnexpectedStop) }, ""},
		{"pause_turn", "null", func(err error) bool { return errors.Is(err, llm.ErrUnexpectedStop) }, ""},
	}
	pool := testdb.New(t)
	for _, tt := range tests {
		t.Run(tt.stop, func(t *testing.T) {
			_, url := newFake(t, reply{status: http.StatusOK, body: messageJSON(tt.stop, "partial", tt.details)})
			res, err := newClient(t, url, pool, nil).Complete(context.Background(), ping())
			if !tt.check(err) {
				t.Fatalf("err = %v", err)
			}
			row := loadCall(t, pool, res.CallID)
			if deref(row.StopReason) != tt.stop || deref(row.Refusal) != tt.refusal || row.ErrorCode != nil {
				t.Errorf("row = %+v", row)
			}
		})
	}
}

func TestAPIErrorsAreClassifiedAndRecorded(t *testing.T) {
	tests := []struct {
		name     string
		reply    reply
		retries  int
		code     llm.ErrorCode
		attempts int
	}{
		{"bad request is not retried", apiError(http.StatusBadRequest, "invalid_request_error"), 2, llm.CodeInvalidRequest, 1},
		{"bad key is not retried", apiError(http.StatusUnauthorized, "authentication_error"), 2, llm.CodeAuthentication, 1},
		{"billing is not retried", apiError(http.StatusPaymentRequired, "billing_error"), 2, llm.CodeBilling, 1},
		{"overloaded is retried", apiError(529, "overloaded_error"), 1, llm.CodeOverloaded, 2},
		{"rate limit is retried", apiError(http.StatusTooManyRequests, "rate_limit_error"), 2, llm.CodeRateLimited, 3},
	}
	pool := testdb.New(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, url := newFake(t, tt.reply)
			c := newClient(t, url, pool, func(cfg *llm.Config) { cfg.MaxRetries = tt.retries })
			_, err := c.Complete(context.Background(), ping())
			var e *llm.Error
			if !errors.As(err, &e) || e.Code != tt.code || e.RequestID != "req_err" {
				t.Fatalf("err = %v", err)
			}
			if fake.count() != tt.attempts {
				t.Errorf("attempts = %d, want %d", fake.count(), tt.attempts)
			}
			var code, requestID string
			if err := pool.QueryRow(context.Background(),
				"SELECT error_code, anthropic_request_id FROM llm_calls ORDER BY occurred_at DESC, id DESC LIMIT 1",
			).Scan(&code, &requestID); err != nil {
				t.Fatal(err)
			}
			if code != string(tt.code) || requestID != "req_err" {
				t.Errorf("row = %s/%s", code, requestID)
			}
		})
	}
}

func TestRetryThenSuccessRecordsOneCall(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, apiError(http.StatusTooManyRequests, "rate_limit_error"), ok("pong"))
	c := newClient(t, url, pool, func(cfg *llm.Config) { cfg.MaxRetries = 2 })
	if _, err := c.Complete(context.Background(), ping()); err != nil {
		t.Fatal(err)
	}
	if fake.count() != 2 || countCalls(t, pool) != 1 {
		t.Errorf("attempts = %d, rows = %d", fake.count(), countCalls(t, pool))
	}
}

func TestCancelledCallIsStillRecorded(t *testing.T) {
	pool := testdb.New(t)
	arrived, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(arrived)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	c := newClient(t, srv.URL, pool, nil)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-arrived
		cancel()
	}()
	res, err := c.Complete(ctx, ping())
	var e *llm.Error
	if !errors.As(err, &e) || e.Code != llm.CodeCanceled {
		t.Fatalf("err = %v", err)
	}
	if row := loadCall(t, pool, res.CallID); deref(row.ErrorCode) != "canceled" {
		t.Errorf("row = %+v", row)
	}
}

func TestInvalidRequestsNeverReachClaude(t *testing.T) {
	route := func(change func(*llm.Route)) llm.Route {
		r := pingRoute
		change(&r)
		return r
	}
	user := llm.UserTurn("ping")
	tests := map[string]llm.Request{
		"route name":            {Route: route(func(r *llm.Route) { r.Name = "Test Ping" }), Turns: []llm.Turn{user}},
		"effort":                {Route: route(func(r *llm.Route) { r.Effort = "extreme" }), Turns: []llm.Turn{user}},
		"system prompt":         {Route: route(func(r *llm.Route) { r.System = " " }), Turns: []llm.Turn{user}},
		"zero max tokens":       {Route: route(func(r *llm.Route) { r.MaxTokens = 0 }), Turns: []llm.Turn{user}},
		"too many for complete": {Route: route(func(r *llm.Route) { r.MaxTokens = 50_000 }), Turns: []llm.Turn{user}},
		"unencodable schema":    {Route: route(func(r *llm.Route) { r.Schema = map[string]any{"bad": func() {}} }), Turns: []llm.Turn{user}},
		"no turns":              {Route: pingRoute},
		"prefill":               {Route: pingRoute, Turns: []llm.Turn{user, {Role: llm.RoleAssistant, Text: "The answer is"}}},
		"assistant first":       {Route: pingRoute, Turns: []llm.Turn{{Role: llm.RoleAssistant, Text: "Hi"}, user}},
		"empty turn":            {Route: pingRoute, Turns: []llm.Turn{{Role: llm.RoleUser}}},
		"empty document":        {Route: pingRoute, Turns: []llm.Turn{llm.UserTurn("ping", llm.Document{Title: "Brief"})}},
		"empty reference":       {Route: pingRoute, Reference: []llm.Document{{Title: "SOP"}}, Turns: []llm.Turn{user}},
		"unknown role":          {Route: pingRoute, Turns: []llm.Turn{{Role: "system", Text: "x"}, user}},
		"assistant document": {Route: pingRoute, Turns: []llm.Turn{
			user, {Role: llm.RoleAssistant, Text: "ok", Documents: []llm.Document{{Text: "x"}}}, user,
		}},
	}
	pool := testdb.New(t)
	fake, url := newFake(t, ok("pong"))
	c := newClient(t, url, pool, nil)
	for name, req := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := c.Complete(context.Background(), req); !errors.Is(err, llm.ErrInvalidRequest) {
				t.Errorf("err = %v", err)
			}
		})
	}
	if fake.count() != 0 || countCalls(t, pool) != 0 {
		t.Errorf("invalid requests reached Claude: attempts = %d, rows = %d", fake.count(), countCalls(t, pool))
	}
}

func TestWithoutAPIKeyNothingIsSent(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, ok("pong"))
	c := newClient(t, url, pool, func(cfg *llm.Config) { cfg.APIKey = "" })
	if _, err := c.Complete(context.Background(), ping()); !errors.Is(err, llm.ErrNotConfigured) {
		t.Errorf("err = %v", err)
	}
	if fake.count() != 0 {
		t.Error("no request should be sent without a key")
	}
}

func TestNewRejectsModelsWithoutPrices(t *testing.T) {
	for name, cfg := range map[string]llm.Config{
		"default model": {Model: "claude-haiku-4-5"},
		"route model":   {Model: "claude-sonnet-5-5", RouteModels: map[string]string{"kb.answer": "claude-fable-5-1"}},
		"route name":    {Model: "claude-sonnet-5-5", RouteModels: map[string]string{"KB Answer": "claude-opus-5-5"}},
	} {
		if _, err := llm.New(cfg, nil, slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestRouteModelOverride(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, ok("pong"))
	c := newClient(t, url, pool, func(cfg *llm.Config) {
		cfg.RouteModels = map[string]string{"test.ping": "claude-opus-5-5"}
	})
	res, err := c.Complete(context.Background(), ping())
	if err != nil {
		t.Fatal(err)
	}
	if model := fake.body(t, 0)["model"]; model != "claude-opus-5-5" {
		t.Errorf("model = %v", model)
	}
	if want := decimal.RequireFromString("0.0058"); !res.CostUSD.Equal(want) || res.Model != "claude-opus-5-5" {
		t.Errorf("result = %+v", res)
	}
}

func sse(events ...string) reply {
	var b strings.Builder
	for _, e := range events {
		var probe struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(e), &probe)
		b.WriteString("event: " + probe.Type + "\ndata: " + e + "\n\n")
	}
	return reply{
		status: http.StatusOK,
		header: map[string]string{"Content-Type": "text/event-stream", "request-id": "req_stream"},
		body:   b.String(),
	}
}

const (
	messageStart = `{"type":"message_start","message":{"id":"msg_01","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":100,"output_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":1000}}}`
	textStart    = `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
	textPo       = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"po"}}`
	textNg       = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ng"}}`
	textStop     = `{"type":"content_block_stop","index":0}`
	messageDelta = `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":20}}`
	messageStop  = `{"type":"message_stop"}`
	overloaded   = `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`
)

func TestStreamDeliversTextAndRecordsCost(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, sse(messageStart, textStart, textPo, textNg, textStop, messageDelta, messageStop))
	var chunks []string
	res, err := newClient(t, url, pool, nil).Stream(context.Background(), ping(), func(s string) error {
		chunks = append(chunks, s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(chunks, "|") != "po|ng" || res.Text != "pong" || res.RequestID != "req_stream" {
		t.Errorf("chunks = %v, result = %+v", chunks, res)
	}
	if fake.body(t, 0)["stream"] != true {
		t.Error("request must set stream: true")
	}
	row := loadCall(t, pool, res.CallID)
	want := decimal.RequireFromString("0.0006")
	if row.InputTokens != 100 || row.CacheRead != 1000 || row.OutputTokens != 20 || !row.Cost.Equal(want) || deref(row.StopReason) != "end_turn" {
		t.Errorf("row = %+v", row)
	}
}

func TestStreamErrorMidwayKeepsPartialUsage(t *testing.T) {
	pool := testdb.New(t)
	_, url := newFake(t, sse(messageStart, textStart, textPo, overloaded))
	var got strings.Builder
	res, err := newClient(t, url, pool, nil).Stream(context.Background(), ping(), func(s string) error {
		got.WriteString(s)
		return nil
	})
	var e *llm.Error
	if !errors.As(err, &e) || e.Code != llm.CodeOverloaded {
		t.Fatalf("err = %v", err)
	}
	row := loadCall(t, pool, res.CallID)
	if res.Text != "po" {
		t.Errorf("text that arrived before the failure must be kept, got %q", res.Text)
	}
	if got.String() != "po" || row.InputTokens != 100 || deref(row.ErrorCode) != "overloaded" || row.StopReason != nil {
		t.Errorf("delivered %q, row = %+v", got.String(), row)
	}
	if row.OutputTokens != 37 || !row.Estimated || !row.Cost.Equal(res.CostUSD) || res.Usage.OutputTokens != 37 {
		t.Errorf("output of a stream cut short is counted from its text and marked estimated: row = %+v, result = %+v", row, res.Usage)
	}
}

func TestStoppedStreamCountsWhatWasWritten(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, sse(messageStart, textStart, textPo, textPo, messageDelta, messageStop))
	gone := errors.New("browser closed")
	res, err := newClient(t, url, pool, nil).Stream(context.Background(), ping(), func(string) error { return gone })
	var e *llm.Error
	if !errors.As(err, &e) || e.Code != llm.CodeCanceled {
		t.Fatalf("err = %v", err)
	}
	row := loadCall(t, pool, res.CallID)
	if row.OutputTokens != 37 || !row.Estimated || deref(row.ErrorCode) != "canceled" {
		t.Errorf("row = %+v", row)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.counted) != 1 || !strings.Contains(string(fake.counted[0]), `"text":"po"`) || !strings.Contains(string(fake.counted[0]), `"model":"claude-sonnet-5-5"`) {
		t.Errorf("count request = %q", fake.counted)
	}
}

func TestCompleteStreamsAreNotEstimated(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, sse(messageStart, textStart, textPo, messageDelta, messageStop))
	res, err := newClient(t, url, pool, nil).Stream(context.Background(), ping(), func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if row := loadCall(t, pool, res.CallID); row.Estimated || row.OutputTokens != 20 {
		t.Errorf("row = %+v", row)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.counted) != 0 {
		t.Error("a finished stream reports its own usage")
	}
}

func TestStreamStopsWhenTheReaderGoesAway(t *testing.T) {
	pool := testdb.New(t)
	_, url := newFake(t, sse(messageStart, textStart, textPo, textNg, textStop, messageDelta, messageStop))
	gone := errors.New("browser closed the connection")
	res, err := newClient(t, url, pool, nil).Stream(context.Background(), ping(), func(string) error { return gone })
	var e *llm.Error
	if !errors.As(err, &e) || e.Code != llm.CodeCanceled || !errors.Is(err, gone) {
		t.Fatalf("err = %v", err)
	}
	if row := loadCall(t, pool, res.CallID); deref(row.ErrorCode) != "canceled" {
		t.Errorf("row = %+v", row)
	}
}
