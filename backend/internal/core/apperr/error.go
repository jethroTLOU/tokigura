package apperr

import (
	"errors"
	"maps"
	"net/http"
)

type ErrorCode string

const (
	CodeBadRequest       ErrorCode = "bad_request"
	CodeValidationFailed ErrorCode = "validation_failed"
	CodeUnauthorized     ErrorCode = "unauthorized"
	CodeForbidden        ErrorCode = "forbidden"
	CodeNotFound         ErrorCode = "not_found"
	CodeConflict         ErrorCode = "conflict"
	CodeTooManyRequests  ErrorCode = "too_many_requests"
	CodeInternal         ErrorCode = "internal_error"
)

type AppError struct {
	Status  int
	Code    ErrorCode
	Message string
	Details map[string]any
}

func (e *AppError) Error() string {
	return e.Message
}

func (e *AppError) With(key string, val any) *AppError {
	details := maps.Clone(e.Details)
	if details == nil {
		details = make(map[string]any, 1)
	}
	details[key] = val

	return &AppError{
		Status:  e.Status,
		Code:    e.Code,
		Message: e.Message,
		Details: details,
	}
}

func BadRequest(msg string) *AppError {
	return &AppError{Status: http.StatusBadRequest, Code: CodeBadRequest, Message: msg}
}

func Unauthorized(msg string) *AppError {
	return &AppError{Status: http.StatusUnauthorized, Code: CodeUnauthorized, Message: msg}
}

func Forbidden(msg string) *AppError {
	return &AppError{Status: http.StatusForbidden, Code: CodeForbidden, Message: msg}
}

func NotFound(msg string) *AppError {
	return &AppError{Status: http.StatusNotFound, Code: CodeNotFound, Message: msg}
}

func Conflict(msg string) *AppError {
	return &AppError{Status: http.StatusConflict, Code: CodeConflict, Message: msg}
}

func TooManyRequests(msg string) *AppError {
	return &AppError{Status: http.StatusTooManyRequests, Code: CodeTooManyRequests, Message: msg}
}

func Validation(details map[string]any) *AppError {
	return &AppError{
		Status:  http.StatusBadRequest,
		Code:    CodeValidationFailed,
		Message: "Validation error.",
		Details: details,
	}
}

func IsCode(err error, code ErrorCode) bool {
	if appErr, ok := errors.AsType[*AppError](err); ok {
		return appErr.Code == code
	}
	return false
}
