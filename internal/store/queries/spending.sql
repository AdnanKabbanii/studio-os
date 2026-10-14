-- name: GetAISettings :one
SELECT * FROM ai_settings LIMIT 1;

-- name: SetDefaultMonthlyCap :one
UPDATE ai_settings
SET default_monthly_cap_usd = sqlc.narg(cap_usd), updated_by = @updated_by
RETURNING *;

-- name: SetUserMonthlyCap :one
UPDATE users SET monthly_ai_cap_usd = sqlc.narg(cap_usd) WHERE id = @id RETURNING *;

-- name: GetSpendingStatus :one
SELECT
    (SELECT coalesce(sum(c.cost_usd), 0) FROM llm_calls c WHERE c.actor_id = u.id AND c.occurred_at >= @since)::numeric AS spent_usd,
    u.monthly_ai_cap_usd AS own_cap_usd,
    s.default_monthly_cap_usd AS default_cap_usd
FROM users u
CROSS JOIN ai_settings s
WHERE u.id = @user_id;

-- name: ListMonthlySpend :many
SELECT c.actor_id::uuid AS user_id, sum(c.cost_usd)::numeric AS spent_usd
FROM llm_calls c
WHERE c.occurred_at >= @since AND c.actor_id IS NOT NULL
GROUP BY c.actor_id;
