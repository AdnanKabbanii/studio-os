-- name: GetOrgSettings :one
SELECT * FROM org_settings LIMIT 1;

-- name: UpsertOrgSettings :one
INSERT INTO org_settings (organisation_name, project_code_prefix, timezone, working_days, updated_by)
VALUES (@organisation_name, @project_code_prefix, @timezone, @working_days, @updated_by)
ON CONFLICT ((true)) DO UPDATE SET
    organisation_name = excluded.organisation_name,
    project_code_prefix = excluded.project_code_prefix,
    timezone = excluded.timezone,
    working_days = excluded.working_days,
    updated_by = excluded.updated_by
RETURNING *;