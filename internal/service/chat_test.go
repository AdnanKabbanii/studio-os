package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"studioos/platform/internal/blob"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
	"studioos/platform/internal/testfiles"
)

type fakeClaude struct {
	mu      sync.Mutex
	bodies  []map[string]any
	answer  func(n int) (status int, body string)
	release chan struct{}
	arrived chan struct{}
}

func sseBody(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		var probe struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(e), &probe)
		b.WriteString("event: " + probe.Type + "\ndata: " + e + "\n\n")
	}
	return b.String()
}

const (
	evStart  = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":120,"output_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`
	evBlock  = `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"","citations":[]}}`
	evCite   = `{"type":"content_block_delta","index":0,"delta":{"type":"citations_delta","citation":{"type":"content_block_location","cited_text":"Exit criteria brief complete","document_index":0,"document_title":"Company handbook","start_block_index":1,"end_block_index":2}}}`
	evText1  = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"A phase closes when "}}`
	evText2  = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"the brief is complete."}}`
	evStop   = `{"type":"content_block_stop","index":0}`
	evDelta  = `{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null,"stop_details":null},"usage":{"output_tokens":24}}`
	evEnd    = `{"type":"message_stop"}`
	evFailed = `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`
)

func citedAnswer() (int, string) {
	return http.StatusOK, sseBody(evStart, evBlock, evText1, evCite, evText2, evStop, evDelta, evEnd)
}

func titleAnswer() (int, string) {
	return http.StatusOK, `{"id":"msg_t","type":"message","role":"assistant","model":"claude-sonnet-5-5",
		"content":[{"type":"text","text":"\"Handbook exit criteria.\""}],"stop_reason":"end_turn","stop_sequence":null,"stop_details":null,
		"usage":{"input_tokens":30,"output_tokens":6,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
}

func (f *fakeClaude) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	if r.URL.Path == "/v1/messages/count_tokens" {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"input_tokens":9}`)
		return
	}
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	f.mu.Lock()
	n := len(f.bodies)
	f.bodies = append(f.bodies, body)
	answer := f.answer
	f.mu.Unlock()
	if f.arrived != nil {
		select {
		case f.arrived <- struct{}{}:
		default:
		}
	}
	if f.release != nil {
		<-f.release
	}
	status, out := citedAnswer()
	switch {
	case answer != nil:
		status, out = answer(n)
	case body["stream"] != true:
		status, out = titleAnswer()
	}
	if strings.HasPrefix(out, "event:") {
		w.Header().Set("Content-Type", "text/event-stream")
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	w.Header().Set("request-id", "req_fake")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, out)
}

func (f *fakeClaude) body(i int) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[i]
}

func (f *fakeClaude) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.bodies)
}

type chatEnv struct {
	pool         *pgxpool.Pool
	svc          *service.Service
	claude       *fakeClaude
	admin, other domain.Actor
	sopID        uuid.UUID
}

func newChatEnv(t *testing.T) *chatEnv {
	t.Helper()
	ctx := context.Background()
	pool := testdb.New(t)
	blobs, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	claude := &fakeClaude{}
	srv := httptest.NewServer(http.HandlerFunc(claude.serve))
	t.Cleanup(srv.Close)
	client, err := llm.New(llm.Config{APIKey: "test", BaseURL: srv.URL, Model: "claude-sonnet-5-5", Timeout: 20 * time.Second}, pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(pool, service.WithBlobs(blobs), service.WithLLM(client))
	admin, err := svc.EnsureDevUser(ctx, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	o, err := store.New(pool).UpsertUserByEmail(ctx, store.UpsertUserByEmailParams{Email: "other@example.test", DisplayName: "Other", Role: domain.RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	pdf := testfiles.PDF("Phase 01 Brief intake", "Exit criteria brief complete")
	sop, err := svc.CreateDocument(ctx, admin, service.NewDocument{
		Kind: domain.DocumentKindSOP, Title: "Company handbook",
		File: service.FileUpload{Filename: "handbook.pdf", Size: int64(len(pdf)), Content: bytes.NewReader(pdf)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sop.Versions[0].TextStatus != domain.TextExtracted || sop.Versions[0].PageCount != 2 {
		t.Fatalf("the SOP text must be extracted: %+v", sop.Versions[0])
	}
	return &chatEnv{pool: pool, svc: svc, claude: claude, admin: admin, other: domain.Actor{UserID: o.ID, Role: o.Role}, sopID: sop.ID}
}

type answered struct {
	service.ReplyResult
	Title *string
}

// ask sends a message and answers it the way the reply endpoint does, titling the chat when asked to.
func (e *chatEnv) ask(t *testing.T, conv *uuid.UUID, text string) (store.Conversation, answered, string) {
	t.Helper()
	c, _, err := e.svc.SendMessage(context.Background(), e.admin, service.SendMessage{ConversationID: conv, Content: text})
	if err != nil {
		t.Fatal(err)
	}
	var streamed strings.Builder
	res := answered{ReplyResult: e.svc.Reply(context.Background(), e.admin, c.ID, func(s string) error {
		streamed.WriteString(s)
		return nil
	})}
	if res.NeedsTitle {
		res.Title = e.svc.TitleChat(context.Background(), e.admin, c.ID)
	}
	return c, res, streamed.String()
}

func TestChatAnswersFromTheLibraryWithCitations(t *testing.T) {
	e := newChatEnv(t)
	conv, res, streamed := e.ask(t, nil, "What are the exit criteria for phase 01?")
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if streamed != "A phase closes when the brief is complete." || res.Message == nil || res.Message.Content != streamed {
		t.Fatalf("streamed %q, saved %+v", streamed, res.Message)
	}
	var cites []map[string]any
	if err := json.Unmarshal(res.Message.Citations, &cites); err != nil || len(cites) != 1 {
		t.Fatalf("citations = %s (%v)", res.Message.Citations, err)
	}
	c := cites[0]
	if c["source"] != "library" || c["document_id"] != e.sopID.String() || c["start_page"] != float64(2) || c["unit"] != "page" || c["n"] != float64(1) {
		t.Errorf("citation = %v", c)
	}
	if res.Title == nil || *res.Title != "Handbook exit criteria" {
		t.Errorf("title = %v", res.Title)
	}

	answer := e.claude.body(0)
	msgs, _ := answer["messages"].([]any)
	first, _ := msgs[0].(map[string]any)["content"].([]any)
	sop, _ := first[0].(map[string]any)
	if sop["type"] != "document" || sop["title"] != "Company handbook" || !strings.HasPrefix(sop["context"].(string), "Company library · sop · version 1") {
		t.Errorf("library document = %v", sop)
	}
	question, _ := first[len(first)-1].(map[string]any)
	text, _ := question["text"].(string)
	if !strings.HasPrefix(text, "<context>Asked by Local Developer (admin) on ") || !strings.HasSuffix(text, "What are the exit criteria for phase 01?") {
		t.Errorf("question = %q", text)
	}
	if question["cache_control"] == nil {
		t.Error("the conversation so far must be cached for the next turn")
	}
	if sys := answer["system"].([]any)[0].(map[string]any)["text"].(string); !strings.Contains(sys, "Studio OS") {
		t.Error("the system prompt must come from prompts/chat/system.md")
	}

	full, err := e.svc.GetConversation(context.Background(), e.admin, conv.ID)
	if err != nil || len(full.Messages) != 2 || full.Title == nil {
		t.Fatalf("conversation = %+v, %v", full, err)
	}
	var calls int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM llm_calls WHERE actor_id = $1", e.admin.UserID).Scan(&calls); err != nil || calls != 2 {
		t.Errorf("answer and title must both be logged to the person: %d, %v", calls, err)
	}
}

func TestFollowUpsReplayTheConversationExactly(t *testing.T) {
	e := newChatEnv(t)
	conv, _, _ := e.ask(t, nil, "First question")
	_, res, _ := e.ask(t, &conv.ID, "Second question")
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	firstCall, followUp := e.claude.body(0), e.claude.body(2)
	before := firstCall["messages"].([]any)[0].(map[string]any)["content"].([]any)
	after := followUp["messages"].([]any)
	again := after[0].(map[string]any)["content"].([]any)
	if a, b := lastText(before), lastText(again); a != b {
		t.Errorf("the first turn changed between calls:\n%q\n%q", a, b)
	}
	if len(after) != 3 || after[1].(map[string]any)["role"] != "assistant" {
		t.Errorf("follow-up turns = %d", len(after))
	}
	if res.Title != nil {
		t.Error("a chat is titled once")
	}
}

func lastText(blocks []any) string {
	b, _ := blocks[len(blocks)-1].(map[string]any)
	s, _ := b["text"].(string)
	return s
}

func TestReplyRules(t *testing.T) {
	e := newChatEnv(t)
	conv, _, _ := e.ask(t, nil, "Hello")
	if res := e.svc.Reply(context.Background(), e.admin, conv.ID, func(string) error { return nil }); !errors.Is(res.Err, service.ErrNothingToAnswer) {
		t.Errorf("answering twice: %v", res.Err)
	}

	e.claude.release, e.claude.arrived = make(chan struct{}), make(chan struct{}, 1)
	if _, _, err := e.svc.SendMessage(context.Background(), e.admin, service.SendMessage{ConversationID: &conv.ID, Content: "Next"}); err != nil {
		t.Fatal(err)
	}
	done := make(chan service.ReplyResult)
	go func() { done <- e.svc.Reply(context.Background(), e.admin, conv.ID, func(string) error { return nil }) }()
	<-e.claude.arrived
	if res := e.svc.Reply(context.Background(), e.admin, conv.ID, func(string) error { return nil }); !errors.Is(res.Err, service.ErrReplyInProgress) {
		t.Errorf("a second writer: %v", res.Err)
	}
	if _, _, err := e.svc.SendMessage(context.Background(), e.admin, service.SendMessage{ConversationID: &conv.ID, Content: "More"}); !errors.Is(err, service.ErrReplyInProgress) {
		t.Errorf("sending while an answer is written: %v", err)
	}
	close(e.claude.release)
	if res := <-done; res.Err != nil {
		t.Error(res.Err)
	}
}

func TestFailedRepliesKeepWhatWasWritten(t *testing.T) {
	e := newChatEnv(t)
	e.claude.answer = func(n int) (int, string) {
		if n == 0 {
			return 529, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`
		}
		return http.StatusOK, sseBody(evStart, evBlock, evText1, evFailed)
	}
	conv, res, _ := e.ask(t, nil, "Hi")
	var le *llm.Error
	if !errors.As(res.Err, &le) || le.Code != llm.CodeOverloaded || res.Message != nil || res.NeedsTitle {
		t.Fatalf("an answer with no text saves nothing and names nothing: %v %+v", res.Err, res.Message)
	}
	partial := e.svc.Reply(context.Background(), e.admin, conv.ID, func(string) error { return nil })
	if partial.Message == nil || partial.Message.Content != "A phase closes when " || partial.Message.Status != domain.MessageFailed || *partial.Message.ErrorCode != "overloaded" {
		t.Fatalf("partial answer = %+v, %v", partial.Message, partial.Err)
	}

	e.claude.answer = nil
	gone := errors.New("browser closed")
	_, _, err := e.svc.SendMessage(context.Background(), e.admin, service.SendMessage{ConversationID: &conv.ID, Content: "Again"})
	if err != nil {
		t.Fatal(err)
	}
	stopped := e.svc.Reply(context.Background(), e.admin, conv.ID, func(string) error { return gone })
	if stopped.Message == nil || stopped.Message.Status != domain.MessageStopped || !stopped.NeedsTitle {
		t.Fatalf("a stopped answer is saved as stopped, and the chat still gets a name: %+v", stopped)
	}

	left, cancel := context.WithCancel(context.Background())
	cancel()
	if title := e.svc.TitleChat(left, e.admin, conv.ID); title == nil || *title != "Handbook exit criteria" {
		t.Errorf("the title is written even after the person has left: %v", title)
	}
	if again := e.svc.TitleChat(context.Background(), e.admin, conv.ID); again != nil {
		t.Error("a chat is titled once")
	}
}

