package logic

import (
	"context"
	"fmt"
	"time"

	commonv1 "github.com/yvvlee/kirby/server/api/common"
	"github.com/yvvlee/kirby/server/internal/converter"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type SnapshotLogic struct {
	configs      repository.ConfigRepository
	structures   repository.StructureRepository
	enums        repository.ConfigEnumRepository
	snapshots    repository.SnapshotRepository
	permissions  permission.Authorizer
	audits       repository.AuditLogRepository
	transactions infra.Transactor
}

// NewSnapshotLogic creates SnapshotLogic with its configuration dependencies.
//
// Parameters: configs reads and writes configuration rows; structures locks and reconciles structure definitions; enums locks and reconciles enum definitions; snapshots reads and writes snapshot rows; permissions checks the caller permissions; audits records successful changes in the transaction; transactions commits state changes and audit events together.
// Returns: *SnapshotLogic.
// Throws: none.
//
//revive:disable-next-line:argument-limit Wire constructors list their injected dependencies explicitly.
func NewSnapshotLogic(
	configs repository.ConfigRepository,
	structures repository.StructureRepository,
	enums repository.ConfigEnumRepository,
	snapshots repository.SnapshotRepository,
	permissions permission.Authorizer,
	audits repository.AuditLogRepository,
	transactions infra.Transactor,
) *SnapshotLogic {
	return &SnapshotLogic{
		configs:      configs,
		structures:   structures,
		enums:        enums,
		snapshots:    snapshots,
		permissions:  permissions,
		audits:       audits,
		transactions: transactions,
	}
}

// Create creates the resource within the authorized scope.
//
// Parameters: ctx carries cancellation and transaction state; param carries the caller identity, scope, and the source project and configuration plus snapshot description and tags.
// Returns: the created resource; returns permission, schema-validation, or transactional write failures.
// Throws: none.
func (l *SnapshotLogic) Create(ctx context.Context, param *entity.CreateSnapshotParam) (*commonv1.Snapshot, error) {
	actor, environmentID := param.Actor, param.EnvironmentID
	if err := l.permissions.Require(ctx, actor.UserID, environmentID, permission.SnapshotWrite, permission.ConfigRead, permission.StructureRead, permission.EnumRead); err != nil {
		return nil, err
	}
	if err := validateTags(param.Tags); err != nil {
		return nil, err
	}
	tagsJSON, err := converter.EncodeTags(param.Tags)
	if err != nil {
		return nil, entity.Invalid("invalid snapshot tags")
	}
	item := &model.Snapshot{
		Status:      model.SnapshotStatusUnreleased,
		IsUsing:     false,
		ProjectID:   param.ProjectID,
		ConfigID:    param.ConfigID,
		Description: param.Description,
		TagsJSON:    tagsJSON,
		Meta: model.Meta{
			CreatedBy: actor.UserID,
			UpdatedBy: actor.UserID,
		},
	}
	err = l.transactions.TX(ctx, func(txctx context.Context) error {
		preview, err := l.lockedPreview(txctx, environmentID, param.ConfigID)
		if err != nil {
			return err
		}
		if preview.Config.ProjectID != param.ProjectID {
			return repository.Missing("config")
		}
		content, err := entity.EncodeConfigSnapshot(preview)
		if err != nil {
			return err
		}
		item.ConfigKey = preview.Config.Key
		item.Content = content
		if err := writeModel("snapshot", l.snapshots.Insert, txctx, item); err != nil {
			return err
		}
		if err := selectSnapshot(txctx, l.snapshots, item, actor.UserID); err != nil {
			return err
		}
		_, err = l.audits.Insert(txctx, snapshotAudit(actor, environmentID, "snapshot.create", item.ID))
		return err
	})
	if err != nil {
		return nil, err
	}
	created, err := l.snapshots.FindByID(ctx, environmentID, item.ID)
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, repository.Missing("snapshot")
	}
	return converter.SnapshotToProto(created)
}

