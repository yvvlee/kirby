package logic

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"path"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

const (
	PermissionAssetWrite = "asset:write"
	DefaultMaxSize       = infra.MaxUploadSize
)

var (
	ErrInvalidInput    = errorsv1.ErrorInvalidParam("asset request is invalid")
	ErrForbidden       = errorsv1.ErrorForbidden("asset operation is not permitted")
	ErrProjectNotFound = errorsv1.ErrorResourceNotFound("project not found in environment").WithMetadata(map[string]string{
		"resource": "project",
	})
	ErrAssetNotFound  = errorsv1.ErrorAssetNotFound("asset not found")
	ErrAssetConflict  = errorsv1.ErrorAssetAlreadyPublished("asset already published")
	ErrAssetIntegrity = errorsv1.ErrorAssetIntegrityFailed("uploaded asset failed integrity validation")
	ErrDependency     = errorsv1.ErrorAssetStorageUnavailable("asset storage unavailable")
)

// Policy controls accepted extensions, MIME types, and size.
type Policy struct {
	MaxSize        uint64
	AllowedByExt   map[string][]string
	UploadLifetime time.Duration
}

// DefaultPolicy permits common image, media, document, and archive formats.
// Parameters: none.
// Returns: an independent copy of the accepted upload types and limits.
// Throws: none.
func DefaultPolicy() Policy {
	return Policy{
		MaxSize: DefaultMaxSize,
		AllowedByExt: map[string][]string{
			".png":  {"image/png"},
			".jpg":  {"image/jpeg"},
			".jpeg": {"image/jpeg"},
			".gif":  {"image/gif"},
			".webp": {"image/webp"},
			".avif": {"image/avif"},
			".mp4":  {"video/mp4"},
			".webm": {"video/webm"},
			".mov":  {"video/quicktime"},
			".mp3":  {"audio/mpeg"},
			".wav":  {"audio/wav", "audio/x-wav"},
			".ogg":  {"audio/ogg", "video/ogg"},
			".pdf":  {"application/pdf"},
			".txt":  {"text/plain"},
			".csv":  {"text/csv", "application/csv"},
			".json": {"application/json"},
			".yaml": {"application/yaml", "application/x-yaml", "text/yaml"},
			".yml":  {"application/yaml", "application/x-yaml", "text/yaml"},
			".zip":  {"application/zip", "application/x-zip-compressed"},
			".gz":   {"application/gzip", "application/x-gzip"},
			".tar":  {"application/x-tar"},
			".doc":  {"application/msword"},
			".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
			".xls":  {"application/vnd.ms-excel"},
			".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
			".ppt":  {"application/vnd.ms-powerpoint"},
			".pptx": {"application/vnd.openxmlformats-officedocument.presentationml.presentation"},
		},
		UploadLifetime: infra.DefaultUploadTTL,
	}
}

// AssetLogic coordinates authorization, project ownership, policy, and storage.
type AssetLogic struct {
	storage    infra.ObjectStorage
	authorizer permission.Authorizer
	projects   repository.ProjectRepository
	policy     Policy
	newID      func() (string, error)
}

// NewAssetLogic constructs asset logic with the fixed public upload policy.
// Parameters: storage publishes assets; authorizer checks the caller; projects resolves project scope.
// Returns: upload logic with the fixed server policy and cryptographic object IDs.
// Throws: an error if the built-in upload policy is inconsistent.
func NewAssetLogic(
	storage infra.ObjectStorage,
	authorizer permission.Authorizer,
	projects repository.ProjectRepository,
) (*AssetLogic, error) {
	return newLogic(storage, authorizer, projects, DefaultPolicy(), func() (string, error) {
		return uuid.New().String(), nil
	})
}

func newLogic(
	storage infra.ObjectStorage,
	authorizer permission.Authorizer,
	projects repository.ProjectRepository,
	policy Policy,
	newID func() (string, error),
) (*AssetLogic, error) {
	if err := validatePolicy(policy); err != nil {
		return nil, err
	}
	return &AssetLogic{
		storage:    storage,
		authorizer: authorizer,
		projects:   projects,
		policy:     policy,
		newID:      newID,
	}, nil
}

