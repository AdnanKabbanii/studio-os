package service

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/engines/brief"
	"studioos/platform/internal/store"
)

type BriefTemplateFieldInput struct {
	Key                string
	Label              string
	LabelAr            string
	Description        string
	Asks               domain.BriefAsks
	CanBeNotApplicable bool
	AppliesWhen        string
	Question           string
	QuestionAr         string
}

type BriefTemplateInput struct {
	Name               string
	NameAr             *string
	Description        string
	PassThreshold      int64
	ThresholdInclusive bool
	// Note is kept with the version a change creates.
	Note   string
	Fields []BriefTemplateFieldInput
}

type BriefTemplate struct {
	store.BriefTemplate
	Version  store.BriefTemplateVersion
	Fields   []store.BriefTemplateField
	Versions []store.ListBriefTemplateVersionsRow
}

type cleanTemplate struct {
	name      string
	nameAr    *string
	desc      string
	threshold brief.Threshold
	note      string
	fields    []brief.Field
}

func cleanBriefTemplate(in BriefTemplateInput) (cleanTemplate, error) {
	name, err := domain.CleanText("name", in.Name, 120)
	if err != nil {
		return cleanTemplate{}, err
	}
	nameAr, err := domain.CleanOptionalText("name_ar", in.NameAr, 120)
	if err != nil {
		return cleanTemplate{}, err
	}
	desc := strings.TrimSpace(in.Description)
	note := strings.TrimSpace(in.Note)
	if len([]rune(desc)) > 500 {
		return cleanTemplate{}, &domain.FieldError{Field: "description", Reason: "must be at most 500 characters"}
	}
	if len([]rune(note)) > 500 {
		return cleanTemplate{}, &domain.FieldError{Field: "note", Reason: "must be at most 500 characters"}
	}
	th := brief.Threshold{Percent: in.PassThreshold, Inclusive: in.ThresholdInclusive}
	if err := brief.ValidateThreshold(th); err != nil {
		return cleanTemplate{}, err
	}
	fields := make([]brief.Field, len(in.Fields))
	for i, f := range in.Fields {
		fields[i] = brief.Field{
			Key:                strings.TrimSpace(f.Key),
			Label:              brief.Text{EN: strings.TrimSpace(f.Label), AR: strings.TrimSpace(f.LabelAr)},
			Description:        strings.TrimSpace(f.Description),
			Asks:               f.Asks,
			CanBeNotApplicable: f.CanBeNotApplicable,
			AppliesWhen:        strings.TrimSpace(f.AppliesWhen),
			Question:           brief.Text{EN: strings.TrimSpace(f.Question), AR: strings.TrimSpace(f.QuestionAr)},
		}
	}
	if err := brief.ValidateFields(fields); err != nil {
		return cleanTemplate{}, err
	}
	return cleanTemplate{name: name, nameAr: nameAr, desc: desc, threshold: th, note: note, fields: fields}, nil
}

func fieldRows(versionID uuid.UUID, fields []brief.Field) []store.InsertBriefTemplateFieldsParams {
	rows := make([]store.InsertBriefTemplateFieldsParams, len(fields))
	for i, f := range fields {
		rows[i] = store.InsertBriefTemplateFieldsParams{
			VersionID: versionID, Position: int64(i + 1), Key: f.Key, Label: f.Label.EN, LabelAr: f.Label.AR,
			Description: f.Description, Asks: f.Asks, CanBeNotApplicable: f.CanBeNotApplicable, AppliesWhen: f.AppliesWhen,
			Question: f.Question.EN, QuestionAr: f.Question.AR,
		}
	}
	return rows
}

// ruleSet turns a stored template version into the engine's rule data.
func ruleSet(name string, nameAr *string, v store.BriefTemplateVersion, fields []store.BriefTemplateField) brief.RuleSet {
	rs := brief.RuleSet{
		Name:      brief.Text{EN: name, AR: name},
		Version:   v.Version,
		Threshold: brief.Threshold{Percent: v.PassThreshold, Inclusive: v.ThresholdInclusive},
		Fields:    make([]brief.Field, len(fields)),
	}
	if nameAr != nil {
		rs.Name.AR = *nameAr
	}
	for i, f := range fields {
		rs.Fields[i] = brief.Field{
			Key: f.Key, Label: brief.Text{EN: f.Label, AR: f.LabelAr}, Description: f.Description, Asks: f.Asks,
			CanBeNotApplicable: f.CanBeNotApplicable, AppliesWhen: f.AppliesWhen,
			Question: brief.Text{EN: f.Question, AR: f.QuestionAr},
		}
	}
	return rs
}

func (s *Service) ListBriefTemplates(ctx context.Context) ([]store.ListBriefTemplatesRow, error) {
	rows, err := store.New(s.pool).ListBriefTemplates(ctx)
	return rows, store.Classify(err)
}

