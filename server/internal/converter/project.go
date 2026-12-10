package converter

import (
	"github.com/yvvlee/kirby/server/internal/model"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

// ProjectToProto converts persisted data to an API message without hiding conversion errors.
//
// Parameters: item contains the persisted record.
// Returns: *commonv1.Project with persisted IDs and metadata; an invalid ID or out-of-range version returns an error.
// Throws: none.
func ProjectToProto(item *model.Project) (*commonv1.Project, error) {
	version, err := validMeta(item.ID, item.Version)
	if err != nil {
		return nil, err
	}
	return &commonv1.Project{
		Id:          item.ID,
		Key:         item.Key,
		Name:        item.Name,
		Description: item.Description,
		CreatedBy:   formatActor(item.CreatedBy),
		UpdatedBy:   formatActor(item.UpdatedBy),
		CreatedAt:   timestamp(item.CreatedAt),
		UpdatedAt:   timestamp(item.UpdatedAt),
		Version:     version,
	}, nil
}
