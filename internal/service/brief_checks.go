package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/engines/brief"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/store"
	"studioos/platform/prompts"
)

const (
	maxBriefDocuments   = 10
	maxBriefRunes       = 400_000
	maxPastedBriefRunes = 100_000
	briefCheckAttempts  = 3
	briefCheckTimeout   = 10 * time.Minute
	activeCheckKey      = "brief_checks_project_id_active_key"
)

var (
	ErrJobsUnavailable      = errors.New("background jobs aren't configured")
	ErrBriefCheckInProgress = errors.New("a brief check is already running for this project")
)

// The rules ride in the system prompt, so the prompt hash on each llm_calls row pins the template version.
func briefRoute(rs brief.RuleSet) llm.Route {
	return llm.Route{
		Name:      "brief.check",
		System:    prompts.BriefExtract + "\n" + rs.Instructions(),
		Effort:    domain.EffortHigh,
		MaxTokens: 32_000,
		Schema:    rs.Schema(),
	}
}

type NewBriefCheck struct {
	TemplateID  uuid.UUID
	DocumentIDs []uuid.UUID
	Text        string
}

type BriefReview struct {
	Status domain.BriefItemStatus
	Note   string
	At     time.Time
	ByName string
}

type BriefCheckItem struct {
	store.BriefCheckItem
	Field    brief.Field
	Evidence []brief.Evidence
	// Effective is the status after people's reviews; Status is what the check found.
	Effective domain.BriefItemStatus
	Review    *BriefReview
}

type BriefCheck struct {
	store.GetBriefCheckRow
	RuleSet   brief.RuleSet
	Documents []store.ListBriefCheckDocumentsRow
	Items     []BriefCheckItem
	Found     brief.Score
	Reviewed  brief.Score
}

type BriefCheckSummary struct {
	store.ListBriefChecksRow
	Reviewed *brief.Score
}

// StartBriefCheck queues a check of a project's brief: chosen project documents, text pasted in (saved as
// a project document first, so it's kept like any other brief), or both.
func (s *Service) StartBriefCheck(ctx context.Context, actor domain.Actor, code domain.ProjectCode, in NewBriefCheck) (BriefCheck, error) {
	if s.jobs == nil {
		return BriefCheck{}, ErrJobsUnavailable
	}
	if s.llm == nil {
		return BriefCheck{}, ErrLLMUnavailable
	}
	if err := s.checkSpending(ctx, actor); err != nil {
		return BriefCheck{}, err
	}
	project, err := s.GetProject(ctx, code)
	if err != nil {
		return BriefCheck{}, err
	}
	template, err := store.New(s.pool).GetBriefTemplate(ctx, in.TemplateID)
	if err != nil || template.ArchivedAt != nil {
		if err == nil || errors.Is(err, pgx.ErrNoRows) {
			return BriefCheck{}, &domain.FieldError{Field: "template_id", Reason: "unknown or archived template"}
		}
		return BriefCheck{}, store.Classify(err)
	}
	templateVersion, err := store.New(s.pool).GetLatestBriefTemplateVersion(ctx, template.ID)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	ids := dedupe(in.DocumentIDs)
	text := strings.TrimSpace(in.Text)
	switch {
	case len(ids) == 0 && text == "":
		return BriefCheck{}, &domain.FieldError{Field: "document_ids", Reason: "choose at least one document or paste the brief"}
	case len(ids)+min(len(text), 1) > maxBriefDocuments:
		return BriefCheck{}, &domain.FieldError{Field: "document_ids", Reason: fmt.Sprintf("check at most %d documents at a time", maxBriefDocuments)}
	case utf8.RuneCountInString(text) > maxPastedBriefRunes:
		return BriefCheck{}, &domain.FieldError{Field: "text", Reason: fmt.Sprintf("paste at most %d characters; upload longer briefs as a file", maxPastedBriefRunes)}
	}
	q := store.New(s.pool)
	versions, err := q.LatestVersionsForDocuments(ctx, store.LatestVersionsForDocumentsParams{DocumentIds: ids, ProjectID: &project.ID})
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	if len(versions) != len(ids) {
		return BriefCheck{}, &domain.FieldError{Field: "document_ids", Reason: "a chosen document isn't in this project"}
	}
	for _, v := range versions {
		if v.TextStatus != domain.TextExtracted {
			return BriefCheck{}, &domain.FieldError{Field: "document_ids", Reason: fmt.Sprintf("%q has no text the check can read (a scan or a drawing?): upload a text version or paste the text", v.Title)}
		}
	}
	if text != "" {
		pasted, err := s.savePastedBrief(ctx, actor, code, text)
		if err != nil {
			return BriefCheck{}, err
		}
		ids = append(ids, pasted.ID)
		versions = append(versions, store.LatestVersionsForDocumentsRow{DocumentID: pasted.ID, VersionID: pasted.Versions[0].ID})
	}
	byDoc := map[uuid.UUID]uuid.UUID{}
	versionIDs := make([]uuid.UUID, 0, len(versions))
	for _, v := range versions {
		byDoc[v.DocumentID] = v.VersionID
		versionIDs = append(versionIDs, v.VersionID)
	}
	size, err := q.VersionTextLength(ctx, versionIDs)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	if size > maxBriefRunes {
		return BriefCheck{}, &domain.FieldError{Field: "document_ids", Reason: fmt.Sprintf("the documents hold %d characters; the check reads at most %d at a time", size, maxBriefRunes)}
	}

	var check store.BriefCheck
	err = store.WithTx(ctx, s.pool, func(tx pgx.Tx, q *store.Queries) error {
		check, err = q.CreateBriefCheck(ctx, store.CreateBriefCheckParams{
			ProjectID: project.ID, TemplateVersionID: templateVersion.ID, RequestedBy: actor.UserID,
		})
		if err != nil {
			return err
		}
		for i, id := range ids {
			err := q.AddBriefCheckDocument(ctx, store.AddBriefCheckDocumentParams{CheckID: check.ID, DocumentVersionID: byDoc[id], Position: int64(i + 1)})
			if err != nil {
				return err
			}
		}
		if _, err := s.jobs.InsertTx(ctx, tx, briefCheckArgs{CheckID: check.ID}, nil); err != nil {
			return fmt.Errorf("queue brief check: %w", err)
		}
		return record(ctx, q, actor, auditEntry{
			action: "brief_check.requested", entityType: "brief_check", entityID: check.ID, projectID: &project.ID,
			after: map[string]any{"check": check, "document_versions": versionIDs},
		})
	})
	if err != nil {
		err = store.Classify(err)
		if errors.Is(err, domain.ErrConflict) && strings.Contains(err.Error(), activeCheckKey) {
			return BriefCheck{}, ErrBriefCheckInProgress
		}
		return BriefCheck{}, err
	}
	return s.GetBriefCheck(ctx, check.ID)
}

