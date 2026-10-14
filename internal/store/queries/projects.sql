-- name: NextProjectNumber :one
INSERT INTO project_code_counters (year, last_number)
VALUES (@year, 1)
ON CONFLICT (year) DO UPDATE SET last_number = project_code_counters.last_number + 1
RETURNING last_number;

-- name: CreateProject :one
INSERT INTO projects (code, unit_id, title, client_id, owner_id, phase_id, due_on)
VALUES (@code, @unit_id, @title, sqlc.narg(client_id), sqlc.narg(owner_id), @phase_id, sqlc.narg(due_on))
RETURNING *;

-- name: GetProjectByCode :one
SELECT * FROM projects WHERE code = @code;

-- name: ListProjects :many
SELECT * FROM projects
WHERE (sqlc.narg(unit_id)::uuid IS NULL OR unit_id = sqlc.narg(unit_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: GetProjectContext :one
SELECT
    p.id, p.code, p.title, p.unit_id, p.phase_id, p.status, p.due_on,
    n.name AS unit_name, ph.name AS phase_name, c.name AS client_name, o.display_name AS owner_name
FROM projects p
JOIN units n ON n.id = p.unit_id
JOIN unit_phases ph ON ph.id = p.phase_id
LEFT JOIN clients c ON c.id = p.client_id
LEFT JOIN users o ON o.id = p.owner_id
WHERE p.id = @id;