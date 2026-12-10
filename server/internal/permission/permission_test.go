package permission

import (
	"context"
	"errors"
	"sync"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/repository"
)

type sourceFixture struct {
	*MockSource
	mu         sync.Mutex
	identities map[[2]int64]repository.PermissionIdentity
	keys       map[[2]int64][]string
	admins     map[int64]bool
}

func roleMatrixSource(t *testing.T) *sourceFixture {
	viewer := []string{ProjectRead, ProjectAPIKeyRead, ConfigRead, StructureRead, EnumRead, SnapshotRead, SnapshotExport}
	editor := append(append([]string(nil), viewer...), ProjectWrite, ConfigWrite, StructureWrite, EnumWrite, SnapshotWrite, SnapshotImport, AssetWrite)
	publisher := append(append([]string(nil), editor...), SnapshotPublish)
	admin := append(append([]string(nil), publisher...), ProjectAPIKeyManage)
	return newSourceFixture(t, &sourceFixture{
		identities: map[[2]int64]repository.PermissionIdentity{
			{1, 10}: {
				EnvironmentID:      10,
				EnvironmentVersion: 1,
				EnvironmentEnabled: true,
				EnvironmentMember:  true,
			},
			{2, 10}: {
				EnvironmentID:      10,
				EnvironmentVersion: 1,
				EnvironmentEnabled: true,
				EnvironmentMember:  true,
			},
			{3, 10}: {
				EnvironmentID:      10,
				EnvironmentVersion: 1,
				EnvironmentEnabled: true,
				EnvironmentMember:  true,
			},
			{4, 10}: {
				EnvironmentID:      10,
				EnvironmentVersion: 1,
				EnvironmentEnabled: true,
				EnvironmentMember:  true,
			},
			{9, 10}: {
				SystemAdmin:        true,
				EnvironmentID:      10,
				EnvironmentVersion: 1,
				EnvironmentEnabled: true,
			},
		},
		keys: map[[2]int64][]string{
			{1, 10}: viewer,
			{2, 10}: editor,
			{3, 10}: publisher,
			{4, 10}: admin,
		},
		admins: map[int64]bool{
			1: false,
			2: false,
			3: false,
			4: false,
			9: true,
		},
	})
}

func TestBuiltinRolePermissionMatrix(t *testing.T) {
	resolver := newResolver(roleMatrixSource(t))
	ctx := context.Background()

	if err := resolver.Require(ctx, 1, 10, ConfigRead, SnapshotExport); err != nil {
		t.Fatalf("viewer read denied: %v", err)
	}
	if err := resolver.Require(ctx, 1, 10, ConfigWrite); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer write error = %v", err)
	}
	if err := resolver.Require(ctx, 2, 10, ConfigWrite, AssetWrite, SnapshotImport); err != nil {
		t.Fatalf("editor write denied: %v", err)
	}
	if err := resolver.Require(ctx, 2, 10, SnapshotPublish); !errors.Is(err, ErrForbidden) {
		t.Fatalf("editor publish error = %v", err)
	}
	if err := resolver.Require(ctx, 3, 10, SnapshotPublish); err != nil {
		t.Fatalf("publisher publish denied: %v", err)
	}
	if err := resolver.Require(ctx, 3, 10, ProjectAPIKeyManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("publisher key manage error = %v", err)
	}
	if err := resolver.Require(ctx, 4, 10, ProjectAPIKeyManage); err != nil {
		t.Fatalf("env admin key manage denied: %v", err)
	}
	if err := resolver.RequireSystem(ctx, 4, SystemUserManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("env admin system permission error = %v", err)
	}
	if err := resolver.RequireSystem(ctx, 9, SystemUserManage); err != nil {
		t.Fatalf("system admin user management denied: %v", err)
	}
}

func TestSystemAdminDoesNotBypassProjectMembership(t *testing.T) {
	resolver := newResolver(roleMatrixSource(t))
	ctx := context.Background()

	if err := resolver.Require(ctx, 9, 10, ConfigRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("system admin without membership read error = %v", err)
	}
	if err := resolver.RequireSystem(ctx, 9, SystemUserManage); err != nil {
		t.Fatalf("system admin user management denied: %v", err)
	}
}

