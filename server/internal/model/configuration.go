package model

import (
	"time"

	"github.com/yvvlee/lorm"

	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

type Project struct {
	lorm.UnimplementedTable `lorm:"projects"`
	Meta
	Key         string `lorm:"key"`
	Name        string `lorm:"name"`
	Description string `lorm:"description"`
}

type ProjectAPIKey struct {
	lorm.UnimplementedTable `lorm:"project_api_keys"`
	RecordMeta
	EnvironmentID int64      `lorm:"environment_id"`
	ProjectID     int64      `lorm:"project_id"`
	Name          string     `lorm:"name"`
	SecretHash    []byte     `lorm:"secret_hash"`
	SecretSuffix  string     `lorm:"secret_suffix"`
	CreatedBy     int64      `lorm:"created_by"`
	LastUsedAt    *time.Time `lorm:"last_used_at"`
	RevokedAt     *time.Time `lorm:"revoked_at"`
}

type Config struct {
	lorm.UnimplementedTable `lorm:"configs"`
	Meta
	EnvironmentID  int64                `lorm:"environment_id"`
	ProjectID      int64                `lorm:"project_id"`
	Key            string               `lorm:"key"`
	Description    string               `lorm:"description"`
	IsArray        bool                 `lorm:"is_array"`
	Type           *commonv1.Field_Type `lorm:"type_json,json"`
	Value          string               `lorm:"value"`
	RuntimeVersion int64                `lorm:"runtime_version"`
}

type Structure struct {
	lorm.UnimplementedTable `lorm:"structures"`
	Meta
	ConfigID    int64             `lorm:"config_id"`
	Key         string            `lorm:"key"`
	Name        string            `lorm:"name"`
	Description string            `lorm:"description"`
	Fields      []*commonv1.Field `lorm:"fields_json,json"`
}

type ConfigEnum struct {
	lorm.UnimplementedTable `lorm:"config_enums"`
	Meta
	ConfigID    int64                    `lorm:"config_id"`
	Key         string                   `lorm:"key"`
	Name        string                   `lorm:"name"`
	Description string                   `lorm:"description"`
	Values      []*commonv1.SelectOption `lorm:"values_json,json"`
}

type Snapshot struct {
	lorm.UnimplementedTable `lorm:"snapshots"`
	Meta
	ProjectID   int64                    `lorm:"project_id"`
	ConfigID    int64                    `lorm:"config_id"`
	ConfigKey   string                   `lorm:"config_key"`
	Description string                   `lorm:"description"`
	Content     string                   `lorm:"content"`
	Status      commonv1.Snapshot_Status `lorm:"status"`
	Tags        []commonv1.Snapshot_Tag  `lorm:"tags_json,json"`
	IsUsing     bool                     `lorm:"is_using"`
	PublishedAt *time.Time               `lorm:"published_at"`
	PublishedBy *int64                   `lorm:"published_by"`
}
