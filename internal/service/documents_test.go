package service_test

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

type docEnv struct {
	pool          *pgxpool.Pool
	svc           *service.Service
	blobDir       string
	admin, member domain.Actor
	project       domain.ProjectCode
}

func newDocEnv(t *testing.T) docEnv {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)
	dir := t.TempDir()
	blobs, err := blob.NewDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	svc := service.New(pool, service.WithBlobs(blobs))
	admin, err := svc.EnsureDevUser(ctx, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	m, err := store.New(pool).UpsertUserByEmail(ctx, store.UpsertUserByEmailParams{
		Email: "designer@example.test", DisplayName: "Designer", Role: domain.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	unit := newUnit(t, svc, admin, "Studio", "Intake")
	p, err := svc.CreateProject(ctx, admin, service.NewProject{UnitID: unit.ID, Title: "Stand"})
	if err != nil {
		t.Fatal(err)
	}
	return docEnv{pool: pool, svc: svc, blobDir: dir, admin: admin, member: domain.Actor{UserID: m.ID, Role: m.Role}, project: p.Code}
}

func upload(name, content string) service.FileUpload {
	return service.FileUpload{Filename: name, Size: int64(len(content)), Content: strings.NewReader(content)}
}

func (e docEnv) auditActions(t *testing.T) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT action FROM audit_log WHERE entity_type = 'document' AND project_id IS NOT NULL ORDER BY occurred_at, id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func TestProjectDocumentLifecycle(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	v1, v2 := "%PDF-1.7\nfirst brief", "%PDF-1.7\nrevised brief"

	doc, err := e.svc.CreateDocument(ctx, e.member, service.NewDocument{
		ProjectCode: &e.project, Kind: domain.DocumentKindBrief, File: upload("RAFAL brief.pdf", v1),
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "RAFAL brief" || len(doc.Versions) != 1 || doc.Versions[0].MimeType != "application/pdf" || doc.Versions[0].UploadedByName != "Designer" {
		t.Errorf("created = %+v", doc)
	}

	doc, err = e.svc.AddDocumentVersion(ctx, e.member, doc.ID, upload("RAFAL brief v2.pdf", v2))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Versions) != 2 || doc.Versions[0].Version != 2 || doc.Versions[1].Version != 1 {
		t.Errorf("versions = %+v", doc.Versions)
	}
	if _, err := e.svc.AddDocumentVersion(ctx, e.member, doc.ID, upload("again.pdf", v2)); fieldOf(err) != "file" {
		t.Errorf("re-uploading the current version must be rejected, got %v", err)
	}

	list, err := e.svc.ListDocuments(ctx, &e.project)
	if err != nil || len(list) != 1 || list[0].LatestVersion != 2 || list[0].Filename != "RAFAL brief v2.pdf" {
		t.Fatalf("list = %+v, %v", list, err)
	}

	v, rc, err := e.svc.OpenDocumentVersion(ctx, e.member, doc.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || string(got) != v1 || v.Filename != "RAFAL brief.pdf" {
		t.Errorf("version 1 = %q (%s), %v", got, v.Filename, err)
	}
	if _, _, err := e.svc.OpenDocumentVersion(ctx, e.member, doc.ID, 3); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a missing version must be not found, got %v", err)
	}

	want := []string{"document.created", "document.version_added", "document.downloaded"}
	if got := e.auditActions(t); !slices.Equal(got, want) {
		t.Errorf("audit = %v, want %v", got, want)
	}
}

func TestUploadsAreCheckedBeforeAnythingIsStored(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	missing := domain.ProjectCode("PRJ-2026-999")
	tests := []struct {
		name  string
		in    service.NewDocument
		field string
		err   error
	}{
		{"zip bytes named pdf", service.NewDocument{ProjectCode: &e.project, Kind: domain.DocumentKindBrief, File: upload("brief.pdf", "PK\x03\x04zip")}, "file", nil},
		{"executable", service.NewDocument{ProjectCode: &e.project, Kind: domain.DocumentKindOther, File: upload("tool.exe", "MZ\x90")}, "file", nil},
		{"empty file", service.NewDocument{ProjectCode: &e.project, Kind: domain.DocumentKindBrief, File: upload("brief.pdf", "")}, "file", nil},
		{"SOP in a project", service.NewDocument{ProjectCode: &e.project, Kind: domain.DocumentKindSOP, File: upload("sop.pdf", "%PDF-1.7")}, "kind", nil},
		{"brief in the library", service.NewDocument{Kind: domain.DocumentKindBrief, File: upload("brief.pdf", "%PDF-1.7")}, "kind", nil},
		{"unknown kind", service.NewDocument{ProjectCode: &e.project, Kind: "memo", File: upload("brief.pdf", "%PDF-1.7")}, "kind", nil},
		{"unknown project", service.NewDocument{ProjectCode: &missing, Kind: domain.DocumentKindBrief, File: upload("brief.pdf", "%PDF-1.7")}, "", domain.ErrNotFound},
	}
	for _, tt := range tests {
		_, err := e.svc.CreateDocument(ctx, e.member, tt.in)
		if tt.err != nil && !errors.Is(err, tt.err) || tt.err == nil && fieldOf(err) != tt.field {
			t.Errorf("%s: got %v", tt.name, err)
		}
	}
	stored, err := os.ReadDir(e.blobDir)
	if err != nil || len(stored) != 0 {
		t.Errorf("rejected uploads must not reach storage: %v, %v", stored, err)
	}
}

func TestLibraryIsEditedByLeadsAndAdmins(t *testing.T) {
	e := newDocEnv(t)
	ctx := context.Background()
	sop := service.NewDocument{Kind: domain.DocumentKindSOP, Title: "Company handbook", File: upload("handbook.pdf", "%PDF-1.7 handbook")}

	if _, err := e.svc.CreateDocument(ctx, e.member, sop); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a member must not add SOPs, got %v", err)
	}
	doc, err := e.svc.CreateDocument(ctx, e.admin, sop)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AddDocumentVersion(ctx, e.member, doc.ID, upload("handbook-v2.pdf", "%PDF-1.7 handbook v2")); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a member must not replace SOPs, got %v", err)
	}
	if _, err := e.svc.CreateDocument(ctx, e.member, service.NewDocument{ProjectCode: &e.project, Kind: domain.DocumentKindBrief, File: upload("brief.pdf", "%PDF-1.7")}); err != nil {
		t.Fatal(err)
	}
	library, err := e.svc.ListDocuments(ctx, nil)
	if err != nil || len(library) != 1 || library[0].Title != "Company handbook" {
		t.Errorf("library = %+v, %v", library, err)
	}
}

func TestUploadsNeedStorage(t *testing.T) {
	pool := testdb.New(t)
	svc := service.New(pool)
	admin, err := svc.EnsureDevUser(context.Background(), "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateDocument(context.Background(), admin, service.NewDocument{
		Kind: domain.DocumentKindSOP, File: upload("sop.pdf", "%PDF-1.7"),
	})
	if !errors.Is(err, service.ErrStorageUnavailable) {
		t.Errorf("got %v", err)
	}
}
