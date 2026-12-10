package service

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/proto/common"
)

type structureLogic interface {
	Create(ctx context.Context, param *entity.CreateStructureParam) (*common.Structure, error)
	Update(ctx context.Context, param *entity.UpdateStructureParam) (*common.Structure, error)
	List(ctx context.Context, param *entity.ListStructureParam) ([]*common.Structure, error)
	Delete(ctx context.Context, actor permission.Actor, environmentID, structureID int64) error
}
type StructureService struct{ structureLogic structureLogic }

// NewStructureService creates StructureService with its application operations.
//
// Parameters: logicLayer supplies the application operations.
// Returns: *StructureService.
// Throws: none.
func NewStructureService(logicLayer *logic.StructureLogic) *StructureService {
	return &StructureService{structureLogic: logicLayer}
}

var _ admin.StructureServiceHTTPServer = (*StructureService)(nil)

// CreateStructure maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.StructureReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *StructureService) CreateStructure(ctx context.Context, request *admin.CreateStructureRequest) (*admin.StructureReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.structureLogic.Create(ctx, &entity.CreateStructureParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ConfigID:      request.ConfigID,
		Key:           request.Key,
		Name:          request.Name,
		Description:   request.Description,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.StructureReply{Structure: item}, nil
}

// UpdateStructure maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.StructureReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *StructureService) UpdateStructure(ctx context.Context, request *admin.UpdateStructureRequest) (*admin.StructureReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	item, err := s.structureLogic.Update(ctx, &entity.UpdateStructureParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		StructureID:   request.Id,
		Key:           request.Key,
		Name:          request.Name,
		Description:   request.Description,
		Fields:        request.Fields,
		Version:       int64(request.Version),
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.StructureReply{Structure: item}, nil
}

// ListStructure maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *admin.ListStructureReply on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *StructureService) ListStructure(ctx context.Context, request *admin.ListStructureRequest) (*admin.ListStructureReply, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	items, err := s.structureLogic.List(ctx, &entity.ListStructureParam{
		Actor:         actor,
		EnvironmentID: request.EnvironmentID,
		ProjectID:     request.ProjectID,
		ConfigID:      request.ConfigID,
		IgnoreID:      request.IgnoreDependencyID,
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &admin.ListStructureReply{List: items}, nil
}

// DeleteStructure maps the authenticated API request to the application operation.
//
// Parameters: ctx carries cancellation and transaction state; request contains the validated request fields.
// Returns: *emptypb.Empty on success, or an API error translated from authentication, validation, or application failure.
// Throws: none.
func (s *StructureService) DeleteStructure(ctx context.Context, request *admin.StructureIDRequest) (*emptypb.Empty, error) {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return nil, apiError(err)
	}
	if err := s.structureLogic.Delete(ctx, actor, request.EnvironmentID, request.Id); err != nil {
		return nil, apiError(err)
	}
	return &emptypb.Empty{}, nil
}
