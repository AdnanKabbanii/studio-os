-- name: CreateAssistant :one
INSERT INTO assistants (key, name, name_ar, description, description_ar, template, created_by)
VALUES (@key, @name, sqlc.narg(name_ar), @description, @description_ar, sqlc.narg(template), @created_by)
RETURNING *;

-- name: LockAssistant :one
SELECT * FROM assistants WHERE id = @id AND archived_at IS NULL FOR UPDATE;

-- name: UpdateAssistant :one
UPDATE assistants
SET name = @name, name_ar = sqlc.narg(name_ar), description = @description, description_ar = @description_ar
WHERE id = @id AND archived_at IS NULL
RETURNING *;

-- name: ArchiveAssistant :one
UPDATE assistants SET archived_at = now() WHERE id = @id AND archived_at IS NULL RETURNING *;

-- name: ListAssistants :many
-- Each assistant with its current version and who may use it (no departments means everyone).
SELECT
    a.*, u.display_name AS created_by_name,
    v.id AS version_id, v.version, v.effort, v.knowledge, v.starters, v.created_at AS version_at,
    coalesce((
        SELECT array_agg(d.department_id ORDER BY d.department_id)
        FROM assistant_departments d WHERE d.assistant_id = a.id
    ), '{}')::uuid[] AS department_ids
FROM assistants a
JOIN users u ON u.id = a.created_by
JOIN LATERAL (
    SELECT x.id, x.version, x.effort, x.knowledge, x.starters, x.created_at
    FROM assistant_versions x
    WHERE x.assistant_id = a.id
    ORDER BY x.version DESC
    LIMIT 1
) v ON true
WHERE @include_archived::boolean OR a.archived_at IS NULL
ORDER BY a.archived_at IS NOT NULL, lower(a.name)
LIMIT 200;

-- name: GetAssistant :one
SELECT
    a.*, u.display_name AS created_by_name,
    coalesce((
        SELECT array_agg(d.department_id ORDER BY d.department_id)
        FROM assistant_departments d WHERE d.assistant_id = a.id
    ), '{}')::uuid[] AS department_ids
FROM assistants a
JOIN users u ON u.id = a.created_by
WHERE a.id = @id;

-- name: GetLatestAssistantVersion :one
SELECT v.*, u.display_name AS created_by_name
FROM assistant_versions v
JOIN users u ON u.id = v.created_by
WHERE v.assistant_id = @assistant_id
ORDER BY v.version DESC
LIMIT 1;

-- name: ListAssistantVersions :many
SELECT v.id, v.version, v.effort, v.knowledge, v.note, v.created_at, u.display_name AS created_by_name
FROM assistant_versions v
JOIN users u ON u.id = v.created_by
WHERE v.assistant_id = @assistant_id
ORDER BY v.version DESC
LIMIT 100;

-- name: NextAssistantVersion :one
SELECT (coalesce(max(version), 0) + 1)::bigint FROM assistant_versions WHERE assistant_id = @assistant_id;

-- name: InsertAssistantVersion :one
INSERT INTO assistant_versions (assistant_id, version, instructions, effort, knowledge, starters, note, created_by)
VALUES (@assistant_id, @version, @instructions, @effort, @knowledge, @starters, @note, @created_by)
RETURNING *;

-- name: InsertAssistantVersionDocuments :copyfrom
INSERT INTO assistant_version_documents (version_id, document_id) VALUES (@version_id, @document_id);

-- name: ListAssistantVersionDocuments :many
SELECT d.id, d.title, d.kind, d.archived_at
FROM assistant_version_documents vd
JOIN documents d ON d.id = vd.document_id
WHERE vd.version_id = @version_id
ORDER BY lower(d.title);

-- name: ClearAssistantDepartments :exec
DELETE FROM assistant_departments WHERE assistant_id = @assistant_id;

-- name: InsertAssistantDepartments :copyfrom
INSERT INTO assistant_departments (assistant_id, department_id) VALUES (@assistant_id, @department_id);

-- name: CountActiveDepartments :one
SELECT count(*)::bigint FROM departments WHERE id = ANY (@ids::uuid[]) AND archived_at IS NULL;

-- name: CountLibraryDocuments :one
-- Only SOPs and templates in the company library can be an assistant's knowledge.
SELECT count(*)::bigint FROM documents
WHERE id = ANY (@ids::uuid[]) AND project_id IS NULL AND archived_at IS NULL;

-- name: GetAssistantVersionForChat :one
SELECT v.id, v.version, v.instructions, v.effort, v.knowledge, a.id AS assistant_id, a.key, a.name, a.archived_at
FROM assistant_versions v
JOIN assistants a ON a.id = v.assistant_id
WHERE v.id = @id;

-- name: ListAssistantVersionDocumentIDs :many
SELECT document_id FROM assistant_version_documents WHERE version_id = @version_id;
