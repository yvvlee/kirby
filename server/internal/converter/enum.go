package converter

import (
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/proto/common"
)

// EnumToProto converts persisted data to an API message without hiding conversion errors.
//
// Parameters: item contains the persisted record.
// Returns: *common.ConfigEnum with persisted IDs and metadata; malformed JSON or out-of-range metadata returns an error.
// Throws: none.
func EnumToProto(item *model.ConfigEnum) (*common.ConfigEnum, error) {
	version, err := validMeta(item.ID, item.Version)
	if err != nil {
		return nil, err
	}
	return &common.ConfigEnum{
		Id:          item.ID,
		ConfigID:    item.ConfigID,
		Key:         item.Key,
		Name:        item.Name,
		Description: item.Description,
		Values:      item.Values,
		CreatedBy:   formatActor(item.CreatedBy),
		UpdatedBy:   formatActor(item.UpdatedBy),
		CreatedAt:   timestamp(item.CreatedAt),
		UpdatedAt:   timestamp(item.UpdatedAt),
		Version:     version,
	}, nil
}

// EnumsToProto converts stored rows without hiding malformed JSON or versions.
//
// Parameters: items contains persisted enum rows.
// Returns: []*common.ConfigEnum with persisted IDs and metadata; malformed JSON or out-of-range metadata returns an error.
// Throws: none.
func EnumsToProto(items []model.ConfigEnum) ([]*common.ConfigEnum, error) {
	result := make([]*common.ConfigEnum, 0, len(items))
	for index := range items {
		item, err := EnumToProto(&items[index])
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}
