package errors

import "fmt"

type AppError struct {
	Code    string
	Message string
	Cause   error
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func New(code, message string) error {
	return &AppError{Code: code, Message: message}
}

func Wrap(code, message string, cause error) error {
	return &AppError{Code: code, Message: message, Cause: cause}
}
