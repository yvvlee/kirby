package logic

import (
	"github.com/google/wire"
)

// ProviderSet includes the concrete providers needed by consumer-side bindings.
// Keeping each binding beside its provider lets Wire verify the full contract.
var ProviderSet = wire.NewSet(
	NewAssetLogic,
	NewAPIKeyLogic,
	NewAuthLogic,
	NewSetupLogic,
	NewConfigLogic,
	NewEnumLogic,
	NewEnvironmentLogic,
	NewEnvironmentPermissionLogic,
	NewExportLogic,
	NewImportLogic,
	NewProjectLogic,
	NewProjectInvitationLogic,
	NewProjectMemberLogic,
	NewPublishLogic,
	NewRuntimeLogic,
	NewSnapshotLogic,
	NewStructureLogic,
	NewAccountChanges,
	NewUserLogic,
	NewSystemSettingsLogic,
)