func (s *Service) savePastedBrief(ctx context.Context, actor domain.Actor, code domain.ProjectCode, text string) (Document, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return Document{}, err
	}
	at := s.now().In(settings.Location())
	data := []byte(text)
	return s.CreateDocument(ctx, actor, NewDocument{
		ProjectCode: &code,
		Kind:        domain.DocumentKindBrief,
		Title:       "Pasted brief, " + at.Format("2 Jan 2006 15:04"),
		File: FileUpload{
			Filename: "pasted-brief-" + at.Format("20060102-1504") + ".txt",
			Size:     int64(len(data)),
			Content:  strings.NewReader(text),
		},
	})
}

func dedupe(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) GetBriefCheck(ctx context.Context, id uuid.UUID) (BriefCheck, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return BriefCheck{}, err
	}
	defer release()
	row, err := q.GetBriefCheck(ctx, id)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	templateVersion, err := q.GetBriefTemplateVersion(ctx, row.TemplateVersionID)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	templateFields, err := q.ListBriefTemplateFields(ctx, row.TemplateVersionID)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	rs := ruleSet(row.TemplateName, row.TemplateNameAr, templateVersion, templateFields)
	docs, err := q.ListBriefCheckDocuments(ctx, id)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	items, err := q.ListBriefCheckItems(ctx, id)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	reviews, err := q.ListLatestBriefCheckReviews(ctx, id)
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	latest := map[uuid.UUID]store.ListLatestBriefCheckReviewsRow{}
	for _, r := range reviews {
		latest[r.ItemID] = r
	}
	out := BriefCheck{GetBriefCheckRow: row, RuleSet: rs, Documents: docs}
	found, reviewed := map[string]domain.BriefItemStatus{}, map[string]domain.BriefItemStatus{}
	for _, it := range items {
		f, ok := rs.Field(it.FieldKey)
		if !ok {
			continue
		}
		item := BriefCheckItem{BriefCheckItem: it, Field: f, Effective: it.Status}
		if err := json.Unmarshal(it.Evidence, &item.Evidence); err != nil {
			return BriefCheck{}, fmt.Errorf("read evidence of %s: %w", it.FieldKey, err)
		}
		if r, ok := latest[it.ID]; ok {
			item.Effective = r.Status
			item.Review = &BriefReview{Status: r.Status, Note: r.Note, At: r.CreatedAt, ByName: r.ReviewedByName}
		}
		found[it.FieldKey], reviewed[it.FieldKey] = it.Status, item.Effective
		out.Items = append(out.Items, item)
	}
	if row.Status == domain.BriefCheckCompleted {
		out.Found, out.Reviewed = brief.ScoreOf(rs.Threshold, found), brief.ScoreOf(rs.Threshold, reviewed)
	}
	return out, nil
}

