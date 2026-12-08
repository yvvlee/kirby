package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

const deterministicID = "123e4567-e89b-12d3-a456-426614174000"

type storageFixture struct {
	*mock_infra.MockObjectStorage
	presignInput  infra.PresignUploadInput
	presignTicket *infra.UploadTicket
	presignErr    error
	metadata      *infra.Metadata
	completeErr   error
	completeCalls int
	deletedKey    string
	deleteErr     error
}

type authorizerFixture struct {
	*mock_permission.MockAuthorizer
	allowed     bool
	err         error
	permission  string
	environment int64
}

type projectsFixture struct {
	*mock_repository.MockProjectRepository
	exists      bool
	err         error
	environment int64
	project     int64
}

func assetNewTestLogic(t *testing.T, storage *storageFixture, authorizer *authorizerFixture, projects *projectsFixture) *AssetLogic {
	t.Helper()

	container := wireTestContainer(t)

	storage.configure(t, container.AssetLogic.storage.(*mock_infra.MockObjectStorage))
	authorizer.configure(t, container.AssetLogic.authorizer.(*mock_permission.MockAuthorizer))
	projects.configure(t, container.AssetLogic.projects.(*mock_repository.MockProjectRepository))
	container.AssetLogic.policy = DefaultPolicy()
	container.AssetLogic.newID = func() (string, error) { return deterministicID, nil }
	logic := container.AssetLogic

	return logic
}

func TestPresignScopesKeyAndChecksPermission(t *testing.T) {
	storage := &storageFixture{}
	authorizer := &authorizerFixture{allowed: true}
	projects := &projectsFixture{exists: true}
	logic := assetNewTestLogic(t, storage, authorizer, projects)

	ticket, err := logic.Presign(membershipContext(t), &entity.PresignAssetParam{
		EnvironmentID: 10,
		ProjectID:     20,
		Filename:      "logo.PNG",
		ContentType:   "image/png",
		Size:          128,
	})
	require.NoError(t, err)
	assert.Equal(t, "environments/10/projects/20/assets/"+deterministicID+".png", ticket.Key)
	assert.Equal(t, PermissionAssetWrite, authorizer.permission)
	assert.Equal(t, int64(10), authorizer.environment)
	assert.Equal(t, int64(20), projects.project)
	assert.Equal(t, uint64(128), storage.presignInput.Size)
	assert.Equal(t, infra.DefaultUploadTTL, storage.presignInput.ExpiresIn)
}

func TestPresignRejectsTraversalOversizeAndMIMEMismatchBeforeDependencies(t *testing.T) {
	authorizer := &authorizerFixture{allowed: true}
	projects := &projectsFixture{exists: true}
	logic := assetNewTestLogic(t, &storageFixture{}, authorizer, projects)
	tests := []*entity.PresignAssetParam{
		{
			EnvironmentID: 1,
			ProjectID:     2,
			Filename:      "../logo.png",
			ContentType:   "image/png",
			Size:          4,
		},
		{
			EnvironmentID: 1,
			ProjectID:     2,
			Filename:      "logo.png",
			ContentType:   "image/jpeg",
			Size:          4,
		},
		{
			EnvironmentID: 1,
			ProjectID:     2,
			Filename:      "logo.png",
			ContentType:   "image/png",
			Size:          DefaultMaxSize + 1,
		},
		{
			EnvironmentID: 1,
			ProjectID:     2,
			Filename:      "payload.exe",
			ContentType:   "application/octet-stream",
			Size:          4,
		},
	}
	for _, input := range tests {
		_, err := logic.Presign(membershipContext(t), input)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrInvalidInput))
	}
	assert.Empty(t, authorizer.permission)
	assert.Zero(t, projects.project)
}

