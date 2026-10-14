package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
)

type assistantKnowledgeValue domain.AssistantKnowledge

func (assistantKnowledgeValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllAssistantKnowledge())
}

type assistantEffortValue domain.Effort

func (assistantEffortValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AssistantEfforts())
}

type assistantDocumentDTO struct {
	ID       uuid.UUID         `json:"id" format:"uuid"`
	Title    string            `json:"title"`
	Kind     documentKindValue `json:"kind"`
	Archived bool              `json:"archived" doc:"Archived documents are no longer read"`
}

type assistantSummaryDTO struct {
	ID            uuid.UUID               `json:"id" format:"uuid"`
	Key           string                  `json:"key"`
	Name          string                  `json:"name"`
	NameAr        *string                 `json:"name_ar,omitempty"`
	Description   string                  `json:"description"`
	DescriptionAr string                  `json:"description_ar"`
	DepartmentIDs []uuid.UUID             `json:"department_ids" doc:"Who may use it; empty means everyone"`
	Version       int64                   `json:"version"`
	Effort        assistantEffortValue    `json:"effort"`
	Knowledge     assistantKnowledgeValue `json:"knowledge"`
	Starters      []string                `json:"starters"`
	CreatedByName string                  `json:"created_by_name"`
	ArchivedAt    *time.Time              `json:"archived_at,omitempty"`
}

type assistantDTO struct {
	ID            uuid.UUID               `json:"id" format:"uuid"`
	Key           string                  `json:"key"`
	Name          string                  `json:"name"`
	NameAr        *string                 `json:"name_ar,omitempty"`
	Description   string                  `json:"description"`
	DescriptionAr string                  `json:"description_ar"`
	DepartmentIDs []uuid.UUID             `json:"department_ids" doc:"Who may use it; empty means everyone"`
	Version       int64                   `json:"version"`
	Effort        assistantEffortValue    `json:"effort"`
	Knowledge     assistantKnowledgeValue `json:"knowledge"`
	Starters      []string                `json:"starters"`
	CreatedByName string                  `json:"created_by_name"`
	ArchivedAt    *time.Time              `json:"archived_at,omitempty"`
	Template      *string                 `json:"template,omitempty"`
	CreatedAt     time.Time               `json:"created_at"`
	UpdatedAt     time.Time               `json:"updated_at"`
	VersionAt     time.Time               `json:"version_at"`
	VersionByName string                  `json:"version_by_name"`
	Instructions  *string                 `json:"instructions,omitempty" doc:"Only shown to admins and leads"`
	Documents     []assistantDocumentDTO  `json:"documents" doc:"The Library documents it reads when its knowledge is 'selected'"`
}

type assistantTemplateDTO struct {
	Key           string                  `json:"key"`
	Name          string                  `json:"name"`
	NameAr        string                  `json:"name_ar"`
	Description   string                  `json:"description"`
	DescriptionAr string                  `json:"description_ar"`
	Instructions  string                  `json:"instructions"`
	Effort        assistantEffortValue    `json:"effort"`
	Knowledge     assistantKnowledgeValue `json:"knowledge"`
	Starters      []string                `json:"starters"`
}

type assistantVersionDTO struct {
	Version       int64                   `json:"version"`
	Effort        assistantEffortValue    `json:"effort"`
	Knowledge     assistantKnowledgeValue `json:"knowledge"`
	Note          string                  `json:"note"`
	CreatedAt     time.Time               `json:"created_at"`
	CreatedByName string                  `json:"created_by_name"`
}

type assistantBody struct {
	Template      string                  `json:"template,omitempty" doc:"The template it started from, when creating"`
	Key           string                  `json:"key,omitempty" maxLength:"40" doc:"Fixed when creating; made from the name if empty"`
	Name          string                  `json:"name" maxLength:"80"`
	NameAr        *string                 `json:"name_ar,omitempty" maxLength:"80"`
	Description   string                  `json:"description,omitempty" maxLength:"500"`
	DescriptionAr string                  `json:"description_ar,omitempty" maxLength:"500"`
	DepartmentIDs []uuid.UUID             `json:"department_ids,omitempty" maxItems:"50" doc:"Who may use it; empty means everyone"`
	Instructions  string                  `json:"instructions" maxLength:"20000"`
	Effort        assistantEffortValue    `json:"effort,omitempty"`
	Knowledge     assistantKnowledgeValue `json:"knowledge,omitempty"`
	DocumentIDs   []uuid.UUID             `json:"document_ids,omitempty" maxItems:"50"`
	Starters      []string                `json:"starters,omitempty" maxItems:"6"`
	Note          string                  `json:"note,omitempty" maxLength:"500" doc:"What changed, recorded with the new version"`
}

