package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
)

const replyHeartbeat = 15 * time.Second

type messageRoleValue domain.MessageRole

func (messageRoleValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllMessageRoles())
}

type messageStatusValue domain.MessageStatus

func (messageStatusValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllMessageStatuses())
}

type ratingValue domain.FeedbackRating

func (ratingValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllFeedbackRatings())
}

type citationSourceValue service.CitationSource

func (citationSourceValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(service.AllCitationSources())
}

type textUnitValue domain.TextUnit

func (textUnitValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllTextUnits())
}

type conversationSummaryDTO struct {
	ID            uuid.UUID `json:"id" format:"uuid"`
	Title         *string   `json:"title,omitempty" doc:"Empty until the first answer names the chat"`
	ProjectCode   *string   `json:"project_code,omitempty"`
	AssistantName *string   `json:"assistant_name,omitempty" doc:"The assistant the chat was started with, if any"`
	Pinned        bool      `json:"pinned"`
	LastMessageAt time.Time `json:"last_message_at"`
	CreatedAt     time.Time `json:"created_at"`
}

type chatAttachmentDTO struct {
	ID         uuid.UUID       `json:"id" format:"uuid"`
	Filename   string          `json:"filename"`
	MimeType   string          `json:"mime_type"`
	SizeBytes  int64           `json:"size_bytes"`
	TextStatus textStatusValue `json:"text_status"`
	PageCount  int64           `json:"page_count"`
}

type segmentDTO struct {
	Text  string `json:"text"`
	Cites []int  `json:"cites,omitempty" doc:"Citation numbers supporting this text"`
}

type citationDTO struct {
	N            int                 `json:"n"`
	Source       citationSourceValue `json:"source"`
	DocumentID   *uuid.UUID          `json:"document_id,omitempty" format:"uuid"`
	Version      int64               `json:"version,omitempty"`
	AttachmentID *uuid.UUID          `json:"attachment_id,omitempty" format:"uuid"`
	Title        string              `json:"title"`
	Unit         textUnitValue       `json:"unit,omitempty"`
	StartPage    int64               `json:"start_page,omitempty"`
	EndPage      int64               `json:"end_page,omitempty"`
	CitedText    string              `json:"cited_text"`
}

type feedbackDTO struct {
	Rating  ratingValue `json:"rating"`
	Comment *string     `json:"comment,omitempty"`
}

type messageDTO struct {
	ID          uuid.UUID           `json:"id" format:"uuid"`
	Seq         int64               `json:"seq"`
	Role        messageRoleValue    `json:"role"`
	Content     string              `json:"content"`
	Segments    []segmentDTO        `json:"segments"`
	Citations   []citationDTO       `json:"citations"`
	Status      messageStatusValue  `json:"status"`
	ErrorCode   *string             `json:"error_code,omitempty"`
	Attachments []chatAttachmentDTO `json:"attachments"`
	Feedback    *feedbackDTO        `json:"feedback,omitempty"`
	CreatedAt   time.Time           `json:"created_at"`
}

type conversationDTO struct {
	ID           uuid.UUID         `json:"id" format:"uuid"`
	Title        *string           `json:"title,omitempty"`
	ProjectCode  *string           `json:"project_code,omitempty"`
	ProjectTitle *string           `json:"project_title,omitempty"`
	Assistant    *chatAssistantDTO `json:"assistant,omitempty" doc:"The assistant the chat was started with; it never changes"`
	Pinned       bool              `json:"pinned"`
	Messages     []messageDTO      `json:"messages"`
	CreatedAt    time.Time         `json:"created_at"`
}

type chatAssistantDTO struct {
	ID   uuid.UUID `json:"id" format:"uuid"`
	Name string    `json:"name"`
}

func optionalCode(code string) *string {
	if code == "" {
		return nil
	}
	return &code
}

