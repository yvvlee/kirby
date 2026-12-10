package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
)

type projectInvitationLogic interface {
	Create(ctx context.Context, actor permission.Actor, projectID int64, role string) (*logic.ProjectInvitationResult, error)
	Get(ctx context.Context, token string) (*model.ProjectInvitation, error)
	Accept(ctx context.Context, actor permission.Actor, token string) (*model.ProjectInvitation, error)
	Revoke(ctx context.Context, actor permission.Actor, token string) error
}

// ProjectInvitationService adapts project invitation logic to HTTP handlers.
type ProjectInvitationService struct {
	logic projectInvitationLogic
}

var _ adminv1.ProjectInvitationServiceHTTPServer = (*ProjectInvitationService)(nil)

// NewProjectInvitationService constructs ProjectInvitationService.
func NewProjectInvitationService(logicLayer *logic.ProjectInvitationLogic) *ProjectInvitationService {
	return &ProjectInvitationService{
		logic: logicLayer,
	}
}

// CreateProjectInvitation generates a single-use link.
func (s *ProjectInvitationService) CreateProjectInvitation(
	ctx context.Context,
	req *adminv1.CreateProjectInvitationRequest,
) (*adminv1.ProjectInvitationReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	result, err := s.logic.Create(ctx, actor, req.ProjectID, req.Role)
	if err != nil {
		return nil, apiError(err)
	}
	reply := invitationReply(result.Invitation)
	reply.Token = result.Token
	return reply, nil
}

// GetProjectInvitation previews a link without joining.
func (s *ProjectInvitationService) GetProjectInvitation(
	ctx context.Context,
	req *adminv1.ProjectInvitationTokenRequest,
) (*adminv1.ProjectInvitationReply, error) {
	item, err := s.logic.Get(ctx, req.Token)
	if err != nil {
		return nil, apiError(err)
	}
	return invitationReply(item), nil
}

// AcceptProjectInvitation consumes a token and creates membership atomically.
func (s *ProjectInvitationService) AcceptProjectInvitation(
	ctx context.Context,
	req *adminv1.ProjectInvitationTokenRequest,
) (*adminv1.ProjectInvitationReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.logic.Accept(ctx, actor, req.Token)
	if err != nil {
		return nil, apiError(err)
	}
	return invitationReply(item), nil
}

// RevokeProjectInvitation invalidates an invitation immediately.
func (s *ProjectInvitationService) RevokeProjectInvitation(
	ctx context.Context,
	req *adminv1.ProjectInvitationTokenRequest,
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

func invitationReply(item *model.ProjectInvitation) *adminv1.ProjectInvitationReply {
	return &adminv1.ProjectInvitationReply{
		ProjectID: item.ProjectID,
		Role:      item.Role,
		ExpiresAt: item.ExpiresAt.Format(time.RFC3339),
	}
}