func (b assistantBody) input() service.AssistantInput {
	return service.AssistantInput{
		Template: b.Template, Key: b.Key, Name: b.Name, NameAr: b.NameAr,
		Description: b.Description, DescriptionAr: b.DescriptionAr, DepartmentIDs: b.DepartmentIDs,
		Instructions: b.Instructions, Effort: domain.Effort(b.Effort), Knowledge: domain.AssistantKnowledge(b.Knowledge),
		DocumentIDs: b.DocumentIDs, Starters: b.Starters, Note: b.Note,
	}
}

type listAssistantsInput struct {
	IncludeArchived bool `query:"include_archived" doc:"Admins and leads only"`
}

type assistantInput struct {
	ID string `path:"id" format:"uuid"`
}

type createAssistantInput struct {
	Body assistantBody
}

type updateAssistantInput struct {
	ID   string `path:"id" format:"uuid"`
	Body assistantBody
}

type assistantOutput struct {
	Body assistantDTO
}

type assistantListOutput struct {
	Body struct {
		Items []assistantSummaryDTO `json:"items"`
	}
}

type assistantTemplatesOutput struct {
	Body struct {
		Items []assistantTemplateDTO `json:"items"`
	}
}

type assistantVersionsOutput struct {
	Body struct {
		Items []assistantVersionDTO `json:"items"`
	}
}

func (h handlers) registerAssistants(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-assistants", Method: http.MethodGet, Path: "/assistants",
		Summary: "The assistants you may chat with", Tags: []string{"assistants"},
	}, h.listAssistants)
	huma.Register(api, huma.Operation{
		OperationID: "list-assistant-templates", Method: http.MethodGet, Path: "/assistant-templates",
		Summary: "Starting points written from the SOPs (admins and leads)", Tags: []string{"assistants"},
	}, h.listAssistantTemplates)
	huma.Register(api, huma.Operation{
		OperationID: "create-assistant", Method: http.MethodPost, Path: "/assistants",
		Summary: "Create an assistant (admins and leads)", Tags: []string{"assistants"}, DefaultStatus: http.StatusCreated,
	}, h.createAssistant)
	huma.Register(api, huma.Operation{
		OperationID: "get-assistant", Method: http.MethodGet, Path: "/assistants/{id}",
		Summary: "An assistant; its instructions only for admins and leads", Tags: []string{"assistants"},
	}, h.getAssistant)
	huma.Register(api, huma.Operation{
		OperationID: "update-assistant", Method: http.MethodPut, Path: "/assistants/{id}",
		Summary:     "Change an assistant (admins and leads)",
		Description: "A change to its instructions, knowledge, effort or starters saves a new version; chats already under way keep theirs.",
		Tags:        []string{"assistants"},
	}, h.updateAssistant)
	huma.Register(api, huma.Operation{
		OperationID: "archive-assistant", Method: http.MethodPost, Path: "/assistants/{id}/archive",
		Summary: "Archive an assistant (admins and leads); chats that use it carry on", Tags: []string{"assistants"},
		DefaultStatus: http.StatusNoContent,
	}, h.archiveAssistant)
	huma.Register(api, huma.Operation{
		OperationID: "list-assistant-versions", Method: http.MethodGet, Path: "/assistants/{id}/versions",
		Summary: "An assistant's version history (admins and leads)", Tags: []string{"assistants"},
	}, h.listAssistantVersions)
}

