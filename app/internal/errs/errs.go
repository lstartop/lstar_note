// Package errs defines the unified IPC error codes used across the Go backend.
package errs

import (
	"errors"
	"fmt"
)

// Error codes shared with the frontend (see spec section 9.6).
const (
	CodeOK           = 0
	CodePathInvalid  = 1001
	CodeNotFound     = 1002
	CodeTitleInvalid = 1003
	CodeNameConflict = 1004
	// CodeFolderBlocked says the notes folder itself is unusable: it cannot be
	// written, or holds an entry the app may not overwrite. The UI offers to
	// empty the folder (renamed aside, never deleted) and pull it back down,
	// which is the only repair that works.
	CodeFolderBlocked = 1005

	CodeNotLoggedIn  = 2001
	CodeTokenInvalid = 2002
	CodeNoPermission = 2003
	CodeRepoNotFound = 2004

	CodeNetwork  = 3001
	CodeConflict = 3002
	CodeNoRemote = 3004
	CodeUnknown  = 9999
)

// Error carries a business code and a user facing message.
type Error struct {
	Code    int
	Message string
	Err     error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

// Unwrap exposes the wrapped error for errors.Is / errors.As.
func (e *Error) Unwrap() error { return e.Err }

// New builds a business error without a wrapped cause.
func New(code int, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Newf builds a formatted business error.
func Newf(code int, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap attaches a cause to a business error.
func Wrap(code int, message string, err error) *Error {
	return &Error{Code: code, Message: message, Err: err}
}

// From converts any error into a business error, keeping the original text for code 9999.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var be *Error
	if errors.As(err, &be) {
		return be
	}
	return &Error{Code: CodeUnknown, Message: err.Error(), Err: err}
}
