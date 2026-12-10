package logic

import (
	"context"
	"strings"

	"github.com/yvvlee/kirby/server/internal/converter"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

// ProjectMemberItem pairs a member user with their project role.
type ProjectMemberItem struct {
	User *commonv1.User
	Role string
}

// ProjectMemberLogic manages project membership and role assignment.
type ProjectMemberLogic struct {
	members      repository.ProjectMemberRepository
	users        repository.UserRepository
	transactions infra.Transactor
	projects     repository.ProjectRepository
}

// NewProjectMemberLogic constructs ProjectMemberLogic.
func NewProjectMemberLogic(
	members repository.ProjectMemberRepository,
	users repository.UserRepository,
	transactions infra.Transactor,
	projects repository.ProjectRepository,
) *ProjectMemberLogic {
	return &ProjectMemberLogic{
		members:      members,
		users:        users,
		transactions: transactions,
		projects:     projects,
	}
}

func (l *ProjectMemberLogic) actorRole(ctx context.Context, actor permission.Actor, projectID int64) (permission.ProjectRole, error) {
	if actor.UserID <= 0 {
		return "", permission.ErrForbidden
	}
	member, err := l.members.Get(ctx, projectID, actor.UserID)
	if err != nil {
		return "", err
	}
	if member == nil {
		return "", permission.ErrForbidden
	}
	return permission.ProjectRole(member.Role), nil
}

// List returns all members of a project visible to actor.
func (l *ProjectMemberLogic) List(ctx context.Context, actor permission.Actor, projectID int64) ([]ProjectMemberItem, error) {
	if _, err := l.actorRole(ctx, actor, projectID); err != nil {
		return nil, err
	}
	items, err := l.members.List(ctx, projectID)
	if err != nil {
		return nil, err
	}
	list := make([]ProjectMemberItem, 0, len(items))
	for index := range items {
		user, err := l.users.Get(ctx, items[index].UserID)
		if err != nil {
			return nil, err
		}
		if user == nil {
			return nil, repository.ErrUserNotFound
		}
		converted, err := converter.UserToProto(user)
		if err != nil {
			return nil, err
		}
		list = append(list, ProjectMemberItem{
			User: converted,
			Role: items[index].Role,
		})
	}
	return list, nil
}

func (l *ProjectMemberLogic) mutateAddProjectMember(ctx context.Context, actor permission.Actor, projectID, userID int64, targetRole string) (*ProjectMemberItem, error) {
	role, err := l.actorRole(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !permission.CanGrant(role, permission.ProjectRole(targetRole)) {
		return nil, permission.ErrForbidden
	}
	user, err := l.users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, repository.ErrUserNotFound
	}
	if !user.Enabled {
		return nil, permission.ErrForbidden
	}
	err = writeModel("project member", l.members.Insert, ctx, &model.ProjectMember{
		ProjectID: projectID,
		UserID:    userID,
		Role:      targetRole,
		CreatedBy: actor.UserID,
	})
	if err != nil {
		return nil, err
	}
	converted, err := converter.UserToProto(user)
	if err != nil {
		return nil, err
	}
	return &ProjectMemberItem{
		User: converted,
		Role: targetRole,
	}, nil
}

func (l *ProjectMemberLogic) mutateUpdateProjectMemberRole(
	ctx context.Context,
	actor permission.Actor,
	projectID, userID int64,
	targetRole string,
) (*ProjectMemberItem, error) {
	role, err := l.actorRole(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !permission.CanGrant(role, permission.ProjectRole(targetRole)) {
		return nil, permission.ErrForbidden
	}
	if targetRole == string(permission.ProjectRoleOwner) && role != permission.ProjectRoleOwner {
		return nil, permission.ErrForbidden
	}
	target, err := l.members.Get(ctx, projectID, userID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, repository.Missing("project member")
	}
	if !permission.CanGrant(role, permission.ProjectRole(target.Role)) {
		return nil, permission.ErrForbidden
	}
	if target.Role == string(permission.ProjectRoleOwner) && targetRole != string(permission.ProjectRoleOwner) {
		owners, err := l.members.CountOwners(ctx, projectID)
		if err != nil {
			return nil, err
		}
		if owners <= 1 {
			return nil, permission.ErrForbidden
		}
	}
	target.Role = targetRole
	if err := writeModel("project member", l.members.Update, ctx, target); err != nil {
		return nil, err
	}
	user, err := l.users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, repository.ErrUserNotFound
	}
	converted, err := converter.UserToProto(user)
	if err != nil {
		return nil, err
	}
	return &ProjectMemberItem{
		User: converted,
		Role: targetRole,
	}, nil
}

func (l *ProjectMemberLogic) mutateRemoveProjectMember(ctx context.Context, actor permission.Actor, projectID, userID int64) error {
	role, err := l.actorRole(ctx, actor, projectID)
	if err != nil {
		return err
	}
	target, err := l.members.Get(ctx, projectID, userID)
	if err != nil {
		return err
	}
	if target == nil {
		return repository.Missing("project member")
	}
	if !permission.CanGrant(role, permission.ProjectRole(target.Role)) {
		return permission.ErrForbidden
	}
	if target.Role == string(permission.ProjectRoleOwner) {
		owners, err := l.members.CountOwners(ctx, projectID)
		if err != nil {
			return err
		}
		if owners <= 1 {
			return permission.ErrForbidden
		}
	}
	return deleteModel("project member", l.members.Delete, ctx, target.ID)
}

// Add grants project membership inside a locked project transaction.
func (l *ProjectMemberLogic) Add(ctx context.Context, actor permission.Actor, projectID, userID int64, role string) (*ProjectMemberItem, error) {
	var result *ProjectMemberItem
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		scope, err := l.projects.LockByID(txctx, 0, projectID)
		if err != nil {
			return err
		}
		if scope == nil {
			return repository.Missing("project")
		}
		result, err = l.mutateAddProjectMember(txctx, actor, projectID, userID, role)
		return err
	})
	return result, err
}

