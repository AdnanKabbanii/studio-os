-- name: CreateDocument :one
INSERT INTO documents (project_id, kind, title, language)
VALUES (sqlc.narg(project_id), @kind, @title, sqlc.narg(language))
RETURNING *;

-- name: LockDocument :one
SELECT id FROM documents WHERE id = @id FOR UPDATE;

-- name: CreateDocumentVersion :one
INSERT INTO document_versions (
    document_id, version, storage_key, filename, mime_type, size_bytes, sha256, uploaded_by,
    text_status, text_unit, page_count
)
VALUES (
    @document_id,
    (SELECT coalesce(max(v.version), 0) + 1 FROM document_versions v WHERE v.document_id = @document_id),
    @storage_key, @filename, @mime_type, @size_bytes, @sha256, @uploaded_by,
    @text_status, sqlc.narg(text_unit), @page_count
)
RETURNING *;

-- name: GetDocument :one
SELECT * FROM documents WHERE id = @id AND archived_at IS NULL;

-- name: TouchDocument :exec
UPDATE documents SET updated_at = now() WHERE id = @id;

-- name: ListDocumentVersions :many
SELECT
    v.id, v.document_id, v.version, v.storage_key, v.filename, v.mime_type, v.size_bytes, v.sha256,
    v.uploaded_by, v.text_status, v.text_unit, v.page_count, v.created_at, u.display_name AS uploaded_by_name
FROM document_versions v
JOIN users u ON u.id = v.uploaded_by
WHERE v.document_id = @document_id
ORDER BY v.version DESC
LIMIT 500;

-- name: GetDocumentVersion :one
SELECT v.*
FROM document_versions v
JOIN documents d ON d.id = v.document_id
WHERE v.document_id = @document_id AND v.version = @version AND d.archived_at IS NULL;

-- name: ListDocuments :many
-- An empty project lists the company library (SOPs and templates).
SELECT
    d.id, d.project_id, d.kind, d.title, d.created_at, d.updated_at,
    v.version AS latest_version, v.filename, v.mime_type, v.size_bytes, v.text_status, v.page_count,
    v.created_at AS latest_at, u.display_name AS latest_by
FROM documents d
JOIN LATERAL (
    SELECT x.version, x.filename, x.mime_type, x.size_bytes, x.text_status, x.page_count, x.created_at, x.uploaded_by
    FROM document_versions x
    WHERE x.document_id = d.id
    ORDER BY x.version DESC
    LIMIT 1
) v ON true
JOIN users u ON u.id = v.uploaded_by
WHERE d.archived_at IS NULL AND d.project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::uuid
ORDER BY v.created_at DESC, d.id
LIMIT 500;

-- name: InsertDocumentPages :copyfrom
INSERT INTO document_pages (document_version_id, page_number, text) VALUES (@document_version_id, @page_number, @text);

-- name: ListKnowledgePages :many
-- The text the assistant reads: the latest readable version of each document, in upload order so the
-- cached prefix stays stable when a new document is added. An empty project means the company library.
SELECT
    d.id AS document_id, d.title, d.kind, v.id AS version_id, v.version, v.text_unit, v.page_count,
    v.created_at AS version_at, p.page_number, p.text
FROM documents d
JOIN LATERAL (
    SELECT x.id, x.version, x.text_unit, x.page_count, x.created_at, x.text_status
    FROM document_versions x
    WHERE x.document_id = d.id
    ORDER BY x.version DESC
    LIMIT 1
) v ON true
JOIN document_pages p ON p.document_version_id = v.id
WHERE d.archived_at IS NULL
    AND d.project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::uuid
    AND (sqlc.narg(document_ids)::uuid[] IS NULL OR d.id = ANY (sqlc.narg(document_ids)::uuid[]))
    AND v.text_status = 'extracted'
ORDER BY d.created_at, d.id, p.page_number;
