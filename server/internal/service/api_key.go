package service

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

type apiKeyLogic interface {
	List(ctx context.Context, actor permission.Actor, environmentID, projectID int64) ([]*commonv1.ProjectApiKey, error)
	Create(ctx context.Context, param *entity.CreateAPIKeyParam) (*logic.APIKeySecretResult, error)
	Rotate(ctx context.Context, param *entity.RotateAPIKeyParam) (*logic.APIKeySecretResult, error)
	Revoke(ctx context.Context, param *entity.RevokeAPIKeyParam) error
}

type APIKeyService struct {
	apiKeyLogic apiKeyLogic
}

// NewAPIKeyService binds API handling to the APIKey business operations.
//
// Parameters: logicLayer implements authorization and transactional business operations.
// Returns: the configured APIKeyService.
// Throws: none.
func NewAPIKeyService(logicLayer *logic.APIKeyLogic) *APIKeyService {
	return &APIKeyService{apiKeyLogic: logicLayer}
}

var _ adminv1.ProjectApiKeyServiceHTTPServer = (*APIKeyService)(nil)

// ListProjectApiKeys returns scoped public credential metadata without secret digests.
//
// Parameters: ctx carries the authenticated transport; request identifies the resource scope and requested fields.
// Returns: the public response, or a sanitized authorization, conflict, conversion, or persistence error.
// Throws: none; failures are returned as errors.
//
//nolint:staticcheck // ST1003: method spelling must match the generated protobuf HTTP server interface.
func (s *APIKeyService) ListProjectApiKeys(ctx context.Context, request *adminv1.ProjectApiKeyScopeRequest) (*adminv1.ListProjectApiKeysReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	items, err := s.apiKeyLogic.List(ctx, actor, request.EnvironmentID, request.ProjectID)
	if err != nil {
		return nil, apiError(err)
	}
	return &adminv1.ListProjectApiKeysReply{List: items}, nil
}

// CreateProjectApiKey returns a generated secret only in its successful creation response.
//
// Parameters: ctx carries the authenticated transport; request identifies the resource scope and requested fields.
// Returns: the public response, or a sanitized authorization, conflict, conversion, or persistence error.
// Throws: none; failures are returned as errors.
//
//nolint:staticcheck // ST1003: method spelling must match the generated protobuf HTTP server interface.
func (s *APIKeyService) CreateProjectApiKey(ctx context.Context, request *adminv1.CreateProjectApiKeyRequest) (*adminv1.ProjectApiKeySecretReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	result, err := s.apiKeyLogic.Create(ctx, &entity.CreateAPIKeyParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ProjectID:     request.ProjectID,
		Name:          request.Name,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &adminv1.ProjectApiKeySecretReply{
		ApiKey: result.Key,
		Secret: result.Secret,
	}, nil
}

// RotateProjectApiKey returns the replacement secret only after rotation succeeds.
//
// Parameters: ctx carries the authenticated transport; request identifies the resource scope and requested fields.
// Returns: the public response, or a sanitized authorization, conflict, conversion, or persistence error.
// Throws: none; failures are returned as errors.
//
//nolint:staticcheck // ST1003: method spelling must match the generated protobuf HTTP server interface.
func (s *APIKeyService) RotateProjectApiKey(ctx context.Context, request *adminv1.ProjectApiKeyIDRequest) (*adminv1.ProjectApiKeySecretReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	result, err := s.apiKeyLogic.Rotate(ctx, &entity.RotateAPIKeyParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ProjectID:     request.ProjectID,
		KeyID:         request.KeyID,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &adminv1.ProjectApiKeySecretReply{
		ApiKey: result.Key,
		Secret: result.Secret,
	}, nil
}

// RevokeProjectApiKey forwards revocation for the authenticated environment and project.
//
// Parameters: ctx carries the authenticated transport; request identifies the resource scope and requested fields.
// Returns: an empty success response, or a sanitized authorization, conflict, conversion, or persistence error.
// Throws: none; failures are returned as errors.
//
//nolint:staticcheck // ST1003: method spelling must match the generated protobuf HTTP server interface.
func (s *APIKeyService) RevokeProjectApiKey(ctx context.Context, request *adminv1.ProjectApiKeyIDRequest) (*emptypb.Empty, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	if err := s.apiKeyLogic.Revoke(ctx, &entity.RevokeAPIKeyParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ProjectID:     request.ProjectID,
		KeyID:         request.KeyID,
	}); err != nil {
		return nil, apiError(err)
	}
	return &emptypb.Empty{}, nil
}
