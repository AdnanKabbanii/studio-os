package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/service"
)

type phaseDTO struct {
	ID       uuid.UUID `json:"id" format:"uuid"`
	Position int64     `json:"position" doc:"1 is the first phase of a project"`
	Name     string    `json:"name"`
	NameAr   *string   `json:"name_ar,omitempty"`
}

type unitDTO struct {
	ID     uuid.UUID  `json:"id" format:"uuid"`
	Name   string     `json:"name"`
	NameAr *string    `json:"name_ar,omitempty"`
	Phases []phaseDTO `json:"phases" doc:"The unit's project phases, in order"`
}

func toUnitDTO(u service.Unit) unitDTO {
	dto := unitDTO{ID: u.ID, Name: u.Name, NameAr: u.NameAr, Phases: make([]phaseDTO, len(u.Phases))}
	for i, p := range u.Phases {
		dto.Phases[i] = phaseDTO{ID: p.ID, Position: p.Position, Name: p.Name, NameAr: p.NameAr}
	}
	return dto
}

type phaseBody struct {
	ID     *uuid.UUID `json:"id,omitempty" format:"uuid" doc:"An existing phase to keep and rename; leave empty to add one"`
	Name   string     `json:"name" minLength:"1" maxLength:"120"`
	NameAr *string    `json:"name_ar,omitempty" maxLength:"120"`
}

type unitBody struct {
	Name   string      `json:"name" minLength:"1" maxLength:"120"`
	NameAr *string     `json:"name_ar,omitempty" maxLength:"120"`
	Phases []phaseBody `json:"phases" minItems:"1" maxItems:"30" doc:"The complete ordered list of phases; it replaces the current one"`
}

func (b unitBody) input() service.UnitInput {
	in := service.UnitInput{Name: b.Name, NameAr: b.NameAr, Phases: make([]service.PhaseInput, len(b.Phases))}
	for i, p := range b.Phases {
		in.Phases[i] = service.PhaseInput{ID: p.ID, Name: p.Name, NameAr: p.NameAr}
	}
	return in
}

type unitOutput struct {
	Body unitDTO
}

type unitListOutput struct {
	Body struct {
		Items []unitDTO `json:"items"`
	}
}

type createUnitInput struct {
	Body unitBody
}

type updateUnitInput struct {
	ID   string `path:"id" format:"uuid"`
	Body unitBody
}

type settingsDTO struct {
	OrganisationName  string  `json:"organisation_name" doc:"Empty until an admin sets it"`
	ProjectCodePrefix string  `json:"project_code_prefix" example:"PRJ"`
	Timezone          string  `json:"timezone" example:"UTC" doc:"IANA time zone used for dates, project years and usage months"`
	WorkingDays       []int64 `json:"working_days" doc:"ISO weekdays: 1 is Monday and 7 is Sunday"`
}

func toSettingsDTO(s domain.Settings) settingsDTO {
	return settingsDTO{
		OrganisationName: s.OrganisationName, ProjectCodePrefix: s.ProjectCodePrefix,
		Timezone: s.Timezone, WorkingDays: s.ISOWorkingDays(),
	}
}

type settingsOutput struct {
	Body settingsDTO
}

type updateSettingsInput struct {
	Body struct {
		OrganisationName  string  `json:"organisation_name" maxLength:"120"`
		ProjectCodePrefix string  `json:"project_code_prefix" minLength:"2" maxLength:"10" doc:"Capital letters and digits, starting with a letter. Changes only the codes of projects created from now on"`
		Timezone          string  `json:"timezone" minLength:"1" maxLength:"64"`
		WorkingDays       []int64 `json:"working_days" minItems:"1" maxItems:"7" doc:"ISO weekdays: 1 is Monday and 7 is Sunday"`
	}
}

func (h handlers) registerUnits(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-units", Method: http.MethodGet, Path: "/units",
		Summary: "Active business units with their phases", Tags: []string{"organisation"},
	}, h.listUnits)
	huma.Register(api, huma.Operation{
		OperationID: "create-unit", Method: http.MethodPost, Path: "/units",
		Summary: "Create a business unit with its phases (admins)", Tags: []string{"organisation"}, DefaultStatus: http.StatusCreated,
	}, h.createUnit)
	huma.Register(api, huma.Operation{
		OperationID: "update-unit", Method: http.MethodPut, Path: "/units/{id}",
		Summary: "Rename a unit and replace its ordered phases (admins)", Tags: []string{"organisation"},
	}, h.updateUnit)
	huma.Register(api, huma.Operation{
		OperationID: "archive-unit", Method: http.MethodPost, Path: "/units/{id}/archive",
		Summary: "Archive a unit that has no open projects (admins)", Tags: []string{"organisation"}, DefaultStatus: http.StatusNoContent,
	}, h.archiveUnit)
	huma.Register(api, huma.Operation{
		OperationID: "get-settings", Method: http.MethodGet, Path: "/settings",
		Summary: "The organisation's settings", Tags: []string{"organisation"},
	}, h.getSettings)
	huma.Register(api, huma.Operation{
		OperationID: "update-settings", Method: http.MethodPut, Path: "/settings",
		Summary: "Change the organisation's settings (admins)", Tags: []string{"organisation"},
	}, h.updateSettings)
}

func (h handlers) listUnits(ctx context.Context, _ *struct{}) (*unitListOutput, error) {
	units, err := h.svc.ListUnits(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &unitListOutput{}
	out.Body.Items = make([]unitDTO, len(units))
	for i, u := range units {
		out.Body.Items[i] = toUnitDTO(u)
	}
	return out, nil
}

func (h handlers) createUnit(ctx context.Context, in *createUnitInput) (*unitOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	u, err := h.svc.CreateUnit(ctx, actor, in.Body.input())
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &unitOutput{Body: toUnitDTO(u)}, nil
}

func (h handlers) updateUnit(ctx context.Context, in *updateUnitInput) (*unitOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	u, err := h.svc.UpdateUnit(ctx, actor, id, in.Body.input())
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &unitOutput{Body: toUnitDTO(u)}, nil
}

func (h handlers) archiveUnit(ctx context.Context, in *departmentIDInput) (*struct{}, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if err := h.svc.ArchiveUnit(ctx, actor, id); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return nil, nil
}

func (h handlers) getSettings(ctx context.Context, _ *struct{}) (*settingsOutput, error) {
	s, err := h.svc.Settings(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &settingsOutput{Body: toSettingsDTO(s)}, nil
}

func (h handlers) updateSettings(ctx context.Context, in *updateSettingsInput) (*settingsOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	s, err := h.svc.UpdateSettings(ctx, actor, service.SettingsInput{
		OrganisationName:  in.Body.OrganisationName,
		ProjectCodePrefix: in.Body.ProjectCodePrefix,
		Timezone:          in.Body.Timezone,
		WorkingDays:       in.Body.WorkingDays,
	})
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &settingsOutput{Body: toSettingsDTO(s)}, nil
}
