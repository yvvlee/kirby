package service

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/proto/common"
)

type projectMemberLogic interface {
	List(ctx context.Context, actor permission.Actor, projectID int64) ([]logic.ProjectMemberItem, error)
	Add(ctx context.Context, actor permission.Actor, projectID, userID int64, role string) (*logic.ProjectMemberItem, error)
	UpdateRole(ctx context.Context, actor permission.Actor, projectID, userID int64, role string) (*logic.ProjectMemberItem, error)
	Remove(ctx context.Context, actor permission.Actor, projectID, userID int64) error
	SearchUsers(ctx context.Context, actor permission.Actor, projectID int64, keyword string) ([]*common.User, error)
}

// ProjectMemberService adapts project membership logic to HTTP handlers.
type ProjectMemberService struct {
	logic projectMemberLogic
}

var _ admin.ProjectMemberServiceHTTPServer = (*ProjectMemberService)(nil)

// NewProjectMemberService constructs ProjectMemberService.
func NewProjectMemberService(l *logic.ProjectMemberLogic) *ProjectMemberService {
	return &ProjectMemberService{logic: l}
}

// ListProjectMembers lists members of a project.
func (s *ProjectMemberService) ListProjectMembers(ctx context.Context, req *admin.ProjectScopeRequest) (*admin.ListProjectMembersReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	items, err := s.logic.List(ctx, actor, req.ProjectID)
	if err != nil {
		return nil, apiError(err)
	}
	list := make([]*admin.ProjectMemberReply, 0, len(items))
	for _, item := range items {
		list = append(list, &admin.ProjectMemberReply{
			User: item.User,
			Role: item.Role,
		})
	}
	return &admin.ListProjectMembersReply{List: list}, nil
}

// AddProjectMember adds a user to a project.
func (s *ProjectMemberService) AddProjectMember(ctx context.Context, req *admin.AddProjectMemberRequest) (*admin.ProjectMemberReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.logic.Add(ctx, actor, req.ProjectID, req.UserID, req.Role)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.ProjectMemberReply{
		User: item.User,
		Role: item.Role,
	}, nil
}

// UpdateProjectMemberRole updates a project member's role.
func (s *ProjectMemberService) UpdateProjectMemberRole(ctx context.Context, req *admin.UpdateProjectMemberRoleRequest) (*admin.ProjectMemberReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.logic.UpdateRole(ctx, actor, req.ProjectID, req.UserID, req.Role)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.ProjectMemberReply{
		User: item.User,
		Role: item.Role,
	}, nil
}

// RemoveProjectMember removes a member from a project.
func (s *ProjectMemberService) RemoveProjectMember(ctx context.Context, req *admin.ProjectMemberTargetRequest) (*emptypb.Empty, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	if err := s.logic.Remove(ctx, actor, req.ProjectID, req.UserID); err != nil {
		return nil, apiError(err)
	}
	return &emptypb.Empty{}, nil
}

// SearchProjectUsers searches enabled users for project membership.
func (s *ProjectMemberService) SearchProjectUsers(ctx context.Context, req *admin.SearchProjectUsersRequest) (*admin.SearchProjectUsersReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	users, err := s.logic.SearchUsers(ctx, actor, req.ProjectID, req.Keyword)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SearchProjectUsersReply{List: users}, nil
}
