package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
)

func fromTemplate(t *testing.T, key string) service.AssistantInput {
	t.Helper()
	for _, tpl := range service.AssistantTemplates() {
		if tpl.Key == key {
			return service.AssistantInput{
				Template: tpl.Key, Name: tpl.Name, NameAr: &tpl.NameAr, Description: tpl.Description,
				DescriptionAr: tpl.DescriptionAr, Instructions: tpl.Instructions, Effort: tpl.Effort,
				Knowledge: tpl.Knowledge, Starters: tpl.Starters,
			}
		}
	}
	t.Fatalf("no template %s", key)
	return service.AssistantInput{}
}

func systemOf(body map[string]any) string {
	var b strings.Builder
	for _, block := range body["system"].([]any) {
		text, _ := block.(map[string]any)["text"].(string)
		b.WriteString(text)
	}
	return b.String()
}

func TestTemplatesAreUsable(t *testing.T) {
	for _, tpl := range service.AssistantTemplates() {
		if tpl.Name == "" || tpl.NameAr == "" || tpl.Description == "" || tpl.DescriptionAr == "" ||
			strings.TrimSpace(tpl.Instructions) == "" || len(tpl.Starters) == 0 || len(tpl.Starters) > 6 {
			t.Errorf("template %s is incomplete", tpl.Key)
		}
	}
}

