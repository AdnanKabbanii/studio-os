package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"studioos/platform/internal/domain"
)

func TestNewProjectCode(t *testing.T) {
	tests := []struct {
		prefix       string
		year, number int64
		want         domain.ProjectCode
		wantErr      bool
	}{
		{"PRJ", 2026, 1, "PRJ-2026-001", false},
		{"PRJ", 2026, 18, "PRJ-2026-018", false},
		{"ACME7", 2026, 1234, "ACME7-2026-1234", false},
		{"PRJ", 2026, 0, "", true},
		{"PRJ", 2019, 1, "", true},
		{"prj", 2026, 1, "", true},
		{"P", 2026, 1, "", true},
		{"1PRJ", 2026, 1, "", true},
	}
	for _, tt := range tests {
		got, err := domain.NewProjectCode(tt.prefix, tt.year, tt.number)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("NewProjectCode(%q, %d, %d) = %q, %v", tt.prefix, tt.year, tt.number, got, err)
		}
		if tt.wantErr && !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("NewProjectCode(%q, %d, %d) error should wrap ErrInvalid, got %v", tt.prefix, tt.year, tt.number, err)
		}
	}
}

func TestParseProjectCode(t *testing.T) {
	for _, s := range []string{"PRJ-2026-001", "ACME-2026-12345"} {
		if _, err := domain.ParseProjectCode(s); err != nil {
			t.Errorf("ParseProjectCode(%q) failed: %v", s, err)
		}
	}
	for _, s := range []string{"", "PRJ-26-001", "prj-2026-001", "PRJ-2026-01", "PRJ-2026-001 ", "P-2026-001"} {
		if _, err := domain.ParseProjectCode(s); err == nil {
			t.Errorf("ParseProjectCode(%q) should fail", s)
		}
	}
}

func TestProjectYearUsesTheGivenZone(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("time zone data unavailable: %v", err)
	}
	newYearInBerlin := time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)
	if got := domain.ProjectYear(newYearInBerlin, berlin); got != 2027 {
		t.Errorf("ProjectYear in Berlin = %d, want 2027", got)
	}
	if got := domain.ProjectYear(newYearInBerlin, time.UTC); got != 2026 {
		t.Errorf("ProjectYear in UTC = %d, want 2026", got)
	}
}

func TestNewSettings(t *testing.T) {
	s, err := domain.NewSettings("  Acme Studio ", " acme ", "Europe/Berlin", []int64{7, 1, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	if s.OrganisationName != "Acme Studio" || s.ProjectCodePrefix != "ACME" || s.Timezone != "Europe/Berlin" {
		t.Errorf("settings not cleaned: %+v", s)
	}
	if want := []int64{1, 2, 7}; !slices.Equal(s.ISOWorkingDays(), want) {
		t.Errorf("working days = %v, want %v", s.ISOWorkingDays(), want)
	}

	bad := []struct {
		name, prefix, zone string
		days               []int64
		field              string
	}{
		{"", "P", "UTC", []int64{1}, "project_code_prefix"},
		{"", "PRJ", "Mars/Olympus", []int64{1}, "timezone"},
		{"", "PRJ", "", []int64{1}, "timezone"},
		{"", "PRJ", "UTC", nil, "working_days"},
		{"", "PRJ", "UTC", []int64{0}, "working_days"},
		{"", "PRJ", "UTC", []int64{8}, "working_days"},
	}
	for _, tt := range bad {
		_, err := domain.NewSettings(tt.name, tt.prefix, tt.zone, tt.days)
		var fe *domain.FieldError
		if !errors.As(err, &fe) || fe.Field != tt.field {
			t.Errorf("NewSettings(%q, %q, %v) = %v, want a %s error", tt.prefix, tt.zone, tt.days, err, tt.field)
		}
	}
}

func TestWorkingDays(t *testing.T) {
	s, err := domain.NewSettings("", "PRJ", "UTC", []int64{7, 1, 2, 3, 4})
	if err != nil {
		t.Fatal(err)
	}
	friday := time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)
	sunday := friday.AddDate(0, 0, 2)
	if s.IsWorkingDay(friday) || !s.IsWorkingDay(sunday) {
		t.Error("Sunday to Thursday week: Friday is off, Sunday is on")
	}
	if got := s.NextWorkingDay(friday); !got.Equal(time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("next working day after Friday = %v, want Sunday", got)
	}
	if def := domain.DefaultSettings(); def.IsWorkingDay(sunday) || !def.IsWorkingDay(friday) {
		t.Error("the default week is Monday to Friday")
	}
}

func TestCleanText(t *testing.T) {
	got, err := domain.CleanText("title", "  جناح المعرض  ", 200)
	if err != nil || got != "جناح المعرض" {
		t.Errorf("CleanText = %q, %v", got, err)
	}
	if _, err := domain.CleanText("title", "   ", 200); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("blank title should be invalid, got %v", err)
	}
	if _, err := domain.CleanText("title", "مرحبا", 4); err == nil {
		t.Error("length must count characters, not bytes")
	}
}

func TestParseEnums(t *testing.T) {
	if _, err := domain.ParseProjectStatus("on_hold"); err != nil {
		t.Error(err)
	}
	if _, err := domain.ParseProjectStatus("ON_HOLD"); err == nil {
		t.Error("status parsing must be exact")
	}
	if _, err := domain.ParseRole("owner"); err == nil {
		t.Error("unknown role must be rejected")
	}
	if _, err := domain.ParseBriefAsks("client"); err != nil {
		t.Error(err)
	}
}
