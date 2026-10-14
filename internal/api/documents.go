package api

import (
	"context"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
)

const uploadReadTimeout = 5 * time.Minute

type textStatusValue domain.TextStatus

func (textStatusValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllTextStatuses())
}

type documentKindValue domain.DocumentKind

func (documentKindValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllDocumentKinds())
}

type documentVersionDTO struct {
	Version        int64           `json:"version"`
	Filename       string          `json:"filename"`
	MimeType       string          `json:"mime_type"`
	SizeBytes      int64           `json:"size_bytes"`
	SHA256         string          `json:"sha256"`
	UploadedBy     uuid.UUID       `json:"uploaded_by" format:"uuid"`
	UploadedByName string          `json:"uploaded_by_name"`
	TextStatus     textStatusValue `json:"text_status" doc:"Whether the assistant can read this file"`
	PageCount      int64           `json:"page_count"`
	CreatedAt      time.Time       `json:"created_at"`
}

type documentDTO struct {
	ID        uuid.UUID            `json:"id" format:"uuid"`
	ProjectID *uuid.UUID           `json:"project_id,omitempty" format:"uuid"`
	Kind      documentKindValue    `json:"kind"`
	Title     string               `json:"title"`
	CreatedAt time.Time            `json:"created_at"`
	UpdatedAt time.Time            `json:"updated_at"`
	Versions  []documentVersionDTO `json:"versions" doc:"Newest first"`
}

type documentSummaryDTO struct {
	ID            uuid.UUID         `json:"id" format:"uuid"`
	Kind          documentKindValue `json:"kind"`
	Title         string            `json:"title"`
	LatestVersion int64             `json:"latest_version"`
	Filename      string            `json:"filename"`
	MimeType      string            `json:"mime_type"`
	SizeBytes     int64             `json:"size_bytes"`
	TextStatus    textStatusValue   `json:"text_status" doc:"Whether the assistant can read the latest version"`
	PageCount     int64             `json:"page_count"`
	LatestAt      time.Time         `json:"latest_at"`
	LatestBy      string            `json:"latest_by"`
}

type uploadForm struct {
	File  huma.FormFile     `form:"file" contentType:"application/octet-stream" required:"true"`
	Title string            `form:"title" required:"false" maxLength:"200" doc:"Defaults to the file name"`
	Kind  documentKindValue `form:"kind" required:"true"`
}

type versionForm struct {
	File huma.FormFile `form:"file" contentType:"application/octet-stream" required:"true"`
}

type projectDocumentsInput struct {
	Code string `path:"code" pattern:"^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$"`
}

type uploadProjectDocumentInput struct {
	Code    string `path:"code" pattern:"^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$"`
	RawBody huma.MultipartFormFiles[uploadForm]
}

type uploadLibraryDocumentInput struct {
	RawBody huma.MultipartFormFiles[uploadForm]
}

type documentInput struct {
	ID string `path:"id" format:"uuid"`
}

type uploadVersionInput struct {
	ID      string `path:"id" format:"uuid"`
	RawBody huma.MultipartFormFiles[versionForm]
}

type documentFileInput struct {
	ID      string `path:"id" format:"uuid"`
	Version int64  `path:"version" minimum:"1"`
	Inline  bool   `query:"inline" doc:"Show PDFs and images in the browser instead of downloading them"`
}

type documentOutput struct {
	Body documentDTO
}

type documentListOutput struct {
	Body struct {
		Items []documentSummaryDTO `json:"items"`
	}
}

func (h handlers) registerDocuments(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-project-documents", Method: http.MethodGet, Path: "/projects/{code}/documents",
		Summary: "A project's documents, latest version of each", Tags: []string{"documents"},
	}, h.listProjectDocuments)
	huma.Register(api, huma.Operation{
		OperationID: "upload-project-document", Method: http.MethodPost, Path: "/projects/{code}/documents",
		Summary: "Upload a brief, drawing, render, contract or other file to a project", Tags: []string{"documents"},
		DefaultStatus: http.StatusCreated, BodyReadTimeout: uploadReadTimeout,
	}, h.uploadProjectDocument)
	huma.Register(api, huma.Operation{
		OperationID: "list-library-documents", Method: http.MethodGet, Path: "/library/documents",
		Summary: "The company library: SOPs and templates", Tags: []string{"documents"},
	}, h.listLibraryDocuments)
	huma.Register(api, huma.Operation{
		OperationID: "upload-library-document", Method: http.MethodPost, Path: "/library/documents",
		Summary: "Add an SOP or template to the library (leads and admins)", Tags: []string{"documents"},
		DefaultStatus: http.StatusCreated, BodyReadTimeout: uploadReadTimeout,
	}, h.uploadLibraryDocument)
	huma.Register(api, huma.Operation{
		OperationID: "get-document", Method: http.MethodGet, Path: "/documents/{id}",
		Summary: "A document with every version", Tags: []string{"documents"},
	}, h.getDocument)
	huma.Register(api, huma.Operation{
		OperationID: "upload-document-version", Method: http.MethodPost, Path: "/documents/{id}/versions",
		Summary: "Upload a new version of a document", Tags: []string{"documents"},
		DefaultStatus: http.StatusCreated, BodyReadTimeout: uploadReadTimeout,
	}, h.uploadDocumentVersion)
	huma.Register(api, huma.Operation{
		OperationID: "download-document-version", Method: http.MethodGet, Path: "/documents/{id}/versions/{version}/file",
		Summary: "Download one version of a document; every download is recorded", Tags: []string{"documents"},
	}, h.downloadDocumentVersion)
}

