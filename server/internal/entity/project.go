package entity

import (
	"github.com/yvvlee/kirby/server/internal/permission"
)

// ProjectUpdate carries mutable project fields for optimistic updates.
type ProjectUpdate struct {
	Name        string
	Description string
	UpdatedBy   int64
	Version     int64
}

// CreateProjectParam holds input for creating a project.
type CreateProjectParam struct {
	Actor       permission.Actor
	Key         string
	Name        string
	Description string
}

// UpdateProjectParam holds input for updating a project.
type UpdateProjectParam struct {
	Actor     permission.Actor
	ProjectID int64
	Update    ProjectUpdate
}

// ListProjectParam holds input for listing projects.
type ListProjectParam struct {
	Actor         permission.Actor
	EnvironmentID int64
	Keyword       string
}
