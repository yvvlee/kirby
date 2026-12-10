package entity

import (
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

var (
	ErrInvalid  = errorsv1.ErrorInvalidConfigData("invalid configuration data")
	ErrConflict = errorsv1.ErrorConfigStateConflict("operation conflicts with current configuration")
)

// Invalid returns a domain validation error.
func Invalid(format string, arguments ...any) error {
	return errorsv1.ErrorInvalidConfigData(format, arguments...)
}

// Conflict returns a domain state conflict error.
func Conflict(format string, arguments ...any) error {
	return errorsv1.ErrorConfigStateConflict(format, arguments...)
}
