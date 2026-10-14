package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func newUser(t *testing.T, q *store.Queries, email string) store.User {
	t.Helper()
	u, err := q.UpsertUserByEmail(context.Background(), store.UpsertUserByEmailParams{
		Email: email, DisplayName: "Test User", Role: domain.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func newProject(t *testing.T, q *store.Queries, code domain.ProjectCode, unitID, phaseID uuid.UUID) (store.Project, error) {
	t.Helper()
	return q.CreateProject(context.Background(), store.CreateProjectParams{
		Code: code, UnitID: unitID, Title: "Test project", PhaseID: phaseID,
	})
}

func TestProjectPhaseMustBelongToItsUnit(t *testing.T) {
	pool := testdb.New(t)
	q := store.New(pool)
	unitA, phasesA := testdb.Unit(t, pool, "Unit A", "Intake", "Delivery")
	unitB, phasesB := testdb.Unit(t, pool, "Unit B", "Kick-off")

	if _, err := newProject(t, q, "PRJ-2026-001", unitA, phasesA[1]); err != nil {
		t.Fatalf("a phase of the project's own unit must be accepted: %v", err)
	}
	if _, err := newProject(t, q, "PRJ-2026-002", unitB, phasesB[0]); err != nil {
		t.Fatalf("a phase of the project's own unit must be accepted: %v", err)
	}
	_, err := newProject(t, q, "PRJ-2026-003", unitA, phasesB[0])
	if !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("a phase of another unit should violate projects_phase_id_unit_id_fkey, got %v", err)
	}
	if _, err := pool.Exec(context.Background(), "DELETE FROM unit_phases WHERE id = $1", phasesA[1]); err == nil {
		t.Error("a phase that projects use must not be deletable")
	}
}

func TestPhasePositionsAreUniquePerUnitButCanBeReordered(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	_, phases := testdb.Unit(t, pool, "Unit A", "First", "Second")

	_, err := pool.Exec(ctx, "UPDATE unit_phases SET position = 1 WHERE id = $1", phases[1])
	if !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("two phases at one position should conflict at commit, got %v", err)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE unit_phases SET position = 2 WHERE id = $1", phases[0]); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE unit_phases SET position = 1 WHERE id = $1", phases[1])
		return err
	})
	if err != nil {
		t.Errorf("swapping two positions in one transaction must work: %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO unit_phases (unit_id, position, name) SELECT unit_id, 3, 'FIRST' FROM unit_phases WHERE id = $1", phases[0]); !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("phase names are unique per unit regardless of case, got %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO unit_phases (unit_id, position, name) SELECT unit_id, 0, 'Zero' FROM unit_phases WHERE id = $1", phases[0]); !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("positions start at 1, got %v", err)
	}
}

func TestOrgSettingsAreASingletonWithChecks(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	if _, err := q.GetOrgSettings(ctx); !errors.Is(store.Classify(err), domain.ErrNotFound) {
		t.Fatalf("no row until an admin saves settings, got %v", err)
	}
	u := newUser(t, q, "admin@example.test")
	save := func(name, prefix, zone string, days []int64) error {
		_, err := q.UpsertOrgSettings(ctx, store.UpsertOrgSettingsParams{
			OrganisationName: name, ProjectCodePrefix: prefix, Timezone: zone, WorkingDays: days, UpdatedBy: &u.ID,
		})
		return store.Classify(err)
	}
	if err := save("Acme", "ACME", "Europe/Berlin", []int64{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if err := save("Acme Ltd", "ACME", "UTC", []int64{1}); err != nil {
		t.Fatalf("saving again updates the one row: %v", err)
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM org_settings").Scan(&rows); err != nil || rows != 1 {
		t.Errorf("settings rows = %d, %v", rows, err)
	}
	for name, err := range map[string]error{
		"lower-case prefix":   save("", "acme", "UTC", []int64{1}),
		"one-letter prefix":   save("", "A", "UTC", []int64{1}),
		"no working days":     save("", "PRJ", "UTC", []int64{}),
		"weekday 0":           save("", "PRJ", "UTC", []int64{0}),
		"weekday 8":           save("", "PRJ", "UTC", []int64{8}),
		"time zone with junk": save("", "PRJ", "UTC; DROP", []int64{1}),
		"padded name":         save(" Acme", "PRJ", "UTC", []int64{1}),
	} {
		if !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: should be rejected, got %v", name, err)
		}
	}
	if _, err := pool.Exec(ctx, "DELETE FROM org_settings"); err == nil {
		t.Error("the settings row must not be deletable")
	}
}

func TestProjectCodeIsUniqueAndWellFormed(t *testing.T) {
	pool := testdb.New(t)
	q := store.New(pool)
	unit, phases := testdb.Unit(t, pool, "Unit A", "Intake")
	if _, err := newProject(t, q, "PRJ-2026-001", unit, phases[0]); err != nil {
		t.Fatal(err)
	}
	_, err := newProject(t, q, "PRJ-2026-001", unit, phases[0])
	if !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("duplicate code should conflict, got %v", err)
	}
	for _, bad := range []domain.ProjectCode{"PRJ-1", "prj-2026-001", "P-2026-001", "PRJ-2026-01"} {
		_, err = newProject(t, q, bad, unit, phases[0])
		if !errors.Is(store.Classify(err), domain.ErrInvalid) {
			t.Errorf("malformed code %q should be rejected, got %v", bad, err)
		}
	}
}
func TestAppendOnlyTables(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	u := newUser(t, q, "audit@example.test")
	if err := q.InsertAudit(ctx, store.InsertAuditParams{
		ActorID: &u.ID, Action: "user.created", EntityType: "user", EntityID: u.ID,
	}); err != nil {
		t.Fatal(err)
	}
	stop := "end_turn"
	if _, err := q.InsertLLMCall(ctx, store.InsertLLMCallParams{
		Route: "brief.completeness", Model: "claude-sonnet-5-5", PromptHash: strings.Repeat("a", 64),
		CostUsd: decimal.RequireFromString("0.012"), LatencyMs: 900, StopReason: &stop,
	}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"UPDATE audit_log SET action = 'user.deleted'",
		"DELETE FROM audit_log",
		"TRUNCATE audit_log",
		"UPDATE llm_calls SET cost_usd = 0",
		"DELETE FROM llm_calls",
		"TRUNCATE llm_calls",
	} {
		_, err := pool.Exec(ctx, stmt)
		if err == nil || !strings.HasPrefix(stmt, "TRUNCATE") && !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%q should be rejected as append-only, got %v", stmt, err)
		}
	}
}

