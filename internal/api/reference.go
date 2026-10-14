package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
)

type referenceOutput struct {
	Body struct {
		Units    []unitDTO     `json:"units" doc:"Active business units with their phases in order"`
		Statuses []statusValue `json:"statuses"`
		Settings settingsDTO   `json:"settings"`
	}
}

type meOutput struct {
	Body struct {
		ID           uuid.UUID   `json:"id" format:"uuid"`
		Email        string      `json:"email" format:"email"`
		DisplayName  string      `json:"display_name"`
		Role         roleValue   `json:"role"`
		Locale       localeValue `json:"locale"`
		DepartmentID *uuid.UUID  `json:"department_id,omitempty" format:"uuid"`
		AISpending   spendingDTO `json:"ai_spending" doc:"Your Claude spend this month and the limit that applies to you"`
	}
}

func (h handlers) registerReference(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-reference",
		Method:      http.MethodGet,
		Path:        "/reference",
		Summary:     "Business units with their phases, project statuses and the organisation's settings",
		Tags:        []string{"reference"},
	}, h.getReference)
	huma.Register(api, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
		Summary:     "The signed-in user",
		Tags:        []string{"users"},
	}, h.getMe)
}

func (h handlers) getReference(ctx context.Context, _ *struct{}) (*referenceOutput, error) {
	units, err := h.svc.ListUnits(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	settings, err := h.svc.Settings(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &referenceOutput{}
	out.Body.Units = make([]unitDTO, len(units))
	for i, u := range units {
		out.Body.Units[i] = toUnitDTO(u)
	}
	out.Body.Statuses = []statusValue{}
	for _, s := range domain.AllProjectStatuses() {
		out.Body.Statuses = append(out.Body.Statuses, statusValue(s))
	}
	out.Body.Settings = toSettingsDTO(settings)
	return out, nil
}

func (h handlers) getMe(ctx context.Context, _ *struct{}) (*meOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	u, err := h.svc.GetUser(ctx, actor.UserID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &meOutput{}
	out.Body.ID = u.ID
	out.Body.Email = u.Email
	out.Body.DisplayName = u.DisplayName
	out.Body.Role = roleValue(u.Role)
	out.Body.Locale = localeValue(u.Locale)
	out.Body.DepartmentID = u.DepartmentID
	sp, err := h.svc.Spending(ctx, actor.UserID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out.Body.AISpending = toSpendingDTO(sp)
	return out, nil
}
