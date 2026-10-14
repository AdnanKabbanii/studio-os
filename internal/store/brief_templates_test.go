package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func TestBriefTemplateRules(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	u := newUser(t, q, "admin@example.test")
	str := func(s string) *string { return &s }

	for name, p := range map[string]store.CreateBriefTemplateParams{
		"blank name":        {Name: " ", CreatedBy: u.ID},
		"blank Arabic name": {Name: "Event brief", NameAr: str(" "), CreatedBy: u.ID},
		"long description":  {Name: "Event brief", Description: strings.Repeat("d", 501), CreatedBy: u.ID},
	} {
		if _, err := q.CreateBriefTemplate(ctx, p); !errors.Is(store.Classify(err), domain.ErrInvalid) {
			t.Errorf("%s: should be rejected, got %v", name, err)
		}
	}
	tpl, err := q.CreateBriefTemplate(ctx, store.CreateBriefTemplateParams{Name: "Event brief", CreatedBy: u.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateBriefTemplate(ctx, store.CreateBriefTemplateParams{Name: "EVENT BRIEF", CreatedBy: u.ID}); !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("template names are unique regardless of case, got %v", err)
	}

	for _, pass := range []int64{0, 101} {
		_, err := q.InsertBriefTemplateVersion(ctx, store.InsertBriefTemplateVersionParams{TemplateID: tpl.ID, Version: 1, PassThreshold: pass, CreatedBy: u.ID})
		if !errors.Is(store.Classify(err), domain.ErrInvalid) {
			t.Errorf("a pass mark of %d should be rejected, got %v", pass, err)
		}
	}
	v1, err := q.InsertBriefTemplateVersion(ctx, store.InsertBriefTemplateVersionParams{TemplateID: tpl.ID, Version: 1, PassThreshold: 85, CreatedBy: u.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.InsertBriefTemplateVersion(ctx, store.InsertBriefTemplateVersionParams{TemplateID: tpl.ID, Version: 1, PassThreshold: 90, CreatedBy: u.ID}); !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("a version number is used once per template, got %v", err)
	}

	field := func(key string, position int64) store.InsertBriefTemplateFieldsParams {
		return store.InsertBriefTemplateFieldsParams{
			VersionID: v1.ID, Position: position, Key: key, Label: "Label", LabelAr: "تسمية", Asks: domain.BriefAsksClient,
			Question: "Question?", QuestionAr: "سؤال؟",
		}
	}
	insert := func(f store.InsertBriefTemplateFieldsParams) error {
		_, err := q.InsertBriefTemplateFields(ctx, []store.InsertBriefTemplateFieldsParams{f})
		return store.Classify(err)
	}
	if err := insert(field("event_name", 1)); err != nil {
		t.Fatalf("a valid field was rejected: %v", err)
	}
	if err := insert(field("event_name", 2)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a key is used once per version, got %v", err)
	}
	if err := insert(field("venue", 1)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a position is used once per version, got %v", err)
	}
	edit := func(f func(*store.InsertBriefTemplateFieldsParams)) store.InsertBriefTemplateFieldsParams {
		p := field("other", 3)
		f(&p)
		return p
	}
	for name, p := range map[string]store.InsertBriefTemplateFieldsParams{
		"upper-case key":                  edit(func(p *store.InsertBriefTemplateFieldsParams) { p.Key = "Venue" }),
		"key starting with a digit":       edit(func(p *store.InsertBriefTemplateFieldsParams) { p.Key = "1venue" }),
		"unknown audience":                edit(func(p *store.InsertBriefTemplateFieldsParams) { p.Asks = "supplier" }),
		"blank English label":             edit(func(p *store.InsertBriefTemplateFieldsParams) { p.Label = " " }),
		"blank Arabic label":              edit(func(p *store.InsertBriefTemplateFieldsParams) { p.LabelAr = "" }),
		"blank question":                  edit(func(p *store.InsertBriefTemplateFieldsParams) { p.Question = "" }),
		"blank Arabic question":           edit(func(p *store.InsertBriefTemplateFieldsParams) { p.QuestionAr = "" }),
		"applies when without the option": edit(func(p *store.InsertBriefTemplateFieldsParams) { p.AppliesWhen = "when needed" }),
		"position zero":                   edit(func(p *store.InsertBriefTemplateFieldsParams) { p.Position = 0 }),
	} {
		if err := insert(p); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: should be rejected, got %v", name, err)
		}
	}
	optional := field("storage", 3)
	optional.CanBeNotApplicable, optional.AppliesWhen = true, "when the stand has a back room"
	if err := insert(optional); err != nil {
		t.Errorf("a field that can be not applicable may say when it applies: %v", err)
	}

	for _, stmt := range []string{
		"UPDATE brief_template_versions SET pass_threshold = 10",
		"DELETE FROM brief_template_versions",
		"UPDATE brief_template_fields SET label = 'changed'",
		"DELETE FROM brief_template_fields",
	} {
		if _, err := pool.Exec(ctx, stmt); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%q should be rejected as append-only, got %v", stmt, err)
		}
	}
}