func toAttachmentDTO(a store.ChatAttachment) chatAttachmentDTO {
	return chatAttachmentDTO{
		ID: a.ID, Filename: a.Filename, MimeType: a.MimeType, SizeBytes: a.SizeBytes,
		TextStatus: textStatusValue(a.TextStatus), PageCount: a.PageCount,
	}
}

func toMessageDTO(m store.Message, attachments []store.ChatAttachment, fb *feedbackDTO) messageDTO {
	dto := messageDTO{
		ID: m.ID, Seq: m.Seq, Role: messageRoleValue(m.Role), Content: m.Content, Status: messageStatusValue(m.Status),
		ErrorCode: m.ErrorCode, CreatedAt: m.CreatedAt, Feedback: fb,
		Segments: []segmentDTO{}, Citations: []citationDTO{}, Attachments: make([]chatAttachmentDTO, 0, len(attachments)),
	}
	if len(m.Segments) > 0 {
		if err := json.Unmarshal(m.Segments, &dto.Segments); err != nil {
			dto.Segments = []segmentDTO{}
		}
	}
	if len(m.Citations) > 0 {
		if err := json.Unmarshal(m.Citations, &dto.Citations); err != nil {
			dto.Citations = []citationDTO{}
		}
	}
	for _, a := range attachments {
		dto.Attachments = append(dto.Attachments, toAttachmentDTO(a))
	}
	return dto
}

func toConversationDTO(c service.Conversation) conversationDTO {
	byMessage := map[uuid.UUID][]store.ChatAttachment{}
	for _, a := range c.Attachments {
		if a.MessageID != nil {
			byMessage[*a.MessageID] = append(byMessage[*a.MessageID], a)
		}
	}
	feedback := map[uuid.UUID]*feedbackDTO{}
	for _, f := range c.Feedback {
		feedback[f.MessageID] = &feedbackDTO{Rating: ratingValue(f.Rating), Comment: f.Comment}
	}
	dto := conversationDTO{
		ID: c.ID, Title: c.Title, ProjectCode: optionalCode(c.ProjectCode), ProjectTitle: c.ProjectTitle,
		Assistant: chatAssistant(c.AssistantID, c.AssistantName),
		Pinned:    c.PinnedAt != nil, CreatedAt: c.CreatedAt, Messages: make([]messageDTO, len(c.Messages)),
	}
	for i, m := range c.Messages {
		dto.Messages[i] = toMessageDTO(m, byMessage[m.ID], feedback[m.ID])
	}
	return dto
}

type listConversationsInput struct {
	Query string `query:"q" maxLength:"200" doc:"Matches chat titles and message text"`
}

type conversationListOutput struct {
	Body struct {
		Items []conversationSummaryDTO `json:"items"`
	}
}

type conversationInput struct {
	ID string `path:"id" format:"uuid"`
}

type conversationOutput struct {
	Body conversationDTO
}

type updateConversationInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Title  *string `json:"title,omitempty" minLength:"1" maxLength:"200"`
		Pinned *bool   `json:"pinned,omitempty"`
	}
}

type conversationSummaryOutput struct {
	Body conversationSummaryDTO
}

type sendMessageInput struct {
	Body struct {
		ConversationID *uuid.UUID  `json:"conversation_id,omitempty" format:"uuid" doc:"Leave empty to start a new chat"`
		ProjectCode    *string     `json:"project_code,omitempty" pattern:"^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$" doc:"For a new chat about a project"`
		AssistantID    *uuid.UUID  `json:"assistant_id,omitempty" format:"uuid" doc:"For a new chat with an assistant"`
		Content        string      `json:"content" maxLength:"20000"`
		AttachmentIDs  []uuid.UUID `json:"attachment_ids,omitempty" maxItems:"10"`
	}
}

type sendMessageOutput struct {
	Body struct {
		Conversation conversationSummaryDTO `json:"conversation"`
		Message      messageDTO             `json:"message"`
	}
}

type attachmentUploadInput struct {
	RawBody huma.MultipartFormFiles[versionForm]
}

