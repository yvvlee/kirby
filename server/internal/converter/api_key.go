package converter

import (
	"github.com/yvvlee/kirby/server/internal/model"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

// APIKeyToProto exposes credential metadata without the stored secret digest.
func APIKeyToProto(item *model.ProjectAPIKey) *commonv1.ProjectApiKey {
	if item == nil {
		return nil
	}
	return &commonv1.ProjectApiKey{
		Id:           item.ID,
		Name:         item.Name,
		CreatedBy:    formatActor(item.CreatedBy),
		CreatedAt:    timestamp(item.CreatedAt),
		LastUsedAt:   optionalTime(item.LastUsedAt),
		RevokedAt:    optionalTime(item.RevokedAt),
		SecretSuffix: item.SecretSuffix,
	}
}
