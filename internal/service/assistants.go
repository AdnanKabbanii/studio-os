package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/store"
	"studioos/platform/prompts"
)

const (
	maxStarters           = 6
	maxStarterRunes       = 300
	maxInstructionsRunes  = 20_000
	maxAssistantDocuments = 50
	assistantKeyIndex     = "assistants_key_key"
	assistantNameIndex    = "assistants_name_key"
)

// Keys become Claude route names ("assistant.<key>"), which allow lowercase letters and underscores only.
var assistantKey = regexp.MustCompile(`^[a-z][a-z_]{1,39}$`)

// AssistantInput is everything an admin or lead sets. Key is fixed at creation; Template only says where
// the assistant started.
type AssistantInput struct {
	Template      string
	Key           string
	Name          string
	NameAr        *string
	Description   string
	DescriptionAr string
	DepartmentIDs []uuid.UUID
	Instructions  string
	Effort        domain.Effort
	Knowledge     domain.AssistantKnowledge
	DocumentIDs   []uuid.UUID
	Starters      []string
	Note          string
}

type Assistant struct {
	store.GetAssistantRow
	Version   store.GetLatestAssistantVersionRow
	Starters  []string
	Documents []store.ListAssistantVersionDocumentsRow
}

type AssistantSummary struct {
	store.ListAssistantsRow
	Starters []string
}

func canManageAssistants(actor domain.Actor) bool {
	switch actor.Role {
	case domain.RoleAdmin, domain.RoleLead:
		return true
	case domain.RoleMember:
		return false
	}
	return false
}

// usable says whether a person may chat with an assistant: managers always, others when it is open to
// everyone or to their home department.
func usable(actor domain.Actor, home *uuid.UUID, departments []uuid.UUID) bool {
	if canManageAssistants(actor) || len(departments) == 0 {
		return true
	}
	return home != nil && slices.Contains(departments, *home)
}

func (s *Service) homeDepartment(ctx context.Context, q *store.Queries, actor domain.Actor) (*uuid.UUID, error) {
	u, err := q.GetUser(ctx, actor.UserID)
	if err != nil {
		return nil, store.Classify(err)
	}
	return u.DepartmentID, nil
}

func decodeStarters(raw []byte) ([]string, error) {
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("read starters: %w", err)
	}
	return out, nil
}

// ListAssistants lists the assistants a person may use; managers see all, and archived ones on request.
func (s *Service) ListAssistants(ctx context.Context, actor domain.Actor, includeArchived bool) ([]AssistantSummary, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	home, err := s.homeDepartment(ctx, q, actor)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListAssistants(ctx, includeArchived && canManageAssistants(actor))
	if err != nil {
		return nil, store.Classify(err)
	}
	out := make([]AssistantSummary, 0, len(rows))
	for _, r := range rows {
		if !usable(actor, home, r.DepartmentIds) {
			continue
		}
		starters, err := decodeStarters(r.Starters)
		if err != nil {
			return nil, err
		}
		out = append(out, AssistantSummary{ListAssistantsRow: r, Starters: starters})
	}
	return out, nil
}

// GetAssistant returns an assistant someone may use. Others get not found, as if it didn't exist.
func (s *Service) GetAssistant(ctx context.Context, actor domain.Actor, id uuid.UUID) (Assistant, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return Assistant{}, err
	}
	defer release()
	return s.getAssistant(ctx, q, actor, id)
}

func (s *Service) getAssistant(ctx context.Context, q *store.Queries, actor domain.Actor, id uuid.UUID) (Assistant, error) {
	a, err := q.GetAssistant(ctx, id)
	if err != nil {
		return Assistant{}, store.Classify(err)
	}
	home, err := s.homeDepartment(ctx, q, actor)
	if err != nil {
		return Assistant{}, err
	}
	if !usable(actor, home, a.DepartmentIds) || (a.ArchivedAt != nil && !canManageAssistants(actor)) {
		return Assistant{}, fmt.Errorf("%w: assistant", domain.ErrNotFound)
	}
	v, err := q.GetLatestAssistantVersion(ctx, id)
	if err != nil {
		return Assistant{}, store.Classify(err)
	}
	starters, err := decodeStarters(v.Starters)
	if err != nil {
		return Assistant{}, err
	}
	docs, err := q.ListAssistantVersionDocuments(ctx, v.ID)
	if err != nil {
		return Assistant{}, store.Classify(err)
	}
	return Assistant{GetAssistantRow: a, Version: v, Starters: starters, Documents: docs}, nil
}

