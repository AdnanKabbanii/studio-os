package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/anthropics/anthropic-sdk-go"
)

var (
	ErrNotConfigured  = errors.New("claude is not configured: set ANTHROPIC_API_KEY")
	ErrInvalidRequest = errors.New("invalid claude request")
	ErrTruncated      = errors.New("claude output was cut off before it finished")
	ErrInvalidOutput  = errors.New("claude output does not match the route's schema")
	ErrUnexpectedStop = errors.New("claude stopped for a reason this route does not handle")
)

type ErrorCode string

const (
	CodeInvalidRequest  ErrorCode = "invalid_request"
	CodeAuthentication  ErrorCode = "authentication"
	CodePermission      ErrorCode = "permission"
	CodeNotFound        ErrorCode = "not_found"
	CodeRequestTooLarge ErrorCode = "request_too_large"
	CodeBilling         ErrorCode = "billing"
	CodeRateLimited     ErrorCode = "rate_limited"
	CodeOverloaded      ErrorCode = "overloaded"
	CodeAPIError        ErrorCode = "api_error"
	CodeTimeout         ErrorCode = "timeout"
	CodeNetwork         ErrorCode = "network"
	CodeCanceled        ErrorCode = "canceled"
	CodeIncomplete      ErrorCode = "incomplete"
)

// Retryable reports whether trying again later may succeed. The SDK has already retried these.
func (c ErrorCode) Retryable() bool {
	switch c {
	case CodeRateLimited, CodeOverloaded, CodeAPIError, CodeTimeout, CodeNetwork, CodeIncomplete:
		return true
	case CodeInvalidRequest, CodeAuthentication, CodePermission, CodeNotFound,
		CodeRequestTooLarge, CodeBilling, CodeCanceled:
		return false
	}
	return false
}

type Error struct {
	Code      ErrorCode
	Status    int
	RequestID string
	err       error
}

func (e *Error) Error() string {
	return fmt.Sprintf("claude %s: %v", e.Code, e.err)
}

func (e *Error) Unwrap() error { return e.err }

type RefusalError struct {
	Category    string
	Explanation string
}

func (e *RefusalError) Error() string {
	if e.Category == "" {
		return "claude declined the request"
	}
	return "claude declined the request (" + e.Category + ")"
}

func classify(err error, requestID string) *Error {
	e := &Error{Code: CodeNetwork, RequestID: requestID, err: err}
	var apiErr *anthropic.Error
	switch {
	case errors.Is(err, context.Canceled):
		e.Code = CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		e.Code = CodeTimeout
	case errors.As(err, &apiErr):
		e.Status = apiErr.StatusCode
		if apiErr.RequestID != "" {
			e.RequestID = apiErr.RequestID
		}
		e.Code = codeFor(apiErr.Type(), apiErr.StatusCode)
	}
	return e
}

func codeFor(t anthropic.ErrorType, status int) ErrorCode {
	switch t {
	case anthropic.ErrorTypeInvalidRequestError:
		return CodeInvalidRequest
	case anthropic.ErrorTypeAuthenticationError:
		return CodeAuthentication
	case anthropic.ErrorTypePermissionError:
		return CodePermission
	case anthropic.ErrorTypeNotFoundError:
		return CodeNotFound
	case anthropic.ErrorTypeRateLimitError:
		return CodeRateLimited
	case anthropic.ErrorTypeTimeoutError:
		return CodeTimeout
	case anthropic.ErrorTypeOverloadedError:
		return CodeOverloaded
	case anthropic.ErrorTypeAPIError:
		return CodeAPIError
	case anthropic.ErrorTypeBillingError:
		return CodeBilling
	}
	switch {
	case status == http.StatusRequestEntityTooLarge:
		return CodeRequestTooLarge
	case status == http.StatusTooManyRequests:
		return CodeRateLimited
	case status == 529:
		return CodeOverloaded
	case status >= http.StatusInternalServerError:
		return CodeAPIError
	case status >= http.StatusBadRequest:
		return CodeInvalidRequest
	}
	return CodeIncomplete
}
