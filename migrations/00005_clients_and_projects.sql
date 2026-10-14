-- +goose Up
CREATE TABLE clients (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL,
    name_ar text,
    industry text,
    website text,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT clients_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 200),
    CONSTRAINT clients_name_ar_check CHECK (char_length(btrim(name_ar)) BETWEEN 1 AND 200),
    CONSTRAINT clients_industry_check CHECK (char_length(industry) <= 120),
    CONSTRAINT clients_website_check CHECK (char_length(website) <= 300)
);

CREATE UNIQUE INDEX clients_name_key ON clients (lower(name)) WHERE archived_at IS NULL;

CREATE TRIGGER clients_set_updated_at BEFORE UPDATE ON clients
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- One gapless counter per year; the prefix is only a label, set in org_settings when a project is created.
CREATE TABLE project_code_counters (
    year bigint PRIMARY KEY,
    last_number bigint NOT NULL,
    CONSTRAINT project_code_counters_year_check CHECK (year BETWEEN 2020 AND 2999),
    CONSTRAINT project_code_counters_last_number_check CHECK (last_number >= 1)
);

CREATE TABLE projects (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    code text NOT NULL,
    unit_id uuid NOT NULL,
    title text NOT NULL,
    client_id uuid REFERENCES clients (id) ON DELETE RESTRICT,
    owner_id uuid REFERENCES users (id) ON DELETE RESTRICT,
    phase_id uuid NOT NULL,
    status text NOT NULL DEFAULT 'active',
    due_on date,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT projects_code_key UNIQUE (code),
    CONSTRAINT projects_code_check CHECK (code ~ '^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$'),
    CONSTRAINT projects_title_check CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT projects_status_check CHECK (status IN ('active', 'on_hold', 'completed', 'cancelled')),
    -- The phase must belong to the project's unit.
    CONSTRAINT projects_phase_id_unit_id_fkey FOREIGN KEY (phase_id, unit_id) REFERENCES unit_phases (id, unit_id) ON DELETE RESTRICT
);

CREATE INDEX projects_client_id_idx ON projects (client_id);
CREATE INDEX projects_owner_id_idx ON projects (owner_id);
CREATE INDEX projects_phase_id_unit_id_idx ON projects (phase_id, unit_id);
CREATE INDEX projects_unit_id_status_created_at_idx ON projects (unit_id, status, created_at DESC);
CREATE INDEX projects_title_trgm_idx ON projects USING gin (title gin_trgm_ops);

CREATE TRIGGER projects_set_updated_at BEFORE UPDATE ON projects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
