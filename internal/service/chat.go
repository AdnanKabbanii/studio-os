package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/store"
	"studioos/platform/prompts"
)

const (
	maxMessageRunes       = 20_000
	maxAttachmentsPerTurn = 10
	maxConversations      = 300
	titleInputRunes       = 2_000
	messagesPerUserBurst  = 8
	messageEveryPerUser   = 4 * time.Second
	chatMaxTokens         = 16_000
	saveTimeout           = 10 * time.Second
	titleTimeout          = 30 * time.Second
)

var (
	ErrLLMUnavailable  = errors.New("the assistant isn't configured")
	ErrReplyInProgress = errors.New("an answer is already being written in this chat")
	ErrNothingToAnswer = errors.New("the last message already has an answer")
)

var (
	titleRoute = llm.Route{Name: "chat.title", System: prompts.ChatTitle, Effort: domain.EffortLow, MaxTokens: 1_024}
)

// chatRoute is the chat's route for an organisation: its name is part of the system prompt, which is stable until an admin renames it.
func chatRoute(organisation string) llm.Route {
	return llm.Route{Name: "chat.answer", System: prompts.ChatSystem(organisation), Effort: domain.EffortMedium, MaxTokens: chatMaxTokens}
}

// chatState is per process: one writer per conversation, and a gentle per-person rate limit.
type chatState struct {
	mu       sync.Mutex
	replying map[uuid.UUID]bool
	limits   map[uuid.UUID]*rate.Limiter
}

func (c *chatState) allow(user uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limits == nil {
		c.limits = map[uuid.UUID]*rate.Limiter{}
	}
	l, ok := c.limits[user]
	if !ok {
		l = rate.NewLimiter(rate.Every(messageEveryPerUser), messagesPerUserBurst)
		c.limits[user] = l
	}
	return l.Allow()
}

func (c *chatState) busy(conversation uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.replying[conversation]
}

func (c *chatState) start(conversation uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.replying == nil {
		c.replying = map[uuid.UUID]bool{}
	}
	if c.replying[conversation] {
		return false
	}
	c.replying[conversation] = true
	return true
}

func (c *chatState) finish(conversation uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.replying, conversation)
}

type SendMessage struct {
	ConversationID *uuid.UUID
	ProjectCode    *domain.ProjectCode
	// AssistantID starts a new chat with an assistant; a chat's assistant never changes.
	AssistantID   *uuid.UUID
	Content       string
	AttachmentIDs []uuid.UUID
}

type Conversation struct {
	store.GetConversationRow
	Messages    []store.Message
	Attachments []store.ChatAttachment
	Feedback    []store.ListConversationFeedbackRow
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (s *Service) ListConversations(ctx context.Context, actor domain.Actor, query string) ([]store.ListConversationsRow, error) {
	var q *string
	if query = strings.TrimSpace(query); query != "" {
		escaped := escapeLike(query)
		q = &escaped
	}
	rows, err := store.New(s.pool).ListConversations(ctx, store.ListConversationsParams{OwnerID: actor.UserID, Query: q, RowLimit: maxConversations})
	return rows, store.Classify(err)
}

func (s *Service) GetConversation(ctx context.Context, actor domain.Actor, id uuid.UUID) (Conversation, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return Conversation{}, err
	}
	defer release()
	c, err := q.GetConversation(ctx, store.GetConversationParams{ID: id, OwnerID: actor.UserID})
	if err != nil {
		return Conversation{}, store.Classify(err)
	}
	out := Conversation{GetConversationRow: c}
	if out.Messages, err = q.ListMessages(ctx, id); err != nil {
		return Conversation{}, store.Classify(err)
	}
	if out.Attachments, err = q.ListConversationAttachments(ctx, id); err != nil {
		return Conversation{}, store.Classify(err)
	}
	if out.Feedback, err = q.ListConversationFeedback(ctx, store.ListConversationFeedbackParams{ConversationID: id, UserID: actor.UserID}); err != nil {
		return Conversation{}, store.Classify(err)
	}
	return out, nil
}

func (s *Service) RenameConversation(ctx context.Context, actor domain.Actor, id uuid.UUID, title string) (store.Conversation, error) {
	clean, err := domain.CleanText("title", title, 200)
	if err != nil {
		return store.Conversation{}, err
	}
	c, err := store.New(s.pool).SetConversationTitle(ctx, store.SetConversationTitleParams{ID: id, OwnerID: actor.UserID, Title: &clean})
	return c, store.Classify(err)
}