// ListBriefChecks lists a project's checks, newest first, each scored after people's reviews.
func (s *Service) ListBriefChecks(ctx context.Context, code domain.ProjectCode) ([]BriefCheckSummary, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	project, err := q.GetProjectByCode(ctx, code)
	if err != nil {
		return nil, store.Classify(err)
	}
	rows, err := q.ListBriefChecks(ctx, project.ID)
	if err != nil {
		return nil, store.Classify(err)
	}
	var done []uuid.UUID
	for _, r := range rows {
		if r.Status == domain.BriefCheckCompleted {
			done = append(done, r.ID)
		}
	}
	statuses, err := q.ListBriefCheckStatuses(ctx, done)
	if err != nil {
		return nil, store.Classify(err)
	}
	byCheck := map[uuid.UUID]map[string]domain.BriefItemStatus{}
	for _, st := range statuses {
		if byCheck[st.CheckID] == nil {
			byCheck[st.CheckID] = map[string]domain.BriefItemStatus{}
		}
		byCheck[st.CheckID][st.FieldKey] = domain.BriefItemStatus(st.Status)
	}
	out := make([]BriefCheckSummary, len(rows))
	for i, r := range rows {
		out[i] = BriefCheckSummary{ListBriefChecksRow: r}
		if r.Status != domain.BriefCheckCompleted {
			continue
		}
		score := brief.ScoreOf(brief.Threshold{Percent: r.PassThreshold, Inclusive: r.ThresholdInclusive}, byCheck[r.ID])
		out[i].Reviewed = &score
	}
	return out, nil
}

// ReviewBriefItem records a person's correction of one field. It changes the score, never the gate:
// whether the brief is good enough to proceed stays a person's decision.
func (s *Service) ReviewBriefItem(ctx context.Context, actor domain.Actor, checkID uuid.UUID, key string, status domain.BriefItemStatus, note string) (BriefCheck, error) {
	check, err := s.GetBriefCheck(ctx, checkID)
	if err != nil {
		return BriefCheck{}, err
	}
	if check.Status != domain.BriefCheckCompleted {
		return BriefCheck{}, &domain.FieldError{Field: "status", Reason: "the check hasn't finished"}
	}
	i := slices.IndexFunc(check.Items, func(it BriefCheckItem) bool { return it.FieldKey == key })
	if i < 0 {
		return BriefCheck{}, fmt.Errorf("%w: field %s", domain.ErrNotFound, key)
	}
	item := check.Items[i]
	note = strings.TrimSpace(note)
	switch {
	case !slices.Contains(domain.AllBriefItemStatuses(), status):
		return BriefCheck{}, &domain.FieldError{Field: "status", Reason: "unknown status"}
	case status == item.Effective:
		return BriefCheck{}, &domain.FieldError{Field: "status", Reason: "the field already has this status"}
	case utf8.RuneCountInString(note) > 1000:
		return BriefCheck{}, &domain.FieldError{Field: "note", Reason: "must be at most 1000 characters"}
	case note == "" && status == domain.BriefItemNotApplicable:
		return BriefCheck{}, &domain.FieldError{Field: "note", Reason: "say why this field doesn't apply"}
	case note == "" && status == domain.BriefItemPresent && len(item.Evidence) == 0:
		return BriefCheck{}, &domain.FieldError{Field: "note", Reason: "say where the answer comes from, since the documents don't show it"}
	}
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		r, err := q.InsertBriefCheckReview(ctx, store.InsertBriefCheckReviewParams{ItemID: item.ID, Status: status, Note: note, ReviewedBy: actor.UserID})
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "brief_check.reviewed", entityType: "brief_check", entityID: checkID, projectID: &check.ProjectID,
			before: map[string]any{"field": key, "status": item.Effective},
			after:  map[string]any{"field": key, "status": status, "note": note, "review_id": r.ID},
		})
	})
	if err != nil {
		return BriefCheck{}, store.Classify(err)
	}
	return s.GetBriefCheck(ctx, checkID)
}

