package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/engines/brief"
	"studioos/platform/internal/service"
)

type briefItemStatusValue domain.BriefItemStatus

func (briefItemStatusValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllBriefItemStatuses())
}

type briefCheckStatusValue domain.BriefCheckStatus

func (briefCheckStatusValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllBriefCheckStatuses())
}

type briefAsksValue domain.BriefAsks

func (briefAsksValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllBriefAsks())
}

type bilingualDTO struct {
	EN string `json:"en"`
	AR string `json:"ar" doc:"A first draft until a native speaker reviews it"`
}

type briefTemplateRefDTO struct {
	ID                 uuid.UUID    `json:"id" format:"uuid"`
	Name               bilingualDTO `json:"name"`
	Version            int64        `json:"version"`
	ThresholdPercent   int64        `json:"threshold_percent"`
	ThresholdInclusive bool         `json:"threshold_inclusive" doc:"True when the score must reach the threshold; false when it must exceed it"`
}
type briefScoreDTO struct {
	Filled        int64   `json:"filled"`
	Applicable    int64   `json:"applicable"`
	Missing       int64   `json:"missing"`
	Unclear       int64   `json:"unclear"`
	NotApplicable int64   `json:"not_applicable"`
	Percent       float64 `json:"percent"`
	MeetsPass     bool    `json:"meets_pass" doc:"Whether the score meets the template's pass mark. People still decide whether the brief is good enough."`
}

type briefEvidenceDTO struct {
	Document int64  `json:"document" doc:"1 is the project record; the checked documents follow"`
	Page     int64  `json:"page"`
	Quote    string `json:"quote"`
}

type briefReviewDTO struct {
	Status briefItemStatusValue `json:"status"`
	Note   string               `json:"note"`
	At     time.Time            `json:"at"`
	ByName string               `json:"by_name"`
}

type briefItemDTO struct {
	Key        string               `json:"key"`
	Label      bilingualDTO         `json:"label"`
	Asks       briefAsksValue       `json:"asks" doc:"Who can answer the question: the client or someone inside the organisation"`
	Found      briefItemStatusValue `json:"found" doc:"What the check found"`
	Status     briefItemStatusValue `json:"status" doc:"The status after people's reviews"`
	Value      string               `json:"value"`
	Note       string               `json:"note"`
	QuestionEN string               `json:"question_en"`
	QuestionAR string               `json:"question_ar"`
	Evidence   []briefEvidenceDTO   `json:"evidence"`
	Review     *briefReviewDTO      `json:"review,omitempty" doc:"The latest review, if anyone has reviewed this field"`
}

type briefCheckDocumentDTO struct {
	Number     int64          `json:"number" doc:"The document's number in evidence; 1 is the project record"`
	DocumentID uuid.UUID      `json:"document_id" format:"uuid"`
	Title      string         `json:"title"`
	Version    int64          `json:"version"`
	Filename   string         `json:"filename"`
	TextUnit   *textUnitValue `json:"text_unit,omitempty"`
	PageCount  int64          `json:"page_count"`
}

type briefCheckDTO struct {
	ID              uuid.UUID               `json:"id" format:"uuid"`
	ProjectCode     string                  `json:"project_code"`
	Status          briefCheckStatusValue   `json:"status"`
	ErrorCode       *string                 `json:"error_code,omitempty"`
	Template        briefTemplateRefDTO     `json:"template"`
	RequestedByName string                  `json:"requested_by_name"`
	CreatedAt       time.Time               `json:"created_at"`
	StartedAt       *time.Time              `json:"started_at,omitempty"`
	FinishedAt      *time.Time              `json:"finished_at,omitempty"`
	Documents       []briefCheckDocumentDTO `json:"documents"`
	Items           []briefItemDTO          `json:"items" doc:"Empty until the check completes"`
	Found           *briefScoreDTO          `json:"found,omitempty" doc:"The score as the check found it"`
	Reviewed        *briefScoreDTO          `json:"reviewed,omitempty" doc:"The score after people's reviews"`
}

