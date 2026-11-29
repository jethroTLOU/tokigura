package apperr

type ErrorCode string

const (
	CodeNotFound         ErrorCode = "not_found"
	CodeValidationFailed ErrorCode = "validation_failed"
	CodeConflict         ErrorCode = "conflict"
	CodeUnauthorized     ErrorCode = "unauthorized"
	CodeForbidden        ErrorCode = "forbidden"
	CodeInternal         ErrorCode = "internal_error"
	CodeBadRequest       ErrorCode = "bad_request"
	CodeTooManyRequests  ErrorCode = "too_many_requests"
	CodePayloadTooLarge  ErrorCode = "payload_too_large"
	CodeMethodNotAllowed ErrorCode = "method_not_allowed"
	CodeRequestTimeout   ErrorCode = "request_timeout"
	CodeUnsupportedMedia ErrorCode = "unsupported_media_type"
)