type attachmentOutput struct {
	Body chatAttachmentDTO
}

type attachmentFileInput struct {
	ID     string `path:"id" format:"uuid"`
	Inline bool   `query:"inline"`
}

type feedbackInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Rating  ratingValue `json:"rating"`
		Comment *string     `json:"comment,omitempty" maxLength:"2000"`
	}
}

type replyInput struct {
	ID string `path:"id" format:"uuid"`
}

type replyDelta struct {
	Text string `json:"text"`
}

type replyTitle struct {
	Title string `json:"title"`
}

type replyError struct {
	Code    string `json:"code" doc:"busy, nothing_to_answer, spending_cap_reached, assistant_unavailable, refused, truncated, rate_limited, overloaded, canceled, timeout, …"`
	Message string `json:"message"`
}

type replyDone struct {
	ConversationID uuid.UUID `json:"conversation_id" format:"uuid"`
}

func summaryFrom(c store.Conversation, code, assistant string) conversationSummaryDTO {
	return conversationSummaryDTO{
		ID: c.ID, Title: c.Title, ProjectCode: optionalCode(code), AssistantName: optionalCode(assistant),
		Pinned: c.PinnedAt != nil, LastMessageAt: c.LastMessageAt, CreatedAt: c.CreatedAt,
	}
}

func chatAssistant(id *uuid.UUID, name string) *chatAssistantDTO {
	if id == nil {
		return nil
	}
	return &chatAssistantDTO{ID: *id, Name: name}
}

func (h handlers) registerChat(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-conversations", Method: http.MethodGet, Path: "/conversations",
		Summary: "Your chats, newest first", Tags: []string{"chat"},
	}, h.listConversations)
	huma.Register(api, huma.Operation{
		OperationID: "get-conversation", Method: http.MethodGet, Path: "/conversations/{id}",
		Summary: "One of your chats with every message", Tags: []string{"chat"},
	}, h.getConversation)
	huma.Register(api, huma.Operation{
		OperationID: "update-conversation", Method: http.MethodPatch, Path: "/conversations/{id}",
		Summary: "Rename or pin a chat", Tags: []string{"chat"},
	}, h.updateConversation)
	huma.Register(api, huma.Operation{
		OperationID: "archive-conversation", Method: http.MethodPost, Path: "/conversations/{id}/archive",
		Summary: "Remove a chat from your history", Tags: []string{"chat"}, DefaultStatus: http.StatusNoContent,
	}, h.archiveConversation)
	huma.Register(api, huma.Operation{
		OperationID: "send-message", Method: http.MethodPost, Path: "/chat/messages",
		Summary: "Save a message, starting a chat if needed; then call reply", Tags: []string{"chat"},
		DefaultStatus: http.StatusCreated,
	}, h.sendMessage)
	huma.Register(api, huma.Operation{
		OperationID: "upload-chat-attachment", Method: http.MethodPost, Path: "/chat/attachments",
		Summary: "Upload a file to attach to your next message", Tags: []string{"chat"},
		DefaultStatus: http.StatusCreated, BodyReadTimeout: uploadReadTimeout,
	}, h.uploadAttachment)
	huma.Register(api, huma.Operation{
		OperationID: "download-chat-attachment", Method: http.MethodGet, Path: "/chat/attachments/{id}/file",
		Summary: "Download one of your chat attachments", Tags: []string{"chat"},
	}, h.downloadAttachment)
	huma.Register(api, huma.Operation{
		OperationID: "rate-message", Method: http.MethodPut, Path: "/messages/{id}/feedback",
		Summary: "Rate an answer; a thumbs-down becomes a case for the eval set", Tags: []string{"chat"},
		DefaultStatus: http.StatusNoContent,
	}, h.rateMessage)
	sse.Register(api, huma.Operation{
		OperationID: "reply", Method: http.MethodPost, Path: "/conversations/{id}/reply",
		Summary: "Stream the assistant's answer to the latest message", Tags: []string{"chat"},
	}, map[string]any{
		"delta":   replyDelta{},
		"message": messageDTO{},
		"title":   replyTitle{},
		"error":   replyError{},
		"done":    replyDone{},
	}, h.reply)
}

