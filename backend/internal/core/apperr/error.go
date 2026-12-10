package apperr

import (
	"errors"
	"fmt"
	"maps"
)

type Kind uint8

const (
	KindInternal Kind = iota
	KindBadRequest
	KindValidation
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindTooManyRequests
)

type AppError struct {
	Kind    Kind
	Code    string
	Message string
	Details map[string]any
	Err     error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func (e *AppError) Is(target error) bool {
	t, ok := target.(*AppError) //nolint:errorlint // Is checks exact target type per errors.Is contract
	return ok && e.Code != "" && e.Code == t.Code
}

func (e *AppError) Wrap(err error) *AppError {
	cp := *e
	cp.Err = err
	return &cp
}

func (e *AppError) With(key string, val any) *AppError {
	details := maps.Clone(e.Details)
	if details == nil {
		details = make(map[string]any, 1)
	}
	details[key] = val

	cp := *e
	cp.Details = details
	return &cp
}

func BadRequest(code, msg string) *AppError {
	return &AppError{Kind: KindBadRequest, Code: code, Message: msg}
}

func Validation(code, msg string, details map[string]any) *AppError {
	return &AppError{
		Kind:    KindValidation,
		Code:    code,
		Message: msg,
		Details: details,
	}
}

func Unauthorized(code, msg string) *AppError {
	return &AppError{Kind: KindUnauthorized, Code: code, Message: msg}
}

func Forbidden(code, msg string) *AppError {
	return &AppError{Kind: KindForbidden, Code: code, Message: msg}
}

func NotFound(code, msg string) *AppError {
	return &AppError{Kind: KindNotFound, Code: code, Message: msg}
}

func Conflict(code, msg string) *AppError {
	return &AppError{Kind: KindConflict, Code: code, Message: msg}
}

func TooManyRequests(code, msg string) *AppError {
	return &AppError{Kind: KindTooManyRequests, Code: code, Message: msg}
}

func IsKind(err error, kind Kind) bool {
	if appErr, ok := errors.AsType[*AppError](err); ok {
		return appErr.Kind == kind
	}
	return false
}
