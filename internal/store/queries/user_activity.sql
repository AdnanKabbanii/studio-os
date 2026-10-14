-- name: RecordUserActivity :exec
INSERT INTO user_activity (user_id, active_on)
VALUES (@user_id, (now() AT TIME ZONE sqlc.arg(timezone)::text)::date)
ON CONFLICT (user_id, active_on) DO UPDATE SET updated_at = now();
