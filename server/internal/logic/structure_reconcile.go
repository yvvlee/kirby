package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// reconcileStructures replaces children by key while retaining IDs and audit history.
// The caller holds the config lock and owns the transaction.
func reconcileStructures(ctx context.Context, repo repository.StructureRepository, scope replacementScope, items []*model.Structure) error {
	existing, err := repo.ListForConfig(ctx, scope.environmentID, scope.configID)
	if err != nil {
		return err
	}
	byKey := make(map[string]*model.Structure, len(existing))
	for index := range existing {
		current := &existing[index]
		byKey[current.Key] = current
	}
	for _, item := range items {
		if err := saveStructureReplacement(ctx, repo, byKey[item.Key], item, scope); err != nil {
			return err
		}
		delete(byKey, item.Key)
	}
	// Keep database lock/write ordering deterministic.
	for _, current := range existing {
		if _, obsolete := byKey[current.Key]; !obsolete {
			continue
		}
		if err := deleteModel("structure", repo.Delete, ctx, current.ID); err != nil {
			return err
		}
	}
	return nil
}

func saveStructureReplacement(ctx context.Context, repo repository.StructureRepository, current, item *model.Structure, scope replacementScope) error {
	item.ConfigID = scope.configID
	item.UpdatedBy = scope.actorID
	if current == nil {
		item.Meta = model.Meta{
			CreatedBy: scope.actorID,
			UpdatedBy: scope.actorID,
		}
		return writeModel("structure", repo.Insert, ctx, item)
	}
	current.Name = item.Name
	current.Description = item.Description
	current.FieldsJSON = item.FieldsJSON
	current.UpdatedBy = scope.actorID
	if err := writeModel("structure", repo.Update, ctx, current); err != nil {
		return err
	}
	*item = *current
	return nil
}