func TestChatsArePrivateAndSearchable(t *testing.T) {
	e := newChatEnv(t)
	ctx := context.Background()
	conv, _, _ := e.ask(t, nil, "Where is the RAFAL brief checklist?")
	if _, err := e.svc.GetConversation(ctx, e.other, conv.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("someone else's chat: %v", err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.other, service.SendMessage{ConversationID: &conv.ID, Content: "x"}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("writing into someone else's chat: %v", err)
	}
	if list, _ := e.svc.ListConversations(ctx, e.other, ""); len(list) != 0 {
		t.Errorf("others see no chats: %v", list)
	}
	for q, want := range map[string]int{"rafal": 1, "exit criteria": 1, "100%": 0, "nothing like this": 0} {
		list, err := e.svc.ListConversations(ctx, e.admin, q)
		if err != nil || len(list) != want {
			t.Errorf("search %q = %d results (%v), want %d", q, len(list), err, want)
		}
	}

	if _, err := e.svc.RenameConversation(ctx, e.admin, conv.ID, "  RAFAL checklist "); err != nil {
		t.Fatal(err)
	}
	pinned, err := e.svc.PinConversation(ctx, e.admin, conv.ID, true)
	if err != nil || pinned.PinnedAt == nil || pinned.Title == nil || *pinned.Title != "RAFAL checklist" {
		t.Fatalf("pin = %+v, %v", pinned, err)
	}
	if err := e.svc.ArchiveConversation(ctx, e.admin, conv.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.ListConversations(ctx, e.admin, ""); len(list) != 0 {
		t.Error("archived chats leave the list")
	}
}

func TestAttachmentsReachTheAssistant(t *testing.T) {
	e := newChatEnv(t)
	ctx := context.Background()
	brief := testfiles.PDF("Client brief: stand 6 by 9 metres")
	a, err := e.svc.UploadChatAttachment(ctx, e.admin, service.FileUpload{Filename: "brief.pdf", Size: int64(len(brief)), Content: bytes.NewReader(brief)})
	if err != nil || a.TextStatus != domain.TextExtracted {
		t.Fatalf("upload = %+v, %v", a, err)
	}
	dwg := []byte("AC1032 drawing")
	d, err := e.svc.UploadChatAttachment(ctx, e.admin, service.FileUpload{Filename: "plan.dwg", Size: int64(len(dwg)), Content: bytes.NewReader(dwg)})
	if err != nil || d.TextStatus != domain.TextUnsupported {
		t.Fatalf("drawing = %+v, %v", d, err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.other, service.SendMessage{Content: "steal", AttachmentIDs: []uuid.UUID{a.ID}}); fieldOf(err) != "attachment_ids" {
		t.Errorf("someone else's attachment: %v", err)
	}
	conv, msg, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{AttachmentIDs: []uuid.UUID{a.ID, d.ID}})
	if err != nil || msg.Content != "" {
		t.Fatalf("a message can be only files: %v", err)
	}
	if res := e.svc.Reply(ctx, e.admin, conv.ID, func(string) error { return nil }); res.Err != nil {
		t.Fatal(res.Err)
	}
	blocks := e.claude.body(e.claude.count() - 1)["messages"].([]any)[0].(map[string]any)["content"].([]any)
	var sawPDF bool
	for _, b := range blocks {
		m := b.(map[string]any)
		if src, _ := m["source"].(map[string]any); m["title"] == "brief.pdf" && src["type"] == "base64" {
			sawPDF = true
		}
	}
	if text := lastText(blocks); !sawPDF || !strings.Contains(text, `"plan.dwg": you can't read it`) {
		t.Errorf("pdf sent = %v, note = %q", sawPDF, text)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{ConversationID: &conv.ID, AttachmentIDs: []uuid.UUID{a.ID}}); fieldOf(err) != "attachment_ids" {
		t.Errorf("an attachment belongs to one message: %v", err)
	}
}

func TestChatLimitsAndFeedback(t *testing.T) {
	e := newChatEnv(t)
	ctx := context.Background()
	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{Content: "   "}); fieldOf(err) != "content" {
		t.Errorf("empty message: %v", err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{Content: strings.Repeat("x", 20_001)}); fieldOf(err) != "content" {
		t.Errorf("long message: %v", err)
	}
	conv, res, _ := e.ask(t, nil, "Rate me")
	if err := e.svc.RateMessage(ctx, e.admin, res.Message.ID, domain.RatingDown, ptr("Wrong phase")); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RateMessage(ctx, e.admin, res.Message.ID, domain.RatingUp, nil); err != nil {
		t.Fatal(err)
	}
	full, _ := e.svc.GetConversation(ctx, e.admin, conv.ID)
	if len(full.Feedback) != 1 || full.Feedback[0].Rating != domain.RatingUp {
		t.Errorf("feedback is one rating per person, latest wins: %+v", full.Feedback)
	}
	if err := e.svc.RateMessage(ctx, e.admin, full.Messages[0].ID, domain.RatingUp, nil); fieldOf(err) != "message" {
		t.Errorf("rating your own question: %v", err)
	}
	if err := e.svc.RateMessage(ctx, e.other, res.Message.ID, domain.RatingUp, nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("rating someone else's chat: %v", err)
	}

	var limited bool
	for range 12 {
		if _, _, err := e.svc.SendMessage(ctx, e.other, service.SendMessage{Content: "spam"}); errors.Is(err, domain.ErrRateLimited) {
			limited = true
			break
		}
	}
	if !limited {
		t.Error("a burst of messages must hit the per-person limit")
	}
}

func ptr(s string) *string { return &s }
