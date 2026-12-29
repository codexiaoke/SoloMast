// Package apperr defines domain error categories and safe client-facing error
// payloads shared across SoloMast modules and transport adapters.
package apperr

import (
	"errors"
	"net/http"
)

// Kind classifies a domain error into a transport-agnostic semantic category.
type Kind int

const (
	// KindInternal represents an unexpected server failure.
	KindInternal Kind = iota
	// KindInvalidArgument represents malformed client input.
	KindInvalidArgument
	// KindUnauthenticated represents missing or invalid credentials.
	KindUnauthenticated
	// KindForbidden represents an authenticated caller lacking permission.
	KindForbidden
	// KindNotFound represents a missing or invisible resource.
	KindNotFound
	// KindConflict represents a state conflict, stale plan, or reused idempotency key.
	KindConflict
	// KindTooManyRequests represents a rate-limited or brute-force throttled request.
	KindTooManyRequests
	// KindNotImplemented represents an endpoint or capability not yet implemented.
	KindNotImplemented
	// KindUnavailable represents a temporarily unavailable dependency.
	KindUnavailable
)

// Error is a structured domain error safe to map into HTTP, CLI, or MCP responses.
type Error struct {
	Kind      Kind
	Code      string
	Message   string
	Retryable bool
	Details   map[string]any
	Cause     error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Cause != nil {
		return e.Code + ": " + e.Message + ": " + e.Cause.Error()
	}
	return e.Code + ": " + e.Message
}

// Unwrap returns the underlying cause for errors.Is and errors.As inspection.
func (e *Error) Unwrap() error { return e.Cause }

// HTTPStatus maps the domain error kind to its standard HTTP status code.
func (e *Error) HTTPStatus() int {
	switch e.Kind {
	case KindInvalidArgument:
		return http.StatusBadRequest
	case KindUnauthenticated:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindTooManyRequests:
		return http.StatusTooManyRequests
	case KindNotImplemented:
		return http.StatusNotImplemented
	case KindUnavailable:
		return http.StatusServiceUnavailable
	case KindInternal:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

// InvalidArgument constructs a client input validation error.
func InvalidArgument(code, msg string) *Error {
	return &Error{Kind: KindInvalidArgument, Code: code, Message: msg}
}

// Unauthenticated constructs an authentication failure error.
func Unauthenticated(code, msg string) *Error {
	return &Error{Kind: KindUnauthenticated, Code: code, Message: msg}
}

// Forbidden constructs an authorization denial error.
func Forbidden(code, msg string) *Error {
	return &Error{Kind: KindForbidden, Code: code, Message: msg}
}

// NotFound constructs a missing resource error.
func NotFound(code, msg string) *Error {
	return &Error{Kind: KindNotFound, Code: code, Message: msg}
}

// Conflict constructs a state or idempotency conflict error.
func Conflict(code, msg string) *Error {
	return &Error{Kind: KindConflict, Code: code, Message: msg}
}

// TooManyRequests constructs a retryable rate-limit rejection error.
func TooManyRequests(code, msg string) *Error {
	return &Error{Kind: KindTooManyRequests, Code: code, Message: msg, Retryable: true}
}

// NotImplemented constructs an explicit unimplemented endpoint error.
func NotImplemented(code, msg string) *Error {
	return &Error{Kind: KindNotImplemented, Code: code, Message: msg}
}

// Unavailable constructs a transient dependency unavailability error.
func Unavailable(code, msg string, cause error) *Error {
	return &Error{Kind: KindUnavailable, Code: code, Message: msg, Retryable: true, Cause: cause}
}

// As extracts a structured *Error from err if present anywhere in the error chain.
func As(err error) (*Error, bool) {
	return errors.AsType[*Error](err)
}
