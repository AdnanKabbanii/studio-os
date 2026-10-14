-- name: InsertAudit :exec
INSERT INTO audit_log (actor_id, action, entity_type, entity_id, project_id, request_id, before, after)
VALUES (
    sqlc.narg(actor_id), @action, @entity_type, @entity_id,
    sqlc.narg(project_id), sqlc.narg(request_id), sqlc.narg(before), sqlc.narg(after)
);

-- name: ListAuditForEntity :many
SELECT * FROM audit_log
WHERE entity_type = @entity_type AND entity_id = @entity_id
ORDER BY occurred_at, id;
