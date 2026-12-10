package service

import (
	"context"
	"errors"
	"log/slog"

	"github.com/yvvlee/kirby/server/api/runtime"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/proto/errs"
)

type runtimeLogic interface {
	Read(ctx context.Context, fullCredential, configKey string) (*logic.RuntimeResult, error)
}

type RuntimeService struct {
	runtime.UnimplementedApiServer
	runtimeLogic runtimeLogic
	logger       *slog.Logger
}

// NewRuntimeService creates RuntimeService with its application operations.
//
// Parameters: logicLayer supplies the application operations; logger records operational failures.
// Returns: *RuntimeService.
// Throws: none.
func NewRuntimeService(logicLayer *logic.RuntimeLogic, logger *slog.Logger) *RuntimeService {
	return &RuntimeService{
		runtimeLogic: logicLayer,
		logger:       logger,
	}
}

var (
	_ runtime.ApiHTTPServer = (*RuntimeService)(nil)
	_ runtime.ApiServer     = (*RuntimeService)(nil)
)

// Config maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *runtime.ConfigReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *RuntimeService) Config(ctx context.Context, request *runtime.ConfigRequest) (*runtime.ConfigReply, error) {
	credential, ok := middleware.RuntimeCredentialFromContext(ctx)
	if !ok {
		return nil, errs.ErrorAPIKeyAuthFailed("API key authentication failed")
	}
	result, err := s.runtimeLogic.Read(ctx, credential, request.Key)
	if err != nil {
		if isInternalError(err) {
			s.logger.ErrorContext(ctx, "runtime config read failed", "error", err)
		}
		return nil, apiError(err)
	}
	if result == nil {
		return nil, errs.ErrorInternal("runtime config read failed")
	}
	return &runtime.ConfigReply{
		Content: result.Content,
		Version: result.Version,
	}, nil
}

func isInternalError(err error) bool {
	return !errors.Is(err, logic.ErrUnauthenticated) &&
		!errors.Is(err, repository.ErrInvalidArgument) &&
		!errors.Is(err, repository.ErrNotFound)
}
