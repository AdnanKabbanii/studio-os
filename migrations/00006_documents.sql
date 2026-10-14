-- +goose Up
CREATE TABLE documents (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    project_id uuid REFERENCES projects (id) ON DELETE RESTRICT,
    kind text NOT NULL,
    title text NOT NULL,
    language text,
    archived_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT documents_kind_check CHECK (kind IN ('sop', 'template', 'brief', 'drawing', 'render', 'contract', 'other')),
    CONSTRAINT documents_scope_check CHECK ((kind IN ('sop', 'template')) = (project_id IS NULL)),
    CONSTRAINT documents_title_check CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT documents_language_check CHECK (language IN ('ar', 'en', 'mixed'))
);

CREATE INDEX documents_project_id_idx ON documents (project_id);

CREATE TRIGGER documents_set_updated_at BEFORE UPDATE ON documents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE document_versions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    document_id uuid NOT NULL REFERENCES documents (id) ON DELETE RESTRICT,
    version bigint NOT NULL,
    storage_key text NOT NULL,
    filename text NOT NULL,
    mime_type text NOT NULL,
    size_bytes bigint NOT NULL,
    sha256 text NOT NULL,
    uploaded_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    text_status text NOT NULL,
    text_unit text,
    page_count bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT document_versions_document_id_version_key UNIQUE (document_id, version),
    CONSTRAINT document_versions_storage_key_key UNIQUE (storage_key),
    CONSTRAINT document_versions_version_check CHECK (version >= 1),
    CONSTRAINT document_versions_filename_check CHECK (char_length(filename) BETWEEN 1 AND 255),
    CONSTRAINT document_versions_mime_type_check CHECK (mime_type ~ '^[a-z0-9.+-]+/[a-z0-9.+-]+$'),
    CONSTRAINT document_versions_size_bytes_check CHECK (size_bytes > 0),
    CONSTRAINT document_versions_sha256_check CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT document_versions_text_status_check CHECK (text_status IN ('extracted', 'empty', 'unsupported', 'failed')),
    CONSTRAINT document_versions_text_unit_check CHECK (text_unit IN ('page', 'slide', 'sheet', 'section')),
    CONSTRAINT document_versions_page_count_check CHECK (page_count >= 0)
);

CREATE INDEX document_versions_uploaded_by_idx ON document_versions (uploaded_by);

CREATE TRIGGER document_versions_append_only BEFORE UPDATE OR DELETE ON document_versions
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER document_versions_no_truncate BEFORE TRUNCATE ON document_versions
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

-- One row per page (or slide, sheet, section) that has text, numbered as in the original file.
CREATE TABLE document_pages (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    document_version_id uuid NOT NULL REFERENCES document_versions (id) ON DELETE RESTRICT,
    page_number bigint NOT NULL,
    text text NOT NULL,
    CONSTRAINT document_pages_page_number_check CHECK (page_number >= 1),
    CONSTRAINT document_pages_text_check CHECK (char_length(text) BETWEEN 1 AND 200000)
);

CREATE UNIQUE INDEX document_pages_document_version_id_page_number_key ON document_pages (document_version_id, page_number);

CREATE TRIGGER document_pages_append_only BEFORE UPDATE OR DELETE ON document_pages
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER document_pages_no_truncate BEFORE TRUNCATE ON document_pages
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

COMMENT ON COLUMN document_pages.text IS 'personal_data';
