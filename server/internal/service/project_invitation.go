package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
)

type projectInvitationLogic interface {
	Create(ctx context.Context, actor permission.Actor, projectID int64, role string) (*logic.ProjectInvitationResult, error)
	Get(ctx context.Context, token string) (*logic.ProjectInvitationResult, error)
	Accept(ctx context.Context, actor permission.Actor, token string) (*logic.ProjectInvitationResult, error)
	Revoke(ctx context.Context, actor permission.Actor, token string) error
}

// ProjectInvitationService adapts project invitation logic to HTTP handlers.
type ProjectInvitationService struct {
	logic projectInvitationLogic
}

var _ admin.ProjectInvitationServiceHTTPServer = (*ProjectInvitationService)(nil)

// NewProjectInvitationService constructs ProjectInvitationService.
func NewProjectInvitationService(logicLayer *logic.ProjectInvitationLogic) *ProjectInvitationService {
	return &ProjectInvitationService{
		logic: logicLayer,
	}
}

// CreateProjectInvitation generates a single-use link.
func (s *ProjectInvitationService) CreateProjectInvitation(
	ctx context.Context,
	req *admin.CreateProjectInvitationRequest,
) (*admin.ProjectInvitationReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	result, err := s.logic.Create(ctx, actor, req.ProjectID, req.Role)
	if err != nil {
		return nil, apiError(err)
	}
	return invitationReply(result), nil
}

// GetProjectInvitation previews a link without joining.
func (s *ProjectInvitationService) GetProjectInvitation(
	ctx context.Context,
	req *admin.ProjectInvitationTokenRequest,
) (*admin.ProjectInvitationReply, error) {
	result, err := s.logic.Get(ctx, req.Token)
	if err != nil {
		return nil, apiError(err)
	}
	return invitationReply(result), nil
}

// AcceptProjectInvitation consumes a token and creates membership atomically.
func (s *ProjectInvitationService) AcceptProjectInvitation(
	ctx context.Context,
	req *admin.ProjectInvitationTokenRequest,
) (*admin.ProjectInvitationReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	result, err := s.logic.Accept(ctx, actor, req.Token)
	if err != nil {
		return nil, apiError(err)
	}
	return invitationReply(result), nil
}

// RevokeProjectInvitation invalidates an invitation immediately.
func (s *ProjectInvitationService) RevokeProjectInvitation(
	ctx context.Context,
	req *admin.ProjectInvitationTokenRequest,
) (*emptypb.Empty, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	if err := s.logic.Revoke(ctx, actor, req.Token); err != nil {
		return nil, apiError(err)
	}
	return &emptypb.Empty{}, nil
}

func invitationReply(result *logic.ProjectInvitationResult) *admin.ProjectInvitationReply {
	reply := &admin.ProjectInvitationReply{
		ProjectID: result.Invitation.ProjectID,
		Role:      result.Invitation.Role,
		ExpiresAt: result.Invitation.ExpiresAt.Format(time.RFC3339),
		Token:     result.Token,
	}
	if result.Project != nil {
		reply.ProjectName = result.Project.Name
		reply.ProjectDescription = result.Project.Description
	}
	return reply
}