func (h handlers) listAssistants(ctx context.Context, in *listAssistantsInput) (*assistantListOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListAssistants(ctx, actor, in.IncludeArchived)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &assistantListOutput{}
	out.Body.Items = make([]assistantSummaryDTO, len(list))
	for i, a := range list {
		out.Body.Items[i] = assistantSummaryDTO{
			ID: a.ID, Key: a.Key, Name: a.Name, NameAr: a.NameAr, Description: a.Description, DescriptionAr: a.DescriptionAr,
			DepartmentIDs: a.DepartmentIds, Version: a.Version, Effort: assistantEffortValue(a.Effort),
			Knowledge: assistantKnowledgeValue(a.Knowledge), Starters: a.Starters, CreatedByName: a.CreatedByName,
			ArchivedAt: a.ArchivedAt,
		}
	}
	return out, nil
}

func (h handlers) listAssistantTemplates(ctx context.Context, _ *struct{}) (*assistantTemplatesOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	if actor.Role == domain.RoleMember {
		return nil, toAPIError(ctx, domain.ErrForbidden)
	}
	out := &assistantTemplatesOutput{}
	for _, t := range service.AssistantTemplates() {
		out.Body.Items = append(out.Body.Items, assistantTemplateDTO{
			Key: t.Key, Name: t.Name, NameAr: t.NameAr, Description: t.Description, DescriptionAr: t.DescriptionAr,
			Instructions: t.Instructions, Effort: assistantEffortValue(t.Effort), Knowledge: assistantKnowledgeValue(t.Knowledge),
			Starters: t.Starters,
		})
	}
	return out, nil
}

func (h handlers) createAssistant(ctx context.Context, in *createAssistantInput) (*assistantOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	a, err := h.svc.CreateAssistant(ctx, actor, in.Body.input())
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &assistantOutput{Body: toAssistantDTO(a, actor)}, nil
}

func (h handlers) getAssistant(ctx context.Context, in *assistantInput) (*assistantOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	a, err := h.svc.GetAssistant(ctx, actor, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &assistantOutput{Body: toAssistantDTO(a, actor)}, nil
}

func (h handlers) updateAssistant(ctx context.Context, in *updateAssistantInput) (*assistantOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	a, err := h.svc.UpdateAssistant(ctx, actor, id, in.Body.input())
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &assistantOutput{Body: toAssistantDTO(a, actor)}, nil
}

func (h handlers) archiveAssistant(ctx context.Context, in *assistantInput) (*struct{}, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if err := h.svc.ArchiveAssistant(ctx, actor, id); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return nil, nil
}

func (h handlers) listAssistantVersions(ctx context.Context, in *assistantInput) (*assistantVersionsOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	rows, err := h.svc.ListAssistantVersions(ctx, actor, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &assistantVersionsOutput{}
	out.Body.Items = make([]assistantVersionDTO, len(rows))
	for i, v := range rows {
		out.Body.Items[i] = assistantVersionDTO{
			Version: v.Version, Effort: assistantEffortValue(v.Effort), Knowledge: assistantKnowledgeValue(v.Knowledge),
			Note: v.Note, CreatedAt: v.CreatedAt, CreatedByName: v.CreatedByName,
		}
	}
	return out, nil
}

func toAssistantDTO(a service.Assistant, actor domain.Actor) assistantDTO {
	dto := assistantDTO{
		ID: a.ID, Key: a.Key, Name: a.Name, NameAr: a.NameAr, Description: a.Description, DescriptionAr: a.DescriptionAr,
		DepartmentIDs: a.DepartmentIds, Version: a.Version.Version, Effort: assistantEffortValue(a.Version.Effort),
		Knowledge: assistantKnowledgeValue(a.Version.Knowledge), Starters: a.Starters, CreatedByName: a.CreatedByName,
		ArchivedAt: a.ArchivedAt,
		Template:   a.Template, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
		VersionAt: a.Version.CreatedAt, VersionByName: a.Version.CreatedByName,
		Documents: make([]assistantDocumentDTO, len(a.Documents)),
	}
	// What an assistant is told is for the people who build assistants, not for everyone who uses them.
	if actor.Role != domain.RoleMember {
		dto.Instructions = &a.Version.Instructions
	}
	for i, d := range a.Documents {
		dto.Documents[i] = assistantDocumentDTO{ID: d.ID, Title: d.Title, Kind: documentKindValue(d.Kind), Archived: d.ArchivedAt != nil}
	}
	return dto
}
