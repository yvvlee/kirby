package permission

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
	"go.uber.org/mock/gomock"
)

type blockingContentCacheFixture struct {
	*mock_infra.MockCache
	Store   infra.Cache
	mu      sync.Mutex
	started chan struct{}
	release chan struct{}
}

type faultCacheFixture struct {
	*mock_infra.MockCache
	Store       infra.Cache
	getErr      error
	setErr      error
	deleteErr   error
	getCalls    int
	setCalls    int
	deleteCalls int
}

type sourceFixture struct {
	*MockSource
	mu          sync.Mutex
	identities  map[[2]int64]repository.PermissionIdentity
	keys        map[[2]int64][]string
	admins      map[int64]bool
	permissions []repositoryPermission
	keyStarted  chan struct{}
	keyRelease  chan struct{}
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
		permissions: []repositoryPermission{
			{ProjectRead},
			{SnapshotPublish},
			{SystemUserManage},
		},
	})
}

func TestBuiltinRolePermissionMatrix(t *testing.T) {
	resolver := newResolver(roleMatrixSource(t), cachetest.New(t))
	tests := []struct {
		name    string
		userID  int64
		allowed []string
		denied  string
	}{
		{name: "viewer", userID: 1, allowed: []string{ProjectRead, SnapshotExport}, denied: ConfigWrite},
		{name: "editor", userID: 2, allowed: []string{ConfigWrite, SnapshotImport}, denied: SnapshotPublish},
		{name: "publisher", userID: 3, allowed: []string{SnapshotPublish, ConfigWrite}, denied: ProjectAPIKeyManage},
		{name: "admin", userID: 4, allowed: []string{ProjectAPIKeyManage}, denied: SystemUserManage},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := resolver.Require(context.Background(), test.userID, 10, test.allowed...); err != nil {
				t.Fatalf("allowed permissions rejected: %v", err)
			}
			if err := resolver.Require(context.Background(), test.userID, 10, test.denied); !errors.Is(err, ErrForbidden) {
				t.Fatalf("denied permission error = %v", err)
			}
		})
	}
}

func TestSystemAdminDoesNotBypassProjectMembership(t *testing.T) {
	resolver := newResolver(roleMatrixSource(t), cachetest.New(t))
	if err := resolver.Require(context.Background(), 9, 10, SnapshotPublish); !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	source := roleMatrixSource(t)
	source.identities[[2]int64{9, 11}] = repository.PermissionIdentity{SystemAdmin: true}
	resolver = newResolver(source, cachetest.New(t))
	if err := resolver.Require(context.Background(), 9, 11, ProjectRead); !errors.Is(err, ErrEnvironmentNotFound) {
		t.Fatalf("missing environment error = %v", err)
	}
}

func TestCrossEnvironmentAccessDoesNotReusePermissionCache(t *testing.T) {
	source := roleMatrixSource(t)
	source.identities[[2]int64{1, 20}] = repository.PermissionIdentity{
		EnvironmentID:      20,
		EnvironmentVersion: 1,
		EnvironmentEnabled: true,
		EnvironmentMember:  true,
	}
	source.keys[[2]int64{1, 20}] = []string{}
	resolver := newResolver(source, cachetest.New(t))
	if err := resolver.Require(context.Background(), 1, 10, ProjectRead); err != nil {
		t.Fatal(err)
	}
	if err := resolver.Require(context.Background(), 1, 20, ProjectRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-environment permission leaked: %v", err)
	}
	if permissionContentKey(1, 10, 1) == permissionContentKey(1, 20, 1) {
		t.Fatal("permission cache key omits environment")
	}
	if permissionContentKey(1, 10, 1) == permissionContentKey(1, 10, 2) {
		t.Fatal("permission cache key omits database generation")
	}
}

func TestForeignAndMissingEnvironmentAreIndistinguishableToOrdinaryUser(t *testing.T) {
	source := roleMatrixSource(t)
	source.identities[[2]int64{1, 20}] = repository.PermissionIdentity{
		EnvironmentID:      20,
		EnvironmentVersion: 1,
		EnvironmentEnabled: true,
	}
	source.identities[[2]int64{1, 30}] = repository.PermissionIdentity{}
	resolver := newResolver(source, cachetest.New(t))
	for _, environmentID := range []int64{20, 30} {
		_, _, err := resolver.Resolve(context.Background(), 1, environmentID)
		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("environment %d disclosed existence: %v", environmentID, err)
		}
	}
}

