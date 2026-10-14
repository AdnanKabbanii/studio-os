package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/google/uuid"

	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/extract"
	"studioos/platform/internal/store"
)

var ErrStorageUnavailable = errors.New("file storage is not configured")

type FileUpload struct {
	Filename string
	Size     int64
	Content  io.ReadSeeker
}

type NewDocument struct {
	ProjectCode *domain.ProjectCode
	Kind        domain.DocumentKind
	Title       string
	File        FileUpload
}

type Document struct {
	store.Document
	Versions []store.ListDocumentVersionsRow
}

type inspectedFile struct {
	filename string
	mimeType string
	sha256   string
	data     []byte
	text     extract.Result
}

// SOPs and templates are the company's rulebook, so only leads and admins change them.
func canEditLibrary(actor domain.Actor) error {
	switch actor.Role {
	case domain.RoleAdmin, domain.RoleLead:
		return nil
	case domain.RoleMember:
		return domain.ErrForbidden
	}
	return domain.ErrForbidden
}

// inspect reads the whole upload once (at most 50 MB): its bytes decide the type, the hash and later the text.
func inspect(f FileUpload) (inspectedFile, error) {
	name, err := domain.CleanFilename(f.Filename)
	if err != nil {
		return inspectedFile{}, err
	}
	switch {
	case f.Size <= 0:
		return inspectedFile{}, &domain.FieldError{Field: "file", Reason: "the file is empty"}
	case f.Size > domain.MaxUploadBytes:
		return inspectedFile{}, &domain.FieldError{Field: "file", Reason: "the file is larger than 50 MB"}
	}
	data, err := io.ReadAll(io.LimitReader(f.Content, domain.MaxUploadBytes+1))
	if err != nil {
		return inspectedFile{}, fmt.Errorf("read upload: %w", err)
	}
	if int64(len(data)) != f.Size {
		return inspectedFile{}, &domain.FieldError{Field: "file", Reason: "the upload was incomplete"}
	}
	mimeType, err := domain.DetectFileType(name, data[:min(len(data), 512)])
	if err != nil {
		return inspectedFile{}, err
	}
	sum := sha256.Sum256(data)
	return inspectedFile{filename: name, mimeType: mimeType, sha256: hex.EncodeToString(sum[:]), data: data}, nil
}

// upload runs before the database transaction: never call the network inside one.
// A failed transaction leaves an unreferenced blob, which is harmless.
func (s *Service) upload(ctx context.Context, prefix string, info inspectedFile) (string, error) {
	if s.blobs == nil {
		return "", ErrStorageUnavailable
	}
	key, err := blob.NewKey(prefix)
	if err != nil {
		return "", err
	}
	if err := s.blobs.Put(ctx, key, bytes.NewReader(info.data), int64(len(info.data)), info.mimeType); err != nil {
		return "", err
	}
	return key, nil
}

func textUnit(u domain.TextUnit) *domain.TextUnit {
	if u == "" {
		return nil
	}
	return &u
}

func (s *Service) createVersion(ctx context.Context, q *store.Queries, documentID uuid.UUID, key string, info inspectedFile, by uuid.UUID) (store.DocumentVersion, error) {
	v, err := q.CreateDocumentVersion(ctx, store.CreateDocumentVersionParams{
		DocumentID: documentID, StorageKey: key, Filename: info.filename, MimeType: info.mimeType,
		SizeBytes: int64(len(info.data)), Sha256: info.sha256, UploadedBy: by,
		TextStatus: info.text.Status, TextUnit: textUnit(info.text.Unit), PageCount: info.text.Count,
	})
	if err != nil || len(info.text.Pages) == 0 {
		return v, err
	}
	rows := make([]store.InsertDocumentPagesParams, len(info.text.Pages))
	for i, p := range info.text.Pages {
		rows[i] = store.InsertDocumentPagesParams{DocumentVersionID: v.ID, PageNumber: p.Number, Text: p.Text}
	}
	_, err = q.InsertDocumentPages(ctx, rows)
	return v, err
}

