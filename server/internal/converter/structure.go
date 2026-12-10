package converter

import (
	"github.com/yvvlee/kirby/server/internal/model"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

// StructureToProto converts persisted data to an API message without hiding conversion errors.
//
// Parameters: item contains the persisted record.
// Returns: *commonv1.Structure with persisted IDs and metadata; malformed JSON or out-of-range metadata returns an error.
// Throws: none.
func StructureToProto(item *model.Structure) (*commonv1.Structure, error) {
	version, err := validMeta(item.ID, item.Version)
	if err != nil {
		return nil, err
	}
	return &commonv1.Structure{
		Id:          item.ID,
		ConfigID:    item.ConfigID,
		Key:         item.Key,
		Name:        item.Name,
		Description: item.Description,
		Fields:      item.Fields,
		CreatedBy:   formatActor(item.CreatedBy),
		UpdatedBy:   formatActor(item.UpdatedBy),
		CreatedAt:   timestamp(item.CreatedAt),
		UpdatedAt:   timestamp(item.UpdatedAt),
		Version:     version,
	}, nil
}

// StructuresToProto converts stored rows without hiding malformed JSON or versions.
//
// Parameters: items contains persisted structure rows.
// Returns: []*commonv1.Structure with persisted IDs and metadata; malformed JSON or out-of-range metadata returns an error.
// Throws: none.
func StructuresToProto(items []model.Structure) ([]*commonv1.Structure, error) {
	result := make([]*commonv1.Structure, 0, len(items))
	for index := range items {
		item, err := StructureToProto(&items[index])
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}
