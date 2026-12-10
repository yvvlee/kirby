package entity

import (
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/proto/common"
)

// CreateEnumParam 创建枚举入参
type CreateEnumParam struct {
	Actor         permission.Actor
	EnvironmentID int64
	ConfigID      int64
	Key           string
	Name          string
	Description   string
	Values        []*common.SelectOption
}

// UpdateEnumParam 更新枚举入参
type UpdateEnumParam struct {
	Actor         permission.Actor
	EnvironmentID int64
	EnumID        int64
	Key           string
	Name          string
	Description   string
	Values        []*common.SelectOption
	Version       int64
}
