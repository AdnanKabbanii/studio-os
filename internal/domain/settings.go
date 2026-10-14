package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

const (
	DefaultProjectCodePrefix = "PRJ"
	DefaultTimezone          = "UTC"
	MaxOrganisationNameRunes = 120
)

var projectCodePrefixPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

// Settings are the organisation's own choices. Working days are ISO weekdays as time.Weekday values.
type Settings struct {
	OrganisationName  string
	ProjectCodePrefix string
	Timezone          string
	WorkingDays       []time.Weekday
}

func DefaultSettings() Settings {
	return Settings{
		ProjectCodePrefix: DefaultProjectCodePrefix,
		Timezone:          DefaultTimezone,
		WorkingDays:       []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday},
	}
}

// NewSettings validates what an admin entered. Working days are ISO numbers: 1 is Monday and 7 is Sunday.
func NewSettings(name, prefix, timezone string, isoDays []int64) (Settings, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > MaxOrganisationNameRunes {
		return Settings{}, invalid("organisation_name", fmt.Sprintf("must be at most %d characters", MaxOrganisationNameRunes))
	}
	prefix = strings.ToUpper(strings.TrimSpace(prefix))
	if !projectCodePrefixPattern.MatchString(prefix) {
		return Settings{}, invalid("project_code_prefix", "use 2 to 10 letters or digits, starting with a letter")
	}
	timezone = strings.TrimSpace(timezone)
	if _, err := time.LoadLocation(timezone); err != nil || timezone == "" || timezone == "Local" {
		return Settings{}, invalid("timezone", "unknown time zone; use a name like Europe/Berlin or UTC")
	}
	days, err := weekdaysFromISO(isoDays)
	if err != nil {
		return Settings{}, err
	}
	return Settings{OrganisationName: name, ProjectCodePrefix: prefix, Timezone: timezone, WorkingDays: days}, nil
}

func weekdaysFromISO(iso []int64) ([]time.Weekday, error) {
	var days []time.Weekday
	for _, n := range iso {
		if n < 1 || n > 7 {
			return nil, invalid("working_days", "weekdays are numbered 1 (Monday) to 7 (Sunday)")
		}
		d := time.Weekday(n % 7)
		if !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		return nil, invalid("working_days", "choose at least one working day")
	}
	slices.Sort(days)
	if days[0] == time.Sunday {
		days = append(days[1:], time.Sunday)
	}
	return days, nil
}

func (s Settings) ISOWorkingDays() []int64 {
	out := make([]int64, len(s.WorkingDays))
	for i, d := range s.WorkingDays {
		out[i] = int64(d)
		if d == time.Sunday {
			out[i] = 7
		}
	}
	return out
}

// Location is the organisation's time zone; a stored name that no longer loads falls back to UTC.
func (s Settings) Location() *time.Location {
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return time.UTC
	}
	return loc
}

func (s Settings) IsWorkingDay(t time.Time) bool {
	return slices.Contains(s.WorkingDays, t.In(s.Location()).Weekday())
}

// NextWorkingDay is the first working day after t, as a date in the organisation's time zone.
func (s Settings) NextWorkingDay(t time.Time) time.Time {
	loc := s.Location()
	d := t.In(loc)
	for range 7 {
		d = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, loc)
		if s.IsWorkingDay(d) {
			return d
		}
	}
	return d
}
