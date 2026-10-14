-- name: CreateBriefTemplate :one
INSERT INTO brief_templates (name, name_ar, description, created_by)
VALUES (@name, sqlc.narg(name_ar), @description, @created_by)
RETURNING *;

-- name: GetBriefTemplate :one
SELECT * FROM brief_templates WHERE id = @id;

-- name: LockBriefTemplate :one
SELECT * FROM brief_templates WHERE id = @id AND archived_at IS NULL FOR UPDATE;

-- name: UpdateBriefTemplate :one
UPDATE brief_templates
SET name = @name, name_ar = sqlc.narg(name_ar), description = @description
WHERE id = @id
RETURNING *;

-- name: ArchiveBriefTemplate :one
UPDATE brief_templates SET archived_at = now() WHERE id = @id RETURNING *;

-- name: ListBriefTemplates :many
SELECT
    t.id, t.name, t.name_ar, t.description, t.created_at, t.updated_at,
    v.id AS version_id, v.version, v.pass_threshold, v.threshold_inclusive,
    (SELECT count(*) FROM brief_template_fields f WHERE f.version_id = v.id)::bigint AS field_count
FROM brief_templates t
JOIN LATERAL (
    SELECT x.id, x.version, x.pass_threshold, x.threshold_inclusive
    FROM brief_template_versions x
    WHERE x.template_id = t.id
    ORDER BY x.version DESC
    LIMIT 1
) v ON true
WHERE t.archived_at IS NULL
ORDER BY lower(t.name), t.id
LIMIT 200;

-- name: NextBriefTemplateVersion :one
SELECT (coalesce(max(version), 0) + 1)::bigint FROM brief_template_versions WHERE template_id = @template_id;

-- name: InsertBriefTemplateVersion :one
INSERT INTO brief_template_versions (template_id, version, pass_threshold, threshold_inclusive, note, created_by)
VALUES (@template_id, @version, @pass_threshold, @threshold_inclusive, @note, @created_by)
RETURNING *;

-- name: InsertBriefTemplateFields :copyfrom
INSERT INTO brief_template_fields (
    version_id, position, key, label, label_ar, description, asks, can_be_not_applicable, applies_when, question, question_ar
)
VALUES (
    @version_id, @position, @key, @label, @label_ar, @description, @asks, @can_be_not_applicable, @applies_when, @question, @question_ar
);

-- name: GetLatestBriefTemplateVersion :one
SELECT * FROM brief_template_versions WHERE template_id = @template_id ORDER BY version DESC LIMIT 1;

-- name: GetBriefTemplateVersion :one
SELECT * FROM brief_template_versions WHERE id = @id;

-- name: ListBriefTemplateVersions :many
SELECT v.*, u.display_name AS created_by_name
FROM brief_template_versions v
JOIN users u ON u.id = v.created_by
WHERE v.template_id = @template_id
ORDER BY v.version DESC
LIMIT 200;

-- name: ListBriefTemplateFields :many
SELECT * FROM brief_template_fields WHERE version_id = @version_id ORDER BY position;