func (s *Service) CreateDocument(ctx context.Context, actor domain.Actor, in NewDocument) (Document, error) {
	if !slices.Contains(domain.AllDocumentKinds(), in.Kind) {
		return Document{}, &domain.FieldError{Field: "kind", Reason: "unknown document kind"}
	}
	var projectID *uuid.UUID
	switch {
	case in.Kind.CompanyWide() && in.ProjectCode != nil:
		return Document{}, &domain.FieldError{Field: "kind", Reason: "SOPs and templates belong to the library, not a project"}
	case !in.Kind.CompanyWide() && in.ProjectCode == nil:
		return Document{}, &domain.FieldError{Field: "kind", Reason: "only SOPs and templates belong to the library"}
	case in.Kind.CompanyWide():
		if err := canEditLibrary(actor); err != nil {
			return Document{}, err
		}
	default:
		p, err := s.GetProject(ctx, *in.ProjectCode)
		if err != nil {
			return Document{}, err
		}
		projectID = &p.ID
	}

	info, err := inspect(in.File)
	if err != nil {
		return Document{}, err
	}
	title := in.Title
	if title == "" {
		title = domain.TitleFromFilename(info.filename)
	}
	title, err = domain.CleanText("title", title, 200)
	if err != nil {
		return Document{}, err
	}
	info.text = s.extractor.Extract(ctx, info.mimeType, info.data)
	key, err := s.upload(ctx, "documents", info)
	if err != nil {
		return Document{}, err
	}

	var doc store.Document
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		doc, err = q.CreateDocument(ctx, store.CreateDocumentParams{ProjectID: projectID, Kind: in.Kind, Title: title})
		if err != nil {
			return err
		}
		v, err := s.createVersion(ctx, q, doc.ID, key, info, actor.UserID)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "document.created", entityType: "document", entityID: doc.ID, projectID: projectID,
			after: map[string]any{"document": doc, "version": v},
		})
	})
	if err != nil {
		return Document{}, store.Classify(err)
	}
	return s.GetDocument(ctx, doc.ID)
}

func (s *Service) AddDocumentVersion(ctx context.Context, actor domain.Actor, documentID uuid.UUID, f FileUpload) (Document, error) {
	current, err := s.GetDocument(ctx, documentID)
	if err != nil {
		return Document{}, err
	}
	if current.Kind.CompanyWide() {
		if err := canEditLibrary(actor); err != nil {
			return Document{}, err
		}
	}
	info, err := inspect(f)
	if err != nil {
		return Document{}, err
	}
	if len(current.Versions) > 0 && current.Versions[0].Sha256 == info.sha256 {
		return Document{}, &domain.FieldError{Field: "file", Reason: "this file is identical to the current version"}
	}
	info.text = s.extractor.Extract(ctx, info.mimeType, info.data)
	key, err := s.upload(ctx, "documents", info)
	if err != nil {
		return Document{}, err
	}
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		if _, err := q.LockDocument(ctx, documentID); err != nil {
			return err
		}
		v, err := s.createVersion(ctx, q, documentID, key, info, actor.UserID)
		if err != nil {
			return err
		}
		if err := q.TouchDocument(ctx, documentID); err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "document.version_added", entityType: "document", entityID: documentID,
			projectID: current.ProjectID, after: v,
		})
	})
	if err != nil {
		return Document{}, store.Classify(err)
	}
	return s.GetDocument(ctx, documentID)
}

func (s *Service) GetDocument(ctx context.Context, id uuid.UUID) (Document, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return Document{}, err
	}
	defer release()
	doc, err := q.GetDocument(ctx, id)
	if err != nil {
		return Document{}, store.Classify(err)
	}
	versions, err := q.ListDocumentVersions(ctx, id)
	if err != nil {
		return Document{}, store.Classify(err)
	}
	return Document{Document: doc, Versions: versions}, nil
}

// ListDocuments lists a project's documents, or the company library when code is nil.
func (s *Service) ListDocuments(ctx context.Context, code *domain.ProjectCode) ([]store.ListDocumentsRow, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	var projectID *uuid.UUID
	if code != nil {
		p, err := q.GetProjectByCode(ctx, *code)
		if err != nil {
			return nil, store.Classify(err)
		}
		projectID = &p.ID
	}
	docs, err := q.ListDocuments(ctx, projectID)
	return docs, store.Classify(err)
}

// OpenDocumentVersion records the download before handing back the file: client documents are confidential.
func (s *Service) OpenDocumentVersion(ctx context.Context, actor domain.Actor, documentID uuid.UUID, version int64) (store.DocumentVersion, io.ReadCloser, error) {
	if s.blobs == nil {
		return store.DocumentVersion{}, nil, ErrStorageUnavailable
	}
	doc, err := s.GetDocument(ctx, documentID)
	if err != nil {
		return store.DocumentVersion{}, nil, err
	}
	v, err := store.New(s.pool).GetDocumentVersion(ctx, store.GetDocumentVersionParams{DocumentID: documentID, Version: version})
	if err != nil {
		return store.DocumentVersion{}, nil, store.Classify(err)
	}
	rc, err := s.blobs.Get(ctx, v.StorageKey)
	if err != nil {
		return store.DocumentVersion{}, nil, fmt.Errorf("open %s v%d: %w", documentID, version, err)
	}
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		return record(ctx, q, actor, auditEntry{
			action: "document.downloaded", entityType: "document", entityID: documentID,
			projectID: doc.ProjectID, after: map[string]any{"version": version},
		})
	})
	if err != nil {
		_ = rc.Close()
		return store.DocumentVersion{}, nil, store.Classify(err)
	}
	return v, rc, nil
}