// Preview builds snapshot content from locked configuration resources.
//
// Parameters: ctx carries cancellation and transaction state; actor identifies the authenticated caller; environmentID selects the authorized environment; configID selects the configuration.
// Returns: encoded content from the locked configuration schema and value, or a validation or repository error.
// Throws: none.
func (l *SnapshotLogic) Preview(ctx context.Context, actor permission.Actor, environmentID, configID int64) (string, error) {
	if err := l.permissions.Require(ctx, actor.UserID, environmentID, permission.SnapshotRead, permission.ConfigRead, permission.StructureRead, permission.EnumRead); err != nil {
		return "", err
	}
	var content string
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		preview, err := l.lockedPreview(txctx, environmentID, configID)
		if err != nil {
			return err
		}
		content, err = entity.EncodeConfigSnapshot(preview)
		return err
	})
	return content, err
}

// Delete removes the resource after checking ownership and dependent state.
//
// Parameters: ctx carries cancellation and transaction state; actor identifies the authenticated caller; environmentID selects the authorized environment; snapshotID selects the snapshot.
// Returns: nil after committing the deletion and audit event; dependency conflicts and permission or write failures are returned.
// Throws: none.
func (l *SnapshotLogic) Delete(ctx context.Context, actor permission.Actor, environmentID, snapshotID int64) error {
	if err := l.permissions.Require(ctx, actor.UserID, environmentID, permission.SnapshotWrite); err != nil {
		return err
	}
	found, err := l.snapshots.FindByID(ctx, environmentID, snapshotID)
	if err != nil {
		return err
	}
	if found == nil {
		return repository.Missing("snapshot")
	}
	return l.transactions.TX(ctx, func(txctx context.Context) error {
		scope, err := l.configs.LockByID(txctx, environmentID, found.ConfigID)
		if err != nil {
			return err
		}
		if scope == nil {
			return repository.Missing("config")
		}
		locked, err := l.snapshots.LockByID(txctx, environmentID, snapshotID)
		if err != nil {
			return err
		}
		if locked == nil {
			return repository.Missing("snapshot")
		}
		if locked.ConfigID != found.ConfigID {
			return repository.Missing("snapshot")
		}
		if locked.IsUsing {
			return entity.Conflict("current snapshot cannot be deleted")
		}
		if locked.Status == model.SnapshotStatusReleased {
			return entity.Conflict("released snapshot cannot be deleted")
		}
		if err := deleteModel("snapshot", l.snapshots.Delete, txctx, snapshotID); err != nil {
			return err
		}
		_, err = l.audits.Insert(txctx, snapshotAudit(actor, environmentID, "snapshot.delete", snapshotID))
		return err
	})
}

// Get returns an authorized snapshot.
//
// Parameters: ctx carries cancellation and transaction state; actor identifies the authenticated caller; environmentID selects the authorized environment; snapshotID selects the snapshot.
// Returns: the authorized snapshot, or a permission, missing-resource, or conversion error.
// Throws: none.
func (l *SnapshotLogic) Get(ctx context.Context, actor permission.Actor, environmentID, snapshotID int64) (*commonv1.Snapshot, error) {
	if err := l.permissions.Require(ctx, actor.UserID, environmentID, permission.SnapshotRead); err != nil {
		return nil, err
	}
	found, err := l.snapshots.FindByID(ctx, environmentID, snapshotID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, repository.Missing("snapshot")
	}
	return converter.SnapshotToProto(found)
}

// Load preserves the draft before replacing it with the selected snapshot.
//
// Parameters: ctx carries cancellation and transaction state; param selects the authorized environment, configuration, and snapshot.
// Returns: the selected snapshot after saving the draft and restoring its configuration; all writes roll back together on failure.
// Throws: none.
func (l *SnapshotLogic) Load(ctx context.Context, param *entity.LoadSnapshotParam) (*commonv1.Snapshot, error) {
	actor, environmentID, configID, snapshotID := param.Actor, param.EnvironmentID, param.ConfigID, param.SnapshotID
	if err := l.permissions.Require(ctx, actor.UserID, environmentID,
		permission.SnapshotWrite, permission.ConfigWrite, permission.StructureWrite, permission.EnumWrite,
		permission.SnapshotRead, permission.ConfigRead, permission.StructureRead, permission.EnumRead,
	); err != nil {
		return nil, err
	}
	found, err := l.snapshots.FindByID(ctx, environmentID, snapshotID)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, repository.Missing("snapshot")
	}
	if found.ConfigID != configID {
		return nil, repository.Missing("snapshot")
	}
	err = l.transactions.TX(ctx, func(txctx context.Context) error {
		return l.loadSnapshot(txctx, actor, environmentID, configID, snapshotID)
	})
	if err != nil {
		return nil, err
	}
	loaded, err := l.snapshots.FindByID(ctx, environmentID, snapshotID)
	if err != nil {
		return nil, err
	}
	if loaded == nil {
		return nil, repository.Missing("snapshot")
	}
	return converter.SnapshotToProto(loaded)
}