func TestAssistantsAreBuiltByAdminsAndLeads(t *testing.T) {
	e := newChatEnv(t)
	ctx := context.Background()
	in := fromTemplate(t, "proposal_drafter")
	if _, err := e.svc.CreateAssistant(ctx, e.other, in); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a member can't build assistants: %v", err)
	}
	a, err := e.svc.CreateAssistant(ctx, e.admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if a.Key != "proposal_drafter" || a.Version.Version != 1 || a.Version.Effort != domain.EffortHigh || len(a.Starters) != 3 || a.Template == nil {
		t.Errorf("created = %+v", a)
	}

	unit := newUnit(t, e.svc, e.admin, "Studio", "Intake")
	project, err := e.svc.CreateProject(ctx, e.admin, service.NewProject{UnitID: unit.ID, Title: "Stand"})
	if err != nil {
		t.Fatal(err)
	}
	brief, err := e.svc.CreateDocument(ctx, e.admin, service.NewDocument{
		ProjectCode: &project.Code, Kind: domain.DocumentKindBrief,
		File: service.FileUpload{Filename: "brief.txt", Size: 5, Content: strings.NewReader("brief")},
	})
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*service.AssistantInput){
		"taken key":                 func(in *service.AssistantInput) { in.Key, in.Name = "proposal_drafter", "Other name" },
		"taken name":                func(in *service.AssistantInput) { in.Key = "other_key" },
		"digits in the key":         func(in *service.AssistantInput) { in.Key, in.Name = "drafter_2", "Drafter two" },
		"an Arabic name and no key": func(in *service.AssistantInput) { in.Key, in.Name = "", "كاتب" },
		"no instructions":           func(in *service.AssistantInput) { in.Key, in.Name, in.Instructions = "a_b", "A b", "  " },
		"selected knowledge, no papers": func(in *service.AssistantInput) {
			in.Key, in.Name, in.Knowledge = "a_c", "A c", domain.KnowledgeSelected
		},
		"a project file as knowledge": func(in *service.AssistantInput) {
			in.Key, in.Name, in.Knowledge, in.DocumentIDs = "a_d", "A d", domain.KnowledgeSelected, []uuid.UUID{brief.ID}
		},
		"too many starters":           func(in *service.AssistantInput) { in.Key, in.Name, in.Starters = "a_e", "A e", make([]string, 7) },
		"an effort beyond assistants": func(in *service.AssistantInput) { in.Key, in.Name, in.Effort = "a_f", "A f", domain.EffortMax },
		"a department that doesn't exist": func(in *service.AssistantInput) {
			in.Key, in.Name, in.DepartmentIDs = "a_g", "A g", []uuid.UUID{uuid.New()}
		},
	}
	for name, change := range bad {
		in := fromTemplate(t, "proposal_drafter")
		change(&in)
		for i := range in.Starters {
			if in.Starters[i] == "" {
				in.Starters[i] = "x"
			}
		}
		if _, err := e.svc.CreateAssistant(ctx, e.admin, in); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAssistantsAreScopedToDepartments(t *testing.T) {
	e := newChatEnv(t)
	ctx := context.Background()
	design, err := e.svc.CreateDepartment(ctx, e.admin, service.DepartmentInput{Name: "Design"})
	if err != nil {
		t.Fatal(err)
	}
	in := fromTemplate(t, "email_reply_drafter")
	in.DepartmentIDs = []uuid.UUID{design.ID}
	a, err := e.svc.CreateAssistant(ctx, e.admin, in)
	if err != nil {
		t.Fatal(err)
	}
	visible := func() bool {
		list, err := e.svc.ListAssistants(ctx, e.other, false)
		if err != nil {
			t.Fatal(err)
		}
		return len(list) == 1
	}
	if visible() {
		t.Error("a member outside the department doesn't see it")
	}
	if _, err := e.svc.GetAssistant(ctx, e.other, a.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("or open it: %v", err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.other, service.SendMessage{AssistantID: &a.ID, Content: "Ideas?"}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("or chat with it: %v", err)
	}
	if _, err := e.svc.SetUserDepartment(ctx, e.admin, e.other.UserID, &design.ID); err != nil {
		t.Fatal(err)
	}
	if !visible() {
		t.Error("a member of the department sees it")
	}
	got, err := e.svc.GetAssistant(ctx, e.other, a.ID)
	if err != nil || got.Version.Instructions == "" {
		t.Errorf("open = %v", err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.other, service.SendMessage{AssistantID: &a.ID, Content: "Ideas?"}); err != nil {
		t.Errorf("and chats with it: %v", err)
	}
}

func TestChatsUseTheirAssistantsVersion(t *testing.T) {
	e := newChatEnv(t)
	ctx := context.Background()
	in := fromTemplate(t, "meeting_actions")
	in.Instructions = "Version one: list the action items."
	a, err := e.svc.CreateAssistant(ctx, e.admin, in)
	if err != nil {
		t.Fatal(err)
	}
	conv, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{AssistantID: &a.ID, Content: "Transcript: Sara will send the floorplan by Thursday."})
	if err != nil {
		t.Fatal(err)
	}
	if res := e.svc.Reply(ctx, e.admin, conv.ID, func(string) error { return nil }); res.Err != nil {
		t.Fatal(res.Err)
	}
	first := e.claude.body(e.claude.count() - 1)
	if sys := systemOf(first); !strings.Contains(sys, "Studio OS") || !strings.Contains(sys, "This assistant: Meeting notes to actions") || !strings.Contains(sys, "Version one") {
		t.Errorf("the assistant's instructions follow the company prompt: %.300s", sys)
	}
	if bytes.Contains(mustJSON(t, first["messages"]), []byte("Company handbook")) {
		t.Error("an assistant with no knowledge doesn't get the Library")
	}
	var route string
	if err := e.pool.QueryRow(ctx, "SELECT route FROM llm_calls WHERE route LIKE 'assistant.%' LIMIT 1").Scan(&route); err != nil || route != "assistant.meeting_notes_to_actions" {
		t.Errorf("the assistant has its own route for costs: %q %v", route, err)
	}

	renamed := in
	renamed.Name = "Meeting actions"
	same, err := e.svc.UpdateAssistant(ctx, e.admin, a.ID, renamed)
	if err != nil || same.Version.Version != 1 || same.Name != "Meeting actions" {
		t.Fatalf("a new name alone is not a new version: %+v %v", same.Version, err)
	}
	changed := renamed
	changed.Instructions, changed.Knowledge, changed.DocumentIDs, changed.Note = "Version two: add risks.", domain.KnowledgeSelected, []uuid.UUID{e.sopID}, "Read the handbook"
	v2, err := e.svc.UpdateAssistant(ctx, e.admin, a.ID, changed)
	if err != nil || v2.Version.Version != 2 || len(v2.Documents) != 1 {
		t.Fatalf("new instructions are a new version: %+v %v", v2.Version, err)
	}

	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{ConversationID: &conv.ID, Content: "And the risks?"}); err != nil {
		t.Fatal(err)
	}
	if res := e.svc.Reply(ctx, e.admin, conv.ID, func(string) error { return nil }); res.Err != nil {
		t.Fatal(res.Err)
	}
	if sys := systemOf(e.claude.body(e.claude.count() - 1)); !strings.Contains(sys, "Version one") || strings.Contains(sys, "Version two") {
		t.Error("a chat keeps the version it started with")
	}
	fresh, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{AssistantID: &a.ID, Content: "New meeting"})
	if err != nil {
		t.Fatal(err)
	}
	if res := e.svc.Reply(ctx, e.admin, fresh.ID, func(string) error { return nil }); res.Err != nil {
		t.Fatal(res.Err)
	}
	newest := e.claude.body(e.claude.count() - 1)
	if !strings.Contains(systemOf(newest), "Version two") || !bytes.Contains(mustJSON(t, newest["messages"]), []byte("Company handbook")) {
		t.Error("a new chat gets the new version and its chosen documents")
	}

	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{ConversationID: &conv.ID, AssistantID: &a.ID, Content: "x"}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("a chat's assistant never changes: %v", err)
	}
	versions, err := e.svc.ListAssistantVersions(ctx, e.admin, a.ID)
	if err != nil || len(versions) != 2 || versions[0].Note != "Read the handbook" {
		t.Errorf("history = %+v %v", versions, err)
	}
	if _, err := e.svc.ListAssistantVersions(ctx, e.other, a.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("history is for admins and leads: %v", err)
	}

	if err := e.svc.ArchiveAssistant(ctx, e.admin, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{AssistantID: &a.ID, Content: "x"}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("an archived assistant starts no chats: %v", err)
	}
	if _, _, err := e.svc.SendMessage(ctx, e.admin, service.SendMessage{ConversationID: &conv.ID, Content: "Still here?"}); err != nil {
		t.Errorf("but its chats carry on: %v", err)
	}
	if res := e.svc.Reply(ctx, e.admin, conv.ID, func(string) error { return nil }); res.Err != nil {
		t.Errorf("and are still answered: %v", res.Err)
	}
	if list, _ := e.svc.ListAssistants(ctx, e.other, false); len(list) != 0 {
		t.Error("archived assistants leave the list")
	}
	var audits int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM audit_log WHERE entity_id = $1", a.ID).Scan(&audits); err != nil || audits != 4 {
		t.Errorf("created, updated twice and archived are audited: %d %v", audits, err)
	}
	if _, err := e.pool.Exec(ctx, "UPDATE assistant_versions SET instructions = 'x'"); err == nil {
		t.Error("versions are append-only")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