type briefCheckArgs struct {
	CheckID uuid.UUID `json:"check_id"`
}

func (briefCheckArgs) Kind() string { return "brief_check" }

func (briefCheckArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: briefCheckAttempts}
}

type briefCheckWorker struct {
	river.WorkerDefaults[briefCheckArgs]
	svc *Service
}

func (w *briefCheckWorker) Timeout(*river.Job[briefCheckArgs]) time.Duration {
	return briefCheckTimeout
}

func (w *briefCheckWorker) Work(ctx context.Context, job *river.Job[briefCheckArgs]) error {
	return w.svc.RunBriefCheck(ctx, job.Args.CheckID, job.Attempt >= job.MaxAttempts)
}

// Workers are the service's background jobs, for the River client that works them.
func (s *Service) Workers() *river.Workers {
	w := river.NewWorkers()
	river.AddWorker(w, &briefCheckWorker{svc: s})
	return w
}

// RunBriefCheck does the work of a queued check. It is safe to run again: a finished check is left alone.
// A transient failure is retried by River until the last attempt; anything else marks the check failed.
func (s *Service) RunBriefCheck(ctx context.Context, id uuid.UUID, lastAttempt bool) error {
	q := store.New(s.pool)
	if _, err := q.StartBriefCheck(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return fmt.Errorf("start brief check: %w", err)
	}
	check, err := q.GetBriefCheck(ctx, id)
	if err != nil {
		return fmt.Errorf("load brief check: %w", err)
	}
	who, err := q.GetUserProfile(ctx, check.RequestedBy)
	if err != nil {
		return fmt.Errorf("load requester: %w", err)
	}
	actor := domain.Actor{UserID: check.RequestedBy, Role: who.Role}
	// The person who asked is charged for the call and named in the audit trail.
	ctx = reqctx.WithActor(ctx, actor)
	templateVersion, err := q.GetBriefTemplateVersion(ctx, check.TemplateVersionID)
	if err != nil {
		return fmt.Errorf("load brief template version: %w", err)
	}
	templateFields, err := q.ListBriefTemplateFields(ctx, check.TemplateVersionID)
	if err != nil {
		return fmt.Errorf("load brief template fields: %w", err)
	}
	rs := ruleSet(check.TemplateName, check.TemplateNameAr, templateVersion, templateFields)
	if s.llm == nil {
		return s.failBriefCheck(ctx, check, actor, "assistant_unavailable", nil)
	}
	docs, request, err := s.briefRequest(ctx, q, check, rs)
	if err != nil {
		return fmt.Errorf("prepare brief check: %w", err)
	}
	res, err := s.llm.Stream(ctx, request, func(string) error { return nil })
	callID := optionalID(res.CallID)
	if err != nil {
		var le *llm.Error
		retry := ctx.Err() != nil || (errors.As(err, &le) && le.Code.Retryable())
		if retry && !lastAttempt {
			return err
		}
		return s.failBriefCheck(ctx, check, actor, briefErrorCode(err), callID)
	}
	items, err := brief.Apply(rs, []byte(res.Text), docs)
	if err != nil {
		return s.failBriefCheck(ctx, check, actor, "invalid_output", callID)
	}
	rows := make([]store.InsertBriefCheckItemsParams, len(items))
	statuses := map[string]domain.BriefItemStatus{}
	for i, it := range items {
		evidence := it.Evidence
		if evidence == nil {
			evidence = []brief.Evidence{}
		}
		raw, err := json.Marshal(evidence)
		if err != nil {
			return fmt.Errorf("encode evidence: %w", err)
		}
		rows[i] = store.InsertBriefCheckItemsParams{
			CheckID: id, FieldKey: it.Key, Position: it.Position, Status: it.Status, Value: it.Value, Note: it.Note,
			QuestionEn: it.QuestionEN, QuestionAr: it.QuestionAR, Evidence: raw,
		}
		statuses[it.Key] = it.Status
	}
	score := brief.ScoreOf(rs.Threshold, statuses)
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	err = store.InTx(saveCtx, s.pool, func(q *store.Queries) error {
		if _, err := q.InsertBriefCheckItems(saveCtx, rows); err != nil {
			return err
		}
		if err := q.CompleteBriefCheck(saveCtx, store.CompleteBriefCheckParams{ID: id, LlmCallID: callID}); err != nil {
			return err
		}
		return record(saveCtx, q, actor, auditEntry{
			action: "brief_check.completed", entityType: "brief_check", entityID: id, projectID: &check.ProjectID,
			after: map[string]any{"template_version_id": check.TemplateVersionID, "version": rs.Version, "score": score, "llm_call_id": callID},
		})
	})
	if err != nil {
		return fmt.Errorf("save brief check: %w", err)
	}
	return nil
}