func (s *Service) PinConversation(ctx context.Context, actor domain.Actor, id uuid.UUID, pinned bool) (store.Conversation, error) {
	c, err := store.New(s.pool).SetConversationPinned(ctx, store.SetConversationPinnedParams{ID: id, OwnerID: actor.UserID, Pinned: pinned})
	return c, store.Classify(err)
}

// Archiving hides a chat from its owner; nothing is deleted.
func (s *Service) ArchiveConversation(ctx context.Context, actor domain.Actor, id uuid.UUID) error {
	if s.chat.busy(id) {
		return ErrReplyInProgress
	}
	_, err := store.New(s.pool).ArchiveConversation(ctx, store.ArchiveConversationParams{ID: id, OwnerID: actor.UserID})
	return store.Classify(err)
}

// SendMessage saves the person's message; Reply then writes the answer. Two steps, so a dropped
// connection never loses what the person wrote.
func (s *Service) SendMessage(ctx context.Context, actor domain.Actor, in SendMessage) (store.Conversation, store.Message, error) {
	content := strings.TrimSpace(in.Content)
	switch {
	case content == "" && len(in.AttachmentIDs) == 0:
		return store.Conversation{}, store.Message{}, &domain.FieldError{Field: "content", Reason: "write a message or attach a file"}
	case utf8.RuneCountInString(content) > maxMessageRunes:
		return store.Conversation{}, store.Message{}, &domain.FieldError{Field: "content", Reason: "the message is too long"}
	case len(in.AttachmentIDs) > maxAttachmentsPerTurn:
		return store.Conversation{}, store.Message{}, &domain.FieldError{Field: "attachment_ids", Reason: "attach at most 10 files"}
	case in.ConversationID != nil && in.AssistantID != nil:
		return store.Conversation{}, store.Message{}, &domain.FieldError{Field: "assistant_id", Reason: "a chat keeps the assistant it started with"}
	case in.ConversationID != nil && s.chat.busy(*in.ConversationID):
		return store.Conversation{}, store.Message{}, ErrReplyInProgress
	case !s.chat.allow(actor.UserID):
		return store.Conversation{}, store.Message{}, domain.ErrRateLimited
	}
	if err := s.checkSpending(ctx, actor); err != nil {
		return store.Conversation{}, store.Message{}, err
	}

	var projectID *uuid.UUID
	if in.ConversationID == nil && in.ProjectCode != nil {
		p, err := s.GetProject(ctx, *in.ProjectCode)
		if err != nil {
			return store.Conversation{}, store.Message{}, err
		}
		projectID = &p.ID
	}
	var versionID *uuid.UUID
	if in.AssistantID != nil {
		a, err := s.GetAssistant(ctx, actor, *in.AssistantID)
		if errors.Is(err, domain.ErrNotFound) {
			return store.Conversation{}, store.Message{}, &domain.FieldError{Field: "assistant_id", Reason: "this assistant isn't available to you"}
		}
		if err != nil {
			return store.Conversation{}, store.Message{}, err
		}
		if a.ArchivedAt != nil {
			return store.Conversation{}, store.Message{}, &domain.FieldError{Field: "assistant_id", Reason: "this assistant has been archived"}
		}
		versionID = &a.Version.ID
	}

	settings, err := s.Settings(ctx)
	if err != nil {
		return store.Conversation{}, store.Message{}, err
	}
	var conv store.Conversation
	var msg store.Message
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		var err error
		if in.ConversationID == nil {
			conv, err = q.CreateConversation(ctx, store.CreateConversationParams{OwnerID: actor.UserID, ProjectID: projectID, AssistantVersionID: versionID})
		} else {
			conv, err = q.LockConversation(ctx, store.LockConversationParams{ID: *in.ConversationID, OwnerID: actor.UserID})
		}
		if err != nil {
			return err
		}
		contextLine, err := contextLine(ctx, q, actor, settings, s.now(), conv.ProjectID)
		if err != nil {
			return err
		}
		seq, err := q.NextMessageSeq(ctx, conv.ID)
		if err != nil {
			return err
		}
		msg, err = q.InsertMessage(ctx, store.InsertMessageParams{
			ConversationID: conv.ID, Seq: seq, Role: domain.MessageUser, AuthorID: &actor.UserID,
			Context: &contextLine, Content: content, Status: domain.MessageComplete,
		})
		if err != nil {
			return err
		}
		if len(in.AttachmentIDs) > 0 {
			bound, err := q.BindChatAttachments(ctx, store.BindChatAttachmentsParams{MessageID: &msg.ID, Ids: in.AttachmentIDs, OwnerID: actor.UserID})
			if err != nil {
				return err
			}
			if len(bound) != len(in.AttachmentIDs) {
				return &domain.FieldError{Field: "attachment_ids", Reason: "an attachment is missing or already sent"}
			}
		}
		if err := q.TouchConversation(ctx, conv.ID); err != nil {
			return err
		}
		if in.ConversationID == nil {
			return record(ctx, q, actor, auditEntry{
				action: "conversation.created", entityType: "conversation", entityID: conv.ID, projectID: projectID,
				after: map[string]any{"assistant_version_id": versionID},
			})
		}
		return nil
	})
	if err != nil {
		return store.Conversation{}, store.Message{}, store.Classify(err)
	}
	return conv, msg, nil
}

