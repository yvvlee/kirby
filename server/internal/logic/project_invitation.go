package logic

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// ProjectInvitationResult carries the persisted invitation, its project metadata, and optional one-time token.
type ProjectInvitationResult struct {
	Invitation *model.ProjectInvitation
	Project    *model.Project
	Token      string
}

// ProjectInvitationLogic owns project invitation lifecycle, RBAC, and atomic acceptance.
type ProjectInvitationLogic struct {
	projects     repository.ProjectRepository
	invitations  repository.ProjectInvitationRepository
	members      repository.ProjectMemberRepository
	settings     repository.ApplicationSettingsRepository
	transactions infra.Transactor
}

// NewProjectInvitationLogic constructs ProjectInvitationLogic with explicit dependencies.
func NewProjectInvitationLogic(
	invitations repository.ProjectInvitationRepository,
	members repository.ProjectMemberRepository,
	settings repository.ApplicationSettingsRepository,
	transactions infra.Transactor,
	projects repository.ProjectRepository,
) *ProjectInvitationLogic {
	return &ProjectInvitationLogic{
		invitations:  invitations,
		projects:     projects,
		members:      members,
		settings:     settings,
		transactions: transactions,
	}
}

// Create generates a single-use project invitation link when self-registration is enabled.
func (l *ProjectInvitationLogic) Create(ctx context.Context, actor permission.Actor, projectID int64, role string) (*ProjectInvitationResult, error) {
	if err := l.authorize(ctx, actor.UserID, projectID, role); err != nil {
		return nil, err
	}
	settings, err := l.settings.Get(ctx, defaultSettingsID)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		return nil, repository.Missing("application settings")
	}
	if !settings.AllowSelfRegistration {
		return nil, permission.ErrForbidden
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))
	item := &model.ProjectInvitation{
		ProjectID: projectID,
		Role:      role,
		TokenHash: hash[:],
		CreatedBy: actor.UserID,
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}
	var project *model.Project
	if err := l.transactions.TX(ctx, func(txctx context.Context) error {
		scope, err := l.projects.LockByID(txctx, 0, item.ProjectID)
		if err != nil {
			return err
		}
		if scope == nil {
			return repository.Missing("project")
		}
		project = scope
		if err := l.authorizeLocked(txctx, actor.UserID, item.ProjectID, item.Role); err != nil {
			return err
		}
		_, err = l.invitations.Insert(txctx, item)
		return repository.ClassifyKeyWriteError("project invitation", err)
	}); err != nil {
		return nil, err
	}
	return &ProjectInvitationResult{
		Invitation: item,
		Project:    project,
		Token:      token,
	}, nil
}

// Get previews an active invitation by bearer token without consuming it.
func (l *ProjectInvitationLogic) Get(ctx context.Context, token string) (*ProjectInvitationResult, error) {
	item, err := l.active(ctx, token)
	if err != nil {
		return nil, err
	}
	project, err := l.projects.FindByID(ctx, 0, item.ProjectID)
	if err != nil {
		return nil, err
	}
	if project == nil {
		return nil, repository.Missing("project")
	}
	return &ProjectInvitationResult{
		Invitation: item,
		Project:    project,
	}, nil
}

// Accept consumes an invitation token and grants project membership atomically.
func (l *ProjectInvitationLogic) Accept(ctx context.Context, actor permission.Actor, token string) (*ProjectInvitationResult, error) {
	var item *model.ProjectInvitation
	var project *model.Project
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		var err error
		item, err = l.active(txctx, token)
		if err != nil {
			return err
		}
		scope, err := l.projects.LockByID(txctx, 0, item.ProjectID)
		if err != nil {
			return err
		}
		if scope == nil {
			return repository.Missing("project")
		}
		project = scope
		if err := l.validCreator(txctx, item); err != nil {
			return err
		}
		if err := l.invitations.Accept(txctx, item.ID, actor.UserID, time.Now().UTC()); err != nil {
			return err
		}
		_, err = l.members.Insert(txctx, &model.ProjectMember{
			ProjectID: item.ProjectID,
			UserID:    actor.UserID,
			Role:      item.Role,
			CreatedBy: item.CreatedBy,
		})
		return repository.ClassifyKeyWriteError("project member", err)
	})
	if err != nil {
		return nil, err
	}
	return &ProjectInvitationResult{
		Invitation: item,
		Project:    project,
	}, nil
}

// Revoke invalidates an active invitation immediately.
func (l *ProjectInvitationLogic) Revoke(ctx context.Context, actor permission.Actor, token string) error {
	item, err := l.active(ctx, token)
	if err != nil {
		return err
	}
	if err := l.authorize(ctx, actor.UserID, item.ProjectID, item.Role); err != nil {
		return err
	}
	return l.transactions.TX(ctx, func(txctx context.Context) error {
		scope, err := l.projects.LockByID(txctx, 0, item.ProjectID)
		if err != nil {
			return err
		}
		if scope == nil {
			return repository.Missing("project")
		}
		if err := l.authorizeLocked(txctx, actor.UserID, item.ProjectID, item.Role); err != nil {
			return err
		}
		item, err = l.active(txctx, token)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		item.RevokedAt = &now
		_, err = l.invitations.Update(txctx, item)
		return repository.WrapDatabaseError(err)
	})
}

func (l *ProjectInvitationLogic) active(ctx context.Context, token string) (*model.ProjectInvitation, error) {
	hash := sha256.Sum256([]byte(token))
	item, err := l.invitations.GetActive(ctx, hash[:], time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, repository.Missing("project invitation")
	}
	return item, nil
}

func (l *ProjectInvitationLogic) authorize(ctx context.Context, userID, projectID int64, target string) error {
	member, err := l.members.Get(ctx, projectID, userID)
	if err != nil {
		return err
	}
	if member == nil {
		return permission.ErrForbidden
	}
	if member.Role != string(permission.ProjectRoleOwner) && member.Role != string(permission.ProjectRoleMaintainer) {
		return permission.ErrForbidden
	}
	if !permission.CanGrant(permission.ProjectRole(member.Role), permission.ProjectRole(target)) {
		return permission.ErrForbidden
	}
	return nil
}

func (l *ProjectInvitationLogic) validCreator(ctx context.Context, item *model.ProjectInvitation) error {
	member, err := l.members.GetForUpdate(ctx, item.ProjectID, item.CreatedBy)
	if err != nil {
		return err
	}
	if member == nil {
		return permission.ErrForbidden
	}
	if member.Role != string(permission.ProjectRoleOwner) && member.Role != string(permission.ProjectRoleMaintainer) {
		return permission.ErrForbidden
	}
	if !permission.CanGrant(permission.ProjectRole(member.Role), permission.ProjectRole(item.Role)) {
		return permission.ErrForbidden
	}
	return nil
}

func (l *ProjectInvitationLogic) authorizeLocked(ctx context.Context, userID, projectID int64, role string) error {
	return l.validCreator(ctx, &model.ProjectInvitation{
		ProjectID: projectID,
		CreatedBy: userID,
		Role:      role,
	})
}
