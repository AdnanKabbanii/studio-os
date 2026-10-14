package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type ProjectCode string

var projectCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}-[0-9]{4}-[0-9]{3,}$`)

func NewProjectCode(prefix string, year, number int64) (ProjectCode, error) {
	if !projectCodePrefixPattern.MatchString(prefix) {
		return "", invalid("project_code", "prefix must be 2 to 10 capital letters or digits, starting with a letter")
	}
	if year < 2020 || year > 2999 {
		return "", invalid("project_code", fmt.Sprintf("year %d out of range", year))
	}
	if number < 1 {
		return "", invalid("project_code", fmt.Sprintf("number %d out of range", number))
	}
	return ProjectCode(fmt.Sprintf("%s-%04d-%03d", prefix, year, number)), nil
}

func ParseProjectCode(s string) (ProjectCode, error) {
	if !projectCodePattern.MatchString(s) {
		return "", invalid("project_code", "expected PREFIX-YYYY-NNN")
	}
	return ProjectCode(s), nil
}

// ProjectYear is the calendar year of t in the given time zone.
func ProjectYear(t time.Time, loc *time.Location) int64 {
	return int64(t.In(loc).Year())
}

func CleanText(field, s string, maxRunes int) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n == 0 {
		return "", invalid(field, "required")
	}
	if n > maxRunes {
		return "", invalid(field, fmt.Sprintf("must be at most %d characters", maxRunes))
	}
	return s, nil
}

func CleanOptionalText(field string, s *string, maxRunes int) (*string, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	v, err := CleanText(field, *s, maxRunes)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

type Actor struct {
	UserID uuid.UUID
	Role   Role
}