// The context line is stored with the message and replayed verbatim, so the cached history never changes.
func contextLine(ctx context.Context, q *store.Queries, actor domain.Actor, settings domain.Settings, now time.Time, projectID *uuid.UUID) (string, error) {
	who, err := q.GetUserProfile(ctx, actor.UserID)
	if err != nil {
		return "", err
	}
	role := string(who.Role)
	if who.DepartmentName != nil {
		role += ", " + *who.DepartmentName
	}
	line := fmt.Sprintf("Asked by %s (%s) on %s (%s).", who.DisplayName, role, now.In(settings.Location()).Format("Monday 2 January 2006 at 15:04"), settings.Timezone)
	if projectID != nil {
		p, err := q.GetProjectContext(ctx, *projectID)
		if err != nil {
			return "", err
		}
		line += fmt.Sprintf(" Project %s %q: unit %s, phase %s, status %s", p.Code, p.Title, p.UnitName, p.PhaseName, p.Status)
		if p.ClientName != nil {
			line += ", client " + *p.ClientName
		}
		if p.DueOn != nil {
			line += ", due " + p.DueOn.Format("2 January 2006")
		}
		line += "."
	}
	return line, nil
}

type ReplyResult struct {
	Message *store.Message
	Err     error
	// NeedsTitle is set when the chat is still untitled and the answer didn't fail; call TitleChat.
	NeedsTitle bool
}

// Reply writes the assistant's answer to the latest message, streaming text to onText as it arrives.
// It always saves what was written, even when the person leaves or the call fails part-way.
// The chat is free for its next message as soon as Reply returns.
func (s *Service) Reply(ctx context.Context, actor domain.Actor, conversationID uuid.UUID, onText func(string) error) ReplyResult {
	if s.llm == nil {
		return ReplyResult{Err: ErrLLMUnavailable}
	}
	// Every Claude call is logged against the person, wherever the call comes from.
	ctx = reqctx.WithActor(ctx, actor)
	if !s.chat.start(conversationID) {
		return ReplyResult{Err: ErrReplyInProgress}
	}
	defer s.chat.finish(conversationID)
	if err := s.checkSpending(ctx, actor); err != nil {
		return ReplyResult{Err: err}
	}

	conv, err := s.GetConversation(ctx, actor, conversationID)
	if err != nil {
		return ReplyResult{Err: err}
	}
	if len(conv.Messages) == 0 || conv.Messages[len(conv.Messages)-1].Role != domain.MessageUser {
		return ReplyResult{Err: ErrNothingToAnswer}
	}
	req, sources, err := s.buildChatRequest(ctx, conv)
	if err != nil {
		return ReplyResult{Err: err}
	}
	res, callErr := s.llm.Stream(ctx, req, onText)

	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	out := ReplyResult{Err: callErr}
	if res.Text != "" {
		msg, err := s.saveAnswer(saveCtx, conv.ID, res, callErr, sources)
		if err != nil {
			return ReplyResult{Err: err}
		}
		out.Message = &msg
	}
	status, _ := answerStatus(callErr)
	out.NeedsTitle = conv.Title == nil && status != domain.MessageFailed
	return out
}