func TestLLMCallRecordsExactlyOneOutcome(t *testing.T) {
	q := store.New(testdb.New(t))
	base := store.InsertLLMCallParams{
		Route: "brief.completeness", Model: "claude-sonnet-5-5", PromptHash: strings.Repeat("b", 64), LatencyMs: 10,
	}
	if _, err := q.InsertLLMCall(context.Background(), base); err == nil {
		t.Error("a call with neither stop_reason nor error_code must be rejected")
	}
	stop, code := "end_turn", "overloaded"
	both := base
	both.StopReason, both.ErrorCode = &stop, &code
	if _, err := q.InsertLLMCall(context.Background(), both); err == nil {
		t.Error("a call with both stop_reason and error_code must be rejected")
	}
}

func TestLLMCallChecks(t *testing.T) {
	q := store.New(testdb.New(t))
	str := func(s string) *string { return &s }
	valid := func() store.InsertLLMCallParams {
		return store.InsertLLMCallParams{
			Route: "brief.completeness", Model: "claude-sonnet-5-5", PromptHash: strings.Repeat("d", 64),
			LatencyMs: 10, StopReason: str("refusal"), RefusalCategory: str("cyber"),
		}
	}
	if _, err := q.InsertLLMCall(context.Background(), valid()); err != nil {
		t.Fatalf("a refusal with its category must be accepted: %v", err)
	}
	for name, change := range map[string]func(*store.InsertLLMCallParams){
		"refusal category without a refusal": func(p *store.InsertLLMCallParams) { p.StopReason = str("end_turn") },
		"malformed refusal category":         func(p *store.InsertLLMCallParams) { p.RefusalCategory = str("Cyber Harm") },
		"malformed stop reason":              func(p *store.InsertLLMCallParams) { p.StopReason, p.RefusalCategory = str("End Turn"), nil },
		"malformed error code": func(p *store.InsertLLMCallParams) {
			p.StopReason, p.RefusalCategory, p.ErrorCode = nil, nil, str("Overloaded!")
		},
		"malformed model":           func(p *store.InsertLLMCallParams) { p.Model = "Claude Sonnet" },
		"oversized request id":      func(p *store.InsertLLMCallParams) { p.RequestID = str(strings.Repeat("r", 65)) },
		"oversized anthropic id":    func(p *store.InsertLLMCallParams) { p.AnthropicRequestID = str(strings.Repeat("a", 129)) },
		"negative tokens":           func(p *store.InsertLLMCallParams) { p.OutputTokens = -1 },
		"negative cost":             func(p *store.InsertLLMCallParams) { p.CostUsd = decimal.RequireFromString("-0.01") },
		"unknown effort":            func(p *store.InsertLLMCallParams) { e := domain.Effort("extreme"); p.Effort = &e },
		"prompt hash is not sha256": func(p *store.InsertLLMCallParams) { p.PromptHash = "abc" },
	} {
		p := valid()
		change(&p)
		if _, err := q.InsertLLMCall(context.Background(), p); !errors.Is(store.Classify(err), domain.ErrInvalid) {
			t.Errorf("%s: should be rejected, got %v", name, err)
		}
	}
}