func (h handlers) listConversations(ctx context.Context, in *listConversationsInput) (*conversationListOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := h.svc.ListConversations(ctx, actor, in.Query)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &conversationListOutput{}
	out.Body.Items = make([]conversationSummaryDTO, len(rows))
	for i, r := range rows {
		out.Body.Items[i] = conversationSummaryDTO{
			ID: r.ID, Title: r.Title, ProjectCode: optionalCode(r.ProjectCode), AssistantName: optionalCode(r.AssistantName),
			Pinned:        r.PinnedAt != nil,
			LastMessageAt: r.LastMessageAt, CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (h handlers) getConversation(ctx context.Context, in *conversationInput) (*conversationOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	c, err := h.svc.GetConversation(ctx, actor, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &conversationOutput{Body: toConversationDTO(c)}, nil
}

func (h handlers) updateConversation(ctx context.Context, in *updateConversationInput) (*conversationSummaryOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	var c store.Conversation
	if in.Body.Title != nil {
		if c, err = h.svc.RenameConversation(ctx, actor, id, *in.Body.Title); err != nil {
			return nil, toAPIError(ctx, err)
		}
	}
	if in.Body.Pinned != nil {
		if c, err = h.svc.PinConversation(ctx, actor, id, *in.Body.Pinned); err != nil {
			return nil, toAPIError(ctx, err)
		}
	}
	full, err := h.svc.GetConversation(ctx, actor, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if c.ID == uuid.Nil {
		c = store.Conversation{ID: full.ID, Title: full.Title, PinnedAt: full.PinnedAt, LastMessageAt: full.LastMessageAt, CreatedAt: full.CreatedAt}
	}
	return &conversationSummaryOutput{Body: summaryFrom(c, full.ProjectCode, full.AssistantName)}, nil
}

func (h handlers) archiveConversation(ctx context.Context, in *conversationInput) (*struct{}, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return nil, toAPIErrorOrNil(ctx, h.svc.ArchiveConversation(ctx, actor, id))
}

func toAPIErrorOrNil(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	return toAPIError(ctx, err)
}

func (h handlers) sendMessage(ctx context.Context, in *sendMessageInput) (*sendMessageOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	send := service.SendMessage{
		ConversationID: in.Body.ConversationID, AssistantID: in.Body.AssistantID,
		Content: in.Body.Content, AttachmentIDs: in.Body.AttachmentIDs,
	}
	if in.Body.ProjectCode != nil {
		code, err := domain.ParseProjectCode(*in.Body.ProjectCode)
		if err != nil {
			return nil, toAPIError(ctx, err)
		}
		send.ProjectCode = &code
	}
	conv, msg, err := h.svc.SendMessage(ctx, actor, send)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	full, err := h.svc.GetConversation(ctx, actor, conv.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	var attachments []store.ChatAttachment
	for _, a := range full.Attachments {
		if a.MessageID != nil && *a.MessageID == msg.ID {
			attachments = append(attachments, a)
		}
	}
	out := &sendMessageOutput{}
	out.Body.Conversation = summaryFrom(conv, full.ProjectCode, full.AssistantName)
	out.Body.Message = toMessageDTO(msg, attachments, nil)
	return out, nil
}

func (h handlers) uploadAttachment(ctx context.Context, in *attachmentUploadInput) (*attachmentOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	form := in.RawBody.Data()
	defer closeUpload(ctx, form.File)
	a, err := h.svc.UploadChatAttachment(ctx, actor, fileUpload(form.File))
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &attachmentOutput{Body: toAttachmentDTO(a)}, nil
}

func (h handlers) downloadAttachment(ctx context.Context, in *attachmentFileInput) (*huma.StreamResponse, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	a, rc, err := h.svc.OpenChatAttachment(ctx, actor, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	v := store.DocumentVersion{Filename: a.Filename, MimeType: a.MimeType}
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		defer func() { _ = rc.Close() }()
		hctx.SetHeader("Content-Type", a.MimeType)
		hctx.SetHeader("Content-Length", strconv.FormatInt(a.SizeBytes, 10))
		hctx.SetHeader("Content-Disposition", disposition(v, in.Inline))
		hctx.SetHeader("X-Content-Type-Options", "nosniff")
		hctx.SetHeader("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; style-src 'unsafe-inline'")
		hctx.SetHeader("Cache-Control", "private, no-store")
		if _, err := io.Copy(hctx.BodyWriter(), rc); err != nil {
			slog.WarnContext(ctx, "attachment download interrupted", "error", err, "attachment_id", a.ID)
		}
	}}, nil
}

func (h handlers) rateMessage(ctx context.Context, in *feedbackInput) (*struct{}, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return nil, toAPIErrorOrNil(ctx, h.svc.RateMessage(ctx, actor, id, domain.FeedbackRating(in.Body.Rating), in.Body.Comment))
}

func replyErrorFrom(err error) replyError {
	var le *llm.Error
	var refusal *llm.RefusalError
	switch {
	case errors.Is(err, service.ErrReplyInProgress):
		return replyError{Code: "busy", Message: err.Error()}
	case errors.Is(err, service.ErrNothingToAnswer):
		return replyError{Code: "nothing_to_answer", Message: err.Error()}
	case errors.Is(err, service.ErrSpendingCapReached):
		return replyError{Code: "spending_cap_reached", Message: err.Error()}
	case errors.Is(err, service.ErrLLMUnavailable), errors.Is(err, llm.ErrNotConfigured):
		return replyError{Code: "assistant_unavailable", Message: err.Error()}
	case errors.Is(err, domain.ErrNotFound):
		return replyError{Code: "not_found", Message: "chat not found"}
	case errors.As(err, &refusal):
		return replyError{Code: "refused", Message: refusal.Error()}
	case errors.Is(err, llm.ErrTruncated):
		return replyError{Code: "truncated", Message: err.Error()}
	case errors.As(err, &le):
		return replyError{Code: string(le.Code), Message: "the assistant couldn't finish"}
	}
	return replyError{Code: "internal", Message: "something went wrong"}
}

// reply streams the answer. Sends are serialised because a heartbeat runs alongside, keeping proxies
// from closing the connection while the model thinks.
func (h handlers) reply(ctx context.Context, in *replyInput, send sse.Sender) {
	var mu sync.Mutex
	emit := func(v any) error {
		mu.Lock()
		defer mu.Unlock()
		return send.Data(v)
	}
	actor, ok := reqctx.Actor(ctx)
	if !ok {
		_ = emit(replyError{Code: "unauthenticated", Message: "authentication required"})
		return
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		_ = emit(replyError{Code: "not_found", Message: "chat not found"})
		return
	}

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		t := time.NewTicker(replyHeartbeat)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				mu.Lock()
				_ = send.Comment("thinking")
				mu.Unlock()
			}
		}
	}()

	// The error goes first so the browser knows how the answer ended when its message arrives;
	// the message ends the answer, and the title follows without holding it up.
	res := h.svc.Reply(ctx, actor, id, func(text string) error { return emit(replyDelta{Text: text}) })
	if res.Err != nil {
		_ = emit(replyErrorFrom(res.Err))
	}
	if res.Message != nil {
		_ = emit(toMessageDTO(*res.Message, nil, nil))
	}
	if res.NeedsTitle {
		if title := h.svc.TitleChat(ctx, actor, id); title != nil {
			_ = emit(replyTitle{Title: *title})
		}
	}
	_ = emit(replyDone{ConversationID: id})
}