func TestPresignRejectsMissingPermissionAndWrongProjectScope(t *testing.T) {
	base := &entity.PresignAssetParam{
		EnvironmentID: 1,
		ProjectID:     2,
		Filename:      "logo.png",
		ContentType:   "image/png",
		Size:          4,
	}

	logic := assetNewTestLogic(t, &storageFixture{}, &authorizerFixture{allowed: false}, &projectsFixture{exists: true})
	_, err := logic.Presign(membershipContext(t), base)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrForbidden))

	logic = assetNewTestLogic(t, &storageFixture{}, &authorizerFixture{allowed: true}, &projectsFixture{exists: false})
	_, err = logic.Presign(membershipContext(t), base)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrProjectNotFound))
}

func TestCompleteRejectsForgedAndCrossEnvironmentKeysBeforeStorage(t *testing.T) {
	storage := &storageFixture{}
	logic := assetNewTestLogic(t, storage, &authorizerFixture{allowed: true}, &projectsFixture{exists: true})

	_, err := logic.Complete(membershipContext(t), 1, 2, "../../forged")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidInput))

	key, err := infra.BuildObjectKey(9, 2, deterministicID, ".png")
	require.NoError(t, err)
	_, err = logic.Complete(membershipContext(t), 1, 2, key)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrForbidden))
	assert.Zero(t, storage.completeCalls)
}

func TestCompleteRevalidatesSizeAndMIMEAndDeletesInvalidObject(t *testing.T) {
	key, err := infra.BuildObjectKey(1, 2, deterministicID, ".png")
	require.NoError(t, err)
	storage := &storageFixture{
		metadata: &infra.Metadata{
			Key:                 key,
			URL:                 "https://objects.example.test/" + key,
			ContentType:         "image/jpeg",
			Size:                4,
			DeclaredContentType: "image/jpeg",
			DeclaredSize:        4,
			LastModified:        time.Now(),
		},
	}
	logic := assetNewTestLogic(t, storage, &authorizerFixture{allowed: true}, &projectsFixture{exists: true})

	_, err = logic.Complete(membershipContext(t), 1, 2, key)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrAssetIntegrity))
	assert.Equal(t, key, storage.deletedKey)

	storage.metadata = nil
	storage.completeErr = infra.ErrObjectIntegrity
	storage.deletedKey = ""
	_, err = logic.Complete(membershipContext(t), 1, 2, key)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrAssetIntegrity))
	assert.Equal(t, key, storage.deletedKey)
}

func TestCompleteReturnsValidatedMetadata(t *testing.T) {
	uploadKey, err := infra.BuildUploadObjectKey(1, 2, deterministicID, ".png")
	require.NoError(t, err)
	finalKey, err := infra.BuildObjectKey(1, 2, "223e4567-e89b-42d3-a456-426614174000", ".png")
	require.NoError(t, err)
	want := &infra.Metadata{
		Key:                 finalKey,
		URL:                 "https://objects.example.test/" + finalKey,
		ContentType:         "image/png",
		Size:                4,
		DeclaredContentType: "image/png",
		DeclaredSize:        4,
	}
	logic := assetNewTestLogic(t, &storageFixture{metadata: want}, &authorizerFixture{allowed: true}, &projectsFixture{exists: true})

	got, err := logic.Complete(membershipContext(t), 1, 2, uploadKey)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestCompleteRejectsStorageResultOutsideRequestedScope(t *testing.T) {
	uploadKey, err := infra.BuildUploadObjectKey(1, 2, deterministicID, ".png")
	require.NoError(t, err)
	foreignKey, err := infra.BuildObjectKey(9, 2, deterministicID, ".png")
	require.NoError(t, err)
	logic := assetNewTestLogic(t, &storageFixture{
		metadata: &infra.Metadata{
			Key:                 foreignKey,
			URL:                 "https://objects.example.test/" + foreignKey,
			ContentType:         "image/png",
			Size:                4,
			DeclaredContentType: "image/png",
			DeclaredSize:        4,
		},
	}, &authorizerFixture{allowed: true}, &projectsFixture{exists: true})

	_, err = logic.Complete(membershipContext(t), 1, 2, uploadKey)
	require.ErrorIs(t, err, ErrAssetIntegrity)
}
func (state *storageFixture) configure(t *testing.T, m *mock_infra.MockObjectStorage) {
	t.Helper()

	state.MockObjectStorage = m
	m.EXPECT().PresignUpload(gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		input infra.PresignUploadInput,
	) (*infra.UploadTicket, error) {
		state.presignInput = input
		if state.presignTicket == nil {
			state.presignTicket = &infra.UploadTicket{
				Key: input.Key,
				URL: "https://upload.example.test",
				Headers: map[string]string{
					"Content-Type": input.ContentType,
				},
			}
		}
		return state.presignTicket, state.presignErr
	}).AnyTimes()
	m.EXPECT().CompleteUpload(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string) (*infra.Metadata, error) {
		state.completeCalls++
		return state.metadata, state.completeErr
	}).AnyTimes()
	m.EXPECT().ReadMetadata(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string) (*infra.Metadata, error) {
		return state.metadata, nil
	}).AnyTimes()
	m.EXPECT().DeleteIncomplete(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, key string) error {
		state.deletedKey = key
		return state.deleteErr
	}).AnyTimes()
}
func (state *authorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), int64(7), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		userID, environmentID int64,
		key string,
	) error {
		state.environment = environmentID
		state.permission = key
		if state.err != nil {
			return state.err
		}
		if !state.allowed {
			return permission.ErrForbidden
		}
		return nil
	}).AnyTimes()
}
func (state *projectsFixture) configure(t *testing.T, m *mock_repository.MockProjectRepository) {
	t.Helper()

	state.MockProjectRepository = m
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, projectID int64,
	) (*model.Project, error) {
		state.environment = environmentID
		state.project = projectID
		if !state.exists || state.err != nil {
			return nil, state.err
		}
		return &model.Project{}, nil
	}).AnyTimes()
}