func TestUserActivityIsOneRowPerPersonPerDay(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	u := newUser(t, q, "active@example.test")
	for range 3 {
		if err := q.RecordUserActivity(ctx, store.RecordUserActivityParams{UserID: u.ID, Timezone: "UTC"}); err != nil {
			t.Fatal(err)
		}
	}
	var rows int
	var firstSeen, lastSeen time.Time
	if err := pool.QueryRow(ctx,
		"SELECT count(*), min(created_at), max(updated_at) FROM user_activity WHERE user_id = $1", u.ID,
	).Scan(&rows, &firstSeen, &lastSeen); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || lastSeen.Before(firstSeen) {
		t.Errorf("rows = %d, first %v, last %v", rows, firstSeen, lastSeen)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO user_activity (user_id, active_on) VALUES ($1, '2026-01-01')", uuid.New()); err == nil {
		t.Error("activity for an unknown user must be rejected")
	}
}

func TestDepartmentRules(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	str := func(s string) *string { return &s }
	badUnit := uuid.New()
	for name, p := range map[string]store.CreateDepartmentParams{
		"blank name":         {Name: "  "},
		"blank Arabic name":  {Name: "Finance", NameAr: str(" ")},
		"unknown unit":       {Name: "Finance", UnitID: &badUnit},
		"name over 120 long": {Name: strings.Repeat("d", 121)},
	} {
		if _, err := q.CreateDepartment(ctx, p); !errors.Is(store.Classify(err), domain.ErrInvalid) {
			t.Errorf("%s: should be rejected, got %v", name, err)
		}
	}
	d, err := q.CreateDepartment(ctx, store.CreateDepartmentParams{Name: "Finance"})
	if err != nil {
		t.Fatal(err)
	}
	u := newUser(t, q, "head@example.test")
	if err := q.AddDepartmentHead(ctx, store.AddDepartmentHeadParams{DepartmentID: d.ID, UserID: u.ID}); err != nil {
		t.Fatal(err)
	}
	if err := q.AddDepartmentHead(ctx, store.AddDepartmentHeadParams{DepartmentID: d.ID, UserID: u.ID}); !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("the same head twice must conflict, got %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET department_id = $1 WHERE id = $2", uuid.New(), u.ID); !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("a person can't belong to a department that doesn't exist, got %v", err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM departments WHERE id = $1", d.ID); err == nil {
		t.Error("a department with heads must not be deletable")
	}
}

func TestDocumentScopeAndVersions(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	u := newUser(t, q, "docs@example.test")
	unit, phases := testdb.Unit(t, pool, "Unit A", "Intake")
	p, err := newProject(t, q, "PRJ-2026-001", unit, phases[0])
	if err != nil {
		t.Fatal(err)
	}

	if _, err := q.CreateDocument(ctx, store.CreateDocumentParams{
		ProjectID: &p.ID, Kind: domain.DocumentKindSOP, Title: "Handbook",
	}); !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("an SOP must not belong to a project, got %v", err)
	}
	if _, err := q.CreateDocument(ctx, store.CreateDocumentParams{
		Kind: domain.DocumentKindBrief, Title: "Client brief",
	}); !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("a brief must belong to a project, got %v", err)
	}

	doc, err := q.CreateDocument(ctx, store.CreateDocumentParams{
		ProjectID: &p.ID, Kind: domain.DocumentKindBrief, Title: "Client brief",
	})
	if err != nil {
		t.Fatal(err)
	}
	for want := int64(1); want <= 3; want++ {
		v, err := q.CreateDocumentVersion(ctx, store.CreateDocumentVersionParams{
			DocumentID: doc.ID,
			StorageKey: "projects/" + string(p.Code) + "/" + uuid.NewString(),
			Filename:   "brief.pdf",
			MimeType:   "application/pdf",
			SizeBytes:  1024,
			Sha256:     strings.Repeat("c", 64),
			UploadedBy: u.ID,
			TextStatus: domain.TextUnsupported,
		})
		if err != nil {
			t.Fatal(err)
		}
		if v.Version != want {
			t.Errorf("version = %d, want %d", v.Version, want)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE document_versions SET filename = 'other.pdf'"); err == nil {
		t.Error("document versions must be immutable")
	}
}

func TestPersonalDataColumnsAreTagged(t *testing.T) {
	want := []string{
		"audit_log.after",
		"audit_log.before",
		"brief_check_items.evidence",
		"brief_check_items.note",
		"brief_check_items.question_ar",
		"brief_check_items.question_en",
		"brief_check_items.value",
		"brief_check_reviews.note",
		"chat_attachment_pages.text",
		"conversations.title",
		"document_pages.text",
		"message_feedback.comment",
		"messages.content",
		"messages.context",
		"users.display_name",
		"users.email",
	}
	got := personalDataColumns(t, testdb.New(t))
	if !slices.Equal(got, want) {
		t.Errorf("personal data columns changed:\n got  %v\n want %v\nupdate this list deliberately when adding or removing personal data", got, want)
	}
}

func personalDataColumns(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname || '.' || a.attname
		FROM pg_description d
		JOIN pg_class c ON c.oid = d.objoid
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = d.objsubid
		WHERE d.description = 'personal_data'
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return cols
}