func (l *SnapshotLogic) loadSnapshot(ctx context.Context, actor permission.Actor, environmentID, configID, snapshotID int64) error {
	current, structures, enums, err := l.lockedResources(ctx, environmentID, configID)
	if err != nil {
		return err
	}
	preview, err := buildPreview(current, structures, enums)
	if err != nil {
		return err
	}
	if err := l.autoSave(ctx, actor, environmentID, current, preview); err != nil {
		return err
	}
	target, err := l.snapshots.LockByID(ctx, environmentID, snapshotID)
	if err != nil {
		return err
	}
	if target == nil {
		return repository.Missing("snapshot")
	}
	if target.ConfigID != configID || target.ProjectID != current.ProjectID {
		return repository.Missing("snapshot")
	}
	content, err := entity.DecodeConfigSnapshot(target.Content)
	if err != nil {
		return err
	}
	if err := validateSnapshotContent(content, current); err != nil {
		return err
	}
	if err := l.restoreConfig(ctx, actor, environmentID, current, content); err != nil {
		return err
	}
	if err := selectSnapshot(ctx, l.snapshots, target, actor.UserID); err != nil {
		return err
	}
	_, err = l.audits.Insert(ctx, snapshotAudit(actor, environmentID, "snapshot.load", snapshotID))
	return err
}

func (l *SnapshotLogic) autoSave(
	ctx context.Context,
	actor permission.Actor,
	environmentID int64,
	current *model.Config,
	preview *entity.ConfigSnapshot,
) error {
	content, err := entity.EncodeConfigSnapshot(preview)
	if err != nil {
		return err
	}
	using, err := l.snapshots.FindCurrentForConfig(ctx, environmentID, current.ID)
	if err != nil {
		return err
	}
	if using != nil && using.Content == content {
		return nil
	}
	saved := &model.Snapshot{
		Status:      model.SnapshotStatusUnreleased,
		IsUsing:     false,
		ProjectID:   current.ProjectID,
		ConfigID:    current.ID,
		ConfigKey:   current.Key,
		Description: "AutoSave-" + time.Now().UTC().Format("20060102T150405.000000000Z"),
		Content:     content,
		TagsJSON:    "[]",
		Meta: model.Meta{
			CreatedBy: actor.UserID,
			UpdatedBy: actor.UserID,
		},
	}
	if err := writeModel("snapshot", l.snapshots.Insert, ctx, saved); err != nil {
		return err
	}
	_, err = l.audits.Insert(ctx, snapshotAudit(actor, environmentID, "snapshot.autosave", saved.ID))
	return err
}

func (l *SnapshotLogic) restoreConfig(
	ctx context.Context,
	actor permission.Actor,
	environmentID int64,
	current *model.Config,
	content *entity.ConfigSnapshot,
) error {
	typeJSON, err := converter.EncodeFieldType(content.Config.Type)
	if err != nil {
		return err
	}
	structures, err := snapshotStructures(content.Structures, current.ID, actor.UserID)
	if err != nil {
		return err
	}
	enums, err := snapshotEnums(content.Enums, current.ID, actor.UserID)
	if err != nil {
		return err
	}
	current.Description = content.Config.Description
	current.IsArray = content.Config.IsArray
	current.TypeJSON = typeJSON
	current.Value = content.Config.Value
	current.UpdatedBy = actor.UserID
	if err := writeModel("config", l.configs.Update, ctx, current); err != nil {
		return err
	}
	if err := reconcileStructures(ctx, l.structures, replacementScope{
		environmentID: environmentID,
		configID:      current.ID,
		actorID:       actor.UserID,
	}, structures); err != nil {
		return err
	}
	err = reconcileConfigEnums(ctx, l.enums, replacementScope{
		environmentID: environmentID,
		configID:      current.ID,
		actorID:       actor.UserID,
	}, enums)
	return err
}

