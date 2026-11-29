package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
	"github.com/labstack/echo/v5"
)

var appErrorHTTPStatus = map[apperr.ErrorCode]int{
	apperr.CodeConflict:         http.StatusConflict,
	apperr.CodeValidationFailed: http.StatusBadRequest,
	apperr.CodeInternal:         http.StatusInternalServerError,
	apperr.CodeNotFound:         http.StatusNotFound,
	apperr.CodeUnauthorized:     http.StatusUnauthorized,
	apperr.CodeForbidden:        http.StatusForbidden,
	apperr.CodeBadRequest:       http.StatusBadRequest,
	apperr.CodeTooManyRequests:  http.StatusTooManyRequests,
	apperr.CodePayloadTooLarge:  http.StatusRequestEntityTooLarge,
	apperr.CodeMethodNotAllowed: http.StatusMethodNotAllowed,
	apperr.CodeRequestTimeout:   http.StatusRequestTimeout,
	apperr.CodeUnsupportedMedia: http.StatusUnsupportedMediaType,
}

var httpStatusAppCode = map[int]apperr.ErrorCode{
	http.StatusBadRequest:            apperr.CodeBadRequest,
	http.StatusUnauthorized:          apperr.CodeUnauthorized,
	http.StatusForbidden:             apperr.CodeForbidden,
	http.StatusNotFound:              apperr.CodeNotFound,
	http.StatusMethodNotAllowed:      apperr.CodeMethodNotAllowed,
	http.StatusRequestTimeout:        apperr.CodeRequestTimeout,
	http.StatusConflict:              apperr.CodeConflict,
	http.StatusRequestEntityTooLarge: apperr.CodePayloadTooLarge,
	http.StatusUnsupportedMediaType:  apperr.CodeUnsupportedMedia,
	http.StatusTooManyRequests:       apperr.CodeTooManyRequests,
}

type errorResponse struct {
	Code    apperr.ErrorCode `json:"code"`
	Message string           `json:"message"`
	Details map[string]any   `json:"details,omitempty"`
}

func newErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
			return
		}

		req := c.Request()
		ctx := req.Context()

		if appErr, ok := errors.AsType[*apperr.AppError](err); ok {
			handleAppError(c, ctx, req, err, appErr)
			return
		}

		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			slog.DebugContext(ctx, "request canceled by client",
				"method", req.Method,
				"path", req.URL.Path,
				"err", err,
			)
			return
		}

		if status := echo.StatusCode(err); status != 0 {
			handleEchoError(c, ctx, req, err, status)
			return
		}

		slog.ErrorContext(ctx, "unhandled error",
			"method", req.Method,
			"path", req.URL.Path,
			"err", err,
		)
		writeErrorJSON(c, http.StatusInternalServerError, apperr.CodeInternal, "Internal Server Error", nil)
	}
}

func handleAppError(
	c *echo.Context,
	ctx context.Context,
	req *http.Request,
	rootErr error,
	appErr *apperr.AppError,
) {
	status, exists := appErrorHTTPStatus[appErr.Code]
	if !exists {
		status = http.StatusInternalServerError
		slog.WarnContext(ctx, "application error code has no mapped http status", "code", appErr.Code)
	}

	if status >= http.StatusInternalServerError {
		slog.ErrorContext(ctx, "internal server error",
			"method", req.Method,
			"path", req.URL.Path,
			"code", appErr.Code,
			"details", appErr.Details,
			"err", rootErr,
		)
		writeErrorJSON(c, status, apperr.CodeInternal, "Internal Server Error", nil)
		return
	}

	if status == http.StatusTooManyRequests {
		slog.WarnContext(ctx, "rate limit exceeded",
			"method", req.Method,
			"path", req.URL.Path,
			"code", appErr.Code,
			"err", rootErr,
		)
	} else {
		slog.DebugContext(ctx, "client error",
			"method", req.Method,
			"path", req.URL.Path,
			"status", status,
			"code", appErr.Code,
			"err", rootErr,
		)
	}

	writeErrorJSON(c, status, appErr.Code, appErr.Message, appErr.Details)
}

func handleEchoError(
	c *echo.Context,
	ctx context.Context,
	req *http.Request,
	rootErr error,
	status int,
) {
	if status >= http.StatusInternalServerError {
		slog.ErrorContext(ctx, "http server error",
			"method", req.Method,
			"path", req.URL.Path,
			"status", status,
			"err", rootErr,
		)
		writeErrorJSON(c, status, apperr.CodeInternal, http.StatusText(status), nil)
		return
	}

	code, ok := httpStatusAppCode[status]
	if !ok {
		code = apperr.CodeBadRequest
	}

	msg := http.StatusText(status)
	if he, ok := errors.AsType[*echo.HTTPError](rootErr); ok && he.Message != "" {
		msg = he.Message
	}

	slog.DebugContext(ctx, "http error",
		"method", req.Method,
		"path", req.URL.Path,
		"status", status,
		"code", code,
		"err", rootErr,
	)

	writeErrorJSON(c, status, code, msg, nil)
}

func writeErrorJSON(
	c *echo.Context,
	status int,
	code apperr.ErrorCode,
	message string,
	details map[string]any,
) {
	if c.Request().Method == http.MethodHead {
		if err := c.NoContent(status); err != nil {
			slog.DebugContext(c.Request().Context(), "failed to write error head response", "err", err)
		}
		return
	}

	payload := errorResponse{
		Code:    code,
		Message: message,
		Details: details,
	}
	if err := c.JSON(status, payload); err != nil {
		slog.DebugContext(c.Request().Context(), "failed to write error json response", "err", err)
	}
}
