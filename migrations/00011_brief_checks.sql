-- +goose Up
-- A brief template is a checklist an organisation defines for what a complete brief holds. Each change is a new
-- version, and a check keeps the version it ran against.
CREATE TABLE brief_templates (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL,
    name_ar text,
    description text NOT NULL DEFAULT '',
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT brief_templates_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    CONSTRAINT brief_templates_name_ar_check CHECK (char_length(btrim(name_ar)) BETWEEN 1 AND 120),
    CONSTRAINT brief_templates_description_check CHECK (char_length(description) <= 500)
);

CREATE UNIQUE INDEX brief_templates_name_key ON brief_templates (lower(name)) WHERE archived_at IS NULL;
CREATE INDEX brief_templates_created_by_idx ON brief_templates (created_by);

CREATE TRIGGER brief_templates_set_updated_at BEFORE UPDATE ON brief_templates
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The score must reach pass_threshold percent: above it, or at it when threshold_inclusive.
CREATE TABLE brief_template_versions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    template_id uuid NOT NULL REFERENCES brief_templates (id) ON DELETE RESTRICT,
    version bigint NOT NULL,
    pass_threshold bigint NOT NULL,
    threshold_inclusive boolean NOT NULL DEFAULT false,
    note text NOT NULL DEFAULT '',
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT brief_template_versions_version_check CHECK (version >= 1),
    CONSTRAINT brief_template_versions_pass_threshold_check CHECK (pass_threshold BETWEEN 1 AND 100),
    CONSTRAINT brief_template_versions_note_check CHECK (char_length(note) <= 500)
);

CREATE UNIQUE INDEX brief_template_versions_template_id_version_key ON brief_template_versions (template_id, version);
CREATE INDEX brief_template_versions_created_by_idx ON brief_template_versions (created_by);

CREATE TRIGGER brief_template_versions_append_only BEFORE UPDATE OR DELETE ON brief_template_versions
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER brief_template_versions_no_truncate BEFORE TRUNCATE ON brief_template_versions
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

-- asks says who can answer a missing field. applies_when is only for a field that may be not applicable: it says when
-- the field applies.
CREATE TABLE brief_template_fields (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    version_id uuid NOT NULL REFERENCES brief_template_versions (id) ON DELETE RESTRICT,
    position bigint NOT NULL,
    key text NOT NULL,
    label text NOT NULL,
    label_ar text NOT NULL,
    description text NOT NULL DEFAULT '',
    asks text NOT NULL,
    can_be_not_applicable boolean NOT NULL DEFAULT false,
    applies_when text NOT NULL DEFAULT '',
    question text NOT NULL,
    question_ar text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT brief_template_fields_position_check CHECK (position >= 1),
    CONSTRAINT brief_template_fields_key_check CHECK (key ~ '^[a-z][a-z0-9_]{0,63}$'),
    CONSTRAINT brief_template_fields_label_check CHECK (char_length(btrim(label)) BETWEEN 1 AND 200),
    CONSTRAINT brief_template_fields_label_ar_check CHECK (char_length(btrim(label_ar)) BETWEEN 1 AND 200),
    CONSTRAINT brief_template_fields_description_check CHECK (char_length(description) <= 1000),
    CONSTRAINT brief_template_fields_asks_check CHECK (asks IN ('client', 'internal')),
    CONSTRAINT brief_template_fields_applies_when_check CHECK (char_length(applies_when) <= 500 AND (can_be_not_applicable OR applies_when = '')),
    CONSTRAINT brief_template_fields_question_check CHECK (char_length(btrim(question)) BETWEEN 1 AND 1000),
    CONSTRAINT brief_template_fields_question_ar_check CHECK (char_length(btrim(question_ar)) BETWEEN 1 AND 1000)
);

CREATE UNIQUE INDEX brief_template_fields_version_id_key_key ON brief_template_fields (version_id, key);
CREATE UNIQUE INDEX brief_template_fields_version_id_position_key ON brief_template_fields (version_id, position);

CREATE TRIGGER brief_template_fields_append_only BEFORE UPDATE OR DELETE ON brief_template_fields
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER brief_template_fields_no_truncate BEFORE TRUNCATE ON brief_template_fields
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

-- A brief check fills in a template's fields from a project's documents, with quoted evidence; people review the
-- result. Nothing here passes a gate.
CREATE TABLE brief_checks (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    project_id uuid NOT NULL REFERENCES projects (id) ON DELETE RESTRICT,
    template_version_id uuid NOT NULL REFERENCES brief_template_versions (id) ON DELETE RESTRICT,
    status text NOT NULL DEFAULT 'queued',
    error_code text,
    requested_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    llm_call_id uuid REFERENCES llm_calls (id) ON DELETE RESTRICT,
    started_at timestamptz,
    finished_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT brief_checks_status_check CHECK (status IN ('queued', 'running', 'completed', 'failed')),
    CONSTRAINT brief_checks_error_code_check CHECK (error_code ~ '^[a-z_]{1,64}$'),
    CONSTRAINT brief_checks_failed_check CHECK ((status = 'failed') = (error_code IS NOT NULL)),
    CONSTRAINT brief_checks_finished_check CHECK ((status IN ('completed', 'failed')) = (finished_at IS NOT NULL)),
    CONSTRAINT brief_checks_started_check CHECK (status = 'queued' OR status = 'failed' OR started_at IS NOT NULL)
);

