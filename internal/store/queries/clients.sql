-- name: CreateClient :one
INSERT INTO clients (name, name_ar, industry, website)
VALUES (@name, sqlc.narg(name_ar), sqlc.narg(industry), sqlc.narg(website))
RETURNING *;

-- name: GetClient :one
SELECT * FROM clients WHERE id = @id;

-- name: ListClients :many
SELECT * FROM clients
WHERE archived_at IS NULL
ORDER BY lower(name), id
LIMIT @row_limit;
