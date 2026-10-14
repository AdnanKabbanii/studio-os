package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func TestBriefCheckRules(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	u := newUser(t, q, "checker@example.test")
	unit, phases := testdb.Unit(t, pool, "Unit A", "Intake")
	p, err := newProject(t, q, "PRJ-2026-001", unit, phases[0])
	if err != nil {
		t.Fatal(err)
	}
	template, err := q.CreateBriefTemplate(ctx, store.CreateBriefTemplateParams{Name: "Event brief", CreatedBy: u.ID})
	if err != nil {
		t.Fatal(err)
	}
	version, err := q.InsertBriefTemplateVersion(ctx, store.InsertBriefTemplateVersionParams{TemplateID: template.ID, Version: 1, PassThreshold: 85, CreatedBy: u.ID})
	if err != nil {
		t.Fatal(err)
	}
	newCheck := func() (store.BriefCheck, error) {
		return q.CreateBriefCheck(ctx, store.CreateBriefCheckParams{
			ProjectID: p.ID, TemplateVersionID: version.ID, RequestedBy: u.ID,
		})
	}
	c, err := newCheck()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newCheck(); !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("one check at a time per project: %v", err)
	}

	if _, err := pool.Exec(ctx, "UPDATE brief_checks SET template_version_id = $1 WHERE id = $2", uuid.New(), c.ID); !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("a check must name a template version that exists: %v", err)
	}
	for _, s := range domain.AllBriefCheckStatuses() {
		_, err := pool.Exec(ctx, `UPDATE brief_checks SET status = $1, started_at = now(),
			finished_at = CASE WHEN $1 IN ('completed', 'failed') THEN now() END,
			error_code = CASE WHEN $1 = 'failed' THEN 'test' END WHERE id = $2`, s, c.ID)
		if err != nil {
			t.Errorf("status %s rejected by the database: %v", s, err)
		}
	}
	bad := map[string]string{
		"failed without an error":  "UPDATE brief_checks SET status = 'failed', finished_at = now(), error_code = NULL WHERE id = $1",
		"completed without finish": "UPDATE brief_checks SET status = 'completed', finished_at = NULL, error_code = NULL WHERE id = $1",
		"running without a start":  "UPDATE brief_checks SET status = 'running', started_at = NULL, finished_at = NULL, error_code = NULL WHERE id = $1",
	}
	for name, sql := range bad {
		if _, err := pool.Exec(ctx, sql, c.ID); !errors.Is(store.Classify(err), domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	item := func(status domain.BriefItemStatus, value, evidence string) error {
		_, err := pool.Exec(ctx, `INSERT INTO brief_check_items (check_id, field_key, position, status, value, evidence)
			VALUES ($1, $2, 1, $3, $4, $5::jsonb)`, c.ID, string(status)+"_field", status, value, evidence)
		return err
	}
	for _, s := range domain.AllBriefItemStatuses() {
		if err := item(s, "B12", `[{"document":2,"page":1,"quote":"stand B12"}]`); err != nil {
			t.Errorf("item status %s rejected by the database: %v", s, err)
		}
	}
	if err := item(domain.BriefItemPresent, "", `[]`); !errors.Is(store.Classify(err), domain.ErrInvalid) {
		t.Errorf("a present field needs a value and evidence: %v", err)
	}
	it, err := q.GetBriefCheckItem(ctx, store.GetBriefCheckItemParams{CheckID: c.ID, FieldKey: "present_field"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE brief_check_items SET value = 'changed' WHERE id = $1", it.ID); err == nil {
		t.Error("items are append-only")
	}
	r, err := q.InsertBriefCheckReview(ctx, store.InsertBriefCheckReviewParams{
		ItemID: it.ID, Status: domain.BriefItemMissing, Note: "the client withdrew it", ReviewedBy: u.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM brief_check_reviews WHERE id = $1", r.ID); err == nil {
		t.Error("reviews are append-only")
	}
}
