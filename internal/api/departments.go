package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
	"studioos/platform/internal/store"
)

type departmentHeadDTO struct {
	UserID      uuid.UUID `json:"user_id" format:"uuid"`
	DisplayName string    `json:"display_name"`
}

type departmentDTO struct {
	ID          uuid.UUID           `json:"id" format:"uuid"`
	Name        string              `json:"name"`
	NameAr      *string             `json:"name_ar,omitempty"`
	UnitID      *uuid.UUID          `json:"unit_id,omitempty" format:"uuid" doc:"Empty when the department serves every unit"`
	MemberCount int64               `json:"member_count"`
	Heads       []departmentHeadDTO `json:"heads"`
	CreatedAt   time.Time           `json:"created_at"`
}

type departmentBody struct {
	Name   string     `json:"name" minLength:"1" maxLength:"120"`
	NameAr *string    `json:"name_ar,omitempty" maxLength:"120"`
	UnitID *uuid.UUID `json:"unit_id,omitempty" format:"uuid" doc:"Leave empty for a department that serves every unit"`
}

func (b departmentBody) input() service.DepartmentInput {
	return service.DepartmentInput{Name: b.Name, NameAr: b.NameAr, UnitID: b.UnitID}
}

type departmentIDInput struct {
	ID string `path:"id" format:"uuid"`
}

type createDepartmentInput struct {
	Body departmentBody
}

type updateDepartmentInput struct {
	ID   string `path:"id" format:"uuid"`
	Body departmentBody
}

type setHeadsInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		UserIDs []uuid.UUID `json:"user_ids" maxItems:"20" doc:"The complete list of heads; an empty list removes them all"`
	}
}

type departmentOutput struct {
	Body departmentDTO
}

type departmentListOutput struct {
	Body struct {
		Items []departmentDTO `json:"items"`
	}
}

type userDTO struct {
	ID           uuid.UUID  `json:"id" format:"uuid"`
	Email        string     `json:"email" format:"email"`
	DisplayName  string     `json:"display_name"`
	Role         roleValue  `json:"role"`
	UnitID       *uuid.UUID `json:"unit_id,omitempty" format:"uuid"`
	DepartmentID *uuid.UUID `json:"department_id,omitempty" format:"uuid"`
	Active       bool       `json:"active"`
}

func toUserDTO(u store.User) userDTO {
	return userDTO{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Role: roleValue(u.Role),
		UnitID: u.UnitID, DepartmentID: u.DepartmentID, Active: u.DeactivatedAt == nil,
	}
}

type userListOutput struct {
	Body struct {
		Items []userDTO `json:"items"`
	}
}

type setUserDepartmentInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		DepartmentID *uuid.UUID `json:"department_id,omitempty" format:"uuid" doc:"Leave empty to remove the person from their department"`
	}
}

type userOutput struct {
	Body userDTO
}

func (h handlers) registerDepartments(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-departments", Method: http.MethodGet, Path: "/departments",
		Summary: "Active departments with their heads and head count", Tags: []string{"team"},
	}, h.listDepartments)
	huma.Register(api, huma.Operation{
		OperationID: "create-department", Method: http.MethodPost, Path: "/departments",
		Summary: "Create a department (admins)", Tags: []string{"team"}, DefaultStatus: http.StatusCreated,
	}, h.createDepartment)
	huma.Register(api, huma.Operation{
		OperationID: "update-department", Method: http.MethodPut, Path: "/departments/{id}",
		Summary: "Rename a department or change its unit (admins)", Tags: []string{"team"},
	}, h.updateDepartment)
	huma.Register(api, huma.Operation{
		OperationID: "set-department-heads", Method: http.MethodPut, Path: "/departments/{id}/heads",
		Summary: "Replace a department's heads (admins)", Tags: []string{"team"},
	}, h.setDepartmentHeads)
	huma.Register(api, huma.Operation{
		OperationID: "archive-department", Method: http.MethodPost, Path: "/departments/{id}/archive",
		Summary: "Archive an empty department (admins)", Tags: []string{"team"}, DefaultStatus: http.StatusNoContent,
	}, h.archiveDepartment)
	huma.Register(api, huma.Operation{
		OperationID: "list-users", Method: http.MethodGet, Path: "/users",
		Summary: "Everyone with an account, active people first", Tags: []string{"team"},
	}, h.listUsers)
	huma.Register(api, huma.Operation{
		OperationID: "set-user-department", Method: http.MethodPut, Path: "/users/{id}/department",
		Summary: "Move a person to a department (admins)", Tags: []string{"team"},
	}, h.setUserDepartment)
}

func parseID(field, s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, &domain.FieldError{Field: field, Reason: "expected a UUID"}
	}
	return id, nil
}

func (h handlers) listDepartments(ctx context.Context, _ *struct{}) (*departmentListOutput, error) {
	depts, err := h.svc.ListDepartments(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &departmentListOutput{}
	out.Body.Items = make([]departmentDTO, len(depts))
	for i, d := range depts {
		out.Body.Items[i] = toDepartmentDTO(d)
	}
	return out, nil
}

func toDepartmentDTO(d service.Department) departmentDTO {
	dto := departmentDTO{
		ID: d.ID, Name: d.Name, NameAr: d.NameAr, UnitID: d.UnitID,
		MemberCount: d.MemberCount, CreatedAt: d.CreatedAt, Heads: make([]departmentHeadDTO, len(d.Heads)),
	}
	for i, hd := range d.Heads {
		dto.Heads[i] = departmentHeadDTO{UserID: hd.UserID, DisplayName: hd.DisplayName}
	}
	return dto
}

func (h handlers) departmentByID(ctx context.Context, id uuid.UUID) (*departmentOutput, error) {
	depts, err := h.svc.ListDepartments(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	for _, d := range depts {
		if d.ID == id {
			return &departmentOutput{Body: toDepartmentDTO(d)}, nil
		}
	}
	return nil, toAPIError(ctx, domain.ErrNotFound)
}

func (h handlers) createDepartment(ctx context.Context, in *createDepartmentInput) (*departmentOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.CreateDepartment(ctx, actor, in.Body.input())
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return h.departmentByID(ctx, d.ID)
}

func (h handlers) updateDepartment(ctx context.Context, in *updateDepartmentInput) (*departmentOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if _, err := h.svc.UpdateDepartment(ctx, actor, id, in.Body.input()); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return h.departmentByID(ctx, id)
}

func (h handlers) setDepartmentHeads(ctx context.Context, in *setHeadsInput) (*departmentOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if err := h.svc.SetDepartmentHeads(ctx, actor, id, in.Body.UserIDs); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return h.departmentByID(ctx, id)
}

func (h handlers) archiveDepartment(ctx context.Context, in *departmentIDInput) (*struct{}, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if err := h.svc.ArchiveDepartment(ctx, actor, id); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return nil, nil
}

func (h handlers) listUsers(ctx context.Context, _ *struct{}) (*userListOutput, error) {
	users, err := h.svc.ListUsers(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &userListOutput{}
	out.Body.Items = make([]userDTO, len(users))
	for i, u := range users {
		out.Body.Items[i] = toUserDTO(u)
	}
	return out, nil
}

func (h handlers) setUserDepartment(ctx context.Context, in *setUserDepartmentInput) (*userOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	u, err := h.svc.SetUserDepartment(ctx, actor, id, in.Body.DepartmentID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &userOutput{Body: toUserDTO(u)}, nil
}
