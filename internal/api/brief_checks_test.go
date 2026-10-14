package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"studioos/platform/internal/api"
	"studioos/platform/internal/auth"
	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/service"
	"studioos/platform/internal/testdb"
)

// allMissing is a valid answer for the two-field template this test creates.
func allMissing(t *testing.T) string {
	t.Helper()
	var fields []map[string]any
	for _, key := range []string{"client_account", "venue"} {
		fields = append(fields, map[string]any{"key": key, "status": "missing", "value": "", "evidence": []any{}, "note": "", "question_en": "", "question_ar": ""})
	}
	text, _ := json.Marshal(map[string]any{"fields": fields})
	delta, _ := json.Marshal(map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": string(text)}})
	events := []string{
		`{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":900,"output_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		string(delta),
		`{"type":"content_block_stop","index":0}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":800}}`,
		`{"type":"message_stop"}`,
	}
	var body string
	for _, e := range events {
		var probe struct{ Type string }
		_ = json.Unmarshal([]byte(e), &probe)
		body += "event: " + probe.Type + "\ndata: " + e + "\n\n"
	}
	return body
}

func TestBriefCheckAPI(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	answer := allMissing(t)
	claude := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(claude.Close)
	logger := slog.New(slog.DiscardHandler)
	client, err := llm.New(llm.Config{APIKey: "test", BaseURL: claude.URL, Model: "claude-sonnet-5-5", Timeout: 20 * time.Second}, pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	blobs, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	queue, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(pool, service.WithBlobs(blobs), service.WithLLM(client), service.WithJobs(queue))
	actor, err := svc.EnsureDevUser(ctx, "api@example.test")
	if err != nil {
		t.Fatal(err)
	}
	unit, err := svc.CreateUnit(ctx, actor, service.UnitInput{Name: "Studio", Phases: []service.PhaseInput{{Name: "Intake"}}})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := svc.CreateBriefTemplate(ctx, actor, service.BriefTemplateInput{
		Name: "Event brief", PassThreshold: 85,
		Fields: []service.BriefTemplateFieldInput{
			{Key: "client_account", Label: "Client", LabelAr: "العميل", Asks: domain.BriefAsksInternal, Question: "Who is the client?", QuestionAr: "من العميل؟"},
			{Key: "venue", Label: "Venue", LabelAr: "المكان", Asks: domain.BriefAsksClient, Question: "Where is it?", QuestionAr: "أين؟"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.CreateProject(ctx, actor, service.NewProject{UnitID: unit.ID, Title: "Expo stand"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.NewHandler(api.Deps{Service: svc, Auth: &auth.Dev{Actor: actor}, DB: pool, Logger: logger}))
	t.Cleanup(srv.Close)
	base := srv.URL + "/api/projects/" + string(p.Code) + "/brief-checks"

	if status, body := call(t, http.MethodPost, base, map[string]any{"template_id": tpl.ID.String()}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_document_ids" {
		t.Errorf("nothing to check: %d %v", status, body)
	}
	status, body := call(t, http.MethodPost, base, map[string]any{"template_id": tpl.ID.String(), "text": "We need a stand at a trade show."})
	template, _ := body["template"].(map[string]any)
	name, _ := template["name"].(map[string]any)
	if status != http.StatusAccepted || body["status"] != "queued" || name["en"] != "Event brief" {
		t.Fatalf("start = %d %v", status, body)
	}
	id := body["id"].(string)
	if status, body := call(t, http.MethodPost, base, map[string]any{"template_id": tpl.ID.String(), "text": "again"}); status != http.StatusConflict || body["code"] != "check_in_progress" {
		t.Errorf("second check while one runs: %d %v", status, body)
	}
	if err := svc.RunBriefCheck(ctx, uuid.MustParse(id), false); err != nil {
		t.Fatal(err)
	}

	status, body = call(t, http.MethodGet, srv.URL+"/api/brief-checks/"+id, nil)
	items, _ := body["items"].([]any)
	if status != http.StatusOK || body["status"] != "completed" || len(items) != 2 || body["reviewed"] == nil {
		t.Fatalf("get = %d %v", status, body["status"])
	}
	first := items[0].(map[string]any)
	if first["key"] != "client_account" || first["asks"] != "internal" || first["question_ar"] == "" {
		t.Errorf("first item = %v", first)
	}

	review := srv.URL + "/api/brief-checks/" + id + "/fields/venue/review"
	if status, body := call(t, http.MethodPost, review, map[string]any{"status": "present"}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_note" {
		t.Errorf("filled without evidence or a note: %d %v", status, body)
	}
	status, body = call(t, http.MethodPost, review, map[string]any{"status": "not_applicable", "note": "Static stand, no screens"})
	if status != http.StatusOK {
		t.Fatalf("review = %d %v", status, body)
	}
	for _, it := range body["items"].([]any) {
		item := it.(map[string]any)
		if item["key"] == "venue" && (item["status"] != "not_applicable" || item["found"] != "missing" || item["review"].(map[string]any)["by_name"] == "") {
			t.Errorf("reviewed item = %v", item)
		}
	}
	if reviewed := body["reviewed"].(map[string]any); reviewed["applicable"] != float64(1) {
		t.Errorf("a field that doesn't apply leaves the count: %v", reviewed)
	}
	if status, _ := call(t, http.MethodPost, srv.URL+"/api/brief-checks/"+id+"/fields/Bad-Key/review", map[string]any{"status": "missing"}); status != http.StatusUnprocessableEntity {
		t.Errorf("malformed field key: %d", status)
	}
	if status, _ := call(t, http.MethodGet, srv.URL+"/api/brief-checks/"+uuid.NewString(), nil); status != http.StatusNotFound {
		t.Errorf("unknown check: %d", status)
	}
	status, body = call(t, http.MethodGet, base, nil)
	list, _ := body["items"].([]any)
	if status != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["reviewed"] == nil {
		t.Errorf("list = %d %v", status, body)
	}
}
