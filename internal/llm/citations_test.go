package llm_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"studioos/platform/internal/llm"
	"studioos/platform/internal/testdb"
)

func citedReply() reply {
	body := `{"id":"msg_01","type":"message","role":"assistant","model":"claude-sonnet-5-5",
		"content":[
			{"type":"thinking","thinking":"","signature":"sig"},
			{"type":"text","text":"A brief needs dimensions","citations":[
				{"type":"content_block_location","cited_text":"Stand dimensions","document_index":0,"document_title":"Company handbook","start_block_index":1,"end_block_index":3}]},
			{"type":"text","text":" and a budget","citations":[
				{"type":"char_location","cited_text":"budget","document_index":1,"document_title":"Notes","start_char_index":0,"end_char_index":6},
				{"type":"page_location","cited_text":"Budget: SAR","document_index":2,"document_title":"Client brief","start_page_number":2,"end_page_number":4}]},
			{"type":"text","text":"."}
		],
		"stop_reason":"end_turn","stop_sequence":null,"stop_details":null,
		"usage":{"input_tokens":10,"output_tokens":5,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}`
	return reply{status: http.StatusOK, body: body}
}

func groundedRequest() llm.Request {
	return llm.Request{
		Route: pingRoute,
		Reference: []llm.Document{{
			Ref: "library:sop", Title: "Company handbook", Context: "Company library, version 2", Cite: true,
			Pages: []llm.Page{{Number: 3, Text: "Phase 01 brief intake"}, {Number: 7, Text: "Stand dimensions"}, {Number: 12, Text: "Exit criteria"}},
		}},
		Turns: []llm.Turn{
			{Role: llm.RoleUser, Text: "What does a brief need?", Documents: []llm.Document{
				{Ref: "attachment:notes", Title: "Notes", Text: "budget first", Cite: true},
				{Ref: "attachment:brief", Title: "Client brief", PDF: []byte("%PDF-1.7 brief"), Cite: true},
			}},
		},
	}
}

func TestCitationsPointAtTheCallersPages(t *testing.T) {
	pool := testdb.New(t)
	_, url := newFake(t, citedReply())
	res, err := newClient(t, url, pool, nil).Complete(context.Background(), groundedRequest())
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "A brief needs dimensions and a budget." || len(res.Segments) != 3 {
		t.Fatalf("text = %q, segments = %+v", res.Text, res.Segments)
	}
	first := res.Segments[0].Citations
	if len(first) != 1 || first[0].Ref != "library:sop" || first[0].StartPage != 7 || first[0].EndPage != 12 || first[0].CitedText != "Stand dimensions" {
		t.Errorf("content-block citation = %+v", first)
	}
	second := res.Segments[1].Citations
	if len(second) != 2 || second[0].Ref != "attachment:notes" || second[0].StartPage != 0 ||
		second[1].Ref != "attachment:brief" || second[1].StartPage != 2 || second[1].EndPage != 3 {
		t.Errorf("text and pdf citations = %+v", second)
	}
	if len(res.Segments[2].Citations) != 0 {
		t.Errorf("uncited text must have no citations: %+v", res.Segments[2])
	}
}

func TestGroundedRequestShape(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, ok("ok"))
	req := groundedRequest()
	req.Turns = append(req.Turns,
		llm.Turn{Role: llm.RoleAssistant, Text: "It needs dimensions."},
		llm.Turn{Role: llm.RoleUser, Text: "And this photo?", Images: []llm.Image{{MediaType: "image/png", Data: []byte("\x89PNG")}}},
	)
	req.CacheConversation = true
	if _, err := newClient(t, url, pool, nil).Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	body := fake.body(t, 0)
	msgs, _ := body["messages"].([]any)
	first, _ := msgs[0].(map[string]any)["content"].([]any)
	sop, _ := first[0].(map[string]any)
	source, _ := sop["source"].(map[string]any)
	pages, _ := source["content"].([]any)
	if source["type"] != "content" || len(pages) != 3 || sop["context"] != "Company library, version 2" || sop["cache_control"] == nil {
		t.Errorf("library document = %v", sop)
	}
	if cit, _ := sop["citations"].(map[string]any); cit["enabled"] != true {
		t.Errorf("citations must be enabled: %v", sop["citations"])
	}
	pdf, _ := first[2].(map[string]any)["source"].(map[string]any)
	if pdf["type"] != "base64" || pdf["media_type"] != "application/pdf" {
		t.Errorf("pdf source = %v", pdf)
	}
	last, _ := msgs[2].(map[string]any)["content"].([]any)
	img, _ := last[0].(map[string]any)
	if img["type"] != "image" || last[len(last)-1].(map[string]any)["cache_control"] == nil {
		t.Errorf("final turn = %v", last)
	}
	if sys, _ := body["system"].([]any); sys[0].(map[string]any)["cache_control"] != nil {
		t.Error("with reference documents the breakpoint belongs on the last document, not the system prompt")
	}
}

func TestContentRulesAreEnforced(t *testing.T) {
	pool := testdb.New(t)
	fake, url := newFake(t, ok("ok"))
	c := newClient(t, url, pool, nil)
	user := func(docs []llm.Document, imgs []llm.Image) llm.Request {
		return llm.Request{Route: pingRoute, Turns: []llm.Turn{{Role: llm.RoleUser, Text: "x", Documents: docs, Images: imgs}}}
	}
	breaks := llm.Request{Route: pingRoute, CacheConversation: true, Turns: []llm.Turn{llm.UserTurn("x")}}
	for i := range 4 {
		breaks.Reference = append(breaks.Reference, llm.Document{Title: string(rune('a' + i)), Text: "t", CacheBreak: true})
	}
	for name, req := range map[string]llm.Request{
		"two sources":       user([]llm.Document{{Title: "x", Text: "a", Pages: []llm.Page{{Number: 1, Text: "b"}}}}, nil),
		"no source":         user([]llm.Document{{Title: "x"}}, nil),
		"blank page":        user([]llm.Document{{Title: "x", Pages: []llm.Page{{Number: 1, Text: " "}}}}, nil),
		"svg image":         user(nil, []llm.Image{{MediaType: "image/svg+xml", Data: []byte("<svg/>")}}),
		"empty image":       user(nil, []llm.Image{{MediaType: "image/png"}}),
		"too many breaks":   breaks,
		"assistant picture": {Route: pingRoute, Turns: []llm.Turn{llm.UserTurn("a"), {Role: llm.RoleAssistant, Images: []llm.Image{{MediaType: "image/png", Data: []byte("x")}}}, llm.UserTurn("b")}},
	} {
		if _, err := c.Complete(context.Background(), req); !errors.Is(err, llm.ErrInvalidRequest) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if fake.count() != 0 {
		t.Error("invalid content must not reach Claude")
	}
}
