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

type briefTemplateFieldDTO struct {
	Key                string         `json:"key"`
	Label              bilingualDTO   `json:"label"`
	Description        string         `json:"description" doc:"Tells the checker what counts as an answer"`
	Asks               briefAsksValue `json:"asks" doc:"Who answers the question when the field is missing"`
	CanBeNotApplicable bool           `json:"can_be_not_applicable"`
	AppliesWhen        string         `json:"applies_when" doc:"For a field that can be not applicable: when it does apply"`
	Question           bilingualDTO   `json:"question" doc:"The default question for a gap"`
}

type briefTemplateVersionDTO struct {
	Version            int64     `json:"version"`
	PassThreshold      int64     `json:"pass_threshold"`
	ThresholdInclusive bool      `json:"threshold_inclusive"`
	Note               string    `json:"note"`
	CreatedByName      string    `json:"created_by_name"`
	CreatedAt          time.Time `json:"created_at"`
}

type briefTemplateSummaryDTO struct {
	ID                 uuid.UUID `json:"id" format:"uuid"`
	Name               string    `json:"name"`
	NameAr             *string   `json:"name_ar,omitempty"`
	Description        string    `json:"description"`
	Version            int64     `json:"version" doc:"The latest version, the one new checks use"`
	PassThreshold      int64     `json:"pass_threshold"`
	ThresholdInclusive bool      `json:"threshold_inclusive"`
	FieldCount         int64     `json:"field_count"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type briefTemplateDTO struct {
	ID                 uuid.UUID                 `json:"id" format:"uuid"`
	Name               string                    `json:"name"`
	NameAr             *string                   `json:"name_ar,omitempty"`
	Description        string                    `json:"description"`
	Version            int64                     `json:"version" doc:"The latest version, the one new checks use"`
	PassThreshold      int64                     `json:"pass_threshold" doc:"The completeness, in percent, that a check's score must reach"`
	ThresholdInclusive bool                      `json:"threshold_inclusive" doc:"True when the score must reach the threshold; false when it must exceed it"`
	Fields             []briefTemplateFieldDTO   `json:"fields" doc:"In the order the checker reports them"`
	Versions           []briefTemplateVersionDTO `json:"versions" doc:"Every version, newest first"`
}

type briefTemplateFieldBody struct {
	Key                string         `json:"key" pattern:"^[a-z][a-z0-9_]{0,63}$" doc:"Lowercase letters, digits and underscores; fixed once checks use it"`
	Label              string         `json:"label" minLength:"1" maxLength:"200"`
	LabelAr            string         `json:"label_ar" minLength:"1" maxLength:"200" doc:"A first draft until a native speaker reviews it"`
	Description        string         `json:"description,omitempty" maxLength:"1000"`
	Asks               briefAsksValue `json:"asks"`
	CanBeNotApplicable bool           `json:"can_be_not_applicable,omitempty"`
	AppliesWhen        string         `json:"applies_when,omitempty" maxLength:"500"`
	Question           string         `json:"question" minLength:"1" maxLength:"1000"`
	QuestionAr         string         `json:"question_ar" minLength:"1" maxLength:"1000" doc:"A first draft until a native speaker reviews it"`
}

type briefTemplateBody struct {
	Name               string                   `json:"name" minLength:"1" maxLength:"120"`
	NameAr             *string                  `json:"name_ar,omitempty" maxLength:"120"`
	Description        string                   `json:"description,omitempty" maxLength:"500"`
	PassThreshold      int64                    `json:"pass_threshold" minimum:"1" maximum:"100"`
	ThresholdInclusive bool                     `json:"threshold_inclusive,omitempty"`
	Note               string                   `json:"note,omitempty" maxLength:"500" doc:"Kept with the new version, when the fields or pass mark changed"`
	Fields             []briefTemplateFieldBody `json:"fields" minItems:"1" maxItems:"80"`
}

func (b briefTemplateBody) input() service.BriefTemplateInput {
	in := service.BriefTemplateInput{
		Name: b.Name, NameAr: b.NameAr, Description: b.Description, PassThreshold: b.PassThreshold,
		ThresholdInclusive: b.ThresholdInclusive, Note: b.Note, Fields: make([]service.BriefTemplateFieldInput, len(b.Fields)),
	}
	for i, f := range b.Fields {
		in.Fields[i] = service.BriefTemplateFieldInput{
			Key: f.Key, Label: f.Label, LabelAr: f.LabelAr, Description: f.Description, Asks: domain.BriefAsks(f.Asks),
			CanBeNotApplicable: f.CanBeNotApplicable, AppliesWhen: f.AppliesWhen, Question: f.Question, QuestionAr: f.QuestionAr,
		}
	}
	return in
}

type briefTemplateIDInput struct {
	ID string `path:"id" format:"uuid"`
}

type createBriefTemplateInput struct {
	Body briefTemplateBody
}

type updateBriefTemplateInput struct {
	ID   string `path:"id" format:"uuid"`
	Body briefTemplateBody
}

type briefTemplateOutput struct {
	Body briefTemplateDTO
}

type briefTemplateListOutput struct {
	Body struct {
		Items []briefTemplateSummaryDTO `json:"items"`
	}
}

func (h handlers) registerBriefTemplates(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-brief-templates", Method: http.MethodGet, Path: "/brief-templates",
		Summary: "Active brief templates", Tags: []string{"brief templates"},
	}, h.listBriefTemplates)
	huma.Register(api, huma.Operation{
		OperationID: "get-brief-template", Method: http.MethodGet, Path: "/brief-templates/{id}",
		Summary: "A brief template with its fields and version history", Tags: []string{"brief templates"},
	}, h.getBriefTemplate)
	huma.Register(api, huma.Operation{
		OperationID: "create-brief-template", Method: http.MethodPost, Path: "/brief-templates",
		Summary: "Define a brief template (admins)", Tags: []string{"brief templates"}, DefaultStatus: http.StatusCreated,
	}, h.createBriefTemplate)
	huma.Register(api, huma.Operation{
		OperationID: "update-brief-template", Method: http.MethodPut, Path: "/brief-templates/{id}",
		Summary:     "Change a brief template (admins)",
		Description: "A change to the fields or the pass mark saves a new version; checks already run keep theirs.",
		Tags:        []string{"brief templates"},
	}, h.updateBriefTemplate)
	huma.Register(api, huma.Operation{
		OperationID: "archive-brief-template", Method: http.MethodPost, Path: "/brief-templates/{id}/archive",
		Summary: "Archive a brief template (admins)", Tags: []string{"brief templates"}, DefaultStatus: http.StatusNoContent,
	}, h.archiveBriefTemplate)
}

func toBriefTemplateDTO(t service.BriefTemplate) briefTemplateDTO {
	dto := briefTemplateDTO{
		ID: t.ID, Name: t.Name, NameAr: t.NameAr, Description: t.Description, Version: t.Version.Version,
		PassThreshold: t.Version.PassThreshold, ThresholdInclusive: t.Version.ThresholdInclusive,
		Fields:   make([]briefTemplateFieldDTO, len(t.Fields)),
		Versions: make([]briefTemplateVersionDTO, len(t.Versions)),
	}
	for i, f := range t.Fields {
		dto.Fields[i] = briefTemplateFieldDTO{
			Key: f.Key, Label: bilingualDTO{EN: f.Label, AR: f.LabelAr}, Description: f.Description, Asks: briefAsksValue(f.Asks),
			CanBeNotApplicable: f.CanBeNotApplicable, AppliesWhen: f.AppliesWhen,
			Question: bilingualDTO{EN: f.Question, AR: f.QuestionAr},
		}
	}
	for i, v := range t.Versions {
		dto.Versions[i] = briefTemplateVersionDTO{
			Version: v.Version, PassThreshold: v.PassThreshold, ThresholdInclusive: v.ThresholdInclusive,
			Note: v.Note, CreatedByName: v.CreatedByName, CreatedAt: v.CreatedAt,
		}
	}
	return dto
}

func toBriefTemplateSummaryDTO(r store.ListBriefTemplatesRow) briefTemplateSummaryDTO {
	return briefTemplateSummaryDTO{
		ID: r.ID, Name: r.Name, NameAr: r.NameAr, Description: r.Description, Version: r.Version,
		PassThreshold: r.PassThreshold, ThresholdInclusive: r.ThresholdInclusive, FieldCount: r.FieldCount, UpdatedAt: r.UpdatedAt,
	}
}

func (h handlers) listBriefTemplates(ctx context.Context, _ *struct{}) (*briefTemplateListOutput, error) {
	rows, err := h.svc.ListBriefTemplates(ctx)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &briefTemplateListOutput{}
	out.Body.Items = make([]briefTemplateSummaryDTO, len(rows))
	for i, r := range rows {
		out.Body.Items[i] = toBriefTemplateSummaryDTO(r)
	}
	return out, nil
}

func (h handlers) getBriefTemplate(ctx context.Context, in *briefTemplateIDInput) (*briefTemplateOutput, error) {
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, toAPIError(ctx, domain.ErrNotFound)
	}
	t, err := h.svc.GetBriefTemplate(ctx, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &briefTemplateOutput{Body: toBriefTemplateDTO(t)}, nil
}

func (h handlers) createBriefTemplate(ctx context.Context, in *createBriefTemplateInput) (*briefTemplateOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	t, err := h.svc.CreateBriefTemplate(ctx, actor, in.Body.input())
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &briefTemplateOutput{Body: toBriefTemplateDTO(t)}, nil
}

func (h handlers) updateBriefTemplate(ctx context.Context, in *updateBriefTemplateInput) (*briefTemplateOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	t, err := h.svc.UpdateBriefTemplate(ctx, actor, id, in.Body.input())
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &briefTemplateOutput{Body: toBriefTemplateDTO(t)}, nil
}

func (h handlers) archiveBriefTemplate(ctx context.Context, in *briefTemplateIDInput) (*struct{}, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID("id", in.ID)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	if err := h.svc.ArchiveBriefTemplate(ctx, actor, id); err != nil {
		return nil, toAPIError(ctx, err)
	}
	return nil, nil
}
