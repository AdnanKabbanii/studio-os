-- name: InsertLLMCall :one
-- Cost centres are fixed when the call happens: the project's unit, else the caller's; and the caller's department.
INSERT INTO llm_calls (
    route, model, effort, prompt_hash,
    input_tokens, output_tokens, thinking_tokens,
    cache_write_5m_tokens, cache_write_1h_tokens, cache_read_tokens,
    cost_usd, latency_ms, stop_reason, refusal_category, error_code,
    inference_geo, service_tier, anthropic_request_id, usage_estimated,
    actor_id, unit_id, department_id, project_id, request_id
)
VALUES (
    @route, @model, sqlc.narg(effort), @prompt_hash,
    @input_tokens, @output_tokens, @thinking_tokens,
    @cache_write_5m_tokens, @cache_write_1h_tokens, @cache_read_tokens,
    @cost_usd, @latency_ms, sqlc.narg(stop_reason), sqlc.narg(refusal_category), sqlc.narg(error_code),
    sqlc.narg(inference_geo), sqlc.narg(service_tier), sqlc.narg(anthropic_request_id), @usage_estimated,
    sqlc.narg(actor_id),
    coalesce(
        (SELECT p.unit_id FROM projects p WHERE p.id = sqlc.narg(project_id)),
        (SELECT u.unit_id FROM users u WHERE u.id = sqlc.narg(actor_id))
    ),
    (SELECT u.department_id FROM users u WHERE u.id = sqlc.narg(actor_id)),
    sqlc.narg(project_id), sqlc.narg(request_id)
)
RETURNING id;
