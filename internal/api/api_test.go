package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"studioos/platform/internal/api"
	"studioos/platform/internal/auth"
	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func newServer(t *testing.T, authenticator auth.Authenticator) *httptest.Server {
	t.Helper()
	return newServerOn(t, testdb.New(t), authenticator)
}

func newServerOn(t *testing.T, pool *pgxpool.Pool, authenticator auth.Authenticator) *httptest.Server {
	t.Helper()
	blobs, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	svc := service.New(pool, service.WithBlobs(blobs))
	if authenticator == nil {
		actor, err := svc.EnsureDevUser(context.Background(), "api@example.test")
		if err != nil {
			t.Fatal(err)
		}
		authenticator = &auth.Dev{Actor: actor}
	}
	srv := httptest.NewServer(api.NewHandler(api.Deps{
		Service: svc,
		Auth:    authenticator,
		DB:      pool,
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}))
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	if resp.ContentLength != 0 {
		_ = json.NewDecoder(resp.Body).Decode(&out)
	}
	return resp.StatusCode, out
}

func TestProjectLifecycle(t *testing.T) {
	srv := newServer(t, nil)

	status, unit := call(t, http.MethodPost, srv.URL+"/api/units", map[string]any{
		"name": "Studio", "phases": []map[string]any{{"name": "Intake"}, {"name": "Delivery"}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create unit = %d %v", status, unit)
	}
	phases, _ := unit["phases"].([]any)
	first, _ := phases[0].(map[string]any)
	status, created := call(t, http.MethodPost, srv.URL+"/api/projects", map[string]any{
		"unit_id": unit["id"],
		"title":   "Exhibition stand",
		"due_on":  "2026-12-14",
	})
	if status != http.StatusCreated {
		t.Fatalf("create status = %d, body %v", status, created)
	}
	code, _ := created["code"].(string)
	if _, err := domain.ParseProjectCode(code); err != nil {
		t.Fatalf("invalid code %q", code)
	}
	if created["phase_id"] != first["id"] || created["due_on"] != "2026-12-14" {
		t.Errorf("unexpected project: %v", created)
	}

	status, got := call(t, http.MethodGet, srv.URL+"/api/projects/"+code, nil)
	if status != http.StatusOK || got["id"] != created["id"] {
		t.Errorf("get status = %d, body %v", status, got)
	}

	status, list := call(t, http.MethodGet, srv.URL+"/api/projects?unit_id="+unit["id"].(string), nil)
	items, _ := list["items"].([]any)
	if status != http.StatusOK || len(items) != 1 {
		t.Errorf("list status = %d, items %v", status, items)
	}
	_, empty := call(t, http.MethodGet, srv.URL+"/api/projects?unit_id="+uuid.NewString(), nil)
	if items, _ := empty["items"].([]any); len(items) != 0 {
		t.Errorf("another unit's filter should be empty, got %v", items)
	}
}

func TestErrorsHaveStableCodes(t *testing.T) {
	srv := newServer(t, nil)
	tests := []struct {
		name   string
		method string
		path   string
		body   any
		status int
		code   string
	}{
		{"unknown unit", http.MethodPost, "/api/projects", map[string]any{"unit_id": "00000000-0000-0000-0000-000000000001", "title": "x"}, http.StatusUnprocessableEntity, "invalid_unit_id"},
		{"blank title", http.MethodPost, "/api/projects", map[string]any{"unit_id": "00000000-0000-0000-0000-000000000001", "title": "   "}, http.StatusUnprocessableEntity, "invalid_title"},
		{"bad date", http.MethodPost, "/api/projects", map[string]any{"unit_id": "00000000-0000-0000-0000-000000000001", "title": "Booth", "due_on": "14/12/2026"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"missing project", http.MethodGet, "/api/projects/PRJ-2026-999", nil, http.StatusNotFound, "not_found"},
		{"malformed code", http.MethodGet, "/api/projects/PRJ-1", nil, http.StatusUnprocessableEntity, "validation_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := call(t, tt.method, srv.URL+tt.path, tt.body)
			if status != tt.status || body["code"] != tt.code {
				t.Errorf("got %d %v, want %d %s", status, body, tt.status, tt.code)
			}
		})
	}
}

func TestDuplicateClientConflicts(t *testing.T) {
	srv := newServer(t, nil)
	if status, body := call(t, http.MethodPost, srv.URL+"/api/clients", map[string]any{"name": "NEOM"}); status != http.StatusCreated {
		t.Fatalf("create client: %d %v", status, body)
	}
	status, body := call(t, http.MethodPost, srv.URL+"/api/clients", map[string]any{"name": "neom"})
	if status != http.StatusConflict || body["code"] != "conflict" {
		t.Errorf("got %d %v, want 409 conflict", status, body)
	}
}

func TestAPIRejectsUnauthenticatedRequests(t *testing.T) {
	srv := newServer(t, auth.DenyAll{})
	status, body := call(t, http.MethodGet, srv.URL+"/api/projects", nil)
	if status != http.StatusUnauthorized || body["code"] != "unauthenticated" {
		t.Errorf("got %d %v, want 401 unauthenticated", status, body)
	}
}

func TestHealthCheck(t *testing.T) {
	srv := newServer(t, auth.DenyAll{})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/up", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Request-Id") == "" {
		t.Errorf("health = %d, request id %q", resp.StatusCode, resp.Header.Get("X-Request-Id"))
	}
}

func TestSpecEnumsComeFromDomain(t *testing.T) {
	spec := api.Spec()
	project := spec.Components.Schemas.Map()["ProjectDTO"]
	if project == nil {
		t.Fatal("ProjectDTO schema missing")
	}
	assertEnum(t, project, "status", domain.AllProjectStatuses())
}

func assertEnum[T ~string](t *testing.T, schema *huma.Schema, property string, want []T) {
	t.Helper()
	prop, ok := schema.Properties[property]
	if !ok || prop == nil {
		t.Fatalf("property %s missing from schema", property)
	}
	gotStrings := make([]string, len(prop.Enum))
	for i, v := range prop.Enum {
		gotStrings[i], _ = v.(string)
	}
	wantStrings := make([]string, len(want))
	for i, v := range want {
		wantStrings[i] = string(v)
	}
	if !slices.Equal(gotStrings, wantStrings) {
		t.Errorf("enum = %v, want %v", gotStrings, wantStrings)
	}
}

func TestMeAndReference(t *testing.T) {
	srv := newServer(t, nil)
	status, me := call(t, http.MethodGet, srv.URL+"/api/me", nil)
	if status != http.StatusOK || me["email"] != "api@example.test" || me["role"] != "admin" {
		t.Errorf("me = %d %v", status, me)
	}
	status, ref := call(t, http.MethodGet, srv.URL+"/api/reference", nil)
	units, _ := ref["units"].([]any)
	settings, _ := ref["settings"].(map[string]any)
	if status != http.StatusOK || len(units) != 0 || settings["project_code_prefix"] != "PRJ" || settings["timezone"] != "UTC" {
		t.Fatalf("a fresh organisation has no units and the default settings: %d %v", status, ref)
	}
}

func TestUsageReportsTheSignedInPersonsActivity(t *testing.T) {
	srv := newServer(t, nil)
	status, body := call(t, http.MethodGet, srv.URL+"/api/usage?from=2026-01-01&to=2026-12-31", nil)
	if status != http.StatusOK || body["scope"] != "all" || body["from"] != "2026-01-01" {
		t.Fatalf("status = %d, body = %v", status, body)
	}
	totals, _ := body["totals"].(map[string]any)
	if totals["cost_usd"] != "0.000000" || totals["active_users"] != float64(1) {
		t.Errorf("totals = %v", totals)
	}
	people, _ := body["by_user"].([]any)
	if len(people) != 1 {
		t.Fatalf("by_user = %v", people)
	}
	if me, _ := people[0].(map[string]any); me["active_days"] != float64(1) || me["calls"] != float64(0) {
		t.Errorf("the signed-in person should be active today with no calls: %v", me)
	}

	for _, tt := range []struct{ query, code string }{
		{"from=yesterday", "validation_failed"},
		{"from=2026-10-10&to=2026-10-01", "invalid_to"},
		{"from=2024-01-01&to=2026-10-01", "invalid_from"},
	} {
		status, body := call(t, http.MethodGet, srv.URL+"/api/usage?"+tt.query, nil)
		if status != http.StatusUnprocessableEntity || body["code"] != tt.code {
			t.Errorf("%s: status = %d, code = %v", tt.query, status, body["code"])
		}
	}
}

func TestDepartmentsAreManagedByAdmins(t *testing.T) {
	pool := testdb.New(t)
	svc := service.New(pool)
	admin, err := svc.EnsureDevUser(context.Background(), "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	member, err := store.New(pool).UpsertUserByEmail(context.Background(), store.UpsertUserByEmailParams{
		Email: "member@example.test", DisplayName: "Member", Role: domain.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	asAdmin := newServerOn(t, pool, &auth.Dev{Actor: admin})
	asMember := newServerOn(t, pool, &auth.Dev{Actor: domain.Actor{UserID: member.ID, Role: member.Role}})

	status, created := call(t, http.MethodPost, asAdmin.URL+"/api/departments", map[string]any{
		"name": "Finance", "name_ar": "المالية",
	})
	if status != http.StatusCreated || created["name"] != "Finance" || created["member_count"] != float64(0) {
		t.Fatalf("create = %d %v", status, created)
	}
	id, _ := created["id"].(string)

	status, body := call(t, http.MethodPost, asMember.URL+"/api/departments", map[string]any{"name": "Shadow IT"})
	if status != http.StatusForbidden || body["code"] != "forbidden" {
		t.Errorf("a member creating a department: %d %v", status, body)
	}

	status, renamed := call(t, http.MethodPut, asAdmin.URL+"/api/departments/"+id, map[string]any{"name": "Finance & Admin"})
	if status != http.StatusOK || renamed["name"] != "Finance & Admin" || renamed["unit_id"] != nil {
		t.Errorf("rename = %d %v", status, renamed)
	}
	status, moved := call(t, http.MethodPut, asAdmin.URL+"/api/users/"+member.ID.String()+"/department", map[string]any{"department_id": id})
	if status != http.StatusOK || moved["department_id"] != id {
		t.Errorf("move person = %d %v", status, moved)
	}
	status, headed := call(t, http.MethodPut, asAdmin.URL+"/api/departments/"+id+"/heads", map[string]any{"user_ids": []string{admin.UserID.String()}})
	if heads, _ := headed["heads"].([]any); status != http.StatusOK || len(heads) != 1 || headed["member_count"] != float64(1) {
		t.Errorf("set heads = %d %v", status, headed)
	}
	status, body = call(t, http.MethodPost, asAdmin.URL+"/api/departments/"+id+"/archive", nil)
	if status != http.StatusUnprocessableEntity || body["code"] != "invalid_department" {
		t.Errorf("archive with people = %d %v", status, body)
	}

	status, list := call(t, http.MethodGet, asMember.URL+"/api/departments", nil)
	items, _ := list["items"].([]any)
	if status != http.StatusOK || len(items) != 1 {
		t.Errorf("everyone can list departments: %d, %d items", status, len(items))
	}
	status, users := call(t, http.MethodGet, asMember.URL+"/api/users", nil)
	if people, _ := users["items"].([]any); status != http.StatusOK || len(people) != 2 {
		t.Errorf("people directory = %d %v", status, users)
	}
	if status, body := call(t, http.MethodPut, asAdmin.URL+"/api/departments/not-a-uuid", map[string]any{"name": "X"}); status != http.StatusUnprocessableEntity {
		t.Errorf("bad id = %d %v", status, body)
	}
}
