package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"studioos/platform/internal/api"
	"studioos/platform/internal/auth"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func uploadFile(t *testing.T, url string, fields map[string]string, filename, content string) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestProjectDocumentsOverHTTP(t *testing.T) {
	srv := newServer(t, nil)
	_, unit := call(t, http.MethodPost, srv.URL+"/api/units", map[string]any{
		"name": "Studio", "phases": []map[string]any{{"name": "Intake"}},
	})
	_, project := call(t, http.MethodPost, srv.URL+"/api/projects", map[string]any{"unit_id": unit["id"], "title": "Stand"})
	code, _ := project["code"].(string)
	base := srv.URL + "/api/projects/" + code + "/documents"
	pdf := "%PDF-1.7\nموجز المشروع"

	status, doc := uploadFile(t, base, map[string]string{"kind": "brief"}, "موجز.pdf", pdf)
	if status != http.StatusCreated || doc["title"] != "موجز" || doc["kind"] != "brief" {
		t.Fatalf("upload = %d %v", status, doc)
	}
	id, _ := doc["id"].(string)

	status, list := call(t, http.MethodGet, base, nil)
	if items, _ := list["items"].([]any); status != http.StatusOK || len(items) != 1 {
		t.Fatalf("list = %d %v", status, list)
	}

	resp, err := http.Get(srv.URL + "/api/documents/" + id + "/versions/1/file")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	_, params, _ := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if resp.StatusCode != http.StatusOK || string(got) != pdf || params["filename"] != "موجز.pdf" ||
		resp.Header.Get("Content-Type") != "application/pdf" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("download = %d %q %v %v", resp.StatusCode, got, resp.Header, params)
	}
	inline, err := http.Get(srv.URL + "/api/documents/" + id + "/versions/1/file?inline=true")
	if err != nil {
		t.Fatal(err)
	}
	_ = inline.Body.Close()
	if d, _, _ := mime.ParseMediaType(inline.Header.Get("Content-Disposition")); d != "inline" {
		t.Errorf("a PDF may open in the browser, got %q", d)
	}

	status, doc = uploadFile(t, srv.URL+"/api/documents/"+id+"/versions", nil, "brief v2.pdf", "%PDF-1.7 v2")
	if versions, _ := doc["versions"].([]any); status != http.StatusCreated || len(versions) != 2 {
		t.Errorf("new version = %d %v", status, doc)
	}

	for _, tt := range []struct {
		name, filename, content, kind, code string
		status                              int
	}{
		{"content doesn't match", "brief.pdf", "PK\x03\x04", "brief", "invalid_file", http.StatusUnprocessableEntity},
		{"executable", "setup.exe", "MZ", "other", "invalid_file", http.StatusUnprocessableEntity},
		{"library kind on a project", "sop.pdf", "%PDF-1.7", "sop", "invalid_kind", http.StatusUnprocessableEntity},
	} {
		status, body := uploadFile(t, base, map[string]string{"kind": tt.kind}, tt.filename, tt.content)
		if status != tt.status || body["code"] != tt.code {
			t.Errorf("%s: %d %v", tt.name, status, body)
		}
	}
}

func TestLibraryUploadsNeedALeadOrAdmin(t *testing.T) {
	pool := testdb.New(t)
	member, err := store.New(pool).UpsertUserByEmail(context.Background(), store.UpsertUserByEmailParams{
		Email: "member@example.test", DisplayName: "Member", Role: domain.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	asMember := newServerOn(t, pool, &auth.Dev{Actor: domain.Actor{UserID: member.ID, Role: member.Role}})
	status, body := uploadFile(t, asMember.URL+"/api/library/documents", map[string]string{"kind": "sop", "title": "Company handbook"}, "handbook.pdf", "%PDF-1.7")
	if status != http.StatusForbidden || body["code"] != "forbidden" {
		t.Errorf("member upload = %d %v", status, body)
	}
}

func TestOversizedUploadsAreRefusedBeforeReading(t *testing.T) {
	h := api.NewHandler(api.Deps{
		Service: service.New(testdb.New(t)),
		Auth:    auth.DenyAll{},
		Logger:  slog.New(slog.DiscardHandler),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/library/documents", strings.NewReader("--x--"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	req.ContentLength = domain.MaxUploadBytes + 2<<20
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "file_too_large") {
		t.Errorf("got %d %s", rec.Code, rec.Body.String())
	}
}