func TestCrossEnvironmentAccessIsIsolated(t *testing.T) {
	source := roleMatrixSource(t)
	source.identities[[2]int64{2, 20}] = repository.PermissionIdentity{
		EnvironmentID:      20,
		EnvironmentVersion: 1,
		EnvironmentEnabled: true,
		EnvironmentMember:  false,
	}
	resolver := newResolver(source)
	ctx := context.Background()

	if err := resolver.Require(ctx, 2, 10, ConfigWrite); err != nil {
		t.Fatalf("member write denied: %v", err)
	}
	if err := resolver.Require(ctx, 2, 20, ConfigWrite); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-environment write error = %v", err)
	}
}

func TestForeignAndMissingEnvironmentAreIndistinguishableToOrdinaryUser(t *testing.T) {
	source := roleMatrixSource(t)
	source.identities[[2]int64{1, 99}] = repository.PermissionIdentity{}
	source.identities[[2]int64{9, 99}] = repository.PermissionIdentity{SystemAdmin: true}
	resolver := newResolver(source)

	if err := resolver.Require(context.Background(), 1, 99, ConfigRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ordinary user missing environment error = %v", err)
	}
	if err := resolver.Require(context.Background(), 9, 99, ConfigRead); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Fatalf("system admin missing environment error = %v", err)
	}
}

func TestMemberRevocationAndRoleDowngradeTakeEffectImmediately(t *testing.T) {
	source := roleMatrixSource(t)
	resolver := newResolver(source)
	ctx := context.Background()

	if err := resolver.Require(ctx, 2, 10, ConfigWrite); err != nil {
		t.Fatal(err)
	}
	source.keys[[2]int64{2, 10}] = []string{ConfigRead}
	if err := resolver.Require(ctx, 2, 10, ConfigWrite); !errors.Is(err, ErrForbidden) {
		t.Fatalf("downgrade retained write permission: %v", err)
	}

	identity := source.identities[[2]int64{2, 10}]
	identity.EnvironmentMember = false
	source.identities[[2]int64{2, 10}] = identity
	if err := resolver.Require(ctx, 2, 10, ConfigRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked member retained read permission: %v", err)
	}
}

func TestOwnerHasAllEnvironmentPermissionsWithoutGrants(t *testing.T) {
	source := roleMatrixSource(t)
	identity := source.identities[[2]int64{1, 10}]
	identity.ProjectRole = "OWNER"
	source.identities[[2]int64{1, 10}] = identity
	source.keys[[2]int64{1, 10}] = nil
	resolver := newResolver(source)

	if err := resolver.Require(context.Background(), 1, 10, ConfigRead, ConfigWrite, SnapshotPublish, ProjectAPIKeyManage); err != nil {
		t.Fatalf("owner denied environment permission: %v", err)
	}
	if err := resolver.RequireSystem(context.Background(), 1, SystemUserManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner unexpectedly obtained system permission: %v", err)
	}
}

func newSourceFixture(t *testing.T, state *sourceFixture) *sourceFixture {
	t.Helper()
	m := NewMockSource(gomock.NewController(t))
	state.MockSource = m
	m.EXPECT().Identity(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, userID, environmentID int64) (repository.PermissionIdentity, error) {
		state.mu.Lock()
		defer state.mu.Unlock()
		identity, ok := state.identities[[2]int64{userID, environmentID}]
		if !ok {
			return repository.PermissionIdentity{}, repository.ErrNotFound
		}
		return identity, nil
	}).AnyTimes()
	m.EXPECT().SystemAdmin(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, userID int64) (bool, error) {
		state.mu.Lock()
		defer state.mu.Unlock()
		value, ok := state.admins[userID]
		if !ok {
			return false, repository.ErrNotFound
		}
		return value, nil
	}).AnyTimes()
	m.EXPECT().KeysForUserEnvironment(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, userID, environmentID int64) ([]string, error) {
		state.mu.Lock()
		value := append([]string(nil), state.keys[[2]int64{userID, environmentID}]...)
		state.mu.Unlock()
		return value, nil
	}).AnyTimes()
	return state
}
