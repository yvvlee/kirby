package service

import (
	"context"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

type environmentPermissionLogic interface {
	Matrix(ctx context.Context, actor permission.Actor, environmentID int64) ([]logic.EnvironmentPermissionRole, error)
	Update(ctx context.Context, actor permission.Actor, environmentID int64, roles []logic.EnvironmentPermissionRole) ([]logic.EnvironmentPermissionRole, error)
}

// EnvironmentPermissionService adapts environment permission matrix operations to HTTP handlers.
type EnvironmentPermissionService struct {
	logic environmentPermissionLogic
}

// NewEnvironmentPermissionService constructs EnvironmentPermissionService.
func NewEnvironmentPermissionService(logicLayer *logic.EnvironmentPermissionLogic) *EnvironmentPermissionService {
	return &EnvironmentPermissionService{logic: logicLayer}
}

var _ adminv1.EnvironmentPermissionServiceHTTPServer = (*EnvironmentPermissionService)(nil)

// GetEnvironmentPermissionMatrix returns the environment permission matrix.
func (s *EnvironmentPermissionService) GetEnvironmentPermissionMatrix(ctx context.Context, req *adminv1.EnvironmentPermissionScopeRequest) (*adminv1.EnvironmentPermissionMatrixReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	roles, err := s.logic.Matrix(ctx, actor, req.EnvironmentID)
	if err != nil {
		return nil, apiError(err)
	}
	return &adminv1.EnvironmentPermissionMatrixReply{Roles: environmentPermissionRolesToProto(roles)}, nil
}

// UpdateEnvironmentPermissionMatrix updates the environment permission matrix.
func (s *EnvironmentPermissionService) UpdateEnvironmentPermissionMatrix(ctx context.Context, req *adminv1.UpdateEnvironmentPermissionMatrixRequest) (*adminv1.EnvironmentPermissionMatrixReply, error) {
	input := make([]logic.EnvironmentPermissionRole, 0, len(req.Roles))
	for _, role := range req.Roles {
		if role == nil {
			return nil, errorsv1.ErrorInvalidParam("missing role")
		}
		input = append(input, logic.EnvironmentPermissionRole{
			Role:        role.Role,
			Permissions: role.Permissions,
		})
	}
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	roles, err := s.logic.Update(ctx, actor, req.EnvironmentID, input)
	if err != nil {
		return nil, apiError(err)
	}
	return &adminv1.EnvironmentPermissionMatrixReply{Roles: environmentPermissionRolesToProto(roles)}, nil
}

func environmentPermissionRolesToProto(roles []logic.EnvironmentPermissionRole) []*adminv1.EnvironmentPermissionRole {
	result := make([]*adminv1.EnvironmentPermissionRole, 0, len(roles))
	for _, role := range roles {
		result = append(result, &adminv1.EnvironmentPermissionRole{
			Role:        role.Role,
			Permissions: role.Permissions,
		})
	}
	return result
}
