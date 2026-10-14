-- name: UpsertUserByEmail :one
INSERT INTO users (email, display_name, role)
VALUES (@email, @display_name, @role)
ON CONFLICT ((lower(email))) DO UPDATE SET display_name = excluded.display_name
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: GetActiveUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower(@email) AND deactivated_at IS NULL;

-- name: ListUsers :many
SELECT * FROM users
ORDER BY deactivated_at IS NOT NULL, lower(display_name), id
LIMIT 1000;

-- name: GetUsersByIDs :many
SELECT * FROM users WHERE id = ANY (@ids::uuid[]);

-- name: LockUser :one
SELECT * FROM users WHERE id = @id FOR UPDATE;

-- name: SetUserDepartment :one
UPDATE users SET department_id = sqlc.narg(department_id) WHERE id = @id RETURNING *;

-- name: GetUserProfile :one
SELECT u.display_name, u.role, d.name AS department_name
FROM users u
LEFT JOIN departments d ON d.id = u.department_id
WHERE u.id = @id;
