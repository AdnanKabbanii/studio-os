-- +goose Up
-- The organisation's own settings. No row means the defaults below; the first save writes the row.
CREATE TABLE org_settings (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    organisation_name text NOT NULL DEFAULT '',
    project_code_prefix text NOT NULL DEFAULT 'PRJ',
    timezone text NOT NULL DEFAULT 'UTC',
    -- ISO weekdays: 1 is Monday, 7 is Sunday.
    working_days bigint[] NOT NULL DEFAULT '{1,2,3,4,5}',
    updated_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT org_settings_organisation_name_check CHECK (char_length(btrim(organisation_name)) = char_length(organisation_name) AND char_length(organisation_name) <= 120),
    CONSTRAINT org_settings_project_code_prefix_check CHECK (project_code_prefix ~ '^[A-Z][A-Z0-9]{1,9}$'),
    CONSTRAINT org_settings_timezone_check CHECK (timezone ~ '^[A-Za-z0-9_+/-]{1,64}$'),
    CONSTRAINT org_settings_working_days_check CHECK (cardinality(working_days) BETWEEN 1 AND 7 AND working_days <@ ARRAY[1, 2, 3, 4, 5, 6, 7]::bigint[])
);

CREATE UNIQUE INDEX org_settings_singleton_key ON org_settings ((true));
CREATE INDEX org_settings_updated_by_idx ON org_settings (updated_by);

CREATE TRIGGER org_settings_set_updated_at BEFORE UPDATE ON org_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER org_settings_reject_delete BEFORE DELETE OR TRUNCATE ON org_settings
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

CREATE TABLE ai_settings (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    default_monthly_cap_usd numeric(10, 2),
    updated_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ai_settings_default_monthly_cap_usd_check CHECK (default_monthly_cap_usd > 0 AND default_monthly_cap_usd <= 10000)
);

-- One row of organisation-wide settings.
CREATE UNIQUE INDEX ai_settings_singleton_key ON ai_settings ((true));
CREATE INDEX ai_settings_updated_by_idx ON ai_settings (updated_by);

CREATE TRIGGER ai_settings_set_updated_at BEFORE UPDATE ON ai_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER ai_settings_reject_delete BEFORE DELETE OR TRUNCATE ON ai_settings
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

-- About 2.5 times a heavy user's modelled monthly cost: it stops a runaway, not normal work.
INSERT INTO ai_settings (default_monthly_cap_usd) VALUES (50);