// Presign authorizes the request and creates a scoped, unguessable key.
// Parameters: ctx carries the caller; param describes the requested project upload.
// Returns: a scoped ticket with its expiration and upload requirements.
// Throws: invalid input, forbidden access, missing project, or wrapped dependency errors.
func (l *AssetLogic) Presign(ctx context.Context, param *entity.PresignAssetParam) (*infra.UploadTicket, error) {
	extension, contentType, err := l.validateUpload(param.Filename, param.ContentType, param.Size)
	if err != nil {
		return nil, err
	}
	if err := l.requireAccess(ctx, param.EnvironmentID, param.ProjectID); err != nil {
		return nil, err
	}
	objectID, err := l.newID()
	if err != nil {
		return nil, fmt.Errorf("%w: generate object ID: %w", ErrDependency, err)
	}
	key, err := infra.BuildObjectKey(param.EnvironmentID, param.ProjectID, objectID, extension)
	if err != nil {
		return nil, fmt.Errorf("%w: generated object key is invalid: %w", ErrDependency, err)
	}
	ticket, err := l.storage.PresignUpload(ctx, infra.PresignUploadInput{
		Key:         key,
		ContentType: contentType,
		Size:        param.Size,
		ExpiresIn:   l.policy.UploadLifetime,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: create upload ticket: %w", ErrDependency, err)
	}
	return ticket, nil
}

// Complete validates key ownership before querying provider metadata.
// Parameters: ctx carries the caller; environmentID and projectID identify ownership; key identifies the upload.
// Returns: validated metadata for the published object.
// Throws: ownership, permission, integrity, conflict, missing-object, or wrapped dependency errors.
func (l *AssetLogic) Complete(ctx context.Context, environmentID, projectID int64, key string) (*infra.Metadata, error) {
	scope, err := infra.ParseObjectKey(key)
	if err != nil {
		return nil, fmt.Errorf("%w: object key is invalid", ErrInvalidInput)
	}
	if scope.EnvironmentID != environmentID || scope.ProjectID != projectID {
		return nil, fmt.Errorf("%w: object belongs to another environment or project", ErrForbidden)
	}
	if err := l.requireAccess(ctx, environmentID, projectID); err != nil {
		return nil, err
	}
	metadata, err := l.completeObject(ctx, key)
	if err != nil {
		return nil, err
	}
	if err := l.validatePublication(ctx, scope, metadata); err != nil {
		return nil, err
	}
	return metadata, nil
}

func (l *AssetLogic) completeObject(ctx context.Context, key string) (*infra.Metadata, error) {
	metadata, err := l.storage.CompleteUpload(ctx, key)
	if err == nil {
		return metadata, nil
	}
	switch {
	case errors.Is(err, infra.ErrObjectNotFound):
		return nil, fmt.Errorf("%w: %w", ErrAssetNotFound, err)
	case errors.Is(err, infra.ErrObjectIntegrity):
		if deleteErr := l.storage.DeleteIncomplete(ctx, key); deleteErr != nil {
			return nil, fmt.Errorf("%w: remove invalid object: %w", ErrDependency, errors.Join(err, deleteErr))
		}
		return nil, fmt.Errorf("%w: stored metadata differs from upload declaration: %w", ErrAssetIntegrity, err)
	case errors.Is(err, infra.ErrObjectConflict):
		return nil, fmt.Errorf("%w: %w", ErrAssetConflict, err)
	default:
		return nil, fmt.Errorf("%w: inspect uploaded object: %w", ErrDependency, err)
	}
}

func (l *AssetLogic) validatePublication(ctx context.Context, scope infra.ObjectScope, metadata *infra.Metadata) error {
	publishedScope, err := infra.ParseObjectKey(metadata.Key)
	if err != nil || publishedScope.Temporary ||
		publishedScope.EnvironmentID != scope.EnvironmentID || publishedScope.ProjectID != scope.ProjectID ||
		publishedScope.Extension != scope.Extension {
		return fmt.Errorf("%w: storage returned an invalid published object scope", ErrAssetIntegrity)
	}
	if err := l.validateCompleted(scope.Extension, metadata); err != nil {
		if deleteErr := l.storage.DeleteIncomplete(ctx, metadata.Key); deleteErr != nil {
			return fmt.Errorf("%w: remove invalid object: %w", ErrDependency, errors.Join(err, deleteErr))
		}
		return err
	}
	return nil
}

func (l *AssetLogic) requireAccess(ctx context.Context, environmentID, projectID int64) error {
	actor, err := permission.ActorFromContext(ctx)
	if err != nil {
		return fmt.Errorf("%w: check environment permission: %w", ErrDependency, err)
	}
	err = l.authorizer.Require(ctx, actor.UserID, environmentID, PermissionAssetWrite)
	if errors.Is(err, permission.ErrForbidden) {
		return fmt.Errorf("%w", ErrForbidden)
	}
	if err != nil {
		return fmt.Errorf("%w: check environment permission: %w", ErrDependency, err)
	}
	project, err := l.projects.FindByID(ctx, environmentID, projectID)
	if err != nil {
		return fmt.Errorf("%w: check project scope: %w", ErrDependency, err)
	}
	if project == nil {
		return fmt.Errorf("%w", ErrProjectNotFound)
	}
	return nil
}

func (l *AssetLogic) validateUpload(filename, contentType string, size uint64) (string, string, error) {
	if filename == "" || len(filename) > 255 || strings.TrimSpace(filename) != filename || strings.ContainsAny(filename, "/\\\x00\r\n") {
		return "", "", fmt.Errorf("%w: filename is invalid", ErrInvalidInput)
	}
	for _, character := range filename {
		if unicode.IsControl(character) {
			return "", "", fmt.Errorf("%w: filename contains control characters", ErrInvalidInput)
		}
	}
	if filename == "." || filename == ".." {
		return "", "", fmt.Errorf("%w: filename is invalid", ErrInvalidInput)
	}
	extension := strings.ToLower(path.Ext(filename))
	allowedTypes, ok := l.policy.AllowedByExt[extension]
	if !ok {
		return "", "", fmt.Errorf("%w: file extension is not allowed", ErrInvalidInput)
	}
	if size == 0 || size > l.policy.MaxSize {
		return "", "", fmt.Errorf("%w: file size exceeds upload policy", ErrInvalidInput)
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || strings.TrimSpace(contentType) != contentType || strings.ContainsAny(contentType, "\r\n") {
		return "", "", fmt.Errorf("%w: content type is invalid", ErrInvalidInput)
	}
	mediaType = strings.ToLower(mediaType)
	for _, allowed := range allowedTypes {
		if mediaType == allowed {
			return extension, mediaType, nil
		}
	}
	return "", "", fmt.Errorf("%w: MIME type does not match file extension", ErrInvalidInput)
}

func (l *AssetLogic) validateCompleted(extension string, metadata *infra.Metadata) error {
	if metadata.Size == 0 || metadata.Size > l.policy.MaxSize {
		return fmt.Errorf("%w: completed asset size is invalid", ErrAssetIntegrity)
	}
	allowedTypes, ok := l.policy.AllowedByExt[extension]
	if !ok {
		return fmt.Errorf("%w: completed asset extension is invalid", ErrAssetIntegrity)
	}
	mediaType, _, err := mime.ParseMediaType(metadata.ContentType)
	if err != nil {
		return fmt.Errorf("%w: completed asset MIME type is invalid", ErrAssetIntegrity)
	}
	for _, allowed := range allowedTypes {
		if strings.EqualFold(mediaType, allowed) {
			return nil
		}
	}
	return fmt.Errorf("%w: completed asset MIME type does not match its extension", ErrAssetIntegrity)
}

func validatePolicy(policy Policy) error {
	if policy.MaxSize == 0 || policy.UploadLifetime <= 0 || policy.UploadLifetime > 24*time.Hour || len(policy.AllowedByExt) == 0 {
		return fmt.Errorf("asset upload policy is invalid")
	}
	for extension, contentTypes := range policy.AllowedByExt {
		if extension == "" || extension != strings.ToLower(extension) || !strings.HasPrefix(extension, ".") || len(contentTypes) == 0 {
			return fmt.Errorf("asset upload policy contains an invalid extension")
		}
		if err := validatePolicyMIMETypes(contentTypes); err != nil {
			return err
		}
	}
	return nil
}

func validatePolicyMIMETypes(contentTypes []string) error {
	for _, contentType := range contentTypes {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != strings.ToLower(contentType) {
			return fmt.Errorf("asset upload policy contains an invalid MIME type")
		}
	}
	return nil
}