// Current returns the snapshot currently selected for the configuration.
//
// Parameters: ctx carries cancellation and transaction state; actor identifies the authenticated caller; environmentID selects the authorized environment; configID selects the configuration.
// Returns: the current authorized snapshot, or a permission, missing-resource, or conversion error.
// Throws: none.
func (l *SnapshotLogic) Current(ctx context.Context, actor permission.Actor, environmentID, configID int64) (*commonv1.Snapshot, error) {
	if err := l.permissions.Require(ctx, actor.UserID, environmentID, permission.SnapshotRead); err != nil {
		return nil, err
	}
	current, err := l.snapshots.FindCurrentForConfig(ctx, environmentID, configID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, repository.Missing("snapshot")
	}
	return converter.SnapshotToProto(current)
}

// Released returns the published snapshot for the configuration.
//
// Parameters: ctx carries cancellation and transaction state; actor identifies the authenticated caller; environmentID selects the authorized environment; configID selects the configuration.
// Returns: the published authorized snapshot, or a permission, missing-resource, or conversion error.
// Throws: none.
func (l *SnapshotLogic) Released(ctx context.Context, actor permission.Actor, environmentID, configID int64) (*commonv1.Snapshot, error) {
	if err := l.permissions.Require(ctx, actor.UserID, environmentID, permission.SnapshotRead); err != nil {
		return nil, err
	}
	released, err := l.snapshots.FindReleasedForConfig(ctx, environmentID, configID)
	if err != nil {
		return nil, err
	}
	if released == nil {
		return nil, repository.Missing("snapshot")
	}
	return converter.SnapshotToProto(released)
}

// List returns the resources visible in the selected scope.
//
// Parameters: ctx carries cancellation and transaction state; param carries the caller identity, scope, and the project, configuration, and requested page.
// Returns: the authorized records, or a permission, repository, or conversion error.
// Throws: none.
func (l *SnapshotLogic) List(ctx context.Context, param *entity.ListSnapshotParam) (repository.PageResult[*commonv1.SimpleSnapshot], error) {
	environmentID := param.EnvironmentID
	if err := l.permissions.Require(ctx, param.Actor.UserID, environmentID, permission.SnapshotRead); err != nil {
		return repository.PageResult[*commonv1.SimpleSnapshot]{}, err
	}
	config, err := l.configs.FindByID(ctx, environmentID, param.ConfigID)
	if err != nil {
		return repository.PageResult[*commonv1.SimpleSnapshot]{}, err
	}
	if config == nil {
		return repository.PageResult[*commonv1.SimpleSnapshot]{}, repository.Missing("config")
	}
	if config.ProjectID != param.ProjectID {
		return repository.PageResult[*commonv1.SimpleSnapshot]{}, repository.Missing("config")
	}
	page, err := l.snapshots.List(ctx, environmentID, repository.SnapshotFilter{
		ProjectID: param.ProjectID,
		ConfigID:  param.ConfigID,
	}, param.Page)
	if err != nil {
		return repository.PageResult[*commonv1.SimpleSnapshot]{}, err
	}
	items := make([]*commonv1.SimpleSnapshot, 0, len(page.Items))
	for index := range page.Items {
		converted, err := converter.SimpleSnapshotToProto(&page.Items[index])
		if err != nil {
			return repository.PageResult[*commonv1.SimpleSnapshot]{}, err
		}
		items = append(items, converted)
	}
	return repository.PageResult[*commonv1.SimpleSnapshot]{
		Items: items,
		Total: page.Total,
		Page:  page.Page,
		Limit: page.Limit,
	}, nil
}

func (l *SnapshotLogic) lockedPreview(ctx context.Context, environmentID, configID int64) (*entity.ConfigSnapshot, error) {
	config, structures, enums, err := l.lockedResources(ctx, environmentID, configID)
	if err != nil {
		return nil, err
	}
	return buildPreview(config, structures, enums)
}

