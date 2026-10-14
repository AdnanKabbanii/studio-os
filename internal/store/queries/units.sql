-- name: CreateUnit :one
INSERT INTO units (name, name_ar)
VALUES (@name, sqlc.narg(name_ar))
RETURNING *;

-- name: GetUnit :one
SELECT * FROM units WHERE id = @id;

-- name: LockUnit :one
SELECT * FROM units WHERE id = @id AND archived_at IS NULL FOR UPDATE;

-- name: ShareLockUnit :one
SELECT * FROM units WHERE id = @id AND archived_at IS NULL FOR SHARE;

-- name: UpdateUnit :one
UPDATE units SET name = @name, name_ar = sqlc.narg(name_ar) WHERE id = @id RETURNING *;

-- name: ArchiveUnit :one
UPDATE units SET archived_at = now() WHERE id = @id RETURNING *;

-- name: ListUnits :many
SELECT * FROM units
WHERE archived_at IS NULL
ORDER BY lower(name), id
LIMIT 200;

-- name: ListUnitPhases :many
SELECT * FROM unit_phases
WHERE unit_id = ANY (@unit_ids::uuid[])
ORDER BY unit_id, position;

-- name: InsertUnitPhase :one
INSERT INTO unit_phases (unit_id, position, name, name_ar)
VALUES (@unit_id, @position, @name, sqlc.narg(name_ar))
RETURNING *;

-- name: UpdateUnitPhase :one
UPDATE unit_phases
SET position = @position, name = @name, name_ar = sqlc.narg(name_ar)
WHERE id = @id AND unit_id = @unit_id
RETURNING *;

-- name: DeleteUnitPhase :exec
DELETE FROM unit_phases WHERE id = @id AND unit_id = @unit_id;

-- Names are unique per unit, so a save that swaps two names would collide halfway; this frees them all first.
-- name: ClearUnitPhaseNames :exec
UPDATE unit_phases SET name = id::text WHERE unit_id = @unit_id;

-- name: FirstUnitPhase :one
SELECT * FROM unit_phases WHERE unit_id = @unit_id ORDER BY position LIMIT 1;

-- name: CountUnitOpenProjects :one
SELECT count(*)::bigint FROM projects WHERE unit_id = @unit_id AND status IN ('active', 'on_hold');

-- name: CountPhaseProjects :one
SELECT count(*)::bigint FROM projects WHERE phase_id = @phase_id;
