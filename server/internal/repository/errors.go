package repository

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound represents a required resource being unavailable to an operation.
	// Read queries return nil instead; callers choose whether absence is an error.
	ErrNotFound = errors.New("repository: resource not found")
	// ErrNoRowsAffected reports a failed guarded write. Callers may distinguish
	// a stale version from a missing resource by doing a scoped read first.
	ErrNoRowsAffected  = errors.New("repository: no rows affected")
	ErrInvalidArgument = errors.New("repository: invalid argument")
)

// Missing reports an operation that requires an unavailable resource.
// Read queries must return a nil model without an error instead.
// Parameters: resource identifies the inaccessible resource.
// Returns: an error wrapping ErrNotFound.
// Throws: none.
func Missing(resource string) error {
	return fmt.Errorf("%w: %s", ErrNotFound, resource)
}

// Unchanged returns a repository error that callers can classify.
// Parameters: resource identifies the guarded write resource.
// Returns: an error wrapping ErrNoRowsAffected.
// Throws: none.
func Unchanged(resource string) error {
	return fmt.Errorf("%w: %s", ErrNoRowsAffected, resource)
}
