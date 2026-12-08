package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/repository"
)

// removeChildren runs in ProjectLogic's transaction after the project row has been lockel.
func (l *ProjectLogic) removeChildren(ctx context.Context, projectID int64) error {
	if err := l.removeConfigChildren(ctx, projectID); err != nil {
		return err
	}
	if err := l.removeEnvironmentChildren(ctx, projectID); err != nil {
		return err
	}
	return l.removeProjectRows(ctx, projectID)
}

func (l *ProjectLogic) removeConfigChildren(ctx context.Context, projectID int64) error {
	configs, err := l.configs.ListForProject(ctx, projectID)
	if err != nil {
		return err
	}
	for _, config := range configs {
		if err := deleteScopedRows(ctx, "config_id", config.ID, l.structures.DeleteByField, l.enums.DeleteByField); err != nil {
			return err
		}
	}
	return nil
}

func (l *ProjectLogic) removeEnvironmentChildren(ctx context.Context, projectID int64) error {
	environments, err := l.environments.ListForProject(ctx, projectID)
	if err != nil {
		return err
	}
	for _, environment := range environments {
		if err := l.removeEnvironmentRows(ctx, environment.ID); err != nil {
			return err
		}
	}
	return nil
}

func (l *ProjectLogic) removeEnvironmentRows(ctx context.Context, id int64) error {
	if err := deleteScopedRows(ctx, "source_environment_id", id, l.imports.DeleteByField); err != nil {
		return err
	}
	if err := deleteScopedRows(ctx, "target_environment_id", id, l.imports.DeleteByField); err != nil {
		return err
	}
	return deleteScopedRows(ctx, "environment_id", id, l.grants.DeleteByField)
}

func (l *ProjectLogic) removeProjectRows(ctx context.Context, id int64) error {
	if err := deleteScopedRows(ctx, "target_project_id", id, l.imports.DeleteByField); err != nil {
		return err
	}
	return deleteScopedRows(ctx, "project_id", id,
		l.snapshots.DeleteByField,
		l.configs.DeleteByField,
		l.keys.DeleteByField,
		l.invitations.DeleteByField,
		l.environments.DeleteByField,
		l.members.DeleteByField,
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
