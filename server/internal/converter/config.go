package converter

import (
	"fmt"

	"github.com/yvvlee/kirby/server/internal/model"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

// ConfigToProto converts persisted data to an API message without hiding conversion errors.
//
// Parameters: item contains the persisted record.
// Returns: *commonv1.Config with persisted IDs and metadata; malformed JSON or out-of-range metadata returns an error.
// Throws: none.
func ConfigToProto(item *model.Config) (*commonv1.Config, error) {
	version, err := validMeta(item.ID, item.Version)
	if err != nil {
		return nil, err
	}
	if item.Type == nil {
		return nil, fmt.Errorf("config type is nil")
	}
	if item.RuntimeVersion < 0 {
		return nil, fmt.Errorf("invalid runtime version")
	}
	return &commonv1.Config{
		Id:             item.ID,
		ProjectID:      item.ProjectID,
		Key:            item.Key,
		Description:    item.Description,
		IsArray:        item.IsArray,
		Type:           item.Type,
		Value:          item.Value,
		RuntimeVersion: uint64(item.RuntimeVersion),
		CreatedBy:      formatActor(item.CreatedBy),
		UpdatedBy:      formatActor(item.UpdatedBy),
		CreatedAt:      timestamp(item.CreatedAt),
		UpdatedAt:      timestamp(item.UpdatedAt),
		Version:        version,
	}, nil
}
