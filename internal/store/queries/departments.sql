-- name: CreateDepartment :one
INSERT INTO departments (name, name_ar, unit_id)
VALUES (@name, sqlc.narg(name_ar), sqlc.narg(unit_id))
RETURNING *;

-- name: LockDepartment :one
SELECT * FROM departments WHERE id = @id AND archived_at IS NULL FOR UPDATE;

-- name: ShareLockDepartment :one
SELECT * FROM departments WHERE id = @id AND archived_at IS NULL FOR SHARE;

-- name: UpdateDepartment :one
UPDATE departments
SET name = @name, name_ar = sqlc.narg(name_ar), unit_id = sqlc.narg(unit_id)
WHERE id = @id
RETURNING *;

-- name: ArchiveDepartment :one
UPDATE departments SET archived_at = now() WHERE id = @id RETURNING *;

-- name: ListDepartments :many
SELECT
    d.id, d.name, d.name_ar, d.unit_id, d.created_at,
    (SELECT count(*) FROM users u WHERE u.department_id = d.id AND u.deactivated_at IS NULL)::bigint AS member_count
FROM departments d
WHERE d.archived_at IS NULL
ORDER BY lower(d.name), d.id
LIMIT 500;

-- name: CountDepartmentMembers :one
SELECT count(*)::bigint FROM users WHERE department_id = @department_id AND deactivated_at IS NULL;

-- name: ListDepartmentHeads :many
SELECT h.department_id, u.id AS user_id, u.display_name
FROM department_heads h
JOIN users u ON u.id = h.user_id
WHERE h.department_id = ANY (@department_ids::uuid[])
ORDER BY lower(u.display_name), u.id;

-- name: DeleteDepartmentHeads :exec
DELETE FROM department_heads WHERE department_id = @department_id;

-- name: AddDepartmentHead :exec
INSERT INTO department_heads (department_id, user_id) VALUES (@department_id, @user_id);

-- name: ListHeadedDepartments :many
SELECT d.id, d.name, d.name_ar
FROM departments d
JOIN department_heads h ON h.department_id = d.id
WHERE h.user_id = @user_id AND d.archived_at IS NULL
ORDER BY lower(d.name), d.id;

-- name: ListUserIDsInDepartments :many
SELECT id FROM users WHERE department_id = ANY (@department_ids::uuid[]) ORDER BY id;