func (s *Service) ListAssistantVersions(ctx context.Context, actor domain.Actor, id uuid.UUID) ([]store.ListAssistantVersionsRow, error) {
	if !canManageAssistants(actor) {
		return nil, domain.ErrForbidden
	}
	rows, err := store.New(s.pool).ListAssistantVersions(ctx, id)
	return rows, store.Classify(err)
}

// keyFromName turns an English name into a route-safe key; an Arabic-only name needs a key typed in.
func keyFromName(name string) string {
	var b strings.Builder
	under := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
			under = false
		case b.Len() > 0 && !under:
			b.WriteByte('_')
			under = true
		}
	}
	return strings.Trim(b.String(), "_")
}

type cleanAssistant struct {
	AssistantInput
	starters []byte
}

func (s *Service) cleanAssistant(ctx context.Context, q *store.Queries, in AssistantInput) (cleanAssistant, error) {
	var err error
	c := cleanAssistant{AssistantInput: in}
	if c.Name, err = domain.CleanText("name", in.Name, 80); err != nil {
		return c, err
	}
	if c.NameAr, err = domain.CleanOptionalText("name_ar", in.NameAr, 80); err != nil {
		return c, err
	}
	c.Description, c.DescriptionAr = strings.TrimSpace(in.Description), strings.TrimSpace(in.DescriptionAr)
	if utf8.RuneCountInString(c.Description) > 500 || utf8.RuneCountInString(c.DescriptionAr) > 500 {
		return c, &domain.FieldError{Field: "description", Reason: "must be at most 500 characters"}
	}
	if c.Instructions, err = domain.CleanText("instructions", in.Instructions, maxInstructionsRunes); err != nil {
		return c, err
	}
	if c.Effort == "" {
		c.Effort = domain.EffortMedium
	}
	if !slices.Contains(domain.AssistantEfforts(), c.Effort) {
		return c, &domain.FieldError{Field: "effort", Reason: "choose low, medium or high"}
	}
	if c.Knowledge == "" {
		c.Knowledge = domain.KnowledgeLibrary
	}
	if !slices.Contains(domain.AllAssistantKnowledge(), c.Knowledge) {
		return c, &domain.FieldError{Field: "knowledge", Reason: "unknown knowledge setting"}
	}
	c.DocumentIDs = nil
	if c.Knowledge == domain.KnowledgeSelected {
		c.DocumentIDs = dedupe(in.DocumentIDs)
		if len(c.DocumentIDs) == 0 || len(c.DocumentIDs) > maxAssistantDocuments {
			return c, &domain.FieldError{Field: "document_ids", Reason: fmt.Sprintf("choose between 1 and %d Library documents", maxAssistantDocuments)}
		}
		n, err := q.CountLibraryDocuments(ctx, c.DocumentIDs)
		if err != nil {
			return c, store.Classify(err)
		}
		if n != int64(len(c.DocumentIDs)) {
			return c, &domain.FieldError{Field: "document_ids", Reason: "choose documents from the company Library"}
		}
	}
	starters := []string{}
	for _, st := range in.Starters {
		if st = strings.TrimSpace(st); st == "" {
			continue
		}
		if utf8.RuneCountInString(st) > maxStarterRunes {
			return c, &domain.FieldError{Field: "starters", Reason: fmt.Sprintf("each starter is at most %d characters", maxStarterRunes)}
		}
		starters = append(starters, st)
	}
	if len(starters) > maxStarters {
		return c, &domain.FieldError{Field: "starters", Reason: fmt.Sprintf("at most %d starters", maxStarters)}
	}
	c.Starters = starters
	if c.starters, err = json.Marshal(starters); err != nil {
		return c, fmt.Errorf("encode starters: %w", err)
	}
	c.DepartmentIDs = dedupe(in.DepartmentIDs)
	if len(c.DepartmentIDs) > 0 {
		n, err := q.CountActiveDepartments(ctx, c.DepartmentIDs)
		if err != nil {
			return c, store.Classify(err)
		}
		if n != int64(len(c.DepartmentIDs)) {
			return c, &domain.FieldError{Field: "department_ids", Reason: "a chosen department doesn't exist or is archived"}
		}
	}
	c.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(c.Note) > 500 {
		return c, &domain.FieldError{Field: "note", Reason: "must be at most 500 characters"}
	}
	return c, nil
}

