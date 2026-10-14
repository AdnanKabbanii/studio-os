package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
)

const dateLayout = "2006-01-02"

type projectDTO struct {
	ID        uuid.UUID   `json:"id" format:"uuid"`
	Code      string      `json:"code" example:"PRJ-2026-001"`
	UnitID    uuid.UUID   `json:"unit_id" format:"uuid"`
	Title     string      `json:"title"`
	PhaseID   uuid.UUID   `json:"phase_id" format:"uuid" doc:"One of the unit's phases"`
	Status    statusValue `json:"status"`
	ClientID  *uuid.UUID  `json:"client_id,omitempty" format:"uuid"`
	OwnerID   *uuid.UUID  `json:"owner_id,omitempty" format:"uuid"`
	DueOn     *string     `json:"due_on,omitempty" format:"date"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

func toProjectDTO(p store.Project) projectDTO {
	dto := projectDTO{
		ID:        p.ID,
		Code:      string(p.Code),
		UnitID:    p.UnitID,
		Title:     p.Title,
		PhaseID:   p.PhaseID,
		Status:    statusValue(p.Status),
		ClientID:  p.ClientID,
		OwnerID:   p.OwnerID,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
	if p.DueOn != nil {
		d := p.DueOn.Format(dateLayout)
		dto.DueOn = &d
	}
	return dto
}

type createProjectInput struct {
	Body struct {
		UnitID   uuid.UUID  `json:"unit_id" format:"uuid"`
		Title    string     `json:"title" minLength:"1" maxLength:"200"`
		ClientID *uuid.UUID `json:"client_id,omitempty" format:"uuid"`
		OwnerID  *uuid.UUID `json:"owner_id,omitempty" format:"uuid"`
		DueOn    *string    `json:"due_on,omitempty" format:"date"`
	}
}

type projectOutput struct {
	Body projectDTO
}

type getProjectInput struct {
	Code string `path:"code" pattern:"^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$"`
}

type listProjectsInput struct {
	UnitID uuid.UUID   `query:"unit_id" format:"uuid" doc:"Limit the list to one unit"`
	Status statusValue `query:"status"`
	Limit  int32       `query:"limit" minimum:"1" maximum:"200" default:"50"`
}

type projectListOutput struct {
	Body struct {
		Items []projectDTO `json:"items"`
	}
}

func (h handlers) registerProjects(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "create-project",
		Method:        http.MethodPost,
		Path:          "/projects",
		Summary:       "Create a project and assign its code",
		Tags:          []string{"projects"},
		DefaultStatus: http.StatusCreated,
	}, h.createProject)
	huma.Register(api, huma.Operation{
		OperationID: "get-project",
		Method:      http.MethodGet,
		Path:        "/projects/{code}",
		Summary:     "Get a project by its code",
		Tags:        []string{"projects"},
	}, h.getProject)
	huma.Register(api, huma.Operation{
		OperationID: "list-projects",
		Method:      http.MethodGet,
		Path:        "/projects",
		Summary:     "List projects, newest first",
		Tags:        []string{"projects"},
	}, h.listProjects)
}

func (h handlers) createProject(ctx context.Context, in *createProjectInput) (*projectOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	dueOn, err := parseDate("due_on", in.Body.DueOn)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	p, err := h.svc.CreateProject(ctx, actor, service.NewProject{
		UnitID:   in.Body.UnitID,
		Title:    in.Body.Title,
		ClientID: in.Body.ClientID,
		OwnerID:  in.Body.OwnerID,
		DueOn:    dueOn,
	})
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &projectOutput{Body: toProjectDTO(p)}, nil
}

func (h handlers) getProject(ctx context.Context, in *getProjectInput) (*projectOutput, error) {
	code, err := domain.ParseProjectCode(in.Code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	p, err := h.svc.GetProject(ctx, code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &projectOutput{Body: toProjectDTO(p)}, nil
}

func (h handlers) listProjects(ctx context.Context, in *listProjectsInput) (*projectListOutput, error) {
	f := service.ProjectFilter{Limit: in.Limit}
	if in.UnitID != uuid.Nil {
		f.UnitID = &in.UnitID
	}
	if in.Status != "" {
		s := domain.ProjectStatus(in.Status)
		f.Status = &s
	}
	projects, err := h.svc.ListProjects(ctx, f)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &projectListOutput{}
	out.Body.Items = make([]projectDTO, len(projects))
	for i, p := range projects {
		out.Body.Items[i] = toProjectDTO(p)
	}
	return out, nil
}

func requireActorFrom(ctx context.Context) (domain.Actor, error) {
	actor, ok := reqctx.Actor(ctx)
	if !ok {
		return domain.Actor{}, huma.Error401Unauthorized("authentication required")
	}
	return actor, nil
}

func parseDate(field string, s *string) (*time.Time, error) {
	if s == nil {
		return nil, nil
	}
	t, err := time.Parse(dateLayout, *s)
	if err != nil {
		return nil, &domain.FieldError{Field: field, Reason: "expected YYYY-MM-DD"}
	}
	return &t, nil
}
