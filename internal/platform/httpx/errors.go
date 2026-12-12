package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Error is an API error with a stable machine-readable code.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

func BadRequest(msg string) *Error { return &Error{http.StatusBadRequest, "bad_request", msg} }
func Invalid(msg string) *Error {
	return &Error{http.StatusUnprocessableEntity, "validation_failed", msg}
}
func NotFound(what string) *Error {
	return &Error{http.StatusNotFound, "not_found", what + " not found"}
}
func Conflict(msg string) *Error { return &Error{http.StatusConflict, "conflict", msg} }
func Unauthorized(msg string) *Error {
	return &Error{http.StatusUnauthorized, "unauthorized", msg}
}
func Forbidden(msg string) *Error { return &Error{http.StatusForbidden, "forbidden", msg} }
func Unavailable(msg string) *Error {
	return &Error{http.StatusServiceUnavailable, "unavailable", msg}
}

// HandlerFunc is a handler that returns an error instead of writing failures itself.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Handle adapts a HandlerFunc. Expected (4xx) errors are returned to the client as JSON; anything else is logged,
// recorded on the active span, and surfaced as an opaque 500 so internals never leak.
func Handle(log *slog.Logger, f HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := f(w, r)
		if err == nil {
			return
		}
		var apiErr *Error
		if !errors.As(err, &apiErr) {
			apiErr = &Error{http.StatusInternalServerError, "internal", "internal server error"}
		}
		if apiErr.Status >= 500 {
			span := trace.SpanFromContext(r.Context())
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			log.ErrorContext(r.Context(), "request failed", "error", err.Error(), "status", apiErr.Status)
		}
		WriteJSON(w, apiErr.Status, apiErr)
	}
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}
