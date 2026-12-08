package logic

import (
	"context"
	"testing"

	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
)

func TestDeleteProjectOwnerOnly(t *testing.T) {
	for _, role := range []string{"OWNER", "MAINTAINER", "MEMBER", "GUEST", ""} {
		t.Run(role, func(t *testing.T) { testDeleteProjectRole(t, role) })
	}
}

func testDeleteProjectRole(t *testing.T, role string) {
	t.Helper()
	container := wireTestContainer(t)
	deps := container.ProjectLogic
	deps.projects.(*mock_repository.MockProjectRepository).EXPECT().LockByID(gomock.Any(), gomock.Any(), int64(9)).Return(&model.Project{}, nil)
	deps.transactions.(*mock_infra.MockTransactor).EXPECT().TX(gomock.Any(), gomock.Any()).DoAndReturn(func(
		ctx context.Context,
		operation func(context.Context) error,
	) error {
		return operation(ctx)
	})
	var member *model.ProjectMember
	if role != "" {
		member = &model.ProjectMember{Role: role}
	}
	deps.members.(*mock_repository.MockProjectMemberRepository).EXPECT().Get(gomock.Any(), int64(9), int64(2)).Return(member, nil)
	if role == "OWNER" {
		expectProjectDeletion(deps)
	}
	logic := container.ProjectLogic
	err := logic.Delete(context.Background(), permission.Actor{UserID: 2}, 9)
	if role != "OWNER" {
		require.ErrorIs(t, err, permission.ErrForbidden)
		return
	}
	require.NoError(t, err)
}

func expectProjectDeletion(deps *ProjectLogic) {
	deps.configs.(*mock_repository.MockConfigRepository).EXPECT().ListForProject(gomock.Any(), int64(9)).Return(nil, nil)
	deps.environments.(*mock_repository.MockEnvironmentRepository).EXPECT().ListForProject(gomock.Any(), int64(9)).Return(nil, nil)
	deps.imports.(*mock_repository.MockImportRecordRepository).EXPECT().DeleteByField(gomock.Any(), "target_project_id", int64(9)).Return(int64(0), nil)
	deps.snapshots.(*mock_repository.MockSnapshotRepository).EXPECT().DeleteByField(gomock.Any(), "project_id", int64(9)).Return(int64(0), nil)
	deps.configs.(*mock_repository.MockConfigRepository).EXPECT().DeleteByField(gomock.Any(), "project_id", int64(9)).Return(int64(0), nil)
	deps.keys.(*mock_repository.MockProjectAPIKeyRepository).EXPECT().DeleteByField(gomock.Any(), "project_id", int64(9)).Return(int64(0), nil)
	deps.invitations.(*mock_repository.MockProjectInvitationRepository).EXPECT().DeleteByField(gomock.Any(), "project_id", int64(9)).Return(int64(0), nil)
	deps.environments.(*mock_repository.MockEnvironmentRepository).EXPECT().DeleteByField(gomock.Any(), "project_id", int64(9)).Return(int64(0), nil)
	deps.members.(*mock_repository.MockProjectMemberRepository).EXPECT().DeleteByField(gomock.Any(), "project_id", int64(9)).Return(int64(0), nil)
	deps.projects.(*mock_repository.MockProjectRepository).EXPECT().Delete(gomock.Any(), int64(9)).Return(int64(1), nil)
	deps.audits.(*mock_repository.MockAuditLogRepository).EXPECT().Insert(gomock.Any(), gomock.Any()).Return(int64(1), nil)
}
