package service

import (
	"context"
	"math"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/proto/common"
	"github.com/yvvlee/kirby/server/proto/errs"
)

type snapshotLogic interface {
	Create(ctx context.Context, param *entity.CreateSnapshotParam) (*common.Snapshot, error)
	Preview(ctx context.Context, actor permission.Actor, environmentID, configID int64) (string, error)
	Delete(ctx context.Context, actor permission.Actor, environmentID, snapshotID int64) error
	Get(ctx context.Context, actor permission.Actor, environmentID, snapshotID int64) (*common.Snapshot, error)
	Load(ctx context.Context, param *entity.LoadSnapshotParam) (*common.Snapshot, error)
	Current(ctx context.Context, actor permission.Actor, environmentID, configID int64) (*common.Snapshot, error)
	Released(ctx context.Context, actor permission.Actor, environmentID, configID int64) (*common.Snapshot, error)
	List(ctx context.Context, param *entity.ListSnapshotParam) (repository.PageResult[*common.SimpleSnapshot], error)
}
type SnapshotService struct{ snapshotLogic snapshotLogic }

// NewSnapshotService creates SnapshotService with its application operations.
//
// Parameters: logicLayer supplies the application operations.
// Returns: *SnapshotService.
// Throws: none.
func NewSnapshotService(logicLayer *logic.SnapshotLogic) *SnapshotService {
	return &SnapshotService{snapshotLogic: logicLayer}
}

var _ admin.SnapshotServiceHTTPServer = (*SnapshotService)(nil)

// CreateSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.SnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) CreateSnapshot(ctx context.Context, request *admin.CreateSnapshotRequest) (*admin.SnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.snapshotLogic.Create(ctx, &entity.CreateSnapshotParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ProjectID:     request.ProjectID,
		ConfigID:      request.ConfigID,
		Description:   request.Description,
		Tags:          request.Tags,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SnapshotReply{Snapshot: item}, nil
}

// PreviewCreatingSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.PreviewCreatingSnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) PreviewCreatingSnapshot(ctx context.Context, request *admin.ConfigSnapshotRequest) (*admin.PreviewCreatingSnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	content, err := s.snapshotLogic.Preview(ctx, actor, request.EnvironmentID, request.ConfigID)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.PreviewCreatingSnapshotReply{Content: content}, nil
}

// DeleteSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *emptypb.Empty on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) DeleteSnapshot(ctx context.Context, request *admin.SnapshotIDRequest) (*emptypb.Empty, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	if err := s.snapshotLogic.Delete(ctx, actor, request.EnvironmentID, request.Id); err != nil {
		return nil, apiError(err)
	}
	return &emptypb.Empty{}, nil
}

// GetSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.SnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) GetSnapshot(ctx context.Context, request *admin.SnapshotIDRequest) (*admin.SnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.snapshotLogic.Get(ctx, actor, request.EnvironmentID, request.Id)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SnapshotReply{Snapshot: item}, nil
}

// LoadSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.SnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) LoadSnapshot(ctx context.Context, request *admin.LoadSnapshotRequest) (*admin.SnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.snapshotLogic.Load(ctx, &entity.LoadSnapshotParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ConfigID:      request.ConfigID,
		SnapshotID:    request.Id,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SnapshotReply{Snapshot: item}, nil
}

// CurrentSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.SnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) CurrentSnapshot(ctx context.Context, request *admin.ConfigSnapshotRequest) (*admin.SnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.snapshotLogic.Current(ctx, actor, request.EnvironmentID, request.ConfigID)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SnapshotReply{Snapshot: item}, nil
}

// ReleasedSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.SnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) ReleasedSnapshot(ctx context.Context, request *admin.ConfigSnapshotRequest) (*admin.SnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.snapshotLogic.Released(ctx, actor, request.EnvironmentID, request.ConfigID)
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.SnapshotReply{Snapshot: item}, nil
}

// ListSnapshot maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.ListSnapshotReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *SnapshotService) ListSnapshot(ctx context.Context, request *admin.ListSnapshotRequest) (*admin.ListSnapshotReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	pageNumber, limit := uint32(1), uint32(20)
	if request.Page != nil {
		if request.Page.Page != nil {
			pageNumber = *request.Page.Page
		}
		if request.Page.Limit != nil {
			limit = *request.Page.Limit
		}
	}
	if pageNumber == 0 || limit == 0 || limit > repository.MaxPageSize {
		return nil, errs.ErrorBadRequest("invalid pagination")
	}
	pageLimit := int(limit)
	page, err := s.snapshotLogic.List(ctx, &entity.ListSnapshotParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ProjectID:     request.ProjectID,
		ConfigID:      request.ConfigID,
		Page: repository.PageRequest{
			Page:  int(pageNumber),
			Limit: pageLimit,
		},
	})
	if err != nil {
		return nil, apiError(err)
	}
	if page.Limit < 0 || uint64(page.Limit) > math.MaxUint32 || page.Total < 0 {
		return nil, errs.ErrorInternal("invalid pagination result")
	}
	responseLimit := uint32(page.Limit)
	total := uint64(page.Total)
	return &admin.ListSnapshotReply{
		Page: &common.Pagination{
			Page:  pageNumber,
			Limit: responseLimit,
			Total: total,
		},
		List: page.Items,
	}, nil
}