func TestAssetAccessRejectsMissingActorBeforeDependencies(t *testing.T) {
	logic := wireTestContainer(t).AssetLogic
	require.ErrorIs(t, logic.requireAccess(context.Background(), 1, 2), ErrDependency)
}

func TestAssetAccessPreservesDependencyErrors(t *testing.T) {
	failure := errors.New("dependency unavailable")
	ctx := membershipContext(t)
	authorization := wireTestContainer(t)
	authorization.AssetLogic.authorizer.(*mock_permission.MockAuthorizer).EXPECT().Require(ctx, int64(7), int64(1), PermissionAssetWrite).Return(failure)
	err := authorization.AssetLogic.requireAccess(ctx, 1, 2)
	require.ErrorIs(t, err, ErrDependency)
	require.ErrorIs(t, err, failure)

	project := wireTestContainer(t)
	project.AssetLogic.authorizer.(*mock_permission.MockAuthorizer).EXPECT().Require(ctx, int64(7), int64(1), PermissionAssetWrite).Return(nil)
	project.AssetLogic.projects.(*mock_repository.MockProjectRepository).EXPECT().FindByID(ctx, int64(1), int64(2)).Return(nil, failure)
	err = project.AssetLogic.requireAccess(ctx, 1, 2)
	require.ErrorIs(t, err, ErrDependency)
	require.ErrorIs(t, err, failure)
}

func TestAssetAccessChecksSelectedEnvironmentAndProject(t *testing.T) {
	ctx := membershipContext(t)
	container := wireTestContainer(t)
	container.AssetLogic.authorizer.(*mock_permission.MockAuthorizer).EXPECT().Require(ctx, int64(7), int64(1), PermissionAssetWrite).Return(nil)
	container.AssetLogic.projects.(*mock_repository.MockProjectRepository).EXPECT().FindByID(ctx, int64(1), int64(20)).Return(nil, nil)
	require.ErrorIs(t, container.AssetLogic.requireAccess(ctx, 1, 20), ErrProjectNotFound)

	container.AssetLogic.authorizer.(*mock_permission.MockAuthorizer).EXPECT().Require(ctx, int64(7), int64(9), PermissionAssetWrite).Return(permission.ErrForbidden)
	require.ErrorIs(t, container.AssetLogic.requireAccess(ctx, 9, 20), ErrForbidden)
}
