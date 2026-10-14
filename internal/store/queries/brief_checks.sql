-- name: LatestVersionsForDocuments :many
SELECT
    d.id AS document_id, d.title, d.kind, v.id AS version_id, v.version, v.filename,
    v.text_status, v.text_unit, v.page_count
FROM documents d
JOIN LATERAL (
    SELECT x.id, x.version, x.filename, x.text_status, x.text_unit, x.page_count
    FROM document_versions x
    WHERE x.document_id = d.id
    ORDER BY x.version DESC
    LIMIT 1
) v ON true
WHERE d.id = ANY(@document_ids::uuid[]) AND d.project_id = @project_id AND d.archived_at IS NULL;

-- name: CreateBriefCheck :one
INSERT INTO brief_checks (project_id, template_version_id, requested_by)
VALUES (@project_id, @template_version_id, @requested_by)
RETURNING *;

-- name: AddBriefCheckDocument :exec
INSERT INTO brief_check_documents (check_id, document_version_id, position)
VALUES (@check_id, @document_version_id, @position);

-- name: GetBriefCheck :one
SELECT
    c.*, p.code AS project_code, u.display_name AS requested_by_name,
    t.id AS template_id, t.name AS template_name, t.name_ar AS template_name_ar,
    v.version AS template_version, v.pass_threshold, v.threshold_inclusive
FROM brief_checks c
JOIN projects p ON p.id = c.project_id
JOIN brief_template_versions v ON v.id = c.template_version_id
JOIN brief_templates t ON t.id = v.template_id
JOIN users u ON u.id = c.requested_by
WHERE c.id = @id;

-- name: ListBriefChecks :many
SELECT
    c.*, u.display_name AS requested_by_name,
    t.name AS template_name, t.name_ar AS template_name_ar,
    v.version AS template_version, v.pass_threshold, v.threshold_inclusive
FROM brief_checks c
JOIN users u ON u.id = c.requested_by
JOIN brief_template_versions v ON v.id = c.template_version_id
JOIN brief_templates t ON t.id = v.template_id
WHERE c.project_id = @project_id
ORDER BY c.created_at DESC
LIMIT 50;

-- name: StartBriefCheck :one
-- A retried job finds its check still running, and starts it again.
UPDATE brief_checks
SET status = 'running', started_at = now()
WHERE id = @id AND status IN ('queued', 'running')
RETURNING *;

-- name: CompleteBriefCheck :exec
UPDATE brief_checks
SET status = 'completed', finished_at = now(), llm_call_id = sqlc.narg(llm_call_id)
WHERE id = @id AND status = 'running';

-- name: FailBriefCheck :exec
UPDATE brief_checks
SET status = 'failed', error_code = @error_code, finished_at = now(), llm_call_id = sqlc.narg(llm_call_id)
WHERE id = @id AND status IN ('queued', 'running');

-- name: InsertBriefCheckItems :copyfrom
INSERT INTO brief_check_items (check_id, field_key, position, status, value, note, question_en, question_ar, evidence)
VALUES (@check_id, @field_key, @position, @status, @value, @note, @question_en, @question_ar, @evidence);

-- name: ListBriefCheckDocuments :many
SELECT
    cd.position, d.id AS document_id, d.title, v.id AS version_id, v.version, v.filename, v.text_unit, v.page_count
FROM brief_check_documents cd
JOIN document_versions v ON v.id = cd.document_version_id
JOIN documents d ON d.id = v.document_id
WHERE cd.check_id = @check_id
ORDER BY cd.position;

-- name: ListBriefCheckPages :many
SELECT cd.position, p.page_number, p.text
FROM brief_check_documents cd
JOIN document_pages p ON p.document_version_id = cd.document_version_id
WHERE cd.check_id = @check_id
ORDER BY cd.position, p.page_number;

-- name: ListBriefCheckItems :many
SELECT i.*
FROM brief_check_items i
WHERE i.check_id = @check_id
ORDER BY i.position;

-- name: ListLatestBriefCheckReviews :many
SELECT DISTINCT ON (r.item_id)
    r.item_id, r.status, r.note, r.created_at, u.display_name AS reviewed_by_name
FROM brief_check_reviews r
JOIN brief_check_items i ON i.id = r.item_id
JOIN users u ON u.id = r.reviewed_by
WHERE i.check_id = @check_id
ORDER BY r.item_id, r.created_at DESC, r.id DESC;

-- name: ListBriefCheckStatuses :many
-- The effective status of every field of the given checks, for scoring a list of checks in one query.
SELECT
    i.check_id, i.field_key,
    coalesce((
        SELECT x.status FROM brief_check_reviews x
        WHERE x.item_id = i.id
        ORDER BY x.created_at DESC, x.id DESC
        LIMIT 1
    ), i.status)::text AS status
FROM brief_check_items i
WHERE i.check_id = ANY(@check_ids::uuid[]);

-- name: GetBriefCheckItem :one
SELECT i.*
FROM brief_check_items i
WHERE i.check_id = @check_id AND i.field_key = @field_key;

-- name: InsertBriefCheckReview :one
INSERT INTO brief_check_reviews (item_id, status, note, reviewed_by)
VALUES (@item_id, @status, @note, @reviewed_by)
RETURNING *;

-- name: VersionTextLength :one
SELECT coalesce(sum(char_length(text)), 0)::bigint AS runes
FROM document_pages
WHERE document_version_id = ANY(@version_ids::uuid[]);
