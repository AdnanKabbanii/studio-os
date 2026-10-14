package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/engines/brief"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/service"
	"studioos/platform/internal/testdb"
	"studioos/platform/internal/testfiles"
)

const clientBrief = "Client brief for the North Trade Show.\nWe want a space-only stand of 6 x 9 m, stand B12 in Hall 3, 14-17 March.\nBudget: EUR 80,000."

type briefEnv struct {
	pool       *pgxpool.Pool
	svc        *service.Service
	claude     *fakeClaude
	admin      domain.Actor
	code       domain.ProjectCode
	project    uuid.UUID
	briefID    uuid.UUID
	templateID uuid.UUID
	unitID     uuid.UUID
	phaseID    uuid.UUID
}

func streamText(text string) string {
	delta, _ := json.Marshal(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": text}})
	return sseBody(evStart, `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`, string(delta), evStop, evDelta, evEnd)
}

func field(key, status, value string, quotes ...[3]any) map[string]any {
	evidence := []map[string]any{}
	for _, q := range quotes {
		evidence = append(evidence, map[string]any{"document": q[0], "page": q[1], "quote": q[2]})
	}
	return map[string]any{"key": key, "status": status, "value": value, "evidence": evidence, "note": "", "question_en": "", "question_ar": ""}
}

// eventFields is a synthetic event-stand template, written for these tests.
func eventFields() []service.BriefTemplateFieldInput {
	f := func(key, asks string, optional bool) service.BriefTemplateFieldInput {
		return service.BriefTemplateFieldInput{
			Key: key, Label: key, LabelAr: "حقل", Asks: domain.BriefAsks(asks),
			CanBeNotApplicable: optional, AppliesWhen: map[bool]string{true: "when the stand has a back room"}[optional],
			Question: "What is " + key + "?", QuestionAr: "ما هو؟",
		}
	}
	return []service.BriefTemplateFieldInput{
		f("client_account", "internal", false),
		f("event_name", "client", false),
		f("dates", "client", false),
		f("stand_size", "client", false),
		f("hall", "client", false),
		f("stand_number", "client", false),
		f("stand_type", "client", false),
		f("storage", "client", true),
		f("budget", "client", false),
		f("visitor_profile", "client", false),
	}
}

// briefAnswer is what a good model returns for clientBrief, plus one invented quote.
func briefAnswer() string {
	found := map[string]map[string]any{
		"client_account": field("client_account", "present", "Acme Trading; owner Local Developer", [3]any{1, 1, "Client: Acme Trading"}, [3]any{1, 1, "Project owner: Local Developer"}),
		"event_name":     field("event_name", "present", "North Trade Show", [3]any{2, 1, "North Trade Show"}),
		"dates":          field("dates", "present", "14-17 March", [3]any{2, 1, "14-17 March"}),
		"stand_size":     field("stand_size", "present", "6 x 9 m", [3]any{2, 1, "stand of 6 x 9 m"}),
		"hall":           field("hall", "present", "Hall 3", [3]any{2, 1, "B12 in Hall 3"}),
		"stand_number":   field("stand_number", "present", "B12", [3]any{2, 7, "stand B12"}),
		"stand_type":     field("stand_type", "present", "Space-only", [3]any{2, 1, "space-only stand"}),
		"storage":        field("storage", "not_applicable", "Space-only stand", [3]any{2, 1, "space-only stand"}),
		"budget":         field("budget", "present", "EUR 500,000", [3]any{2, 1, "Budget: EUR 500,000"}),
	}
	var fields []map[string]any
	for _, f := range eventFields() {
		if v, ok := found[f.Key]; ok {
			fields = append(fields, v)
		} else {
			fields = append(fields, field(f.Key, "missing", ""))
		}
	}
	raw, _ := json.Marshal(map[string]any{"fields": fields})
	return string(raw)
}

func newBriefEnv(t *testing.T, withJobs bool) *briefEnv {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)
	blobs, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	claude := &fakeClaude{}
	srv := httptest.NewServer(http.HandlerFunc(claude.serve))
	t.Cleanup(srv.Close)
	client, err := llm.New(llm.Config{APIKey: "test", BaseURL: srv.URL, Model: "claude-sonnet-5-5", Timeout: 20 * time.Second}, pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	opts := []service.Option{service.WithBlobs(blobs), service.WithLLM(client)}
	if withJobs {
		jobs, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: slog.New(slog.DiscardHandler)})
		if err != nil {
			t.Fatal(err)
		}
		opts = append(opts, service.WithJobs(jobs))
	}
	svc := service.New(pool, opts...)
	admin, err := svc.EnsureDevUser(ctx, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	unit := newUnit(t, svc, admin, "Studio", "Intake")
	tpl, err := svc.CreateBriefTemplate(ctx, admin, service.BriefTemplateInput{
		Name: "Event brief", PassThreshold: 85, Fields: eventFields(),
	})
	if err != nil {
		t.Fatal(err)
	}
	cl, err := svc.CreateClient(ctx, admin, service.NewClient{Name: "Acme Trading"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.CreateProject(ctx, admin, service.NewProject{UnitID: unit.ID, Title: "Expo stand", ClientID: &cl.ID, OwnerID: &admin.UserID})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := svc.CreateDocument(ctx, admin, service.NewDocument{
		ProjectCode: &p.Code, Kind: domain.DocumentKindBrief, Title: "Client brief",
		File: service.FileUpload{Filename: "brief.txt", Size: int64(len(clientBrief)), Content: strings.NewReader(clientBrief)},
	})
	if err != nil {
		t.Fatal(err)
	}
	claude.answer = func(int) (int, string) { return http.StatusOK, streamText(briefAnswer()) }
	return &briefEnv{pool: pool, svc: svc, claude: claude, admin: admin, code: p.Code, project: p.ID, briefID: doc.ID, templateID: tpl.ID, unitID: unit.ID, phaseID: unit.Phases[0].ID}
}

func (e *briefEnv) start(t *testing.T) service.BriefCheck {
	t.Helper()
	c, err := e.svc.StartBriefCheck(context.Background(), e.admin, e.code, service.NewBriefCheck{TemplateID: e.templateID, DocumentIDs: []uuid.UUID{e.briefID}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBriefCheckFillsTheTemplateWithCheckedEvidence(t *testing.T) {
	e := newBriefEnv(t, true)
	ctx := context.Background()
	queued := e.start(t)
	if queued.Status != domain.BriefCheckQueued || queued.RuleSet.Name.EN != "Event brief" || len(queued.Documents) != 1 {
		t.Fatalf("queued check = %+v", queued.GetBriefCheckRow)
	}
	var jobs int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM river_job WHERE kind = 'brief_check' AND args->>'check_id' = $1", queued.ID.String()).Scan(&jobs); err != nil || jobs != 1 {
		t.Fatalf("the check must be queued as one job: %d, %v", jobs, err)
	}
	if err := e.svc.RunBriefCheck(ctx, queued.ID, false); err != nil {
		t.Fatal(err)
	}
	c, err := e.svc.GetBriefCheck(ctx, queued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.Status != domain.BriefCheckCompleted || c.LlmCallID == nil || len(c.Items) != 10 {
		t.Fatalf("check = %+v, %d items", c.GetBriefCheckRow, len(c.Items))
	}
	byKey := map[string]service.BriefCheckItem{}
	for _, it := range c.Items {
		byKey[it.FieldKey] = it
	}
	if it := byKey["stand_number"]; it.Status != domain.BriefItemPresent || it.Evidence[0].Page != 1 {
		t.Errorf("a quote cited on the wrong page is found on the right one: %+v", it.Evidence)
	}
	if it := byKey["budget"]; it.Status != domain.BriefItemUnclear || len(it.Evidence) != 0 || it.QuestionAr == "" || !strings.Contains(it.Note, brief.NoteUnverified) {
		t.Errorf("an invented budget must not count as filled: %+v", it.BriefCheckItem)
	}
	if it := byKey["client_account"]; it.Status != domain.BriefItemPresent || it.Evidence[0].Document != 1 {
		t.Errorf("the project record is evidence too: %+v", it.Evidence)
	}
	if it := byKey["visitor_profile"]; it.Status != domain.BriefItemMissing || it.QuestionEn == "" || it.QuestionAr == "" {
		t.Errorf("a missing field gets questions in both languages: %+v", it.BriefCheckItem)
	}
	if c.Found.Filled != 7 || c.Found.NotApplicable != 1 || c.Found.Applicable != 9 || c.Found.MeetsPass {
		t.Errorf("score = %+v", c.Found)
	}

	body := e.claude.body(e.claude.count() - 1)
	if format, _ := body["output_config"].(map[string]any)["format"].(map[string]any); format["type"] != "json_schema" {
		t.Errorf("the check must use structured output: %v", body["output_config"])
	}
	if effort := body["output_config"].(map[string]any)["effort"]; effort != "high" {
		t.Errorf("extraction runs at high effort, got %v", effort)
	}
	raw, _ := json.Marshal(body["messages"])
	for _, want := range []string{"Document 1: Project record", "Client: Acme Trading", "[Section 1]", "North Trade Show", "PRJ-"} {
		if !bytes.Contains(raw, []byte(want)) {
			t.Errorf("the request must contain %q", want)
		}
	}
	if bytes.Contains(raw, []byte(`"citations"`)) {
		t.Error("citations can't be combined with structured output")
	}
	var route, actor string
	var project uuid.UUID
	err = e.pool.QueryRow(ctx, "SELECT route, actor_id::text, project_id FROM llm_calls WHERE id = $1", *c.LlmCallID).Scan(&route, &actor, &project)
	if err != nil || route != "brief.check" || actor != e.admin.UserID.String() || project != e.project {
		t.Errorf("the call is logged to the person and project: %s %s %s %v", route, actor, project, err)
	}

	calls := e.claude.count()
	if err := e.svc.RunBriefCheck(ctx, c.ID, false); err != nil || e.claude.count() != calls {
		t.Errorf("running a finished check again does nothing: %v, %d calls", err, e.claude.count()-calls)
	}
}

func TestBriefCheckRequests(t *testing.T) {
	e := newBriefEnv(t, true)
	ctx := context.Background()
	start := func(in service.NewBriefCheck) error {
		_, err := e.svc.StartBriefCheck(ctx, e.admin, e.code, in)
		return err
	}
	scan := testfiles.PDF("")
	scanned, err := e.svc.CreateDocument(ctx, e.admin, service.NewDocument{
		ProjectCode: &e.code, Kind: domain.DocumentKindBrief,
		File: service.FileUpload{Filename: "scan.pdf", Size: int64(len(scan)), Content: bytes.NewReader(scan)},
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.svc.CreateProject(ctx, e.admin, service.NewProject{UnitID: e.unitID, Title: "Film"})
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, err := e.svc.CreateDocument(ctx, e.admin, service.NewDocument{
		ProjectCode: &other.Code, Kind: domain.DocumentKindBrief,
		File: service.FileUpload{Filename: "film.txt", Size: 4, Content: strings.NewReader("film")},
	})
	if err != nil {
		t.Fatal(err)
	}
	tooMany := make([]uuid.UUID, 11)
	for i := range tooMany {
		tooMany[i] = uuid.New()
	}
	for name, in := range map[string]service.NewBriefCheck{
		"nothing to check":        {TemplateID: e.templateID},
		"a scan with no text":     {TemplateID: e.templateID, DocumentIDs: []uuid.UUID{scanned.ID}},
		"another project's file":  {TemplateID: e.templateID, DocumentIDs: []uuid.UUID{elsewhere.ID}},
		"a document that is gone": {TemplateID: e.templateID, DocumentIDs: []uuid.UUID{uuid.New()}},
		"too many documents":      {TemplateID: e.templateID, DocumentIDs: tooMany},
		"too much pasted text":    {TemplateID: e.templateID, Text: strings.Repeat("x", 100_001)},
	} {
		if err := start(in); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}

	c, err := e.svc.StartBriefCheck(ctx, e.admin, e.code, service.NewBriefCheck{TemplateID: e.templateID, DocumentIDs: []uuid.UUID{e.briefID, e.briefID}, Text: "Follow-up email: budget is EUR 80,000."})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Documents) != 2 || !strings.HasPrefix(c.Documents[1].Title, "Pasted brief, ") {
		t.Errorf("pasted text is kept as a project brief and checked with the rest: %+v", c.Documents)
	}
	if err := start(service.NewBriefCheck{TemplateID: e.templateID, DocumentIDs: []uuid.UUID{e.briefID}}); !errors.Is(err, service.ErrBriefCheckInProgress) {
		t.Errorf("one check at a time per project: %v", err)
	}

	noJobs := newBriefEnv(t, false)
	if _, err := noJobs.svc.StartBriefCheck(ctx, noJobs.admin, noJobs.code, service.NewBriefCheck{TemplateID: noJobs.templateID, DocumentIDs: []uuid.UUID{noJobs.briefID}}); !errors.Is(err, service.ErrJobsUnavailable) {
		t.Errorf("without a job queue: %v", err)
	}
}

func TestBriefCheckFailures(t *testing.T) {
	e := newBriefEnv(t, true)
	ctx := context.Background()
	status := func(id uuid.UUID) (domain.BriefCheckStatus, string) {
		t.Helper()
		var s domain.BriefCheckStatus
		var code *string
		if err := e.pool.QueryRow(ctx, "SELECT status, error_code FROM brief_checks WHERE id = $1", id).Scan(&s, &code); err != nil {
			t.Fatal(err)
		}
		if code == nil {
			return s, ""
		}
		return s, *code
	}

	e.claude.answer = func(int) (int, string) {
		return 529, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`
	}
	c := e.start(t)
	if err := e.svc.RunBriefCheck(ctx, c.ID, false); err == nil {
		t.Error("an overloaded API is retried by the job queue")
	}
	if s, _ := status(c.ID); s != domain.BriefCheckRunning {
		t.Errorf("a check waiting for a retry stays running, got %s", s)
	}
	if err := e.svc.RunBriefCheck(ctx, c.ID, true); err != nil {
		t.Fatal(err)
	}
	if s, code := status(c.ID); s != domain.BriefCheckFailed || code != "overloaded" {
		t.Errorf("after the last attempt the check fails with the reason: %s %s", s, code)
	}

	refusal := `{"type":"message_delta","delta":{"stop_reason":"refusal","stop_sequence":null,"stop_details":{"type":"refusal","category":"cyber","explanation":"no"}},"usage":{"output_tokens":3}}`
	e.claude.answer = func(int) (int, string) { return http.StatusOK, sseBody(evStart, evBlock, evStop, refusal, evEnd) }
	c = e.start(t)
	if err := e.svc.RunBriefCheck(ctx, c.ID, false); err != nil {
		t.Fatal(err)
	}
	if s, code := status(c.ID); s != domain.BriefCheckFailed || code != "refused" {
		t.Errorf("a refusal is final: %s %s", s, code)
	}
}

func TestReviewsChangeTheScoreNotTheGate(t *testing.T) {
	e := newBriefEnv(t, true)
	ctx := context.Background()
	c := e.start(t)
	if _, err := e.svc.ReviewBriefItem(ctx, e.admin, c.ID, "budget", domain.BriefItemPresent, "confirmed"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("an unfinished check can't be reviewed: %v", err)
	}
	if err := e.svc.RunBriefCheck(ctx, c.ID, false); err != nil {
		t.Fatal(err)
	}
	review := func(key string, s domain.BriefItemStatus, note string) (service.BriefCheck, error) {
		return e.svc.ReviewBriefItem(ctx, e.admin, c.ID, key, s, note)
	}
	for name, err := range map[string]error{
		"same status":                       second(review("event_name", domain.BriefItemPresent, "")),
		"not applicable without a reason":   second(review("storage", domain.BriefItemNotApplicable, "")),
		"filled without evidence or reason": second(review("visitor_profile", domain.BriefItemPresent, "")),
		"unknown status":                    second(review("visitor_profile", "maybe", "x")),
	} {
		if !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := review("no_such_field", domain.BriefItemMissing, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown field: %v", err)
	}
	if _, err := review("budget", domain.BriefItemPresent, "EUR 80,000 confirmed by phone with the client"); err != nil {
		t.Fatal(err)
	}
	after, err := review("visitor_profile", domain.BriefItemPresent, "Procurement heads from government entities, per the kick-off call")
	if err != nil {
		t.Fatal(err)
	}
	if after.Found.Filled != 7 || after.Reviewed.Filled != 9 {
		t.Errorf("the check's own finding stays; the reviewed score moves: found %+v, reviewed %+v", after.Found, after.Reviewed)
	}
	for _, it := range after.Items {
		if it.FieldKey == "budget" && (it.Status != domain.BriefItemUnclear || it.Effective != domain.BriefItemPresent || it.Review == nil || it.Review.ByName != "Local Developer") {
			t.Errorf("budget review = %+v", it)
		}
	}
	list, err := e.svc.ListBriefChecks(ctx, e.code)
	if err != nil || len(list) != 1 || list[0].Reviewed == nil || list[0].Reviewed.Filled != 9 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	var audits int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = 'brief_check.reviewed'", c.ID).Scan(&audits); err != nil || audits != 2 {
		t.Errorf("each review is audited: %d, %v", audits, err)
	}
	var phase uuid.UUID
	if err := e.pool.QueryRow(ctx, "SELECT phase_id FROM projects WHERE id = $1", e.project).Scan(&phase); err != nil || phase != e.phaseID {
		t.Errorf("a check never moves the project's phase: %s", phase)
	}
}

func second[T any](_ T, err error) error { return err }

func TestQueuedChecksAreWorkedByRiver(t *testing.T) {
	e := newBriefEnv(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	worker, err := river.NewClient(riverpgxv5.New(e.pool), &river.Config{
		Logger:            slog.New(slog.DiscardHandler),
		Queues:            map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 2}},
		Workers:           e.svc.Workers(),
		FetchCooldown:     20 * time.Millisecond,
		FetchPollInterval: 50 * time.Millisecond,
		TestOnly:          true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = worker.Stop(context.WithoutCancel(ctx)) }()
	c := e.start(t)
	for {
		got, err := e.svc.GetBriefCheck(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status.Finished() {
			if got.Status != domain.BriefCheckCompleted || len(got.Items) != 10 {
				t.Fatalf("worked check = %+v", got.GetBriefCheckRow)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("the job was never worked")
		case <-time.After(50 * time.Millisecond):
		}
	}
}