// TitleChat names an untitled chat from its first message. It runs to completion even if the person
// has already left, and a failure only leaves the chat untitled (llm logs the call either way).
func (s *Service) TitleChat(ctx context.Context, actor domain.Actor, conversationID uuid.UUID) *string {
	if s.llm == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(reqctx.WithActor(ctx, actor)), titleTimeout)
	defer cancel()
	conv, err := s.GetConversation(ctx, actor, conversationID)
	if err != nil || conv.Title != nil || len(conv.Messages) == 0 {
		return nil
	}
	return s.generateTitle(ctx, conv)
}

func answerStatus(callErr error) (domain.MessageStatus, *string) {
	if callErr == nil {
		return domain.MessageComplete, nil
	}
	code := "failed"
	var e *llm.Error
	switch {
	case errors.As(callErr, &e) && e.Code == llm.CodeCanceled:
		return domain.MessageStopped, nil
	case errors.As(callErr, &e):
		code = string(e.Code)
	case errors.Is(callErr, llm.ErrTruncated):
		code = "truncated"
	}
	return domain.MessageFailed, &code
}

func (s *Service) saveAnswer(ctx context.Context, conversationID uuid.UUID, res llm.Result, callErr error, sources map[string]citedSource) (store.Message, error) {
	segments, citations := encodeCitations(res.Segments, sources)
	segJSON, err := json.Marshal(segments)
	if err != nil {
		return store.Message{}, fmt.Errorf("encode segments: %w", err)
	}
	citeJSON, err := json.Marshal(citations)
	if err != nil {
		return store.Message{}, fmt.Errorf("encode citations: %w", err)
	}
	status, code := answerStatus(callErr)
	var callID *uuid.UUID
	if res.CallID != uuid.Nil {
		callID = &res.CallID
	}
	var msg store.Message
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		seq, err := q.NextMessageSeq(ctx, conversationID)
		if err != nil {
			return err
		}
		msg, err = q.InsertMessage(ctx, store.InsertMessageParams{
			ConversationID: conversationID, Seq: seq, Role: domain.MessageAssistant, Content: res.Text,
			Segments: segJSON, Citations: citeJSON, Status: status, ErrorCode: code, LlmCallID: callID,
		})
		if err != nil {
			return err
		}
		return q.TouchConversation(ctx, conversationID)
	})
	return msg, store.Classify(err)
}

func (s *Service) generateTitle(ctx context.Context, conv Conversation) *string {
	first := conv.Messages[0]
	input := first.Content
	if utf8.RuneCountInString(input) > titleInputRunes {
		input = string([]rune(input)[:titleInputRunes])
	}
	if strings.TrimSpace(input) == "" {
		for _, a := range conv.Attachments {
			input += a.Filename + "\n"
		}
	}
	res, err := s.llm.Complete(ctx, llm.Request{Route: titleRoute, ProjectID: conv.ProjectID, Turns: []llm.Turn{llm.UserTurn(input)}})
	if err != nil {
		return nil
	}
	title := strings.Trim(strings.TrimSpace(strings.SplitN(res.Text, "\n", 2)[0]), `"'“”«».`)
	if title == "" {
		return nil
	}
	if utf8.RuneCountInString(title) > 80 {
		title = string([]rune(title)[:80])
	}
	if err := store.New(s.pool).SetGeneratedTitle(ctx, store.SetGeneratedTitleParams{ID: conv.ID, Title: &title}); err != nil {
		return nil
	}
	return &title
}

func (s *Service) RateMessage(ctx context.Context, actor domain.Actor, messageID uuid.UUID, rating domain.FeedbackRating, comment *string) error {
	clean, err := domain.CleanOptionalText("comment", comment, 2000)
	if err != nil {
		return err
	}
	q := store.New(s.pool)
	m, err := q.GetMessageForFeedback(ctx, store.GetMessageForFeedbackParams{ID: messageID, OwnerID: actor.UserID})
	if err != nil {
		return store.Classify(err)
	}
	if m.Role != domain.MessageAssistant {
		return &domain.FieldError{Field: "message", Reason: "only answers can be rated"}
	}
	_, err = q.UpsertFeedback(ctx, store.UpsertFeedbackParams{MessageID: messageID, UserID: actor.UserID, Rating: rating, Comment: clean})
	return store.Classify(err)
}