func (s *Service) insertVersion(ctx context.Context, q *store.Queries, actor domain.Actor, assistantID uuid.UUID, c cleanAssistant) (store.AssistantVersion, error) {
	n, err := q.NextAssistantVersion(ctx, assistantID)
	if err != nil {
		return store.AssistantVersion{}, err
	}
	v, err := q.InsertAssistantVersion(ctx, store.InsertAssistantVersionParams{
		AssistantID: assistantID, Version: n, Instructions: c.Instructions, Effort: c.Effort,
		Knowledge: c.Knowledge, Starters: c.starters, Note: c.Note, CreatedBy: actor.UserID,
	})
	if err != nil || len(c.DocumentIDs) == 0 {
		return v, err
	}
	rows := make([]store.InsertAssistantVersionDocumentsParams, len(c.DocumentIDs))
	for i, id := range c.DocumentIDs {
		rows[i] = store.InsertAssistantVersionDocumentsParams{VersionID: v.ID, DocumentID: id}
	}
	_, err = q.InsertAssistantVersionDocuments(ctx, rows)
	return v, err
}

func replaceDepartments(ctx context.Context, q *store.Queries, assistantID uuid.UUID, ids []uuid.UUID) error {
	if err := q.ClearAssistantDepartments(ctx, assistantID); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	rows := make([]store.InsertAssistantDepartmentsParams, len(ids))
	for i, id := range ids {
		rows[i] = store.InsertAssistantDepartmentsParams{AssistantID: assistantID, DepartmentID: id}
	}
	_, err := q.InsertAssistantDepartments(ctx, rows)
	return err
}

func assistantConflict(err error) error {
	switch {
	case !errors.Is(err, domain.ErrConflict):
		return err
	case strings.Contains(err.Error(), assistantKeyIndex):
		return &domain.FieldError{Field: "key", Reason: "this key is already used by another assistant, now or in the past"}
	case strings.Contains(err.Error(), assistantNameIndex):
		return &domain.FieldError{Field: "name", Reason: "another assistant already has this name"}
	}
	return err
}

func (s *Service) CreateAssistant(ctx context.Context, actor domain.Actor, in AssistantInput) (Assistant, error) {
	if !canManageAssistants(actor) {
		return Assistant{}, domain.ErrForbidden
	}
	q := store.New(s.pool)
	c, err := s.cleanAssistant(ctx, q, in)
	if err != nil {
		return Assistant{}, err
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		key = keyFromName(c.Name)
	}
	if !assistantKey.MatchString(key) {
		return Assistant{}, &domain.FieldError{Field: "key", Reason: "use 2–40 lowercase English letters and underscores, starting with a letter"}
	}
	var template *string
	if t := strings.TrimSpace(in.Template); t != "" {
		if _, ok := assistantTemplate(t); !ok {
			return Assistant{}, &domain.FieldError{Field: "template", Reason: "unknown template"}
		}
		template = &t
	}
	var id uuid.UUID
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		a, err := q.CreateAssistant(ctx, store.CreateAssistantParams{
			Key: key, Name: c.Name, NameAr: c.NameAr, Description: c.Description, DescriptionAr: c.DescriptionAr,
			Template: template, CreatedBy: actor.UserID,
		})
		if err != nil {
			return err
		}
		id = a.ID
		if err := replaceDepartments(ctx, q, a.ID, c.DepartmentIDs); err != nil {
			return err
		}
		v, err := s.insertVersion(ctx, q, actor, a.ID, c)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "assistant.created", entityType: "assistant", entityID: a.ID,
			after: map[string]any{"assistant": a, "version": v, "departments": c.DepartmentIDs, "documents": c.DocumentIDs},
		})
	})
	if err != nil {
		return Assistant{}, assistantConflict(store.Classify(err))
	}
	return s.GetAssistant(ctx, actor, id)
}

