-- +goose Up
CREATE TABLE audit_log (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    actor_id uuid REFERENCES users (id) ON DELETE RESTRICT,
    action text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid NOT NULL,
    project_id uuid REFERENCES projects (id) ON DELETE RESTRICT,
    request_id text,
    before jsonb,
    after jsonb,
    CONSTRAINT audit_log_action_check CHECK (action ~ '^[a-z_]+\.[a-z_]+$'),
    CONSTRAINT audit_log_entity_type_check CHECK (entity_type ~ '^[a-z_]+$'),
    CONSTRAINT audit_log_request_id_check CHECK (char_length(request_id) <= 64)
);

CREATE INDEX audit_log_entity_idx ON audit_log (entity_type, entity_id, occurred_at DESC);
CREATE INDEX audit_log_project_id_idx ON audit_log (project_id, occurred_at DESC);
CREATE INDEX audit_log_actor_id_idx ON audit_log (actor_id, occurred_at DESC);

CREATE TRIGGER audit_log_append_only BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

COMMENT ON COLUMN audit_log.before IS 'personal_data';
COMMENT ON COLUMN audit_log.after IS 'personal_data';

CREATE TABLE llm_calls (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    route text NOT NULL,
    model text NOT NULL,
    effort text,
    prompt_hash text NOT NULL,
    input_tokens bigint NOT NULL DEFAULT 0,
    output_tokens bigint NOT NULL DEFAULT 0,
    thinking_tokens bigint NOT NULL DEFAULT 0,
    cache_write_5m_tokens bigint NOT NULL DEFAULT 0,
    cache_write_1h_tokens bigint NOT NULL DEFAULT 0,
    cache_read_tokens bigint NOT NULL DEFAULT 0,
    cost_usd numeric(12, 6) NOT NULL DEFAULT 0,
    latency_ms bigint NOT NULL,
    stop_reason text,
    refusal_category text,
    error_code text,
    inference_geo text,
    service_tier text,
    anthropic_request_id text,
    actor_id uuid REFERENCES users (id) ON DELETE RESTRICT,
    unit_id uuid REFERENCES units (id) ON DELETE RESTRICT,
    department_id uuid REFERENCES departments (id) ON DELETE RESTRICT,
    project_id uuid REFERENCES projects (id) ON DELETE RESTRICT,
    request_id text,
    usage_estimated boolean NOT NULL DEFAULT false,
    CONSTRAINT llm_calls_route_check CHECK (route ~ '^[a-z_.]+$'),
    CONSTRAINT llm_calls_model_check CHECK (model ~ '^[a-z0-9.-]+$'),
    CONSTRAINT llm_calls_effort_check CHECK (effort IN ('low', 'medium', 'high', 'xhigh', 'max')),
    CONSTRAINT llm_calls_prompt_hash_check CHECK (prompt_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT llm_calls_tokens_check CHECK (
        input_tokens >= 0 AND output_tokens >= 0 AND thinking_tokens >= 0
        AND cache_write_5m_tokens >= 0 AND cache_write_1h_tokens >= 0 AND cache_read_tokens >= 0
    ),
    CONSTRAINT llm_calls_cost_usd_check CHECK (cost_usd >= 0),
    CONSTRAINT llm_calls_latency_ms_check CHECK (latency_ms >= 0),
    CONSTRAINT llm_calls_outcome_check CHECK ((stop_reason IS NULL) <> (error_code IS NULL)),
    CONSTRAINT llm_calls_stop_reason_check CHECK (stop_reason ~ '^[a-z0-9_-]{1,64}$'),
    CONSTRAINT llm_calls_error_code_check CHECK (error_code ~ '^[a-z_]{1,64}$'),
    CONSTRAINT llm_calls_refusal_category_check CHECK (
        refusal_category IS NULL OR (stop_reason = 'refusal' AND refusal_category ~ '^[a-z0-9_-]{1,64}$')
    ),
    CONSTRAINT llm_calls_inference_geo_check CHECK (inference_geo ~ '^[a-z0-9_-]{1,64}$'),
    CONSTRAINT llm_calls_service_tier_check CHECK (service_tier ~ '^[a-z0-9_-]{1,64}$'),
    CONSTRAINT llm_calls_anthropic_request_id_check CHECK (char_length(anthropic_request_id) <= 128),
    CONSTRAINT llm_calls_request_id_check CHECK (char_length(request_id) <= 64)
);

CREATE INDEX llm_calls_occurred_at_idx ON llm_calls USING brin (occurred_at);
CREATE INDEX llm_calls_actor_id_idx ON llm_calls (actor_id, occurred_at);
CREATE INDEX llm_calls_project_id_idx ON llm_calls (project_id, occurred_at);
CREATE INDEX llm_calls_department_id_idx ON llm_calls (department_id, occurred_at);
CREATE INDEX llm_calls_unit_id_idx ON llm_calls (unit_id, occurred_at);

CREATE TRIGGER llm_calls_append_only BEFORE UPDATE OR DELETE ON llm_calls
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER llm_calls_no_truncate BEFORE TRUNCATE ON llm_calls
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