func TestDatabaseGenerationPreventsConcurrentStaleWriter(t *testing.T) {
	source := roleMatrixSource(t)
	source.keyStarted = make(chan struct{}, 1)
	source.keyRelease = make(chan struct{})
	resolver := newResolver(source, cachetest.New(t))

	result := make(chan []string, 1)
	errorsChannel := make(chan error, 1)
	go func() {
		keys, _, err := resolver.Resolve(context.Background(), 1, 10)
		result <- keys
		errorsChannel <- err
	}()
	<-source.keyStarted
	release := source.keyRelease
	source.mu.Lock()
	source.keys[[2]int64{1, 10}] = []string{ConfigWrite}
	identity := source.identities[[2]int64{1, 10}]
	identity.EnvironmentVersion++
	source.identities[[2]int64{1, 10}] = identity
	source.keyStarted = nil
	source.keyRelease = nil
	source.mu.Unlock()
	close(release)
	if err := <-errorsChannel; err != nil {
		t.Fatal(err)
	}
	keys := <-result
	if len(keys) != 1 || keys[0] != ConfigWrite {
		t.Fatalf("stale permissions survived database generation change: %v", keys)
	}

	cached, _, err := resolver.Resolve(context.Background(), 1, 10)
	if err != nil || len(cached) != 1 || cached[0] != ConfigWrite {
		t.Fatalf("subsequent permissions = %v, err=%v", cached, err)
	}
}

func TestDatabaseGenerationPreventsConcurrentCachedStaleReader(t *testing.T) {
	source := roleMatrixSource(t)
	store := newBlockingContentCacheFixture(t, &blockingContentCacheFixture{Store: cachetest.New(t)})
	resolver := newResolver(source, store)
	if _, _, err := resolver.Resolve(context.Background(), 1, 10); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.started = make(chan struct{}, 1)
	store.release = make(chan struct{})
	started, release := store.started, store.release
	store.mu.Unlock()

	result := make(chan []string, 1)
	errorsChannel := make(chan error, 1)
	go func() {
		keys, _, err := resolver.Resolve(context.Background(), 1, 10)
		result <- keys
		errorsChannel <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("cached permission read did not start")
	}
	source.mu.Lock()
	source.keys[[2]int64{1, 10}] = []string{ConfigWrite}
	identity := source.identities[[2]int64{1, 10}]
	identity.EnvironmentVersion++
	source.identities[[2]int64{1, 10}] = identity
	source.mu.Unlock()
	close(release)
	if err := <-errorsChannel; err != nil {
		t.Fatal(err)
	}
	keys := <-result
	if len(keys) != 1 || keys[0] != ConfigWrite {
		t.Fatalf("stale cached permissions survived database generation change: %v", keys)
	}
}

func TestMemberRevocationRejectsCachedPermissions(t *testing.T) {
	source := roleMatrixSource(t)
	resolver := newResolver(source, cachetest.New(t))
	if err := resolver.Require(context.Background(), 1, 10, ProjectRead); err != nil {
		t.Fatal(err)
	}

	source.mu.Lock()
	identity := source.identities[[2]int64{1, 10}]
	identity.EnvironmentVersion++
	identity.EnvironmentMember = false
	source.identities[[2]int64{1, 10}] = identity
	source.mu.Unlock()

	if err := resolver.Require(context.Background(), 1, 10, ProjectRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("revoked member retained cached permission: %v", err)
	}
}

func TestRolePermissionShrinkRejectsCachedPermission(t *testing.T) {
	source := roleMatrixSource(t)
	source.keys[[2]int64{1, 10}] = []string{ProjectRead, ConfigWrite}
	resolver := newResolver(source, cachetest.New(t))
	if err := resolver.Require(context.Background(), 1, 10, ConfigWrite); err != nil {
		t.Fatal(err)
	}

	source.mu.Lock()
	source.keys[[2]int64{1, 10}] = []string{ProjectRead}
	identity := source.identities[[2]int64{1, 10}]
	identity.EnvironmentVersion++
	source.identities[[2]int64{1, 10}] = identity
	source.mu.Unlock()

	if err := resolver.Require(context.Background(), 1, 10, ConfigWrite); !errors.Is(err, ErrForbidden) {
		t.Fatalf("removed role permission remained authorized: %v", err)
	}
	if err := resolver.Require(context.Background(), 1, 10, ProjectRead); err != nil {
		t.Fatalf("retained role permission was rejected: %v", err)
	}
}

