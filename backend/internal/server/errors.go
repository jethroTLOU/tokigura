package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
)

type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func Wrap(fn HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			HandleError(w, r, err)
		}
	}
}

var errorMap = map[apperr.ErrorCode]int{
	apperr.CodeConflict:         http.StatusConflict,
	apperr.CodeValidationFailed: http.StatusBadRequest,
	apperr.CodeInternal:         http.StatusInternalServerError,
	apperr.CodeNotFound:         http.StatusNotFound,
	apperr.CodeUnauthorized:     http.StatusUnauthorized,
	apperr.CodeForbidden:        http.StatusForbidden,
	apperr.CodeBadRequest:       http.StatusBadRequest,
	apperr.CodeTooManyRequests:  http.StatusTooManyRequests,
}

func HandleError(w http.ResponseWriter, r *http.Request, e error) {
	ctx := r.Context()
	status := http.StatusInternalServerError

	if err, ok := errors.AsType[*apperr.AppError](e); ok {
		if mappedStatus, exists := errorMap[err.Code]; exists {
			status = mappedStatus
		} else {
			slog.WarnContext(
				ctx,
				"application error code has no mapped http status",
				"code",
				err.Code,
			)
		}

		if status >= http.StatusInternalServerError {
			slog.ErrorContext(ctx, "internal server error",
				"method", r.Method,
				"path", r.URL.Path,
				"code", err.Code,
				"details", err.Details,
				"err", e.Error(),
			)
			_ = WriteJSON(w, status, Map{"message": "Internal Server Error"})
			return
		}

		if status == http.StatusTooManyRequests {
			slog.WarnContext(ctx, "rate limit exceeded",
				"method", r.Method,
				"path", r.URL.Path,
				"code", err.Code,
				"err", e.Error(),
			)
		} else {
			slog.DebugContext(ctx, "client error",
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"code", err.Code,
				"err", e.Error(),
			)
		}

		response := Map{
			"message": err.Message,
			"code":    err.Code,
		}
		if len(err.Details) > 0 {
			response["details"] = err.Details
		}

		_ = WriteJSON(w, status, response)
		return
	}

	if errors.Is(e, context.Canceled) && ctx.Err() != nil {
		slog.DebugContext(ctx, "request canceled by client",
			"method", r.Method,
			"path", r.URL.Path,
			"err", e.Error(),
		)
		return
	}

	slog.ErrorContext(ctx, "unhandled error",
		"method", r.Method,
		"path", r.URL.Path,
		"err", e.Error(),
	)
	_ = WriteJSON(w, status, Map{"message": "Internal Server Error"})
}
