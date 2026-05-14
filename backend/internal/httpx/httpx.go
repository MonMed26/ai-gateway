// Package httpx provides shared HTTP helpers: error envelope, JSON encoding,
// request ID generation, and small response utilities.
package httpx

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// APIError is the JSON error envelope used by all REST endpoints.
//
//	{ "error": { "code": "...", "message": "..." } }
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Status is not serialized; it controls the HTTP response code.
	Status int `json:"-"`
}

func (e *APIError) Error() string { return e.Message }

// Common error constructors. Keep codes stable; clients may key on them.
func ErrBadRequest(msg string) *APIError {
	return &APIError{Code: "bad_request", Message: msg, Status: http.StatusBadRequest}
}
func ErrUnauthorized(msg string) *APIError {
	if msg == "" {
		msg = "unauthorized"
	}
	return &APIError{Code: "unauthorized", Message: msg, Status: http.StatusUnauthorized}
}
func ErrForbidden(msg string) *APIError {
	if msg == "" {
		msg = "forbidden"
	}
	return &APIError{Code: "forbidden", Message: msg, Status: http.StatusForbidden}
}
func ErrNotFound(msg string) *APIError {
	if msg == "" {
		msg = "not found"
	}
	return &APIError{Code: "not_found", Message: msg, Status: http.StatusNotFound}
}
func ErrConflict(msg string) *APIError {
	return &APIError{Code: "conflict", Message: msg, Status: http.StatusConflict}
}
func ErrInsufficientBalance(msg string) *APIError {
	if msg == "" {
		msg = "insufficient balance"
	}
	return &APIError{Code: "insufficient_balance", Message: msg, Status: http.StatusPaymentRequired}
}
func ErrValidation(msg string) *APIError {
	return &APIError{Code: "validation_error", Message: msg, Status: http.StatusUnprocessableEntity}
}
func ErrTooManyRequests(msg string) *APIError {
	if msg == "" {
		msg = "too many requests"
	}
	return &APIError{Code: "rate_limited", Message: msg, Status: http.StatusTooManyRequests}
}
func ErrInternal(msg string) *APIError {
	if msg == "" {
		msg = "internal server error"
	}
	return &APIError{Code: "internal", Message: msg, Status: http.StatusInternalServerError}
}
func ErrUpstream(msg string) *APIError {
	if msg == "" {
		msg = "upstream error"
	}
	return &APIError{Code: "upstream_error", Message: msg, Status: http.StatusBadGateway}
}

// WriteError writes an APIError as JSON. Falls back to internal_error
// for unknown errors.
func WriteError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		apiErr = ErrInternal(err.Error())
	}
	WriteJSON(w, apiErr.Status, map[string]any{
		"error": map[string]any{
			"code":    apiErr.Code,
			"message": apiErr.Message,
		},
	})
}

// WriteJSON serializes v to JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// DecodeJSON decodes a JSON body into dst with a sensible 1MB limit.
func DecodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return ErrBadRequest("invalid json body: " + err.Error())
	}
	return nil
}

// NewRequestID returns a short request id (UUIDv4).
func NewRequestID() string { return uuid.NewString() }
