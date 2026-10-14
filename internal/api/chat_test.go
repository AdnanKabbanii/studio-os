package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"studioos/platform/internal/api"
	"studioos/platform/internal/auth"
	"studioos/platform/internal/blob"
	"studioos/platform/internal/llm"
	"studioos/platform/internal/service"
	"studioos/platform/internal/testdb"
)

const streamedAnswer = "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"claude-sonnet-5-5\",\"content\":[],\"stop_reason\":null,\"stop_sequence\":null,\"usage\":{\"input_tokens\":10,\"output_tokens\":1}}}\n\n" +
	"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n" +
	"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello \"}}\n\n" +
	"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Sam\"}}\n\n" +
	"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n" +
	"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\",\"stop_sequence\":null,\"stop_details\":null},\"usage\":{\"output_tokens\":4}}\n\n" +
	"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"

const titleJSON = `{"id":"t","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[{"type":"text","text":"Greeting"}],"stop_reason":"end_turn","stop_sequence":null,"stop_details":null,"usage":{"input_tokens":5,"output_tokens":2}}`

func newChatServer(t *testing.T) *httptest.Server {
	t.Helper()
	claude := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), `"stream":true`) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, streamedAnswer)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, titleJSON)
	}))
	t.Cleanup(claude.Close)
	pool := testdb.New(t)
	blobs, err := blob.NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	logger := slog.New(slog.DiscardHandler)
	client, err := llm.New(llm.Config{APIKey: "test", BaseURL: claude.URL, Model: "claude-sonnet-5-5", Timeout: 20 * time.Second}, pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(pool, service.WithBlobs(blobs), service.WithLLM(client))
	actor, err := svc.EnsureDevUser(context.Background(), "chat@example.test")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(api.NewHandler(api.Deps{Service: svc, Auth: &auth.Dev{Actor: actor}, DB: pool, Logger: logger}))
	t.Cleanup(srv.Close)
	return srv
}

type sseEvent struct {
	name string
	data map[string]any
}

func readEvents(t *testing.T, url string) []sseEvent {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type %q", ct)
	}
	raw, _ := io.ReadAll(resp.Body)
	events := []sseEvent{}
	for _, chunk := range strings.Split(string(raw), "\n\n") {
		var ev sseEvent
		for _, line := range strings.Split(chunk, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				ev.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev.data)
			}
		}
		if ev.data != nil {
			if ev.name == "" {
				ev.name = "message"
			}
			events = append(events, ev)
		}
	}
	return events
}

func TestChatOverHTTP(t *testing.T) {
	srv := newChatServer(t)
	status, sent := call(t, http.MethodPost, srv.URL+"/api/chat/messages", map[string]any{"content": "Hi there"})
	if status != http.StatusCreated {
		t.Fatalf("send = %d %v", status, sent)
	}
	conv, _ := sent["conversation"].(map[string]any)
	id, _ := conv["id"].(string)

	events := readEvents(t, srv.URL+"/api/conversations/"+id+"/reply")
	var names []string
	var streamed string
	for _, e := range events {
		names = append(names, e.name)
		if e.name == "delta" {
			streamed += e.data["text"].(string)
		}
	}
	if got := strings.Join(names, ","); got != "delta,delta,message,title,done" || streamed != "Hello Sam" || len(events) < 3 {
		t.Fatalf("events = %s, streamed %q", got, streamed)
	}
	answer := events[2].data
	if answer["role"] != "assistant" || answer["content"] != "Hello Sam" || answer["status"] != "complete" {
		t.Errorf("answer = %v", answer)
	}

	again := readEvents(t, srv.URL+"/api/conversations/"+id+"/reply")
	if len(again) == 0 {
		t.Fatal("replying twice must send an error event")
	}
	if again[0].name != "error" || again[0].data["code"] != "nothing_to_answer" {
		t.Errorf("replying twice = %v", again)
	}

	_, list := call(t, http.MethodGet, srv.URL+"/api/conversations", nil)
	items, _ := list["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "Greeting" {
		t.Errorf("list = %v", list)
	}
	status, pinned := call(t, http.MethodPatch, srv.URL+"/api/conversations/"+id, map[string]any{"pinned": true, "title": "Hello chat"})
	if status != http.StatusOK || pinned["pinned"] != true || pinned["title"] != "Hello chat" {
		t.Errorf("update = %d %v", status, pinned)
	}
	_, full := call(t, http.MethodGet, srv.URL+"/api/conversations/"+id, nil)
	msgs, _ := full["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %v", full)
	}
	answerID, _ := msgs[1].(map[string]any)["id"].(string)
	if status, body := call(t, http.MethodPut, srv.URL+"/api/messages/"+answerID+"/feedback", map[string]any{"rating": "down", "comment": "Too short"}); status != http.StatusNoContent {
		t.Errorf("feedback = %d %v", status, body)
	}
	if status, _ := call(t, http.MethodPost, srv.URL+"/api/conversations/"+id+"/archive", nil); status != http.StatusNoContent {
		t.Errorf("archive = %d", status)
	}
	if status, body := call(t, http.MethodGet, srv.URL+"/api/conversations/"+id, nil); status != http.StatusNotFound {
		t.Errorf("archived chat = %d %v", status, body)
	}
	if status, body := call(t, http.MethodPost, srv.URL+"/api/chat/messages", map[string]any{"content": ""}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_content" {
		t.Errorf("empty message = %d %v", status, body)
	}
}
