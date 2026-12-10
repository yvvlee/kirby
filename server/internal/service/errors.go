package service

import (
	"errors"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"

	"github.com/yvvlee/kirby/server/proto/errs"
)

func apiError(err error) error {
	if err == nil {
		return nil
	}
	var kratosErr *kratoserrors.Error
	if errors.As(err, &kratosErr) {
		return kratosErr
	}
	return errs.ErrorInternal("operation failed").WithCause(err)
}
