package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/repository"
)

type projectDeletion struct {
	configs      repository.ConfigRepository
	structures   repository.StructureRepository
	enums        repository.ConfigEnumRepository
	snapshots    repository.SnapshotRepository
	environments repository.EnvironmentRepository
	grants       repository.EnvironmentPermissionRepository
	keys         repository.ProjectAPIKeyRepository
	invitations  repository.ProjectInvitationRepository
	imports      repository.ImportRecordRepository
	members      repository.ProjectMemberRepository
}

// NewProjectDeletion supplies the model repositories used by project removal.
// Parameters: repositories persist each child model in the caller transaction.
// Returns: project deletion coordination.
// Throws: none.
func NewProjectDeletion(
	configs repository.ConfigRepository,
	structures repository.StructureRepository,
	enums repository.ConfigEnumRepository,
	snapshots repository.SnapshotRepository,
	environments repository.EnvironmentRepository,
	grants repository.EnvironmentPermissionRepository,
	keys repository.ProjectAPIKeyRepository,
	invitations repository.ProjectInvitationRepository,
	imports repository.ImportRecordRepository,
	members repository.ProjectMemberRepository,
) *projectDeletion {
	return &projectDeletion{
		configs:      configs,
		structures:   structures,
		enums:        enums,
		snapshots:    snapshots,
		environments: environments,
		grants:       grants,
		keys:         keys,
		invitations:  invitations,
		imports:      imports,
		members:      members,
	}
}

// removeChildren runs in ProjectLogic's transaction after the project row has been locked.
func (d *projectDeletion) removeChildren(ctx context.Context, projectID int64) error {
	if err := d.removeConfigChildren(ctx, projectID); err != nil {
		return err
	}
	if err := d.removeEnvironmentChildren(ctx, projectID); err != nil {
		return err
	}
	return d.removeProjectRows(ctx, projectID)
}

func (d *projectDeletion) removeConfigChildren(ctx context.Context, projectID int64) error {
	configs, err := d.configs.ListForProject(ctx, projectID)
	if err != nil {
		return err
	}
	for _, config := range configs {
		if err := deleteScopedRows(ctx, "config_id", config.ID, d.structures.DeleteByField, d.enums.DeleteByField); err != nil {
			return err
		}
	}
	return nil
}

func (d *projectDeletion) removeEnvironmentChildren(ctx context.Context, projectID int64) error {
	environments, err := d.environments.ListForProject(ctx, projectID)
	if err != nil {
		return err
	}
	for _, environment := range environments {
		if err := d.removeEnvironmentRows(ctx, environment.ID); err != nil {
			return err
		}
	}
	return nil
}

func (d *projectDeletion) removeEnvironmentRows(ctx context.Context, id int64) error {
	if err := deleteScopedRows(ctx, "source_environment_id", id, d.imports.DeleteByField); err != nil {
		return err
	}
	if err := deleteScopedRows(ctx, "target_environment_id", id, d.imports.DeleteByField); err != nil {
		return err
	}
	return deleteScopedRows(ctx, "environment_id", id, d.grants.DeleteByField)
}

func (d *projectDeletion) removeProjectRows(ctx context.Context, id int64) error {
	if err := deleteScopedRows(ctx, "target_project_id", id, d.imports.DeleteByField); err != nil {
		return err
	}
	return deleteScopedRows(ctx, "project_id", id,
		d.snapshots.DeleteByField,
		d.configs.DeleteByField,
		d.keys.DeleteByField,
		d.invitations.DeleteByField,
		d.environments.DeleteByField,
		d.members.DeleteByField,
	)
}

func deleteScopedRows(ctx context.Context, field string, id int64, deletes ...func(context.Context, string, any) (int64, error)) error {
	for _, remove := range deletes {
		if _, err := remove(ctx, field, id); err != nil {
			return repository.WrapDatabaseError(err)
		}
	}
	return nil
}
