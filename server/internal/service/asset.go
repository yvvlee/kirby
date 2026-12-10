package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/logic"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

// AssetService implements adminv1.AssetServiceHTTPServer.
type AssetService struct {
	assetLogic *logic.AssetLogic
}

// NewAssetService constructs the HTTP service adapter.
func NewAssetService(logicLayer *logic.AssetLogic) *AssetService {
	return &AssetService{
		assetLogic: logicLayer,
	}
}

// PresignAsset authorizes and creates a direct-upload ticket.
// Parameters: ctx carries the caller; request describes the asset and project scope.
// Returns: a signed upload ticket.
// Throws: an API error when authorization, validation, or storage fails.
func (service *AssetService) PresignAsset(ctx context.Context, request *adminv1.PresignAssetRequest) (*adminv1.PresignAssetReply, error) {
	ticket, err := service.assetLogic.Presign(ctx, &entity.PresignAssetParam{
		EnvironmentID: request.GetEnvironmentID(),
		ProjectID:     request.GetProjectID(),
		Filename:      request.GetFilename(),
		ContentType:   request.GetContentType(),
		Size:          request.GetSize(),
	})
	if err != nil {
		return nil, apiError(err)
	}
	return &adminv1.PresignAssetReply{
		ObjectKey:    ticket.Key,
		UploadURL:    ticket.URL,
		Headers:      ticket.Headers,
		ExpiresAt:    timestamppb.New(ticket.ExpiresAt),
		UploadMethod: ticket.Method,
		FormFields:   ticket.FormFields,
	}, nil
}

// CompleteAsset verifies provider metadata and returns the canonical asset URL.
// Parameters: ctx carries the HTTP request; request identifies the uploaded object.
// Returns: published metadata with an absolute S3 resource URL for other applications.
// Throws: an API error for an invalid public address, upload, or inaccessible scope.
func (service *AssetService) CompleteAsset(ctx context.Context, request *adminv1.CompleteAssetRequest) (*adminv1.CompleteAssetReply, error) {
	metadata, err := service.assetLogic.Complete(ctx, request.GetEnvironmentID(), request.GetProjectID(), request.GetObjectKey())
	if err != nil {
		return nil, apiError(err)
	}
	return &adminv1.CompleteAssetReply{
		Asset: &commonv1.Asset{
			ObjectKey:   metadata.Key,
			Url:         metadata.URL,
			ContentType: metadata.ContentType,
			Size:        metadata.Size,
		},
	}, nil
}

var _ adminv1.AssetServiceHTTPServer = (*AssetService)(nil)