func TestRedisFailuresCannotPreserveStaleAuthorization(t *testing.T) {
	source := roleMatrixSource(t)
	source.keys[[2]int64{1, 10}] = []string{ProjectRead, ConfigWrite}
	redisErr := errors.New("Redis unavailable")
	store := newFaultCacheFixture(t, &faultCacheFixture{Store: cachetest.New(t)})
	resolver := newResolver(source, store)
	if err := resolver.Require(context.Background(), 1, 10, ConfigWrite); err != nil {
		t.Fatal(err)
	}

	source.mu.Lock()
	source.keys[[2]int64{1, 10}] = []string{ProjectRead}
	identity := source.identities[[2]int64{1, 10}]
	identity.EnvironmentVersion++
	source.identities[[2]int64{1, 10}] = identity
	source.mu.Unlock()
	store.deleteErr = redisErr
	if err := resolver.Invalidate(context.Background(), 1, 10); !errors.Is(err, redisErr) {
		t.Fatalf("cleanup error = %v", err)
	}
	store.getErr = redisErr
	store.setErr = redisErr

	if err := resolver.Require(context.Background(), 1, 10, ConfigWrite); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Redis outage preserved removed permission: %v", err)
	}
	if err := resolver.Require(context.Background(), 1, 10, ProjectRead); err != nil {
		t.Fatalf("Redis outage rejected current database permission: %v", err)
	}
	if store.getCalls == 0 || store.setCalls == 0 || store.deleteCalls == 0 {
		t.Fatalf("Redis fault paths were not exercised: get=%d set=%d delete=%d", store.getCalls, store.setCalls, store.deleteCalls)
	}
}

func TestOwnerHasAllEnvironmentPermissionsWithoutGrants(t *testing.T) {
	source := roleMatrixSource(t)
	identity := source.identities[[2]int64{1, 10}]
	identity.ProjectRole = "OWNER"
	source.identities[[2]int64{1, 10}] = identity
	source.keys[[2]int64{1, 10}] = nil
	resolver := newResolver(source, cachetest.New(t))
	if err := resolver.Require(context.Background(), 1, 10, ConfigWrite, SnapshotPublish, ProjectAPIKeyManage); err != nil {
		t.Fatal(err)
	}
	if err := resolver.Require(context.Background(), 1, 10, SystemUserManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("owner unexpectedly obtained system permission: %v", err)
	}
}

func TestRoleDowngradeDoesNotReuseCachedPermissions(t *testing.T) {
	source := roleMatrixSource(t)
	identity := source.identities[[2]int64{1, 10}]
	identity.ProjectRole = "MAINTAINER"
	source.identities[[2]int64{1, 10}] = identity
	source.keys[[2]int64{1, 10}] = []string{ConfigWrite}
	resolver := newResolver(source, cachetest.New(t))
	if err := resolver.Require(context.Background(), 1, 10, ConfigWrite); err != nil {
		t.Fatal(err)
	}
	identity.ProjectRole = "GUEST"
	source.identities[[2]int64{1, 10}] = identity
	source.keys[[2]int64{1, 10}] = []string{ConfigRead}
	if err := resolver.Require(context.Background(), 1, 10, ConfigWrite); !errors.Is(err, ErrForbidden) {
		t.Fatalf("downgrade retained write permission: %v", err)
	}
}
func newBlockingContentCacheFixture(t *testing.T, state *blockingContentCacheFixture) *blockingContentCacheFixture {
	t.Helper()
	m := mock_infra.NewMockCache(gomock.NewController(t))
	state.MockCache = m
	m.EXPECT().Set(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(state.Store.Set).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(state.Store.Delete).AnyTimes()
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, key string) ([]byte, error) {
		value, err := state.Store.Get(ctx, key)
		state.mu.Lock()
		started, release := state.started, state.release
		if started != nil && strings.Contains(key, ":version:") {
			state.started = nil
			state.release = nil
		}
		state.mu.Unlock()
		if started != nil && strings.Contains(key, ":version:") {
			started <- struct{}{}
			<-release
		}
		return value, err
	}).AnyTimes()
	return state
}
func newFaultCacheFixture(t *testing.T, state *faultCacheFixture) *faultCacheFixture {
	t.Helper()
	m := mock_infra.NewMockCache(gomock.NewController(t))
	state.MockCache = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, key string) ([]byte, error) {
		state.getCalls++
		if state.getErr != nil {
			return nil, state.getErr
		}
		return state.Store.Get(ctx, key)
	}).AnyTimes()
	m.EXPECT().Set(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, key string, value []byte, ttl time.Duration) error {
		state.setCalls++
		if state.setErr != nil {
			return state.setErr
		}
		return state.Store.Set(ctx, key, value, ttl)
	}).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, key string) error {
		state.deleteCalls++
		if state.deleteErr != nil {
			return state.deleteErr
		}
		return state.Store.Delete(ctx, key)
	}).AnyTimes()
	return state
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
		started, release := state.keyStarted, state.keyRelease
		state.mu.Unlock()
		if started != nil {
			select {
			case started <- struct{}{}:
			default:
			}
		}
		if release != nil {
			<-release
		}
		return value, nil
	}).AnyTimes()
	return state
}
