-- name: CreateConversation :one
INSERT INTO conversations (owner_id, project_id, assistant_version_id)
VALUES (@owner_id, sqlc.narg(project_id), sqlc.narg(assistant_version_id))
RETURNING *;

-- name: GetConversation :one
-- project_code is empty when the chat has no project.
-- assistant_name is empty when the chat has no assistant.
SELECT c.*, coalesce(p.code::text, '')::text AS project_code, p.title AS project_title,
    av.assistant_id, coalesce(a.name, '')::text AS assistant_name
FROM conversations c
LEFT JOIN projects p ON p.id = c.project_id
LEFT JOIN assistant_versions av ON av.id = c.assistant_version_id
LEFT JOIN assistants a ON a.id = av.assistant_id
WHERE c.id = @id AND c.owner_id = @owner_id AND c.archived_at IS NULL;

-- name: LockConversation :one
SELECT * FROM conversations WHERE id = @id AND owner_id = @owner_id AND archived_at IS NULL FOR UPDATE;

-- name: ListConversations :many
-- The query matches titles and message text; the caller escapes LIKE wildcards.
SELECT c.id, c.title, c.project_id, coalesce(p.code::text, '')::text AS project_code, c.pinned_at, c.last_message_at, c.created_at,
    coalesce(a.name, '')::text AS assistant_name
FROM conversations c
LEFT JOIN projects p ON p.id = c.project_id
LEFT JOIN assistant_versions av ON av.id = c.assistant_version_id
LEFT JOIN assistants a ON a.id = av.assistant_id
WHERE c.owner_id = @owner_id AND c.archived_at IS NULL
    AND (
        sqlc.narg(query)::text IS NULL
        OR c.title ILIKE '%' || sqlc.narg(query)::text || '%'
        OR EXISTS (
            SELECT 1 FROM messages m
            WHERE m.conversation_id = c.id AND m.content ILIKE '%' || sqlc.narg(query)::text || '%'
        )
    )
ORDER BY c.last_message_at DESC, c.id
LIMIT @row_limit;

-- name: SetConversationTitle :one
UPDATE conversations SET title = @title
WHERE id = @id AND owner_id = @owner_id AND archived_at IS NULL
RETURNING *;

-- name: SetGeneratedTitle :exec
-- Never overwrites a title the person chose.
UPDATE conversations SET title = @title WHERE id = @id AND title IS NULL;

-- name: SetConversationPinned :one
UPDATE conversations
SET pinned_at = CASE WHEN @pinned::boolean THEN coalesce(pinned_at, now()) END
WHERE id = @id AND owner_id = @owner_id AND archived_at IS NULL
RETURNING *;

-- name: ArchiveConversation :one
UPDATE conversations SET archived_at = now()
WHERE id = @id AND owner_id = @owner_id AND archived_at IS NULL
RETURNING id;

-- name: TouchConversation :exec
UPDATE conversations SET last_message_at = now() WHERE id = @id;

-- name: NextMessageSeq :one
SELECT (coalesce(max(seq), 0) + 1)::bigint FROM messages WHERE conversation_id = @conversation_id;

-- name: InsertMessage :one
INSERT INTO messages (
    conversation_id, seq, role, author_id, context, content, segments, citations, status, error_code, llm_call_id
)
VALUES (
    @conversation_id, @seq, @role, sqlc.narg(author_id), sqlc.narg(context), @content,
    sqlc.narg(segments), sqlc.narg(citations), @status, sqlc.narg(error_code), sqlc.narg(llm_call_id)
)
RETURNING *;

-- name: ListMessages :many
SELECT * FROM messages WHERE conversation_id = @conversation_id ORDER BY seq LIMIT 5000;

-- name: GetMessageForFeedback :one
SELECT m.id, m.role FROM messages m
JOIN conversations c ON c.id = m.conversation_id
WHERE m.id = @id AND c.owner_id = @owner_id AND c.archived_at IS NULL;

-- name: CreateChatAttachment :one
INSERT INTO chat_attachments (
    owner_id, storage_key, filename, mime_type, size_bytes, sha256, text_status, text_unit, page_count
)
VALUES (
    @owner_id, @storage_key, @filename, @mime_type, @size_bytes, @sha256, @text_status, sqlc.narg(text_unit), @page_count
)
RETURNING *;

-- name: InsertChatAttachmentPages :copyfrom
INSERT INTO chat_attachment_pages (attachment_id, page_number, text) VALUES (@attachment_id, @page_number, @text);

-- name: BindChatAttachments :many
UPDATE chat_attachments SET message_id = @message_id
WHERE id = ANY (@ids::uuid[]) AND owner_id = @owner_id AND message_id IS NULL
RETURNING id;

-- name: GetChatAttachment :one
SELECT * FROM chat_attachments WHERE id = @id AND owner_id = @owner_id;

-- name: ListConversationAttachments :many
SELECT a.*
FROM chat_attachments a
JOIN messages m ON m.id = a.message_id
WHERE m.conversation_id = @conversation_id
ORDER BY m.seq, a.created_at, a.id;

-- name: ListAttachmentPages :many
SELECT attachment_id, page_number, text
FROM chat_attachment_pages
WHERE attachment_id = ANY (@ids::uuid[])
ORDER BY attachment_id, page_number;

-- name: UpsertFeedback :one
INSERT INTO message_feedback (message_id, user_id, rating, comment)
VALUES (@message_id, @user_id, @rating, sqlc.narg(comment))
ON CONFLICT (message_id, user_id) DO UPDATE SET rating = excluded.rating, comment = excluded.comment
RETURNING *;

-- name: ListConversationFeedback :many
SELECT f.message_id, f.rating, f.comment
FROM message_feedback f
JOIN messages m ON m.id = f.message_id
WHERE m.conversation_id = @conversation_id AND f.user_id = @user_id;