func (s *Service) GetBriefTemplate(ctx context.Context, id uuid.UUID) (BriefTemplate, error) {
	q, release, err := s.reads(ctx)
	if err != nil {
		return BriefTemplate{}, err
	}
	defer release()
	t, err := q.GetBriefTemplate(ctx, id)
	if err != nil {
		return BriefTemplate{}, store.Classify(err)
	}
	v, err := q.GetLatestBriefTemplateVersion(ctx, id)
	if err != nil {
		return BriefTemplate{}, store.Classify(err)
	}
	fields, err := q.ListBriefTemplateFields(ctx, v.ID)
	if err != nil {
		return BriefTemplate{}, store.Classify(err)
	}
	versions, err := q.ListBriefTemplateVersions(ctx, id)
	if err != nil {
		return BriefTemplate{}, store.Classify(err)
	}
	return BriefTemplate{BriefTemplate: t, Version: v, Fields: fields, Versions: versions}, nil
}

func (s *Service) CreateBriefTemplate(ctx context.Context, actor domain.Actor, in BriefTemplateInput) (BriefTemplate, error) {
	if err := requireAdmin(actor); err != nil {
		return BriefTemplate{}, err
	}
	c, err := cleanBriefTemplate(in)
	if err != nil {
		return BriefTemplate{}, err
	}
	var id uuid.UUID
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		t, err := q.CreateBriefTemplate(ctx, store.CreateBriefTemplateParams{Name: c.name, NameAr: c.nameAr, Description: c.desc, CreatedBy: actor.UserID})
		if err != nil {
			return err
		}
		id = t.ID
		v, err := insertTemplateVersion(ctx, q, actor, t.ID, 1, c)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{
			action: "brief_template.created", entityType: "brief_template", entityID: t.ID,
			after: map[string]any{"template": t, "version": v, "fields": c.fields},
		})
	})
	if err != nil {
		return BriefTemplate{}, store.Classify(err)
	}
	return s.GetBriefTemplate(ctx, id)
}

func insertTemplateVersion(ctx context.Context, q *store.Queries, actor domain.Actor, templateID uuid.UUID, version int64, c cleanTemplate) (store.BriefTemplateVersion, error) {
	v, err := q.InsertBriefTemplateVersion(ctx, store.InsertBriefTemplateVersionParams{
		TemplateID: templateID, Version: version, PassThreshold: c.threshold.Percent, ThresholdInclusive: c.threshold.Inclusive,
		Note: c.note, CreatedBy: actor.UserID,
	})
	if err != nil {
		return store.BriefTemplateVersion{}, err
	}
	if _, err := q.InsertBriefTemplateFields(ctx, fieldRows(v.ID, c.fields)); err != nil {
		return store.BriefTemplateVersion{}, err
	}
	return v, nil
}

// UpdateBriefTemplate renames a template and, when its fields or pass mark changed, saves a new version.
// Checks already run keep the version they used.
func (s *Service) UpdateBriefTemplate(ctx context.Context, actor domain.Actor, id uuid.UUID, in BriefTemplateInput) (BriefTemplate, error) {
	if err := requireAdmin(actor); err != nil {
		return BriefTemplate{}, err
	}
	c, err := cleanBriefTemplate(in)
	if err != nil {
		return BriefTemplate{}, err
	}
	err = store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockBriefTemplate(ctx, id)
		if err != nil {
			return err
		}
		current, err := q.GetLatestBriefTemplateVersion(ctx, id)
		if err != nil {
			return err
		}
		currentFields, err := q.ListBriefTemplateFields(ctx, current.ID)
		if err != nil {
			return err
		}
		after, err := q.UpdateBriefTemplate(ctx, store.UpdateBriefTemplateParams{ID: id, Name: c.name, NameAr: c.nameAr, Description: c.desc})
		if err != nil {
			return err
		}
		changed := current.PassThreshold != c.threshold.Percent || current.ThresholdInclusive != c.threshold.Inclusive ||
			!sameFields(ruleSet("", nil, current, currentFields).Fields, c.fields)
		var version *store.BriefTemplateVersion
		if changed {
			v, err := insertTemplateVersion(ctx, q, actor, id, current.Version+1, c)
			if err != nil {
				return err
			}
			version = &v
		}
		return record(ctx, q, actor, auditEntry{
			action: "brief_template.updated", entityType: "brief_template", entityID: id,
			before: map[string]any{"template": before, "version": current.Version},
			after:  map[string]any{"template": after, "new_version": version, "fields": c.fields},
		})
	})
	if err != nil {
		return BriefTemplate{}, store.Classify(err)
	}
	return s.GetBriefTemplate(ctx, id)
}

func sameFields(a, b []brief.Field) bool {
	return slices.EqualFunc(a, b, func(x, y brief.Field) bool { return x == y })
}

// ArchiveBriefTemplate takes a template out of the pickers. Checks that used it keep it.
func (s *Service) ArchiveBriefTemplate(ctx context.Context, actor domain.Actor, id uuid.UUID) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	err := store.InTx(ctx, s.pool, func(q *store.Queries) error {
		before, err := q.LockBriefTemplate(ctx, id)
		if err != nil {
			return err
		}
		after, err := q.ArchiveBriefTemplate(ctx, id)
		if err != nil {
			return err
		}
		return record(ctx, q, actor, auditEntry{action: "brief_template.archived", entityType: "brief_template", entityID: id, before: before, after: after})
	})
	return store.Classify(err)
}
