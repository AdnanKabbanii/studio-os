-- +goose Up
CREATE TABLE conversations (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    project_id uuid REFERENCES projects (id) ON DELETE RESTRICT,
    assistant_version_id uuid REFERENCES assistant_versions (id) ON DELETE RESTRICT,
    title text,
    pinned_at timestamptz,
    archived_at timestamptz,
    last_message_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversations_title_check CHECK (char_length(btrim(title)) BETWEEN 1 AND 200)
);

CREATE INDEX conversations_owner_id_idx ON conversations (owner_id, last_message_at DESC);
CREATE INDEX conversations_project_id_idx ON conversations (project_id);
CREATE INDEX conversations_assistant_version_id_idx ON conversations (assistant_version_id);
CREATE INDEX conversations_title_idx ON conversations USING gin (title gin_trgm_ops);

CREATE TRIGGER conversations_set_updated_at BEFORE UPDATE ON conversations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMENT ON COLUMN conversations.title IS 'personal_data';

-- Messages are never edited: the history sent back to the model must match what was said.
CREATE TABLE messages (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    conversation_id uuid NOT NULL REFERENCES conversations (id) ON DELETE RESTRICT,
    seq bigint NOT NULL,
    role text NOT NULL,
    author_id uuid REFERENCES users (id) ON DELETE RESTRICT,
    context text,
    content text NOT NULL,
    segments jsonb,
    citations jsonb,
    status text NOT NULL DEFAULT 'complete',
    error_code text,
    llm_call_id uuid REFERENCES llm_calls (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT messages_role_check CHECK (role IN ('user', 'assistant')),
    CONSTRAINT messages_status_check CHECK (status IN ('complete', 'stopped', 'failed')),
    CONSTRAINT messages_seq_check CHECK (seq >= 1),
    CONSTRAINT messages_author_check CHECK ((role = 'user') = (author_id IS NOT NULL)),
    CONSTRAINT messages_user_status_check CHECK (role = 'assistant' OR (status = 'complete' AND llm_call_id IS NULL)),
    CONSTRAINT messages_content_check CHECK (char_length(content) <= 200000),
    CONSTRAINT messages_context_check CHECK (char_length(context) <= 4000),
    CONSTRAINT messages_error_code_check CHECK (error_code ~ '^[a-z_]{1,64}$'),
    CONSTRAINT messages_segments_check CHECK (jsonb_typeof(segments) = 'array'),
    CONSTRAINT messages_citations_check CHECK (jsonb_typeof(citations) = 'array')
);

CREATE UNIQUE INDEX messages_conversation_id_seq_key ON messages (conversation_id, seq);
CREATE INDEX messages_author_id_idx ON messages (author_id);
CREATE INDEX messages_llm_call_id_idx ON messages (llm_call_id);
-- Chat search matches message text with ILIKE; without this index every search scans every message.
CREATE INDEX messages_content_trgm_idx ON messages USING gin (content gin_trgm_ops);

CREATE TRIGGER messages_append_only BEFORE UPDATE OR DELETE ON messages
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER messages_no_truncate BEFORE TRUNCATE ON messages
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

COMMENT ON COLUMN messages.content IS 'personal_data';
COMMENT ON COLUMN messages.context IS 'personal_data';

-- Files attached in chat: uploaded before the message is sent, then bound to it.
CREATE TABLE chat_attachments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    message_id uuid REFERENCES messages (id) ON DELETE RESTRICT,
    storage_key text NOT NULL,
    filename text NOT NULL,
    mime_type text NOT NULL,
    size_bytes bigint NOT NULL,
    sha256 text NOT NULL,
    text_status text NOT NULL,
    text_unit text,
    page_count bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chat_attachments_filename_check CHECK (char_length(filename) BETWEEN 1 AND 255),
    CONSTRAINT chat_attachments_mime_type_check CHECK (mime_type ~ '^[a-z0-9.+-]+/[a-z0-9.+-]+$'),
    CONSTRAINT chat_attachments_size_bytes_check CHECK (size_bytes > 0),
    CONSTRAINT chat_attachments_sha256_check CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    CONSTRAINT chat_attachments_text_status_check CHECK (text_status IN ('extracted', 'empty', 'unsupported', 'failed')),
    CONSTRAINT chat_attachments_text_unit_check CHECK (text_unit IN ('page', 'slide', 'sheet', 'section')),
    CONSTRAINT chat_attachments_page_count_check CHECK (page_count >= 0)
);

CREATE UNIQUE INDEX chat_attachments_storage_key_key ON chat_attachments (storage_key);
CREATE INDEX chat_attachments_owner_id_idx ON chat_attachments (owner_id);
CREATE INDEX chat_attachments_message_id_idx ON chat_attachments (message_id);

CREATE TRIGGER chat_attachments_set_updated_at BEFORE UPDATE ON chat_attachments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE chat_attachment_pages (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    attachment_id uuid NOT NULL REFERENCES chat_attachments (id) ON DELETE RESTRICT,
    page_number bigint NOT NULL,
    text text NOT NULL,
    CONSTRAINT chat_attachment_pages_page_number_check CHECK (page_number >= 1),
    CONSTRAINT chat_attachment_pages_text_check CHECK (char_length(text) BETWEEN 1 AND 200000)
);

CREATE UNIQUE INDEX chat_attachment_pages_attachment_id_page_number_key ON chat_attachment_pages (attachment_id, page_number);

CREATE TRIGGER chat_attachment_pages_append_only BEFORE UPDATE OR DELETE ON chat_attachment_pages
    FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER chat_attachment_pages_no_truncate BEFORE TRUNCATE ON chat_attachment_pages
    FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

COMMENT ON COLUMN chat_attachment_pages.text IS 'personal_data';

-- A thumbs-down is a candidate case for the evaluation set.
CREATE TABLE message_feedback (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    message_id uuid NOT NULL REFERENCES messages (id) ON DELETE RESTRICT,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    rating text NOT NULL,
    comment text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT message_feedback_rating_check CHECK (rating IN ('up', 'down')),
    CONSTRAINT message_feedback_comment_check CHECK (char_length(comment) <= 2000)
);

CREATE UNIQUE INDEX message_feedback_message_id_user_id_key ON message_feedback (message_id, user_id);
CREATE INDEX message_feedback_user_id_idx ON message_feedback (user_id);

CREATE TRIGGER message_feedback_set_updated_at BEFORE UPDATE ON message_feedback
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMENT ON COLUMN message_feedback.comment IS 'personal_data';
