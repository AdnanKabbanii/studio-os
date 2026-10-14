-- +goose Up
-- Assistants are named chat configurations built by admins and leads: their own instructions, the
-- documents they read, starter prompts and who may use them. They draft; they never act.
CREATE TABLE assistants (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    key text NOT NULL,
    name text NOT NULL,
    name_ar text,
    description text NOT NULL DEFAULT '',
    description_ar text NOT NULL DEFAULT '',
    template text,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT assistants_key_check CHECK (key ~ '^[a-z][a-z_]{1,39}$'),
    CONSTRAINT assistants_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 80),
    CONSTRAINT assistants_name_ar_check CHECK (char_length(btrim(name_ar)) BETWEEN 1 AND 80),
    CONSTRAINT assistants_description_check CHECK (char_length(description) <= 500),
    CONSTRAINT assistants_description_ar_check CHECK (char_length(description_ar) <= 500),
    CONSTRAINT assistants_template_check CHECK (template ~ '^[a-z][a-z_]{1,39}$')
);

-- The key names the assistant's route in llm_calls (route names allow letters and underscores only), so it is
-- never reused, even after archiving.
CREATE UNIQUE INDEX assistants_key_key ON assistants (key);
CREATE UNIQUE INDEX assistants_name_key ON assistants (lower(name)) WHERE archived_at IS NULL;
CREATE INDEX assistants_created_by_idx ON assistants (created_by);

CREATE TRIGGER assistants_set_updated_at BEFORE UPDATE ON assistants
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Who may use an assistant. No rows means everyone.
CREATE TABLE assistant_departments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    assistant_id uuid NOT NULL REFERENCES assistants (id) ON DELETE RESTRICT,
    department_id uuid NOT NULL REFERENCES departments (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX assistant_departments_assistant_id_department_id_key ON assistant_departments (assistant_id, department_id);
CREATE INDEX assistant_departments_department_id_idx ON assistant_departments (department_id);

-- What an assistant does, one version per change. A chat keeps the version it started with, because a
-- conversation's instructions must never change under it.
CREATE TABLE assistant_versions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    assistant_id uuid NOT NULL REFERENCES assistants (id) ON DELETE RESTRICT,
    version bigint NOT NULL,
    instructions text NOT NULL,
    effort text NOT NULL DEFAULT 'medium',
    knowledge text NOT NULL DEFAULT 'library',
    starters jsonb NOT NULL DEFAULT '[]',
    note text NOT NULL DEFAULT '',
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT assistant_versions_version_check CHECK (version >= 1),
    CONSTRAINT assistant_versions_instructions_check CHECK (char_length(btrim(instructions)) BETWEEN 1 AND 20000),
    CONSTRAINT assistant_versions_effort_check CHECK (effort IN ('low', 'medium', 'high')),
    CONSTRAINT assistant_versions_knowledge_check CHECK (knowledge IN ('library', 'selected', 'none')),
    CONSTRAINT assistant_versions_starters_check CHECK (jsonb_typeof(starters) = 'array' AND jsonb_array_length(starters) <= 6),
    CONSTRAINT assistant_versions_note_check CHECK (char_length(note) <= 500)
);

CREATE UNIQUE INDEX assistant_versions_assistant_id_version_key ON assistant_versions (assistant_id, version);
CREATE INDEX assistant_versions_created_by_idx ON assistant_versions (created_by);

CREATE TRIGGER assistant_versions_append_only BEFORE UPDATE OR DELETE ON assistant_versions
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER assistant_versions_no_truncate BEFORE TRUNCATE ON assistant_versions
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

-- The Library documents a version reads when its knowledge is 'selected'.
CREATE TABLE assistant_version_documents (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    version_id uuid NOT NULL REFERENCES assistant_versions (id) ON DELETE RESTRICT,
    document_id uuid NOT NULL REFERENCES documents (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX assistant_version_documents_version_id_document_id_key ON assistant_version_documents (version_id, document_id);
CREATE INDEX assistant_version_documents_document_id_idx ON assistant_version_documents (document_id);

CREATE TRIGGER assistant_version_documents_append_only BEFORE UPDATE OR DELETE ON assistant_version_documents
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER assistant_version_documents_no_truncate BEFORE TRUNCATE ON assistant_version_documents
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
