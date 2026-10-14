package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func TestAssistantConstraintsMatchDomain(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	q := store.New(pool)
	u := newUser(t, q, "builder@example.test")
	a, err := q.CreateAssistant(ctx, store.CreateAssistantParams{Key: "proposal_drafter", Name: "Proposal drafter", CreatedBy: u.ID})
	if err != nil {
		t.Fatal(err)
	}
	version := int64(0)
	insert := func(effort domain.Effort, knowledge domain.AssistantKnowledge) error {
		version++
		_, err := q.InsertAssistantVersion(ctx, store.InsertAssistantVersionParams{
			AssistantID: a.ID, Version: version, Instructions: "Draft proposals.", Effort: effort,
			Knowledge: knowledge, Starters: []byte(`[]`), CreatedBy: u.ID,
		})
		return err
	}
	for _, k := range domain.AllAssistantKnowledge() {
		if err := insert(domain.EffortMedium, k); err != nil {
			t.Errorf("knowledge %s rejected by the database: %v", k, err)
		}
	}
	for _, e := range domain.AllEfforts() {
		err := insert(e, domain.KnowledgeLibrary)
		allowed := slices.Contains(domain.AssistantEfforts(), e)
		if (err == nil) != allowed {
			t.Errorf("effort %s: allowed %v, database said %v", e, allowed, err)
		}
	}
	for name, sql := range map[string]string{
		"a key with digits":      fmt.Sprintf("UPDATE assistants SET key = 'drafter_2' WHERE id = '%s'", a.ID),
		"seven starters":         fmt.Sprintf("INSERT INTO assistant_versions (assistant_id, version, instructions, starters, created_by) VALUES ('%s', 99, 'x', '[1,2,3,4,5,6,7]', '%s')", a.ID, u.ID),
		"a version without text": fmt.Sprintf("INSERT INTO assistant_versions (assistant_id, version, instructions, created_by) VALUES ('%s', 98, '  ', '%s')", a.ID, u.ID),
	} {
		if _, err := pool.Exec(ctx, sql); !errors.Is(store.Classify(err), domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := q.ArchiveAssistant(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	_, err = q.CreateAssistant(ctx, store.CreateAssistantParams{Key: "proposal_drafter", Name: "Proposal drafter", CreatedBy: u.ID})
	if !errors.Is(store.Classify(err), domain.ErrConflict) {
		t.Errorf("a key is never reused, even after archiving: %v", err)
	}
	if _, err := q.CreateAssistant(ctx, store.CreateAssistantParams{Key: "proposal_writer", Name: "Proposal drafter", CreatedBy: u.ID}); err != nil {
		t.Errorf("an archived assistant's name can be reused: %v", err)
	}
}
