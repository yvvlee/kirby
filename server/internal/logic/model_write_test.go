package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type creationProjectsFake struct {
	repository.ProjectRepository
}

func (creationProjectsFake) LockByID(_ context.Context, _, projectID int64) (*model.Project, error) {
	return &model.Project{
		Meta: model.Meta{
			ID: projectID,
		},
	}, nil
}