func toDocumentDTO(d service.Document) documentDTO {
	dto := documentDTO{
		ID: d.ID, ProjectID: d.ProjectID, Kind: documentKindValue(d.Kind), Title: d.Title,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, Versions: make([]documentVersionDTO, len(d.Versions)),
	}
	for i, v := range d.Versions {
		dto.Versions[i] = documentVersionDTO{
			Version: v.Version, Filename: v.Filename, MimeType: v.MimeType, SizeBytes: v.SizeBytes, SHA256: v.Sha256,
			UploadedBy: v.UploadedBy, UploadedByName: v.UploadedByName, CreatedAt: v.CreatedAt,
			TextStatus: textStatusValue(v.TextStatus), PageCount: v.PageCount,
		}
	}
	return dto
}

func toDocumentList(docs []store.ListDocumentsRow) *documentListOutput {
	out := &documentListOutput{}
	out.Body.Items = make([]documentSummaryDTO, len(docs))
	for i, d := range docs {
		out.Body.Items[i] = documentSummaryDTO{
			ID: d.ID, Kind: documentKindValue(d.Kind), Title: d.Title, LatestVersion: d.LatestVersion,
			Filename: d.Filename, MimeType: d.MimeType, SizeBytes: d.SizeBytes, LatestAt: d.LatestAt, LatestBy: d.LatestBy,
			TextStatus: textStatusValue(d.TextStatus), PageCount: d.PageCount,
		}
	}
	return out
}

func fileUpload(f huma.FormFile) service.FileUpload {
	return service.FileUpload{Filename: f.Filename, Size: f.Size, Content: f.File}
}

func closeUpload(ctx context.Context, f huma.FormFile) {
	if f.File == nil {
		return
	}
	if err := f.Close(); err != nil {
		slog.WarnContext(ctx, "close upload", "error", err)
	}
}

func (h handlers) listProjectDocuments(ctx context.Context, in *projectDocumentsInput) (*documentListOutput, error) {
	code, err := domain.ParseProjectCode(in.Code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	docs, err := h.svc.ListDocuments(ctx, &code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return toDocumentList(docs), nil
}

func (h handlers) listLibraryDocuments(ctx context.Context, _ *struct{}) (*documentListOutput, error) {
	docs, err := h.svc.ListDocuments(ctx, nil)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return toDocumentList(docs), nil
}

func (h handlers) createDocument(ctx context.Context, code *domain.ProjectCode, form *uploadForm) (*documentOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	defer closeUpload(ctx, form.File)
	doc, err := h.svc.CreateDocument(ctx, actor, service.NewDocument{
		ProjectCode: code, Kind: domain.DocumentKind(form.Kind), Title: form.Title, File: fileUpload(form.File),
	})
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &documentOutput{Body: toDocumentDTO(doc)}, nil
}

func (h handlers) uploadProjectDocument(ctx context.Context, in *uploadProjectDocumentInput) (*documentOutput, error) {
	code, err := domain.ParseProjectCode(in.Code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return h.createDocument(ctx, &code, in.RawBody.Data())
}

func (h handlers) uploadLibraryDocument(ctx context.Context, in *uploadLibraryDocumentInput) (*documentOutput, error) {
	return h.createDocument(ctx, nil, in.RawBody.Data())
}

func (h handlers) getDocument(ctx context.Context, in *documentInput) (*documentOutput, error) {
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	doc, err := h.svc.GetDocument(ctx, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &documentOutput{Body: toDocumentDTO(doc)}, nil
}

func (h handlers) uploadDocumentVersion(ctx context.Context, in *uploadVersionInput) (*documentOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	form := in.RawBody.Data()
	defer closeUpload(ctx, form.File)
	doc, err := h.svc.AddDocumentVersion(ctx, actor, id, fileUpload(form.File))
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &documentOutput{Body: toDocumentDTO(doc)}, nil
}

// Only PDFs and images may open in the browser; everything else downloads, and nothing is content-sniffed.
func disposition(v store.DocumentVersion, inline bool) string {
	kind := "attachment"
	switch v.MimeType {
	case "application/pdf", "image/png", "image/jpeg", "image/webp":
		if inline {
			kind = "inline"
		}
	}
	return mime.FormatMediaType(kind, map[string]string{"filename": v.Filename})
}

func (h handlers) downloadDocumentVersion(ctx context.Context, in *documentFileInput) (*huma.StreamResponse, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	v, rc, err := h.svc.OpenDocumentVersion(ctx, actor, id, in.Version)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		defer func() { _ = rc.Close() }()
		hctx.SetHeader("Content-Type", v.MimeType)
		hctx.SetHeader("Content-Length", strconv.FormatInt(v.SizeBytes, 10))
		hctx.SetHeader("Content-Disposition", disposition(v, in.Inline))
		hctx.SetHeader("X-Content-Type-Options", "nosniff")
		hctx.SetHeader("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; style-src 'unsafe-inline'")
		hctx.SetHeader("Cache-Control", "private, no-store")
		if _, err := io.Copy(hctx.BodyWriter(), rc); err != nil {
			id, _ := reqctx.RequestID(ctx)
			slog.WarnContext(ctx, "download interrupted", "error", err, "document_id", v.DocumentID, "request_id", id)
		}
	}}, nil
}