func optionalID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func briefErrorCode(err error) string {
	var refusal *llm.RefusalError
	var le *llm.Error
	switch {
	case errors.As(err, &refusal):
		return "refused"
	case errors.Is(err, llm.ErrTruncated):
		return "truncated"
	case errors.Is(err, llm.ErrInvalidOutput):
		return "invalid_output"
	case errors.As(err, &le):
		return string(le.Code)
	}
	return "failed"
}

func (s *Service) failBriefCheck(ctx context.Context, check store.GetBriefCheckRow, actor domain.Actor, code string, callID *uuid.UUID) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	err := store.InTx(ctx, s.pool, func(q *store.Queries) error {
		if err := q.FailBriefCheck(ctx, store.FailBriefCheckParams{ID: check.ID, ErrorCode: &code, LlmCallID: callID}); err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "brief_check.failed", entityType: "brief_check", entityID: check.ID, projectID: &check.ProjectID,
			after: map[string]any{"error_code": code, "llm_call_id": callID},
		})
	})
	if err != nil {
		return fmt.Errorf("record failed brief check: %w", err)
	}
	return nil
}

// briefRequest gives the model the project record as document 1 and the chosen documents after it, with
// page markers, and returns the same documents for checking the quotes that come back.
func (s *Service) briefRequest(ctx context.Context, q *store.Queries, check store.GetBriefCheckRow, rs brief.RuleSet) ([]brief.Document, llm.Request, error) {
	record, err := s.projectRecord(ctx, q, check.ProjectID)
	if err != nil {
		return nil, llm.Request{}, err
	}
	files, err := q.ListBriefCheckDocuments(ctx, check.ID)
	if err != nil {
		return nil, llm.Request{}, err
	}
	pages, err := q.ListBriefCheckPages(ctx, check.ID)
	if err != nil {
		return nil, llm.Request{}, err
	}
	docs := []brief.Document{{Number: 1, Title: "Project record", Pages: []brief.Page{{Number: 1, Text: record}}}}
	llmDocs := []llm.Document{{Title: "Document 1: Project record", Text: record}}
	var list strings.Builder
	list.WriteString("1. Project record (from the platform)\n")
	for _, f := range files {
		d := brief.Document{Number: f.Position + 1, Title: f.Title}
		for _, p := range pages {
			if p.Position == f.Position {
				d.Pages = append(d.Pages, brief.Page{Number: p.PageNumber, Text: p.Text})
			}
		}
		unit := domain.UnitPage
		if f.TextUnit != nil {
			unit = *f.TextUnit
		}
		docs = append(docs, d)
		llmDocs = append(llmDocs, llm.Document{
			Title: fmt.Sprintf("Document %d: %s", d.Number, f.Title),
			Text:  brief.Render(d, unit),
		})
		fmt.Fprintf(&list, "%d. %s (%s, version %d)\n", d.Number, f.Title, f.Filename, f.Version)
	}
	instruction := fmt.Sprintf("Fill in the %s for project %s from these documents:\n%s", rs.Name.EN, check.ProjectCode, list.String())
	return docs, llm.Request{
		Route:     briefRoute(rs),
		Turns:     []llm.Turn{llm.UserTurn(instruction, llmDocs...)},
		ProjectID: &check.ProjectID,
	}, nil
}

func (s *Service) projectRecord(ctx context.Context, q *store.Queries, projectID uuid.UUID) (string, error) {
	p, err := q.GetProjectContext(ctx, projectID)
	if err != nil {
		return "", err
	}
	lines := []string{
		"Project code: " + string(p.Code),
		"Working title: " + p.Title,
		"Unit: " + p.UnitName,
		"Phase: " + p.PhaseName,
		"Client: " + orNotRecorded(p.ClientName),
		"Project owner: " + orNotRecorded(p.OwnerName),
	}
	if p.DueOn != nil {
		lines = append(lines, "Due date: "+p.DueOn.Format("2 January 2006"))
	}
	return strings.Join(lines, "\n"), nil
}

func orNotRecorded(s *string) string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return "not recorded"
	}
	return *s
}
