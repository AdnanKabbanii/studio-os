package brief

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"studioos/platform/internal/domain"
)

const (
	maxValueRunes    = 4000
	maxNoteRunes     = 2000
	maxQuestionRunes = 2000
	maxQuoteRunes    = 600
	maxEvidence      = 5
)

// Notes added by the checks below; the model's own notes come first.
const (
	NoteUnverified    = "The quoted evidence isn't in the documents, so this needs checking."
	NoteNoValue       = "Marked as filled without a value."
	NoteNotApplicable = "Marked as not applicable, but the template requires this field."
	NoteNotReported   = "The check didn't report on this field."
)

type Item struct {
	Key        string
	Position   int64
	Status     domain.BriefItemStatus
	Value      string
	Note       string
	QuestionEN string
	QuestionAR string
	Evidence   []Evidence
}

func fieldSchema(keys []string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"key", "status", "value", "evidence", "note", "question_en", "question_ar"},
		"properties": map[string]any{
			"key":    map[string]any{"type": "string", "enum": keys},
			"status": map[string]any{"type": "string", "enum": []string{"present", "unclear", "missing", "not_applicable"}},
			"value":  map[string]any{"type": "string"},
			"evidence": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"document", "page", "quote"},
					"properties": map[string]any{
						"document": map[string]any{"type": "integer"},
						"page":     map[string]any{"type": "integer"},
						"quote":    map[string]any{"type": "string"},
					},
				},
			},
			"note":        map[string]any{"type": "string"},
			"question_en": map[string]any{"type": "string"},
			"question_ar": map[string]any{"type": "string"},
		},
	}
}

// Schema is one list of fields whose keys must come from the template. A property per field would
// guarantee completeness, but its grammar is too large for structured outputs; Apply covers any field
// the model leaves out.
func (rs RuleSet) Schema() map[string]any {
	var keys []string
	for _, f := range rs.Fields {
		keys = append(keys, f.Key)
	}
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"fields"},
		"properties": map[string]any{
			"fields": map[string]any{"type": "array", "items": fieldSchema(keys)},
		},
	}
}

// Instructions describes the template's fields for the system prompt.
func (rs RuleSet) Instructions() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## The template: %s (version %d)\n\n", rs.Name.EN, rs.Version)
	for _, f := range rs.Fields {
		who := "the client"
		if f.Asks == domain.BriefAsksInternal {
			who = "the organisation's own team"
		}
		fmt.Fprintf(&b, "- `%s` - %s.", f.Key, f.Label.EN)
		if f.Description != "" {
			fmt.Fprintf(&b, " %s", f.Description)
		}
		fmt.Fprintf(&b, " Questions go to %s.", who)
		switch {
		case f.AppliesWhen != "":
			fmt.Fprintf(&b, " Applies %s.", f.AppliesWhen)
		case f.CanBeNotApplicable:
			b.WriteString(" May not apply.")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Render lays a document out for the model with a marker before each page, slide, sheet or section.
func Render(d Document, unit domain.TextUnit) string {
	label := "Page"
	switch unit {
	case domain.UnitSlide:
		label = "Slide"
	case domain.UnitSheet:
		label = "Sheet"
	case domain.UnitSection:
		label = "Section"
	case domain.UnitPage:
	}
	var b strings.Builder
	for _, p := range d.Pages {
		fmt.Fprintf(&b, "[%s %d]\n%s\n\n", label, p.Number, strings.TrimSpace(p.Text))
	}
	return strings.TrimSpace(b.String())
}

type modelField struct {
	Key        string     `json:"key"`
	Status     string     `json:"status"`
	Value      string     `json:"value"`
	Evidence   []Evidence `json:"evidence"`
	Note       string     `json:"note"`
	QuestionEN string     `json:"question_en"`
	QuestionAR string     `json:"question_ar"`
}

type modelOutput struct {
	Fields []modelField `json:"fields"`
}

// Apply turns the model's answer into the check's items, in the template's order, and enforces what the
// model can't be trusted to: a filled field needs a value and a quote that really is in the documents,
// "not applicable" only where the template allows it, and every gap gets a question in both languages.
func Apply(rs RuleSet, output []byte, docs []Document) ([]Item, error) {
	var out modelOutput
	if err := json.Unmarshal(output, &out); err != nil {
		return nil, fmt.Errorf("read brief check output: %w", err)
	}
	c := newCorpus(docs)
	reported := map[string]modelField{}
	for _, m := range out.Fields {
		if _, seen := reported[m.Key]; !seen {
			reported[m.Key] = m
		}
	}
	var items []Item
	for i, f := range rs.Fields {
		m, ok := reported[f.Key]
		if !ok {
			m = modelField{Status: string(domain.BriefItemUnclear), Note: NoteNotReported}
		}
		it := Item{
			Key:        f.Key,
			Position:   int64(i + 1),
			Status:     domain.BriefItemStatus(m.Status),
			Value:      clip(m.Value, maxValueRunes),
			Note:       clip(m.Note, maxNoteRunes),
			QuestionEN: clip(m.QuestionEN, maxQuestionRunes),
			QuestionAR: clip(m.QuestionAR, maxQuestionRunes),
		}
		for _, ev := range m.Evidence {
			if len(it.Evidence) == maxEvidence {
				break
			}
			ev.Quote = clip(ev.Quote, maxQuoteRunes)
			if found, ok := c.locate(ev); ok {
				it.Evidence = append(it.Evidence, found)
			}
		}
		settle(&it, f, len(m.Evidence) > 0)
		items = append(items, it)
	}
	return items, nil
}

func settle(it *Item, f Field, hadEvidence bool) {
	switch it.Status {
	case domain.BriefItemPresent:
		switch {
		case it.Value == "":
			it.Status, it.Note = domain.BriefItemUnclear, addNote(it.Note, NoteNoValue)
		case len(it.Evidence) == 0:
			it.Status, it.Note = domain.BriefItemUnclear, addNote(it.Note, NoteUnverified)
		}
	case domain.BriefItemNotApplicable:
		if !f.CanBeNotApplicable {
			it.Status, it.Note = domain.BriefItemUnclear, addNote(it.Note, NoteNotApplicable)
		}
	case domain.BriefItemUnclear:
		if hadEvidence && len(it.Evidence) == 0 {
			it.Note = addNote(it.Note, NoteUnverified)
		}
	case domain.BriefItemMissing:
		it.Value, it.Evidence = "", nil
	default:
		it.Status = domain.BriefItemUnclear
	}
	switch it.Status {
	case domain.BriefItemPresent, domain.BriefItemNotApplicable:
		it.QuestionEN, it.QuestionAR = "", ""
	case domain.BriefItemMissing, domain.BriefItemUnclear:
		if it.QuestionEN == "" {
			it.QuestionEN = f.Question.EN
		}
		if it.QuestionAR == "" {
			it.QuestionAR = f.Question.AR
		}
	}
}

func addNote(note, add string) string {
	if note == "" {
		return add
	}
	return clip(note+" "+add, maxNoteRunes)
}

func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:max]))
}
