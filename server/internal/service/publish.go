package service

import (
	"context"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/proto/common"
)

type publishLogic interface {
	Publish(ctx context.Context, param *entity.PublishSnapshotParam) (*common.Snapshot, error)
	Unpublish(ctx context.Context, param *entity.UnpublishSnapshotParam) (*common.Snapshot, error)
}

type PublishService struct {
	publishLogic publishLogic
}

// NewPublishService creates PublishService with its application operations.
//
// Parameters: logicLayer supplies the application operations.
// Returns: *PublishService.
// Throws: none.
func NewPublishService(logicLayer *logic.PublishLogic) *PublishService {
	return &PublishService{publishLogic: logicLayer}
}

var _ admin.PublicationServiceHTTPServer = (*PublishService)(nil)

// PublishSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.SnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *PublishService) PublishSnapshot(ctx context.Context, request *admin.PublishSnapshotRequest) (*admin.SnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.publishLogic.Publish(ctx, &entity.PublishSnapshotParam{
		Actor:           actor,
		EnvironmentID:   request.EnvironmentID,
		SnapshotID:      request.SnapshotID,
		ExpectedVersion: request.Version,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SnapshotReply{Snapshot: item}, nil
}

// UnpublishSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.SnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *PublishService) UnpublishSnapshot(ctx context.Context, request *admin.PublishSnapshotRequest) (*admin.SnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.publishLogic.Unpublish(ctx, &entity.UnpublishSnapshotParam{
		Actor:           actor,
		EnvironmentID:   request.EnvironmentID,
		SnapshotID:      request.SnapshotID,
		ExpectedVersion: request.Version,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SnapshotReply{Snapshot: item}, nil
}