func buildPreview(config *model.Config, structures []*commonv1.Structure, enums []*commonv1.ConfigEnum) (*entity.ConfigSnapshot, error) {
	schema, err := entity.NewSchema(structures, enums)
	if err != nil {
		return nil, err
	}
	converted, err := converter.ConfigToProto(config)
	if err != nil {
		return nil, err
	}
	if err := schema.ValidateConfig(converted); err != nil {
		return nil, err
	}
	tree, err := schema.BuildTree(converted)
	if err != nil {
		return nil, err
	}
	return &entity.ConfigSnapshot{
		Config:     converted,
		Structures: structures,
		Enums:      enums,
		Tree:       tree,
	}, nil
}

func (l *SnapshotLogic) lockedResources(
	ctx context.Context,
	environmentID, configID int64,
) (*model.Config, []*commonv1.Structure, []*commonv1.ConfigEnum, error) {
	resources := configResources{
		configs:    l.configs,
		structures: l.structures,
		enums:      l.enums,
	}
	return resources.lock(ctx, environmentID, configID)
}

func validateSnapshotContent(content *entity.ConfigSnapshot, current *model.Config) error {
	if content == nil || content.Config == nil || content.Config.Type == nil || current == nil {
		return entity.Invalid("snapshot content is incomplete")
	}
	if content.Config.Id != current.ID || content.Config.ProjectID != current.ProjectID || content.Config.Key != current.Key {
		return entity.Conflict("snapshot does not belong to config")
	}
	for _, item := range content.Structures {
		if item == nil || item.ConfigID != current.ID {
			return entity.Invalid("snapshot structure belongs to another config")
		}
	}
	for _, item := range content.Enums {
		if item == nil || item.ConfigID != current.ID {
			return entity.Invalid("snapshot enum belongs to another config")
		}
	}
	schema, err := entity.NewSchema(content.Structures, content.Enums)
	if err != nil {
		return err
	}
	return schema.ValidateConfig(content.Config)
}

func snapshotStructures(items []*commonv1.Structure, configID, actorID int64) ([]*model.Structure, error) {
	result := make([]*model.Structure, 0, len(items))
	for _, item := range items {
		fieldsJSON, err := converter.EncodeFields(item.Fields)
		if err != nil {
			return nil, err
		}
		result = append(result, &model.Structure{
			ConfigID:    configID,
			Key:         item.Key,
			Name:        item.Name,
			Description: item.Description,
			FieldsJSON:  fieldsJSON,
			Meta: model.Meta{
				CreatedBy: actorID,
				UpdatedBy: actorID,
			},
		})
	}
	return result, nil
}

func snapshotEnums(items []*commonv1.ConfigEnum, configID, actorID int64) ([]*model.ConfigEnum, error) {
	result := make([]*model.ConfigEnum, 0, len(items))
	for _, item := range items {
		valuesJSON, err := converter.EncodeOptions(item.Values)
		if err != nil {
			return nil, err
		}
		result = append(result, &model.ConfigEnum{
			ConfigID:    configID,
			Key:         item.Key,
			Name:        item.Name,
			Description: item.Description,
			ValuesJSON:  valuesJSON,
			Meta: model.Meta{
				CreatedBy: actorID,
				UpdatedBy: actorID,
			},
		})
	}
	return result, nil
}

func validateTags(tags []commonv1.Snapshot_Tag) error {
	seen := make(map[commonv1.Snapshot_Tag]struct{}, len(tags))
	for _, tag := range tags {
		if tag < commonv1.Snapshot_RELEASE || tag > commonv1.Snapshot_REUSE {
			return entity.Invalid("invalid snapshot tag")
		}
		if _, duplicate := seen[tag]; duplicate {
			return entity.Invalid("duplicate snapshot tag")
		}
		seen[tag] = struct{}{}
	}
	return nil
}

func snapshotAudit(actor permission.Actor, environmentID int64, action string, resourceID int64) *model.AuditLog {
	actorID := actor.UserID
	return &model.AuditLog{
		EnvironmentID: &environmentID,
		ActorUserID:   &actorID,
		Action:        action,
		ResourceType:  "snapshot",
		ResourceID:    fmt.Sprintf("%d", resourceID),
		Result:        model.AuditResultSucceeded,
		RequestID:     actor.RequestID,
	}
}
