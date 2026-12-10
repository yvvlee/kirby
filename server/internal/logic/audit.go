package logic

import (
	"strconv"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
)

const defaultSettingsID int64 = 1

func newAuditLog(actor permission.Actor, action, resourceType string, resourceID int64) *model.AuditLog {
	actorID := actor.UserID
	return &model.AuditLog{
		ActorUserID:  &actorID,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   strconv.FormatInt(resourceID, 10),
		Result:       model.AuditResultSucceeded,
		RequestID:    actor.RequestID,
	}
}

func newScopedAuditLog(actor permission.Actor, environmentID int64, action, resourceType string, resourceID int64) *model.AuditLog {
	entry := newAuditLog(actor, action, resourceType, resourceID)
	entry.EnvironmentID = &environmentID
	return entry
}
