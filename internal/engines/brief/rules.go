// Package brief is the brief completeness check (Engine C): a brief template defined by the organisation as
// rule data, the scoring, and the checks that keep the model's extraction honest. It has no database or
// network access.
package brief

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"studioos/platform/internal/domain"
)

type Text struct {
	EN string `json:"en"`
	AR string `json:"ar"`
}

type Field struct {
	Key         string
	Label       Text
	Description string
	// Asks says who can answer the field when it is missing: the client, or someone in the organisation.
	Asks domain.BriefAsks
	// CanBeNotApplicable allows the status "not applicable"; AppliesWhen then says when the field does apply.
	CanBeNotApplicable bool
	AppliesWhen        string
	Question           Text
}

// Threshold is the completeness the score must reach: above Percent, or at it when Inclusive.
type Threshold struct {
	Percent   int64
	Inclusive bool
}

type RuleSet struct {
	Name      Text
	Version   int64
	Threshold Threshold
	Fields    []Field
}

func (rs RuleSet) Field(key string) (Field, bool) {
	for _, f := range rs.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

const (
	MaxFields = 80

	maxLabelRunes       = 200
	maxDescriptionRunes = 1000
	maxAppliesWhenRunes = 500
	maxFieldQuestion    = 1000
)

var fieldKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// ValidateFields checks a template's fields before they're saved, so an admin gets a message that names the
// field, ahead of the database's own constraints.
func ValidateFields(fields []Field) error {
	if len(fields) == 0 {
		return &domain.FieldError{Field: "fields", Reason: "add at least one field"}
	}
	if len(fields) > MaxFields {
		return &domain.FieldError{Field: "fields", Reason: fmt.Sprintf("use at most %d fields", MaxFields)}
	}
	seen := map[string]bool{}
	for i, f := range fields {
		at := func(reason string) error {
			return &domain.FieldError{Field: "fields", Reason: fmt.Sprintf("field %d: %s", i+1, reason)}
		}
		switch {
		case !fieldKeyPattern.MatchString(f.Key):
			return at("the key must be lowercase letters, digits and underscores, starting with a letter (64 characters at most)")
		case seen[f.Key]:
			return at(fmt.Sprintf("the key %q is used twice", f.Key))
		case blank(f.Label.EN) || blank(f.Label.AR):
			return at("give a label in English and in Arabic")
		case tooLong(f.Label.EN, maxLabelRunes) || tooLong(f.Label.AR, maxLabelRunes):
			return at(fmt.Sprintf("labels can be at most %d characters", maxLabelRunes))
		case tooLong(f.Description, maxDescriptionRunes):
			return at(fmt.Sprintf("the description can be at most %d characters", maxDescriptionRunes))
		case !validAsks(f.Asks):
			return at("say who answers it: the client or someone inside")
		case f.AppliesWhen != "" && !f.CanBeNotApplicable:
			return at("\"applies when\" only makes sense for a field that can be not applicable")
		case tooLong(f.AppliesWhen, maxAppliesWhenRunes):
			return at(fmt.Sprintf("\"applies when\" can be at most %d characters", maxAppliesWhenRunes))
		case blank(f.Question.EN) || blank(f.Question.AR):
			return at("give the default question in English and in Arabic")
		case tooLong(f.Question.EN, maxFieldQuestion) || tooLong(f.Question.AR, maxFieldQuestion):
			return at(fmt.Sprintf("questions can be at most %d characters", maxFieldQuestion))
		}
		seen[f.Key] = true
	}
	return nil
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func tooLong(s string, max int) bool { return utf8.RuneCountInString(s) > max }

func validAsks(a domain.BriefAsks) bool {
	for _, v := range domain.AllBriefAsks() {
		if a == v {
			return true
		}
	}
	return false
}

// ValidateThreshold checks the pass mark: a whole percentage from 1 to 100.
func ValidateThreshold(t Threshold) error {
	if t.Percent < 1 || t.Percent > 100 {
		return &domain.FieldError{Field: "pass_threshold", Reason: "enter a whole percentage from 1 to 100"}
	}
	return nil
}