type briefCheckSummaryDTO struct {
	ID              uuid.UUID             `json:"id" format:"uuid"`
	Status          briefCheckStatusValue `json:"status"`
	ErrorCode       *string               `json:"error_code,omitempty"`
	Template        bilingualDTO          `json:"template"`
	RequestedByName string                `json:"requested_by_name"`
	CreatedAt       time.Time             `json:"created_at"`
	FinishedAt      *time.Time            `json:"finished_at,omitempty"`
	Reviewed        *briefScoreDTO        `json:"reviewed,omitempty"`
}

type projectBriefChecksInput struct {
	Code string `path:"code" pattern:"^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$"`
}

type startBriefCheckInput struct {
	Code string `path:"code" pattern:"^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$"`
	Body struct {
		TemplateID  uuid.UUID   `json:"template_id" format:"uuid" doc:"The brief template to check against; its latest version is used"`
		DocumentIDs []uuid.UUID `json:"document_ids,omitempty" maxItems:"10" doc:"Project documents to check; the latest version of each is read"`
		Text        string      `json:"text,omitempty" maxLength:"100000" doc:"Brief text pasted in, such as a client email. It is saved as a project brief and checked with the documents."`
	}
}

type briefCheckInput struct {
	ID string `path:"id" format:"uuid"`
}

type reviewBriefFieldInput struct {
	ID   string `path:"id" format:"uuid"`
	Key  string `path:"key" pattern:"^[a-z][a-z0-9_]{0,63}$"`
	Body struct {
		Status briefItemStatusValue `json:"status"`
		Note   string               `json:"note,omitempty" maxLength:"1000" doc:"Required when marking a field not applicable, or filled without evidence"`
	}
}

type briefCheckOutput struct {
	Body briefCheckDTO
}

type briefCheckListOutput struct {
	Body struct {
		Items []briefCheckSummaryDTO `json:"items"`
	}
}

func (h handlers) registerBriefChecks(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-brief-checks", Method: http.MethodGet, Path: "/projects/{code}/brief-checks",
		Summary: "A project's brief checks, newest first", Tags: []string{"brief checks"},
	}, h.listBriefChecks)
	huma.Register(api, huma.Operation{
		OperationID: "start-brief-check", Method: http.MethodPost, Path: "/projects/{code}/brief-checks",
		Summary:     "Check the project's brief against a brief template",
		Description: "Queues the check and returns at once; poll the check until it has finished, usually within a minute or two.",
		Tags:        []string{"brief checks"}, DefaultStatus: http.StatusAccepted,
	}, h.startBriefCheck)
	huma.Register(api, huma.Operation{
		OperationID: "get-brief-check", Method: http.MethodGet, Path: "/brief-checks/{id}",
		Summary: "A brief check with every field, its evidence and reviews", Tags: []string{"brief checks"},
	}, h.getBriefCheck)
	huma.Register(api, huma.Operation{
		OperationID: "review-brief-field", Method: http.MethodPost, Path: "/brief-checks/{id}/fields/{key}/review",
		Summary: "Correct one field of a brief check; the review is recorded with your name", Tags: []string{"brief checks"},
	}, h.reviewBriefField)
}

