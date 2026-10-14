package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"studioos/platform/internal/domain"
	"studioos/platform/internal/reqctx"
	"studioos/platform/internal/service"
)

type apiError struct {
	Status  int                 `json:"-"`
	Code    string              `json:"code" doc:"Stable machine-readable error code"`
	Message string              `json:"message"`
	Errors  []*huma.ErrorDetail `json:"errors,omitempty"`
}

func (e *apiError) Error() string {
	return e.Message
}

func (e *apiError) GetStatus() int {
	return e.Status
}

func (e *apiError) ContentType(string) string {
	return "application/problem+json"
}

func init() {
	huma.DefaultArrayNullable = false
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		details := make([]*huma.ErrorDetail, 0, len(errs))
		for _, err := range errs {
			var d *huma.ErrorDetail
			if errors.As(err, &d) {
				details = append(details, d)
				continue
			}
			details = append(details, &huma.ErrorDetail{Message: err.Error()})
		}
		return &apiError{Status: status, Code: codeForStatus(status), Message: msg, Errors: details}
	}
}

func codeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusUnauthorized:
		return "unauthenticated"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusUnprocessableEntity:
		return "validation_failed"
	}
	return "internal"
}

func toAPIError(ctx context.Context, err error) error {
	var fe *domain.FieldError
	switch {
	case errors.As(err, &fe):
		return &apiError{
			Status:  http.StatusUnprocessableEntity,
			Code:    "invalid_" + fe.Field,
			Message: fe.Error(),
		}
	case errors.Is(err, domain.ErrNotFound):
		return &apiError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
	case errors.Is(err, domain.ErrConflict):
		return &apiError{Status: http.StatusConflict, Code: "conflict", Message: err.Error()}
	case errors.Is(err, domain.ErrForbidden):
		return &apiError{Status: http.StatusForbidden, Code: "forbidden", Message: err.Error()}
	case errors.Is(err, domain.ErrRateLimited):
		return &apiError{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: err.Error()}
	case errors.Is(err, service.ErrSpendingCapReached):
		return &apiError{Status: http.StatusTooManyRequests, Code: "spending_cap_reached", Message: err.Error()}
	case errors.Is(err, service.ErrReplyInProgress):
		return &apiError{Status: http.StatusConflict, Code: "busy", Message: err.Error()}
	case errors.Is(err, service.ErrBriefCheckInProgress):
		return &apiError{Status: http.StatusConflict, Code: "check_in_progress", Message: err.Error()}
	case errors.Is(err, service.ErrJobsUnavailable):
		return &apiError{Status: http.StatusServiceUnavailable, Code: "jobs_unavailable", Message: err.Error()}
	case errors.Is(err, service.ErrLLMUnavailable):
		return &apiError{Status: http.StatusServiceUnavailable, Code: "assistant_unavailable", Message: err.Error()}
	case errors.Is(err, service.ErrStorageUnavailable):
		return &apiError{Status: http.StatusServiceUnavailable, Code: "storage_unavailable", Message: err.Error()}
	}
	id, _ := reqctx.RequestID(ctx)
	slog.ErrorContext(ctx, "unhandled error", "error", err, "request_id", id)
	return &apiError{Status: http.StatusInternalServerError, Code: "internal", Message: "internal error"}
}
