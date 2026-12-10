// Package permission resolves server-side, environment-scoped authorization directly from the database.
package permission

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/yvvlee/kirby/server/internal/repository"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

// Authorizer resolves and enforces environment and system permissions for admin APIs.
type Authorizer interface {
	Require(ctx context.Context, userID int64, environmentID int64, required ...string) error
	Resolve(ctx context.Context, userID, environmentID int64) ([]string, bool, error)
	RequireSystem(ctx context.Context, userID int64, required string) error
}

const (
	ProjectRead         = "project:read"
	ProjectWrite        = "project:write"
	ProjectAPIKeyRead   = "project:api_key:read"
	ProjectAPIKeyManage = "project:api_key:manage"
	ConfigRead          = "config:read"
	ConfigWrite         = "config:write"
	StructureRead       = "structure:read"
	StructureWrite      = "structure:write"
	EnumRead            = "enum:read"
	EnumWrite           = "enum:write"
	SnapshotRead        = "snapshot:read"
	SnapshotWrite       = "snapshot:write"
	SnapshotPublish     = "snapshot:publish"
	SnapshotExport      = "snapshot:export"
	SnapshotImport      = "snapshot:import"
	AssetWrite          = "asset:write"
	SystemUserManage    = "system:user:manage"
)

var (
	ErrForbidden           = errorsv1.ErrorForbidden("permission denied")
	ErrEnvironmentNotFound = errorsv1.ErrorResourceNotFound("environment not found").WithMetadata(map[string]string{
		"resource": "environment",
	})
)

type source interface {
	Identity(ctx context.Context, userID, environmentID int64) (repository.PermissionIdentity, error)
	SystemAdmin(ctx context.Context, userID int64) (bool, error)
	KeysForUserEnvironment(ctx context.Context, userID, environmentID int64) ([]string, error)
}

type repositorySource struct {
	repository.PermissionRepository
}

// Resolver evaluates admin permissions directly against authoritative database state.
type Resolver struct {
	source source
}

// NewResolver constructs Resolver backed by the permission repository.
func NewResolver(source repository.PermissionRepository) *Resolver {
	return &Resolver{
		source: repositorySource{PermissionRepository: source},
	}
}

func newResolver(source source) *Resolver {
	return &Resolver{source: source}
}

// Resolve reads current account status, project role, and environment grants from the database.
func (r *Resolver) Resolve(ctx context.Context, userID, environmentID int64) ([]string, bool, error) {
	identity, err := r.identity(ctx, userID, environmentID)
	if err != nil {
		return nil, false, err
	}
	if identity.ProjectRole == string(ProjectRoleOwner) {
		return ownerPermissionKeys(), false, nil
	}
	keys, err := r.source.KeysForUserEnvironment(ctx, userID, environmentID)
	if err != nil {
		return nil, false, err
	}
	return normalize(keys), false, nil
}

func (r *Resolver) identity(ctx context.Context, userID, environmentID int64) (repository.PermissionIdentity, error) {
	identity, err := r.source.Identity(ctx, userID, environmentID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return repository.PermissionIdentity{}, ErrForbidden
		}
		return repository.PermissionIdentity{}, err
	}
	if identity.EnvironmentID == 0 {
		if identity.SystemAdmin {
			return repository.PermissionIdentity{}, ErrEnvironmentNotFound
		}
		return repository.PermissionIdentity{}, ErrForbidden
	}
	if !identity.EnvironmentEnabled || !identity.EnvironmentMember {
		return repository.PermissionIdentity{}, ErrForbidden
	}
	if identity.EnvironmentVersion < 0 {
		return repository.PermissionIdentity{}, fmt.Errorf("invalid environment permission version")
	}
	return identity, nil
}

// Require verifies that the user holds every requested permission in the environment.
func (r *Resolver) Require(ctx context.Context, userID, environmentID int64, required ...string) error {
	keys, _, err := r.Resolve(ctx, userID, environmentID)
	if err != nil {
		return err
	}
	available := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		available[key] = struct{}{}
	}
	for _, key := range required {
		if _, ok := available[key]; !ok {
			return ErrForbidden
		}
	}
	return nil
}

// RequireSystem checks current enabled-account status for a system-only permission.
func (r *Resolver) RequireSystem(ctx context.Context, userID int64, required string) error {
	if !strings.HasPrefix(required, "system:") {
		return fmt.Errorf("system permission key required")
	}
	isSystemAdmin, err := r.source.SystemAdmin(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrForbidden
		}
		return err
	}
	if !isSystemAdmin {
		return ErrForbidden
	}
	return nil
}

func normalize(keys []string) []string {
	result := slices.Clone(keys)
	slices.Sort(result)
	return slices.Compact(result)
}

func ownerPermissionKeys() []string {
	return []string{
		AssetWrite, ConfigRead, ConfigWrite, EnumRead, EnumWrite,
		ProjectAPIKeyManage, ProjectAPIKeyRead, ProjectRead, ProjectWrite,
		SnapshotExport, SnapshotImport, SnapshotPublish, SnapshotRead, SnapshotWrite,
		StructureRead, StructureWrite,
	}
}

// KeysForUserEnvironment expands stored environment permission points into concrete permission keys.
func (s repositorySource) KeysForUserEnvironment(ctx context.Context, userID, environmentID int64) ([]string, error) {
	points, err := s.PointsForUserEnvironment(ctx, userID, environmentID)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, point := range points {
		keys = append(keys, permissionKeysForPoint(point)...)
	}
	return keys, nil
}

func permissionKeysForPoint(point string) []string {
	switch EnvironmentPermission(point) {
	case EnvironmentPermissionRead:
		return []string{ProjectRead, ProjectAPIKeyRead, ConfigRead, StructureRead, EnumRead, SnapshotRead, SnapshotExport}
	case EnvironmentPermissionWrite:
		return []string{ProjectWrite, ConfigWrite, StructureWrite, EnumWrite, SnapshotWrite, SnapshotImport, AssetWrite}
	case EnvironmentPermissionPublish:
		return []string{SnapshotPublish}
	case EnvironmentPermissionAPIKeyManage:
		return []string{ProjectAPIKeyRead, ProjectAPIKeyManage}
	default:
		return nil
	}
}
