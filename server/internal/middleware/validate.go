package middleware

import (
	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/validate"
)

// ValidateRequest uses the official PGV validator on both transports.
// Parameters: none.
// Returns: middleware preserving VALIDATOR errors and their original causes.
// Throws: propagates validation and downstream errors.
func ValidateRequest() kratosmiddleware.Middleware {
	return validate.Validator()
}
