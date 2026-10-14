package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"studioos/platform/internal/auth"
	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
	"studioos/platform/internal/testdb"
)

func TestAssistantsAPI(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	admin, err := service.New(pool).EnsureDevUser(ctx, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	member, err := store.New(pool).UpsertUserByEmail(ctx, store.UpsertUserByEmailParams{
		Email: "member@example.test", DisplayName: "Member", Role: domain.RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	asAdmin := newServerOn(t, pool, &auth.Dev{Actor: admin}).URL + "/api"
	asMember := newServerOn(t, pool, &auth.Dev{Actor: domain.Actor{UserID: member.ID, Role: member.Role}}).URL + "/api"

	status, body := call(t, http.MethodGet, asAdmin+"/assistant-templates", nil)
	if templates, _ := body["items"].([]any); status != http.StatusOK || len(templates) != 4 {
		t.Fatalf("templates = %d %v", status, body)
	}
	if status, _ := call(t, http.MethodGet, asMember+"/assistant-templates", nil); status != http.StatusForbidden {
		t.Errorf("a member reading templates: %d", status)
	}
	if status, body := call(t, http.MethodPost, asMember+"/assistants", map[string]any{"name": "Mine", "instructions": "x"}); status != http.StatusForbidden || body["code"] != "forbidden" {
		t.Errorf("a member creating an assistant: %d %v", status, body)
	}

	for name, tc := range map[string]struct {
		body map[string]any
		code string
	}{
		"a key with digits":           {map[string]any{"name": "Drafter", "key": "drafter_2", "instructions": "x"}, "invalid_key"},
		"selected without documents":  {map[string]any{"name": "Drafter", "instructions": "x", "knowledge": "selected"}, "invalid_document_ids"},
		"an unknown template":         {map[string]any{"name": "Drafter", "instructions": "x", "template": "nope"}, "invalid_template"},
		"no instructions":             {map[string]any{"name": "Drafter", "instructions": "  "}, "invalid_instructions"},
		"a department that isn't one": {map[string]any{"name": "Drafter", "instructions": "x", "department_ids": []string{uuid.NewString()}}, "invalid_department_ids"},
	} {
		if status, body := call(t, http.MethodPost, asAdmin+"/assistants", tc.body); status != http.StatusUnprocessableEntity || body["code"] != tc.code {
			t.Errorf("%s: %d %v", name, status, body)
		}
	}

	status, created := call(t, http.MethodPost, asAdmin+"/assistants", map[string]any{
		"template": "meeting_actions", "name": "Meeting notes to actions", "instructions": "List every action with an owner and a date.",
		"starters": []string{"Turn this transcript into actions", " "},
	})
	if status != http.StatusCreated || created["key"] != "meeting_notes_to_actions" || created["version"] != float64(1) || created["instructions"] == nil {
		t.Fatalf("create = %d %v", status, created)
	}
	if starters, _ := created["starters"].([]any); len(starters) != 1 {
		t.Errorf("blank starters are dropped: %v", created["starters"])
	}
	id, _ := created["id"].(string)
	if status, body := call(t, http.MethodPost, asAdmin+"/assistants", map[string]any{"name": "meeting notes TO actions", "key": "other_key", "instructions": "x"}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_name" {
		t.Errorf("a name already in use: %d %v", status, body)
	}

	status, seen := call(t, http.MethodGet, asMember+"/assistants/"+id, nil)
	if _, shown := seen["instructions"]; status != http.StatusOK || shown {
		t.Errorf("a member sees the assistant but not its instructions: %d %v", status, seen)
	}
	if status, _ := call(t, http.MethodGet, asMember+"/assistants/"+id+"/versions", nil); status != http.StatusForbidden {
		t.Errorf("a member reading the version history: %d", status)
	}

	status, chat := call(t, http.MethodPost, asMember+"/chat/messages", map[string]any{"content": "Here are my notes", "assistant_id": id})
	if status != http.StatusCreated {
		t.Fatalf("start a chat with the assistant = %d %v", status, chat)
	}
	conversationID, _ := chat["conversation"].(map[string]any)["id"].(string)
	status, conv := call(t, http.MethodGet, asMember+"/conversations/"+conversationID, nil)
	if a, _ := conv["assistant"].(map[string]any); status != http.StatusOK || a["id"] != id || a["name"] != "Meeting notes to actions" {
		t.Errorf("the chat names its assistant: %d %v", status, conv["assistant"])
	}
	if status, body := call(t, http.MethodPost, asMember+"/chat/messages", map[string]any{"content": "More", "conversation_id": conversationID, "assistant_id": id}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_assistant_id" {
		t.Errorf("switching a chat's assistant: %d %v", status, body)
	}

	if status, _ := call(t, http.MethodPost, asAdmin+"/departments", map[string]any{"name": "Design"}); status != http.StatusCreated {
		t.Fatalf("create department = %d", status)
	}
	status, departments := call(t, http.MethodGet, asAdmin+"/departments", nil)
	items, _ := departments["items"].([]any)
	if status != http.StatusOK || len(items) == 0 {
		t.Fatalf("departments = %d %v", status, departments)
	}
	someDepartment, _ := items[0].(map[string]any)["id"].(string)
	status, updated := call(t, http.MethodPut, asAdmin+"/assistants/"+id, map[string]any{
		"name": "Meeting notes to actions", "instructions": "List every action with an owner and a date.",
		"department_ids": []string{someDepartment}, "note": "Tie actions to gates",
	})
	if status != http.StatusOK || updated["version"] != float64(2) {
		t.Fatalf("update = %d %v", status, updated)
	}
	status, versions := call(t, http.MethodGet, asAdmin+"/assistants/"+id+"/versions", nil)
	if list, _ := versions["items"].([]any); status != http.StatusOK || len(list) != 2 || list[0].(map[string]any)["note"] != "Tie actions to gates" {
		t.Errorf("versions = %d %v", status, versions)
	}
	if status, _ := call(t, http.MethodGet, asMember+"/assistants/"+id, nil); status != http.StatusNotFound {
		t.Errorf("an assistant for another department is hidden from a member: %d", status)
	}
	if status, body := call(t, http.MethodPost, asMember+"/chat/messages", map[string]any{"content": "Hi", "assistant_id": id}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_assistant_id" {
		t.Errorf("chatting with a hidden assistant: %d %v", status, body)
	}

	if status, _ := call(t, http.MethodPost, asMember+"/assistants/"+id+"/archive", nil); status != http.StatusForbidden {
		t.Errorf("a member archiving: %d", status)
	}
	if status, body := call(t, http.MethodPost, asAdmin+"/assistants/"+id+"/archive", nil); status != http.StatusNoContent {
		t.Fatalf("archive = %d %v", status, body)
	}
	status, list := call(t, http.MethodGet, asAdmin+"/assistants", nil)
	if active, _ := list["items"].([]any); status != http.StatusOK || len(active) != 0 {
		t.Errorf("archived assistants leave the list: %d %v", status, list)
	}
	status, list = call(t, http.MethodGet, asAdmin+"/assistants?include_archived=true", nil)
	if all, _ := list["items"].([]any); status != http.StatusOK || len(all) != 1 || all[0].(map[string]any)["archived_at"] == nil {
		t.Errorf("archived assistants on request: %d %v", status, list)
	}
	if status, body := call(t, http.MethodPut, asAdmin+"/assistants/"+id, map[string]any{"name": "Revived", "instructions": "x"}); status != http.StatusUnprocessableEntity || body["code"] != "invalid_assistant" {
		t.Errorf("changing an archived assistant: %d %v", status, body)
	}
	if status, _ := call(t, http.MethodGet, asAdmin+"/assistants/"+uuid.NewString(), nil); status != http.StatusNotFound {
		t.Errorf("unknown assistant: %d", status)
	}
}
