package service

import (
	"errors"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"

	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

func apiError(err error) error {
	if err == nil {
		return nil
	}
	var kratosErr *kratoserrors.Error
	if errors.As(err, &kratosErr) {
		return kratosErr
	}
	return errorsv1.ErrorInternal("operation failed").WithCause(err)
}
