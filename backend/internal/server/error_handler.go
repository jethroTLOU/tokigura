package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/jethroTLOU/tokigura/internal/core/apperr"
	"github.com/jethroTLOU/tokigura/internal/core/logger"
)

const (
	codeInternalError = "INTERNAL_ERROR"
	codeBadRequest    = "BAD_REQUEST"
)

var httpStatusAppCode = map[int]string{
	http.StatusBadRequest:            codeBadRequest,
	http.StatusUnauthorized:          "UNAUTHORIZED",
	http.StatusForbidden:             "FORBIDDEN",
	http.StatusNotFound:              "NOT_FOUND",
	http.StatusMethodNotAllowed:      "METHOD_NOT_ALLOWED",
	http.StatusRequestTimeout:        "REQUEST_TIMEOUT",
	http.StatusConflict:              "CONFLICT",
	http.StatusRequestEntityTooLarge: "PAYLOAD_TOO_LARGE",
	http.StatusUnsupportedMediaType:  "UNSUPPORTED_MEDIA_TYPE",
	http.StatusTooManyRequests:       "TOO_MANY_REQUESTS",
}

type errorResponse struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
}

func newErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if resp, unwrappedErr := echo.UnwrapResponse(
			c.Response(),
		); unwrappedErr == nil && resp != nil &&
			resp.Committed {
			return
		}

		req := c.Request()
		ctx := req.Context()

		if appErr, ok := errors.AsType[*apperr.AppError](err); ok {
			handleAppError(ctx, c, req, err, appErr)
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
			handleEchoError(ctx, c, req, err, status)
			return
		}

		slog.ErrorContext(ctx, "unhandled error",
			"method", req.Method,
			"path", req.URL.Path,
			"err", err,
		)
		writeErrorJSON(
			ctx,
			c,
			http.StatusInternalServerError,
			codeInternalError,
			"Internal Server Error",
			nil,
		)
	}
}

func handleAppError(
	ctx context.Context,
	c *echo.Context,
	req *http.Request,
	rootErr error,
	appErr *apperr.AppError,
) {
	status := kindToHTTPStatus(appErr.Kind)

	if status >= http.StatusInternalServerError {
		slog.ErrorContext(ctx, "internal server error",
			"method", req.Method,
			"path", req.URL.Path,
			"code", appErr.Code,
			"details", appErr.Details,
			"err", rootErr,
		)
		writeErrorJSON(ctx, c, status, codeInternalError, "Internal Server Error", nil)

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

	writeErrorJSON(ctx, c, status, appErr.Code, appErr.Message, appErr.Details)
}

func handleEchoError(
	ctx context.Context,
	c *echo.Context,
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
		writeErrorJSON(ctx, c, status, codeInternalError, http.StatusText(status), nil)

		return
	}

	code, ok := httpStatusAppCode[status]
	if !ok {
		code = codeBadRequest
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

	writeErrorJSON(ctx, c, status, code, msg, nil)
}

func writeErrorJSON(
	ctx context.Context,
	c *echo.Context,
	status int,
	code string,
	message string,
	details map[string]any,
) {
	if c.Request().Method == http.MethodHead {
		if err := c.NoContent(status); err != nil {
			slog.DebugContext(ctx, "failed to write error head response", "err", err)
		}

		return
	}

	reqID, _ := logger.RequestID(ctx)
	payload := errorResponse{
		Code:      code,
		Message:   message,
		Details:   details,
		RequestID: reqID,
	}
	if err := c.JSON(status, payload); err != nil {
		slog.DebugContext(ctx, "failed to write error json response", "err", err)
	}
}

func kindToHTTPStatus(k apperr.Kind) int {
	switch k {
	case apperr.KindBadRequest:
		return http.StatusBadRequest
	case apperr.KindValidation:
		return http.StatusUnprocessableEntity
	case apperr.KindUnauthorized:
		return http.StatusUnauthorized
	case apperr.KindForbidden:
		return http.StatusForbidden
	case apperr.KindNotFound:
		return http.StatusNotFound
	case apperr.KindConflict:
		return http.StatusConflict
	case apperr.KindTooManyRequests:
		return http.StatusTooManyRequests
	case apperr.KindInternal:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}
