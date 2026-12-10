package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// removeChildren runs in ProjectLogic's transaction after the project row has been locked.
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
		if err := deleteScopedRows(ctx, model.Structure_Cols().ConfigID(), config.ID, l.structures.DeleteByField); err != nil {
			return err
		}
		if err := deleteScopedRows(ctx, model.ConfigEnum_Cols().ConfigID(), config.ID, l.enums.DeleteByField); err != nil {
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
	if err := deleteScopedRows(ctx, model.ImportRecord_Cols().SourceEnvironmentID(), id, l.imports.DeleteByField); err != nil {
		return err
	}
	if err := deleteScopedRows(ctx, model.ImportRecord_Cols().TargetEnvironmentID(), id, l.imports.DeleteByField); err != nil {
		return err
	}
	return deleteScopedRows(ctx, model.EnvironmentPermissionGrant_Cols().EnvironmentID(), id, l.grants.DeleteByField)
}

func (l *ProjectLogic) removeProjectRows(ctx context.Context, id int64) error {
	if err := deleteScopedRows(ctx, model.ImportRecord_Cols().TargetProjectID(), id, l.imports.DeleteByField); err != nil {
		return err
	}
	return deleteScopedRows(ctx, model.Config_Cols().ProjectID(), id,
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