// UpdateAssistant saves the assistant's details and, when what it does has changed, a new version.
// Chats already under way keep the version they started with.
func (s *Service) UpdateAssistant(ctx context.Context, actor domain.Actor, id uuid.UUID, in AssistantInput) (Assistant, error) {
	if !canManageAssistants(actor) {
		return Assistant{}, domain.ErrForbidden
	}
	before, err := s.GetAssistant(ctx, actor, id)
	if err != nil {
		return Assistant{}, err
	}
	if before.ArchivedAt != nil {
		return Assistant{}, &domain.FieldError{Field: "assistant", Reason: "an archived assistant can't be changed"}
	}
	q := store.New(s.pool)
	c, err := s.cleanAssistant(ctx, q, in)
	if err != nil {
		return Assistant{}, err
	}
	var beforeDocs []uuid.UUID
	for _, d := range before.Documents {
		beforeDocs = append(beforeDocs, d.ID)
	}
	slices.SortFunc(beforeDocs, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	afterDocs := slices.Clone(c.DocumentIDs)
	slices.SortFunc(afterDocs, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	changed := c.Instructions != before.Version.Instructions || c.Effort != before.Version.Effort ||
		c.Knowledge != before.Version.Knowledge || !slices.Equal(c.Starters, before.Starters) || !slices.Equal(afterDocs, beforeDocs)
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		if _, err := q.LockAssistant(ctx, id); err != nil {
			return err
		}
		a, err := q.UpdateAssistant(ctx, store.UpdateAssistantParams{
			ID: id, Name: c.Name, NameAr: c.NameAr, Description: c.Description, DescriptionAr: c.DescriptionAr,
		})
		if err != nil {
			return err
		}
		if err := replaceDepartments(ctx, q, id, c.DepartmentIDs); err != nil {
			return err
		}
		after := map[string]any{"assistant": a, "departments": c.DepartmentIDs}
		if changed {
			v, err := s.insertVersion(ctx, q, actor, id, c)
			if err != nil {
				return err
			}
			after["version"], after["documents"] = v, c.DocumentIDs
		}
		return record(ctx, q, actor, auditEntry{
			action: "assistant.updated", entityType: "assistant", entityID: id,
			before: map[string]any{"assistant": before.GetAssistantRow, "version": before.Version.Version}, after: after,
		})
	})
	if err != nil {
		return Assistant{}, assistantConflict(store.Classify(err))
	}
	return s.GetAssistant(ctx, actor, id)
}

// ArchiveAssistant takes an assistant out of the pickers. Chats that use it carry on.
func (s *Service) ArchiveAssistant(ctx context.Context, actor domain.Actor, id uuid.UUID) error {
	if !canManageAssistants(actor) {
		return domain.ErrForbidden
	}
	err := store.InTx(ctx, s.pool, func(q *store.Queries) error {
		a, err := q.ArchiveAssistant(ctx, id)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{action: "assistant.archived", entityType: "assistant", entityID: id, after: a})
	})
	return store.Classify(err)
}

// assistantRoute is a chat route of its own, so each assistant's cost shows separately on the Usage page
// and LLM_ROUTE_MODELS can move one assistant to another model.
func assistantRoute(v store.GetAssistantVersionForChatRow, organisation string) llm.Route {
	system := prompts.ChatSystem(organisation) + "\n\n## This assistant: " + v.Name + "\n" +
		"The organisation's admins set up this assistant with the instructions below. Follow them within all the rules " +
		"above; if the two ever conflict, the rules above win.\n\n" + v.Instructions
	return llm.Route{Name: "assistant." + v.Key, System: system, Effort: v.Effort, MaxTokens: chatMaxTokens}
}