// UpdateRole changes an existing member's role inside a locked project transaction.
func (l *ProjectMemberLogic) UpdateRole(ctx context.Context, actor permission.Actor, projectID, userID int64, role string) (*ProjectMemberItem, error) {
	var result *ProjectMemberItem
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		scope, err := l.projects.LockByID(txctx, 0, projectID)
		if err != nil {
			return err
		}
		if scope == nil {
			return repository.Missing("project")
		}
		result, err = l.mutateUpdateProjectMemberRole(txctx, actor, projectID, userID, role)
		return err
	})
	return result, err
}

// Remove deletes a project member inside a locked project transaction.
func (l *ProjectMemberLogic) Remove(ctx context.Context, actor permission.Actor, projectID, userID int64) error {
	return l.transactions.TX(ctx, func(txctx context.Context) error {
		scope, err := l.projects.LockByID(txctx, 0, projectID)
		if err != nil {
			return err
		}
		if scope == nil {
			return repository.Missing("project")
		}
		return l.mutateRemoveProjectMember(txctx, actor, projectID, userID)
	})
}

// SearchUsers searches enabled users eligible to be added to a project.
func (l *ProjectMemberLogic) SearchUsers(ctx context.Context, actor permission.Actor, projectID int64, keyword string) ([]*commonv1.User, error) {
	role, err := l.actorRole(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if role != permission.ProjectRoleOwner && role != permission.ProjectRoleMaintainer {
		return nil, permission.ErrForbidden
	}
	users, err := l.users.ListManagedUsers(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*commonv1.User, 0)
	for index := range users {
		user := &users[index]
		if !user.Enabled || !strings.Contains(strings.ToLower(user.Username+" "+user.Email+" "+user.Nickname), strings.ToLower(keyword)) {
			continue
		}
		converted, err := converter.UserToProto(user)
		if err != nil {
			return nil, err
		}
		result = append(result, converted)
	}
	return result, nil
}
