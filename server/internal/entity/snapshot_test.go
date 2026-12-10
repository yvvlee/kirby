package entity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/yvvlee/kirby/server/proto/common"
)

func TestConfigSnapshotRoundTripsProtobufOneofs(t *testing.T) {
	value := &ConfigSnapshot{
		Config: &common.Config{
			Id:        1,
			ProjectID: 2,
			Key:       "user",
			Type:      structureType("User"),
			Value:     `{"name":"Ada"}`,
		},
		Structures: []*common.Structure{{
			Id:       3,
			ConfigID: 1,
			Key:      "User",
			Name:     "User",
			Fields: []*common.Field{{
				Key:  "name",
				Name: "Name",
				Type: baseType(common.Field_STRING),
			}},
		}},
		Enums: []*common.ConfigEnum{},
		Tree: &common.TreeNode{
			Value: &common.Field{
				Key:  "user",
				Name: "User",
				Type: structureType("User"),
			},
		},
	}
	encoded, err := EncodeConfigSnapshot(value)
	require.NoError(t, err)
	decoded, err := DecodeConfigSnapshot(encoded)
	require.NoError(t, err)
	assert.True(t, proto.Equal(value.Config, decoded.Config))
	assert.True(t, proto.Equal(value.Structures[0], decoded.Structures[0]))
	assert.True(t, proto.Equal(value.Tree, decoded.Tree))
}

func TestConfigSnapshotRejectsUnknownAndTrailingContent(t *testing.T) {
	_, err := DecodeConfigSnapshot(`{"config":{},"structures":[],"enums":[],"tree":{},"unknown":true}`)
	assert.Error(t, err)
	_, err = DecodeConfigSnapshot(`{"config":{},"structures":[],"enums":[],"tree":{}} {}`)
	assert.Error(t, err)
}
