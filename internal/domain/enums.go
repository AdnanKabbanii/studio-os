package domain

import "slices"

type ProjectStatus string

const (
	ProjectStatusActive    ProjectStatus = "active"
	ProjectStatusOnHold    ProjectStatus = "on_hold"
	ProjectStatusCompleted ProjectStatus = "completed"
	ProjectStatusCancelled ProjectStatus = "cancelled"
)

func AllProjectStatuses() []ProjectStatus {
	return []ProjectStatus{ProjectStatusActive, ProjectStatusOnHold, ProjectStatusCompleted, ProjectStatusCancelled}
}

func ParseProjectStatus(s string) (ProjectStatus, error) {
	return parse("status", s, AllProjectStatuses())
}

type Role string

const (
	RoleAdmin  Role = "admin"
	RoleLead   Role = "lead"
	RoleMember Role = "member"
)

func AllRoles() []Role {
	return []Role{RoleAdmin, RoleLead, RoleMember}
}

func ParseRole(s string) (Role, error) {
	return parse("role", s, AllRoles())
}

type Locale string

const (
	LocaleArabic  Locale = "ar"
	LocaleEnglish Locale = "en"
)

func AllLocales() []Locale {
	return []Locale{LocaleArabic, LocaleEnglish}
}

type DocumentKind string

const (
	DocumentKindSOP      DocumentKind = "sop"
	DocumentKindTemplate DocumentKind = "template"
	DocumentKindBrief    DocumentKind = "brief"
	DocumentKindDrawing  DocumentKind = "drawing"
	DocumentKindRender   DocumentKind = "render"
	DocumentKindContract DocumentKind = "contract"
	DocumentKindOther    DocumentKind = "other"
)

func AllDocumentKinds() []DocumentKind {
	return []DocumentKind{
		DocumentKindSOP, DocumentKindTemplate, DocumentKindBrief, DocumentKindDrawing,
		DocumentKindRender, DocumentKindContract, DocumentKindOther,
	}
}

func (k DocumentKind) CompanyWide() bool {
	switch k {
	case DocumentKindSOP, DocumentKindTemplate:
		return true
	case DocumentKindBrief, DocumentKindDrawing, DocumentKindRender, DocumentKindContract, DocumentKindOther:
		return false
	}
	return false
}

type Language string

const (
	LanguageArabic  Language = "ar"
	LanguageEnglish Language = "en"
	LanguageMixed   Language = "mixed"
)

type Effort string

const (
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
	EffortXHigh  Effort = "xhigh"
	EffortMax    Effort = "max"
)

func AllEfforts() []Effort {
	return []Effort{EffortLow, EffortMedium, EffortHigh, EffortXHigh, EffortMax}
}

func parse[T ~string](field, s string, allowed []T) (T, error) {
	v := T(s)
	if slices.Contains(allowed, v) {
		return v, nil
	}
	return "", invalid(field, "unknown value "+s)
}
