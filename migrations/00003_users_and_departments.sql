-- +goose Up
CREATE TABLE departments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL,
    name_ar text,
    unit_id uuid REFERENCES units (id) ON DELETE RESTRICT,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT departments_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT departments_name_ar_check CHECK (char_length(btrim(name_ar)) BETWEEN 1 AND 120)
);

CREATE UNIQUE INDEX departments_name_key ON departments (lower(name)) WHERE archived_at IS NULL;
CREATE INDEX departments_unit_id_idx ON departments (unit_id);

CREATE TRIGGER departments_set_updated_at BEFORE UPDATE ON departments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    email text NOT NULL,
    display_name text NOT NULL,
    role text NOT NULL DEFAULT 'member',
    unit_id uuid REFERENCES units (id) ON DELETE RESTRICT,
    department_id uuid REFERENCES departments (id) ON DELETE RESTRICT,
    locale text NOT NULL DEFAULT 'en',
    sso_issuer text,
    sso_subject text,
    monthly_ai_cap_usd numeric(10, 2),
    deactivated_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_check CHECK (email ~ '^[^@\s]+@[^@\s]+$' AND char_length(email) <= 254),
    CONSTRAINT users_display_name_check CHECK (char_length(btrim(display_name)) BETWEEN 1 AND 120),
    CONSTRAINT users_role_check CHECK (role IN ('admin', 'lead', 'member')),
    CONSTRAINT users_locale_check CHECK (locale IN ('ar', 'en')),
    CONSTRAINT users_sso_identity_check CHECK ((sso_issuer IS NULL) = (sso_subject IS NULL)),
    CONSTRAINT users_monthly_ai_cap_usd_check CHECK (monthly_ai_cap_usd > 0 AND monthly_ai_cap_usd <= 10000)
);

CREATE UNIQUE INDEX users_email_key ON users (lower(email));
CREATE UNIQUE INDEX users_sso_identity_key ON users (sso_issuer, sso_subject) WHERE sso_subject IS NOT NULL;
CREATE INDEX users_unit_id_idx ON users (unit_id);
CREATE INDEX users_department_id_idx ON users (department_id);

CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMENT ON COLUMN users.email IS 'personal_data';
COMMENT ON COLUMN users.display_name IS 'personal_data';

-- Heads are added and removed, never edited; audit_log keeps the history.
CREATE TABLE department_heads (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    department_id uuid NOT NULL REFERENCES departments (id) ON DELETE RESTRICT,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX department_heads_department_id_user_id_key ON department_heads (department_id, user_id);
CREATE INDEX department_heads_user_id_idx ON department_heads (user_id);
