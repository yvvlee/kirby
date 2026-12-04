package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// selectSnapshot keeps selection changes inside the caller's configuration lock and transaction.
func selectSnapshot(ctx context.Context, snapshots repository.SnapshotRepository, item *model.Snapshot, actorID int64) error {
	if _, err := snapshots.ClearCurrent(ctx, item.ConfigID, item.ID, actorID); err != nil {
		return err
	}
	item.IsUsing = true
	item.UpdatedBy = actorID
	return writeModel("current snapshot", snapshots.Update, ctx, item)
}