CREATE INDEX brief_checks_project_id_idx ON brief_checks (project_id, created_at DESC);
CREATE UNIQUE INDEX brief_checks_project_id_active_key ON brief_checks (project_id) WHERE status IN ('queued', 'running');
CREATE INDEX brief_checks_template_version_id_idx ON brief_checks (template_version_id);
CREATE INDEX brief_checks_requested_by_idx ON brief_checks (requested_by);
CREATE INDEX brief_checks_llm_call_id_idx ON brief_checks (llm_call_id);

CREATE TRIGGER brief_checks_set_updated_at BEFORE UPDATE ON brief_checks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The exact versions read, so a check can always be traced to what it saw.
CREATE TABLE brief_check_documents (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    check_id uuid NOT NULL REFERENCES brief_checks (id) ON DELETE RESTRICT,
    document_version_id uuid NOT NULL REFERENCES document_versions (id) ON DELETE RESTRICT,
    position bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT brief_check_documents_position_check CHECK (position >= 1)
);

CREATE UNIQUE INDEX brief_check_documents_check_id_document_version_id_key ON brief_check_documents (check_id, document_version_id);
CREATE UNIQUE INDEX brief_check_documents_check_id_position_key ON brief_check_documents (check_id, position);
CREATE INDEX brief_check_documents_document_version_id_idx ON brief_check_documents (document_version_id);

CREATE TRIGGER brief_check_documents_append_only BEFORE UPDATE OR DELETE ON brief_check_documents
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER brief_check_documents_no_truncate BEFORE TRUNCATE ON brief_check_documents
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

-- What the check found, field by field. Written once; people's reviews go in brief_check_reviews.
CREATE TABLE brief_check_items (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    check_id uuid NOT NULL REFERENCES brief_checks (id) ON DELETE RESTRICT,
    field_key text NOT NULL,
    position bigint NOT NULL,
    status text NOT NULL,
    value text NOT NULL DEFAULT '',
    note text NOT NULL DEFAULT '',
    question_en text NOT NULL DEFAULT '',
    question_ar text NOT NULL DEFAULT '',
    evidence jsonb NOT NULL DEFAULT '[]',
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT brief_check_items_field_key_check CHECK (field_key ~ '^[a-z][a-z0-9_]{0,63}$'),
    CONSTRAINT brief_check_items_position_check CHECK (position >= 1),
    CONSTRAINT brief_check_items_status_check CHECK (status IN ('present', 'missing', 'unclear', 'not_applicable')),
    CONSTRAINT brief_check_items_value_check CHECK (char_length(value) <= 4000),
    CONSTRAINT brief_check_items_note_check CHECK (char_length(note) <= 2000),
    CONSTRAINT brief_check_items_question_en_check CHECK (char_length(question_en) <= 2000),
    CONSTRAINT brief_check_items_question_ar_check CHECK (char_length(question_ar) <= 2000),
    CONSTRAINT brief_check_items_evidence_check CHECK (jsonb_typeof(evidence) = 'array'),
    CONSTRAINT brief_check_items_present_check CHECK (status <> 'present' OR (value <> '' AND jsonb_array_length(evidence) > 0))
);

CREATE UNIQUE INDEX brief_check_items_check_id_field_key_key ON brief_check_items (check_id, field_key);

CREATE TRIGGER brief_check_items_append_only BEFORE UPDATE OR DELETE ON brief_check_items
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER brief_check_items_no_truncate BEFORE TRUNCATE ON brief_check_items
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

COMMENT ON COLUMN brief_check_items.value IS 'personal_data';
COMMENT ON COLUMN brief_check_items.note IS 'personal_data';
COMMENT ON COLUMN brief_check_items.question_en IS 'personal_data';
COMMENT ON COLUMN brief_check_items.question_ar IS 'personal_data';
COMMENT ON COLUMN brief_check_items.evidence IS 'personal_data';

-- A person's correction of one field. The latest review of an item wins; earlier ones stay as history.
CREATE TABLE brief_check_reviews (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    item_id uuid NOT NULL REFERENCES brief_check_items (id) ON DELETE RESTRICT,
    status text NOT NULL,
    note text NOT NULL DEFAULT '',
    reviewed_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT brief_check_reviews_status_check CHECK (status IN ('present', 'missing', 'unclear', 'not_applicable')),
    CONSTRAINT brief_check_reviews_note_check CHECK (char_length(note) <= 1000)
);

CREATE INDEX brief_check_reviews_item_id_idx ON brief_check_reviews (item_id, created_at DESC);
CREATE INDEX brief_check_reviews_reviewed_by_idx ON brief_check_reviews (reviewed_by);

CREATE TRIGGER brief_check_reviews_append_only BEFORE UPDATE OR DELETE ON brief_check_reviews
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER brief_check_reviews_no_truncate BEFORE TRUNCATE ON brief_check_reviews
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

COMMENT ON COLUMN brief_check_reviews.note IS 'personal_data';
