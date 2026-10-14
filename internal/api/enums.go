package api

import (
	"github.com/danielgtaylor/huma/v2"

	"studioos/platform/internal/domain"
)

type statusValue domain.ProjectStatus

func (statusValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllProjectStatuses())
}

func enumSchema[T ~string](values []T) *huma.Schema {
	enum := make([]any, len(values))
	for i, v := range values {
		enum[i] = string(v)
	}
	return &huma.Schema{Type: huma.TypeString, Enum: enum}
}

type roleValue domain.Role

func (roleValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllRoles())
}

type localeValue domain.Locale

func (localeValue) Schema(huma.Registry) *huma.Schema {
	return enumSchema(domain.AllLocales())
}
