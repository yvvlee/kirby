package entity

import (
	"github.com/yvvlee/kirby/server/internal/permission"
)

// EnvironmentUpdate carries mutable environment fields for optimistic updates.
type EnvironmentUpdate struct {
	Name        string
	Description string
	Enabled     bool
	UpdatedBy   int64
	Version     int64
}

// CreateEnvironmentParam holds input for creating an environment.
type CreateEnvironmentParam struct {
	Actor       permission.Actor
	ProjectID   int64
	Key         string
	Name        string
	Description string
}

// UpdateEnvironmentParam holds input for updating an environment.
type UpdateEnvironmentParam struct {
	Actor         permission.Actor
	EnvironmentID int64
	Update        EnvironmentUpdate
}
