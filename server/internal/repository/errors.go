package repository

import (
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

var (
	// ErrDatabase represents an underlying database or driver failure.
	ErrDatabase = errorsv1.ErrorDatabaseError("database error")
	// ErrNotFound represents a required resource being unavailable to an operation.
	// Read queries return nil instead; callers choose whether absence is an error.
	ErrNotFound = errorsv1.ErrorResourceNotFound("resource not found")
	// ErrNoRowsAffected reports a failed guarded write. Callers may distinguish
	// a stale version from a missing resource by doing a scoped read first.
	ErrNoRowsAffected  = errorsv1.ErrorResourceVersionConflict("resource version conflict")
	ErrInvalidArgument = errorsv1.ErrorInvalidParam("invalid request")
)

// Missing reports an operation that requires an unavailable resource.
func Missing(resource string) error {
	return errorsv1.ErrorResourceNotFound("%s not found", resource).WithMetadata(map[string]string{
		"resource": resource,
	})
}

// Unchanged reports a guarded write that failed due to a version conflict.
func Unchanged(resource string) error {
	return errorsv1.ErrorResourceVersionConflict("%s version conflict", resource).WithMetadata(map[string]string{
		"resource": resource,
	})
}
