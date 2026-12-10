package service

import (
	"context"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/proto/errs"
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

var _ admin.EnvironmentPermissionServiceHTTPServer = (*EnvironmentPermissionService)(nil)

// GetEnvironmentPermissionMatrix returns the environment permission matrix.
func (s *EnvironmentPermissionService) GetEnvironmentPermissionMatrix(ctx context.Context, req *admin.EnvironmentPermissionScopeRequest) (*admin.EnvironmentPermissionMatrixReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	roles, err := s.logic.Matrix(ctx, actor, req.EnvironmentID)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.EnvironmentPermissionMatrixReply{Roles: environmentPermissionRolesToProto(roles)}, nil
}

// UpdateEnvironmentPermissionMatrix updates the environment permission matrix.
func (s *EnvironmentPermissionService) UpdateEnvironmentPermissionMatrix(ctx context.Context, req *admin.UpdateEnvironmentPermissionMatrixRequest) (*admin.EnvironmentPermissionMatrixReply, error) {
	input := make([]logic.EnvironmentPermissionRole, 0, len(req.Roles))
	for _, role := range req.Roles {
		if role == nil {
			return nil, errs.ErrorInvalidParam("missing role")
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
	return &admin.EnvironmentPermissionMatrixReply{Roles: environmentPermissionRolesToProto(roles)}, nil
}

func environmentPermissionRolesToProto(roles []logic.EnvironmentPermissionRole) []*admin.EnvironmentPermissionRole {
	result := make([]*admin.EnvironmentPermissionRole, 0, len(roles))
	for _, role := range roles {
		result = append(result, &admin.EnvironmentPermissionRole{
			Role:        role.Role,
			Permissions: role.Permissions,
		})
	}
	return result
}
