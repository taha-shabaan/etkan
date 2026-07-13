package responses

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/etkan/server/internal/platform/http/requestctx"
	"github.com/etkan/server/internal/shared/kernel/pagination"
)

// Standard error codes.
const (
	CodeNotFound     = "NOT_FOUND"
	CodeConflict     = "CONFLICT"
	CodeValidation   = "VALIDATION_ERROR"
	CodeUnauthorized = "UNAUTHORIZED"
	CodeForbidden    = "FORBIDDEN"
	CodeInternal     = "INTERNAL_ERROR"
)

// envelope is the standard JSON response structure.
type envelope struct {
	Data  any        `json:"data,omitempty"`
	Error *errorBody `json:"error,omitempty"`
	Meta  *meta      `json:"meta,omitempty"`
}

type errorBody struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Details []FieldError `json:"details,omitempty"`
}

// ErrorResponse is the Swagger-visible model for error responses.
type ErrorResponse struct {
	Error struct {
		Code    string       `json:"code" example:"VALIDATION_ERROR"`
		Message string       `json:"message" example:"invalid request"`
		Details []FieldError `json:"details,omitempty"`
	} `json:"error"`
}

// FieldError describes a per-field validation failure.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type meta struct {
	RequestID string               `json:"request_id,omitempty"`
	Page      *pagination.Response `json:"page,omitempty"`
}

// JSON writes a success response wrapped in the standard envelope.
func JSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	resp := envelope{
		Data: data,
		Meta: &meta{RequestID: requestctx.GetRequestID(r.Context())},
	}
	writeJSON(w, status, resp)
}

// Paginated writes a success response with pagination metadata.
func Paginated(w http.ResponseWriter, r *http.Request, status int, data any, page pagination.Response) {
	resp := envelope{
		Data: data,
		Meta: &meta{
			RequestID: requestctx.GetRequestID(r.Context()),
			Page:      &page,
		},
	}
	writeJSON(w, status, resp)
}

// Error writes an error response wrapped in the standard envelope.
func Error(w http.ResponseWriter, r *http.Request, status int, code string, message string) {
	resp := envelope{
		Error: &errorBody{Code: code, Message: message},
		Meta:  &meta{RequestID: requestctx.GetRequestID(r.Context())},
	}
	writeJSON(w, status, resp)
}

// ValidationError writes a 422 with per-field details.
func ValidationError(w http.ResponseWriter, r *http.Request, message string, details []FieldError) {
	resp := envelope{
		Error: &errorBody{Code: CodeValidation, Message: message, Details: details},
		Meta:  &meta{RequestID: requestctx.GetRequestID(r.Context())},
	}
	writeJSON(w, http.StatusUnprocessableEntity, resp)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL_ERROR","message":"failed to encode response"}}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
