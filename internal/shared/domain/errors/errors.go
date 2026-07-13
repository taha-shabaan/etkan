package errors

import (
	"errors"
	"fmt"
	"github.com/etkan/server/internal/shared/i18n"
)

// FieldError describes a validation failure on a specific field.
type FieldError struct {
	Field   string
	Message string
	Key     i18n.MessageKey
	Params  map[string]string
}

// NotFoundError indicates a requested resource does not exist.
type NotFoundError struct {
	Entity string
	ID     string
	Key    i18n.MessageKey
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s not found: %s", e.Entity, e.ID)
}

// NewNotFound creates a new NotFoundError for the given entity and ID.
func NewNotFound(entity, id string) *NotFoundError {
	return &NotFoundError{
		Entity: entity,
		ID:     id,
		Key:    i18n.MsgCommonNotFound,
	}
}

// ConflictError indicates a state conflict (e.g. duplicate, optimistic lock failure).
type ConflictError struct {
	Message string
	Key     i18n.MessageKey
}

func (e *ConflictError) Error() string { return e.Message }

// NewConflict creates a new ConflictError with auto-resolved message key.
func NewConflict(msg string) *ConflictError {
	return &ConflictError{Message: msg, Key: i18n.KeyFor(msg)}
}

// ValidationError indicates invalid input with per-field details.
type ValidationError struct {
	Message string
	Key     i18n.MessageKey
	Fields  []FieldError
}

func (e *ValidationError) Error() string { return e.Message }

// NewValidation creates a new ValidationError with auto-resolved message key.
func NewValidation(msg string, fields ...FieldError) *ValidationError {
	normalized := make([]FieldError, len(fields))
	for i, f := range fields {
		normalized[i] = f
		if normalized[i].Key == "" {
			normalized[i].Key = i18n.KeyFor(f.Message)
		}
	}
	return &ValidationError{Message: msg, Key: i18n.KeyFor(msg), Fields: normalized}
}

// NewFieldError builds a field validation error with optional message key.
func NewFieldError(field, message string, key i18n.MessageKey, params map[string]string) FieldError {
	if key == "" {
		key = i18n.KeyFor(message)
	}
	return FieldError{Field: field, Message: message, Key: key, Params: params}
}

// UnauthorizedError indicates missing or invalid credentials.
type UnauthorizedError struct {
	Message string
	Key     i18n.MessageKey
}

func (e *UnauthorizedError) Error() string { return e.Message }

// NewUnauthorized creates a new UnauthorizedError with auto-resolved message key.
func NewUnauthorized(msg string) *UnauthorizedError {
	return &UnauthorizedError{Message: msg, Key: i18n.KeyFor(msg)}
}

// ForbiddenError indicates the caller lacks permission.
type ForbiddenError struct {
	Message string
	Key     i18n.MessageKey
}

func (e *ForbiddenError) Error() string { return e.Message }

// NewForbidden creates a new ForbiddenError with auto-resolved message key.
func NewForbidden(msg string) *ForbiddenError {
	return &ForbiddenError{Message: msg, Key: i18n.KeyFor(msg)}
}

// IsNotFound checks if the error is a NotFoundError.
func IsNotFound(err error) bool {
	var target *NotFoundError
	return errors.As(err, &target)
}

// IsConflict checks if the error is a ConflictError.
func IsConflict(err error) bool {
	var target *ConflictError
	return errors.As(err, &target)
}

// IsValidation checks if the error is a ValidationError.
func IsValidation(err error) bool {
	var target *ValidationError
	return errors.As(err, &target)
}

// IsUnauthorized checks if the error is an UnauthorizedError.
func IsUnauthorized(err error) bool {
	var target *UnauthorizedError
	return errors.As(err, &target)
}

// IsForbidden checks if the error is a ForbiddenError.
func IsForbidden(err error) bool {
	var target *ForbiddenError
	return errors.As(err, &target)
}
