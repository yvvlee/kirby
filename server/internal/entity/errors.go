package entity

import (
	"github.com/yvvlee/kirby/server/proto/errs"
)

var (
	ErrInvalid  = errs.ErrorInvalidConfigData("invalid configuration data")
	ErrConflict = errs.ErrorConfigStateConflict("operation conflicts with current configuration")
)

// Invalid returns a domain validation error.
func Invalid(format string, arguments ...any) error {
	return errs.ErrorInvalidConfigData(format, arguments...)
}

// Conflict returns a domain state conflict error.
func Conflict(format string, arguments ...any) error {
	return errs.ErrorConfigStateConflict(format, arguments...)
}
