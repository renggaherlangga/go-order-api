// Package apperror defines the errors that the service layer returns on purpose:
// invalid input, missing records and conflicts. The HTTP layer turns them into
// status codes, so business rules never need to know about HTTP.
package apperror

import "errors"

// Kind tells the HTTP layer which status code an error maps to.
type Kind int

const (
	KindInvalid Kind = iota + 1
	KindNotFound
	KindConflict
	KindUnauthorized
)

// Error is an expected error. Its Code is stable and meant for clients to check;
// its Message is for people.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	// Fields maps a request field to what is wrong with it.
	Fields map[string]string
}

func (e *Error) Error() string { return e.Message }

func Invalid(code, message string) *Error {
	return &Error{Kind: KindInvalid, Code: code, Message: message}
}

func NotFound(code, message string) *Error {
	return &Error{Kind: KindNotFound, Code: code, Message: message}
}

func Conflict(code, message string) *Error {
	return &Error{Kind: KindConflict, Code: code, Message: message}
}

func Unauthorized(code, message string) *Error {
	return &Error{Kind: KindUnauthorized, Code: code, Message: message}
}

// As reports whether err is, or wraps, an *Error.
func As(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

// Validation collects field errors so a client sees every problem at once,
// not one per request.
type Validation struct {
	fields map[string]string
}

// Add records a problem with field. Only the first problem per field is kept.
func (v *Validation) Add(field, problem string) {
	if v.fields == nil {
		v.fields = make(map[string]string)
	}
	if _, ok := v.fields[field]; !ok {
		v.fields[field] = problem
	}
}

// Err returns nil when nothing was added.
func (v *Validation) Err() error {
	if len(v.fields) == 0 {
		return nil
	}
	return &Error{
		Kind:    KindInvalid,
		Code:    "validation_failed",
		Message: "some fields are invalid",
		Fields:  v.fields,
	}
}