func (h handlers) listBriefChecks(ctx context.Context, in *projectBriefChecksInput) (*briefCheckListOutput, error) {
	code, err := domain.ParseProjectCode(in.Code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	checks, err := h.svc.ListBriefChecks(ctx, code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	out := &briefCheckListOutput{}
	out.Body.Items = make([]briefCheckSummaryDTO, len(checks))
	for i, c := range checks {
		out.Body.Items[i] = briefCheckSummaryDTO{
			ID: c.ID, Status: briefCheckStatusValue(c.Status), ErrorCode: c.ErrorCode, Template: bilingualOf(c.TemplateName, c.TemplateNameAr),
			RequestedByName: c.RequestedByName, CreatedAt: c.CreatedAt, FinishedAt: c.FinishedAt, Reviewed: toScoreDTO(c.Reviewed),
		}
	}
	return out, nil
}

func (h handlers) startBriefCheck(ctx context.Context, in *startBriefCheckInput) (*briefCheckOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	code, err := domain.ParseProjectCode(in.Code)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	c, err := h.svc.StartBriefCheck(ctx, actor, code, service.NewBriefCheck{TemplateID: in.Body.TemplateID, DocumentIDs: in.Body.DocumentIDs, Text: in.Body.Text})
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &briefCheckOutput{Body: toBriefCheckDTO(c)}, nil
}

func (h handlers) getBriefCheck(ctx context.Context, in *briefCheckInput) (*briefCheckOutput, error) {
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, toAPIError(ctx, domain.ErrNotFound)
	}
	c, err := h.svc.GetBriefCheck(ctx, id)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &briefCheckOutput{Body: toBriefCheckDTO(c)}, nil
}

func (h handlers) reviewBriefField(ctx context.Context, in *reviewBriefFieldInput) (*briefCheckOutput, error) {
	actor, err := requireActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, toAPIError(ctx, domain.ErrNotFound)
	}
	c, err := h.svc.ReviewBriefItem(ctx, actor, id, in.Key, domain.BriefItemStatus(in.Body.Status), in.Body.Note)
	if err != nil {
		return nil, toAPIError(ctx, err)
	}
	return &briefCheckOutput{Body: toBriefCheckDTO(c)}, nil
}

func toScoreDTO(s *brief.Score) *briefScoreDTO {
	if s == nil {
		return nil
	}
	return &briefScoreDTO{
		Filled: s.Filled, Applicable: s.Applicable, Missing: s.Missing, Unclear: s.Unclear,
		NotApplicable: s.NotApplicable, Percent: s.Percent, MeetsPass: s.MeetsPass,
	}
}

func bilingualOf(en string, ar *string) bilingualDTO {
	dto := bilingualDTO{EN: en, AR: en}
	if ar != nil {
		dto.AR = *ar
	}
	return dto
}
func toBriefCheckDTO(c service.BriefCheck) briefCheckDTO {
	dto := briefCheckDTO{
		ID: c.ID, ProjectCode: string(c.ProjectCode), Status: briefCheckStatusValue(c.Status), ErrorCode: c.ErrorCode,
		Template:        briefTemplateRefDTO{ID: c.TemplateID, Name: bilingualDTO(c.RuleSet.Name), Version: c.RuleSet.Version, ThresholdPercent: c.RuleSet.Threshold.Percent, ThresholdInclusive: c.RuleSet.Threshold.Inclusive},
		RequestedByName: c.RequestedByName,
		CreatedAt:       c.CreatedAt, StartedAt: c.StartedAt, FinishedAt: c.FinishedAt,
		Documents: make([]briefCheckDocumentDTO, len(c.Documents)), Items: make([]briefItemDTO, len(c.Items)),
	}
	for i, d := range c.Documents {
		dto.Documents[i] = briefCheckDocumentDTO{
			Number: d.Position + 1, DocumentID: d.DocumentID, Title: d.Title, Version: d.Version,
			Filename: d.Filename, TextUnit: (*textUnitValue)(d.TextUnit), PageCount: d.PageCount,
		}
	}
	for i, it := range c.Items {
		item := briefItemDTO{
			Key: it.FieldKey, Label: bilingualDTO(it.Field.Label), Asks: briefAsksValue(it.Field.Asks),
			Found: briefItemStatusValue(it.Status), Status: briefItemStatusValue(it.Effective),
			Value: it.Value, Note: it.Note, QuestionEN: it.QuestionEn, QuestionAR: it.QuestionAr,
			Evidence: make([]briefEvidenceDTO, len(it.Evidence)),
		}
		for j, ev := range it.Evidence {
			item.Evidence[j] = briefEvidenceDTO(ev)
		}
		if r := it.Review; r != nil {
			item.Review = &briefReviewDTO{Status: briefItemStatusValue(r.Status), Note: r.Note, At: r.At, ByName: r.ByName}
		}
		dto.Items[i] = item
	}
	if c.Status == domain.BriefCheckCompleted {
		dto.Found, dto.Reviewed = toScoreDTO(&c.Found), toScoreDTO(&c.Reviewed)
	}
	return dto
}
