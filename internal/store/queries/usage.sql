-- name: UsageTotals :one
SELECT
    count(*)::bigint AS calls,
    count(c.error_code)::bigint AS failed,
    count(*) FILTER (WHERE c.stop_reason = 'refusal')::bigint AS refused,
    coalesce(sum(c.input_tokens), 0)::bigint AS input_tokens,
    coalesce(sum(c.output_tokens), 0)::bigint AS output_tokens,
    coalesce(sum(c.thinking_tokens), 0)::bigint AS thinking_tokens,
    coalesce(sum(c.cache_write_5m_tokens + c.cache_write_1h_tokens), 0)::bigint AS cache_write_tokens,
    coalesce(sum(c.cache_read_tokens), 0)::bigint AS cache_read_tokens,
    coalesce(sum(c.cost_usd), 0)::numeric AS cost_usd,
    count(*) FILTER (WHERE c.actor_id IS NULL)::bigint AS automated_calls,
    coalesce(sum(c.cost_usd) FILTER (WHERE c.actor_id IS NULL), 0)::numeric AS automated_cost_usd
FROM llm_calls c
WHERE c.occurred_at >= @from_at AND c.occurred_at < @to_at
    AND (@scope_all::boolean OR c.actor_id = ANY (@actor_ids::uuid[]));

-- name: UsageByUser :many
WITH calls AS (
    SELECT
        c.actor_id,
        count(*)::bigint AS calls,
        count(c.error_code)::bigint AS failed,
        sum(c.input_tokens + c.cache_write_5m_tokens + c.cache_write_1h_tokens + c.cache_read_tokens)::bigint AS input_tokens,
        sum(c.output_tokens)::bigint AS output_tokens,
        sum(c.cost_usd)::numeric AS cost_usd,
        max(c.occurred_at)::timestamptz AS last_call_at
    FROM llm_calls c
    WHERE c.occurred_at >= @from_at AND c.occurred_at < @to_at AND c.actor_id IS NOT NULL
    GROUP BY c.actor_id
),
activity AS (
    SELECT a.user_id, count(*)::bigint AS active_days, max(a.updated_at)::timestamptz AS last_seen_at
    FROM user_activity a
    WHERE a.active_on >= @from_on AND a.active_on <= @to_on
    GROUP BY a.user_id
)
SELECT
    u.id AS user_id,
    u.display_name,
    u.role,
    u.unit_id,
    u.department_id,
    d.name AS department_name,
    d.name_ar AS department_name_ar,
    coalesce(k.calls, 0)::bigint AS calls,
    coalesce(k.failed, 0)::bigint AS failed,
    coalesce(k.input_tokens, 0)::bigint AS input_tokens,
    coalesce(k.output_tokens, 0)::bigint AS output_tokens,
    coalesce(k.cost_usd, 0)::numeric AS cost_usd,
    k.last_call_at,
    coalesce(a.active_days, 0)::bigint AS active_days,
    a.last_seen_at
FROM users u
LEFT JOIN departments d ON d.id = u.department_id
LEFT JOIN calls k ON k.actor_id = u.id
LEFT JOIN activity a ON a.user_id = u.id
WHERE (@scope_all::boolean OR u.id = ANY (@actor_ids::uuid[]))
    AND (u.deactivated_at IS NULL OR k.calls IS NOT NULL OR a.active_days IS NOT NULL)
ORDER BY coalesce(k.cost_usd, 0) DESC, u.display_name
LIMIT 1000;

-- name: UsageByRoute :many
SELECT
    c.route,
    c.model,
    count(*)::bigint AS calls,
    count(c.error_code)::bigint AS failed,
    sum(c.input_tokens + c.cache_write_5m_tokens + c.cache_write_1h_tokens + c.cache_read_tokens)::bigint AS input_tokens,
    sum(c.output_tokens)::bigint AS output_tokens,
    sum(c.cache_read_tokens)::bigint AS cache_read_tokens,
    sum(c.cost_usd)::numeric AS cost_usd,
    (percentile_cont(0.5) WITHIN GROUP (ORDER BY c.latency_ms))::bigint AS median_latency_ms
FROM llm_calls c
WHERE c.occurred_at >= @from_at AND c.occurred_at < @to_at
    AND (@scope_all::boolean OR c.actor_id = ANY (@actor_ids::uuid[]))
GROUP BY c.route, c.model
ORDER BY sum(c.cost_usd) DESC, c.route, c.model
LIMIT 500;

-- name: UsageByDay :many
SELECT
    (c.occurred_at AT TIME ZONE sqlc.arg(timezone)::text)::date AS day,
    count(*)::bigint AS calls,
    sum(c.cost_usd)::numeric AS cost_usd
FROM llm_calls c
WHERE c.occurred_at >= @from_at AND c.occurred_at < @to_at
    AND (@scope_all::boolean OR c.actor_id = ANY (@actor_ids::uuid[]))
GROUP BY 1
ORDER BY 1;

-- name: UsageByUnit :many
SELECT
    c.unit_id,
    n.name AS unit_name,
    n.name_ar AS unit_name_ar,
    count(*)::bigint AS calls,
    sum(c.cost_usd)::numeric AS cost_usd
FROM llm_calls c
LEFT JOIN units n ON n.id = c.unit_id
WHERE c.occurred_at >= @from_at AND c.occurred_at < @to_at
    AND (@scope_all::boolean OR c.actor_id = ANY (@actor_ids::uuid[]))
GROUP BY c.unit_id, n.name, n.name_ar
ORDER BY sum(c.cost_usd) DESC, n.name;

-- name: UsageByDepartment :many
SELECT
    c.department_id,
    d.name AS department_name,
    d.name_ar AS department_name_ar,
    count(*)::bigint AS calls,
    sum(c.cost_usd)::numeric AS cost_usd
FROM llm_calls c
LEFT JOIN departments d ON d.id = c.department_id
WHERE c.occurred_at >= @from_at AND c.occurred_at < @to_at
    AND (@scope_all::boolean OR c.actor_id = ANY (@actor_ids::uuid[]))
GROUP BY c.department_id, d.name, d.name_ar
ORDER BY sum(c.cost_usd) DESC, d.name;

-- name: CountActiveUsers :one
SELECT count(DISTINCT a.user_id)::bigint
FROM user_activity a
WHERE a.active_on >= @from_on AND a.active_on <= @to_on
    AND (@scope_all::boolean OR a.user_id = ANY (@actor_ids::uuid[]));
