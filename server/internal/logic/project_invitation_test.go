package logic

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

func TestProjectInvitationGetReturnsProjectMetadata(t *testing.T) {
	controller := gomock.NewController(t)
	invitations := mock_repository.NewMockProjectInvitationRepository(controller)
	members := mock_repository.NewMockProjectMemberRepository(controller)
	settings := mock_repository.NewMockApplicationSettingsRepository(controller)
	transactions := mock_infra.NewMockTransactor(controller)
	projects := mock_repository.NewMockProjectRepository(controller)

	expiresAt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	token := "invite-token-1"
	hash := sha256.Sum256([]byte(token))

	invitations.EXPECT().
		GetActive(gomock.Any(), hash[:], gomock.Any()).
		Return(&model.ProjectInvitation{
			RecordMeta: model.RecordMeta{ID: 5},
			ProjectID:  42,
			Role:       string(permission.ProjectRoleMember),
			CreatedBy:  1,
			ExpiresAt:  expiresAt,
		}, nil)
	projects.EXPECT().
		FindByID(gomock.Any(), int64(0), int64(42)).
		Return(&model.Project{
			Meta:        model.Meta{ID: 42},
			Name:        "Billing Service",
			Description: "Shared billing configurations",
		}, nil)

	logicLayer := NewProjectInvitationLogic(invitations, members, settings, transactions, projects)
	result, err := logicLayer.Get(context.Background(), token)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Invitation)
	require.NotNil(t, result.Project)
	assert.Equal(t, int64(42), result.Invitation.ProjectID)
	assert.Equal(t, string(permission.ProjectRoleMember), result.Invitation.Role)
	assert.Equal(t, "Billing Service", result.Project.Name)
	assert.Equal(t, "Shared billing configurations", result.Project.Description)
	assert.Empty(t, result.Token)
}

func TestProjectInvitationGetReturnsMissingWhenProjectDeleted(t *testing.T) {
	controller := gomock.NewController(t)
	invitations := mock_repository.NewMockProjectInvitationRepository(controller)
	members := mock_repository.NewMockProjectMemberRepository(controller)
	settings := mock_repository.NewMockApplicationSettingsRepository(controller)
	transactions := mock_infra.NewMockTransactor(controller)
	projects := mock_repository.NewMockProjectRepository(controller)

	token := "invite-token-missing-project"
	hash := sha256.Sum256([]byte(token))

	invitations.EXPECT().
		GetActive(gomock.Any(), hash[:], gomock.Any()).
		Return(&model.ProjectInvitation{
			RecordMeta: model.RecordMeta{ID: 6},
			ProjectID:  99,
			Role:       string(permission.ProjectRoleMember),
			CreatedBy:  1,
			ExpiresAt:  time.Now().UTC().Add(time.Hour),
		}, nil)
	projects.EXPECT().
		FindByID(gomock.Any(), int64(0), int64(99)).
		Return(nil, nil)

	logicLayer := NewProjectInvitationLogic(invitations, members, settings, transactions, projects)
	result, err := logicLayer.Get(context.Background(), token)
	assert.Nil(t, result)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestProjectInvitationCreateReturnsProjectMetadataAndToken(t *testing.T) {
	controller := gomock.NewController(t)
	invitations := mock_repository.NewMockProjectInvitationRepository(controller)
	members := mock_repository.NewMockProjectMemberRepository(controller)
	settings := mock_repository.NewMockApplicationSettingsRepository(controller)
	transactions := mock_infra.NewMockTransactor(controller)
	projects := mock_repository.NewMockProjectRepository(controller)

	members.EXPECT().
		Get(gomock.Any(), int64(42), int64(7)).
		Return(&model.ProjectMember{
			ProjectID: 42,
			UserID:    7,
			Role:      string(permission.ProjectRoleOwner),
		}, nil)
	settings.EXPECT().
		Get(gomock.Any(), defaultSettingsID).
		Return(&model.ApplicationSettings{AllowSelfRegistration: true}, nil)
	transactions.EXPECT().
		TX(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
	projects.EXPECT().
		LockByID(gomock.Any(), int64(0), int64(42)).
		Return(&model.Project{
			Meta:        model.Meta{ID: 42},
			Name:        "Core Platform",
			Description: "Core runtime settings",
		}, nil)
	members.EXPECT().
		GetForUpdate(gomock.Any(), int64(42), int64(7)).
		Return(&model.ProjectMember{
			ProjectID: 42,
			UserID:    7,
			Role:      string(permission.ProjectRoleOwner),
		}, nil)
	invitations.EXPECT().
		Insert(gomock.Any(), gomock.Any()).
		Return(int64(1), nil)

	logicLayer := NewProjectInvitationLogic(invitations, members, settings, transactions, projects)
	result, err := logicLayer.Create(
		context.Background(),
		permission.Actor{UserID: 7},
		42,
		string(permission.ProjectRoleMember),
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Project)
	assert.NotEmpty(t, result.Token)
	assert.Equal(t, "Core Platform", result.Project.Name)
	assert.Equal(t, "Core runtime settings", result.Project.Description)
}

func TestProjectInvitationAcceptReturnsProjectMetadata(t *testing.T) {
	controller := gomock.NewController(t)
	invitations := mock_repository.NewMockProjectInvitationRepository(controller)
	members := mock_repository.NewMockProjectMemberRepository(controller)
	settings := mock_repository.NewMockApplicationSettingsRepository(controller)
	transactions := mock_infra.NewMockTransactor(controller)
	projects := mock_repository.NewMockProjectRepository(controller)

	token := "invite-token-accept"
	hash := sha256.Sum256([]byte(token))

	transactions.EXPECT().
		TX(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
	invitations.EXPECT().
		GetActive(gomock.Any(), hash[:], gomock.Any()).
		Return(&model.ProjectInvitation{
			RecordMeta: model.RecordMeta{ID: 12},
			ProjectID:  42,
			Role:       string(permission.ProjectRoleMember),
			CreatedBy:  7,
			ExpiresAt:  time.Now().UTC().Add(time.Hour),
		}, nil)
	projects.EXPECT().
		LockByID(gomock.Any(), int64(0), int64(42)).
		Return(&model.Project{
			Meta:        model.Meta{ID: 42},
			Name:        "Billing Service",
			Description: "Shared billing configurations",
		}, nil)
	members.EXPECT().
		GetForUpdate(gomock.Any(), int64(42), int64(7)).
		Return(&model.ProjectMember{
			ProjectID: 42,
			UserID:    7,
			Role:      string(permission.ProjectRoleOwner),
		}, nil)
	invitations.EXPECT().
		Accept(gomock.Any(), int64(12), int64(19), gomock.Any()).
		Return(nil)
	members.EXPECT().
		Insert(gomock.Any(), gomock.Any()).
		Return(int64(1), nil)

	logicLayer := NewProjectInvitationLogic(invitations, members, settings, transactions, projects)
	result, err := logicLayer.Accept(context.Background(), permission.Actor{UserID: 19}, token)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Project)
	assert.Equal(t, int64(42), result.Invitation.ProjectID)
	assert.Equal(t, "Billing Service", result.Project.Name)
	assert.Equal(t, "Shared billing configurations", result.Project.Description)
}
