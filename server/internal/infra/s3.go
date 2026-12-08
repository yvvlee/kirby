package infra

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/yvvlee/kirby/server/internal/conf"
)

const (
	// DefaultUploadTTL limits how long a browser upload ticket remains valid.
	DefaultUploadTTL = 15 * time.Minute
	// MaxUploadSize is enforced both before signing and by the storage provider.
	MaxUploadSize = 64 * 1024 * 1024
	// UploadMethodPost sends a multipart form governed by an S3 POST policy.
	UploadMethodPost = "POST"
)

var (
	ErrInvalidInput       = errors.New("invalid object storage input")
	ErrObjectNotFound     = errors.New("object not found")
	ErrObjectConflict     = errors.New("object already published")
	ErrObjectIntegrity    = errors.New("object metadata does not match upload declaration")
	ErrStorageUnavailable = errors.New("object storage unavailable")
)

// PresignUploadInput describes one direct browser upload.
type PresignUploadInput struct {
	Key         string
	ContentType string
	Size        uint64
	ExpiresIn   time.Duration
}

// UploadTicket contains only the data the browser sends to object storage.
// It must never contain a management JWT, Cookie, or project API key.
type UploadTicket struct {
	Key        string
	URL        string
	Method     string
	Headers    map[string]string
	FormFields map[string]string
	ExpiresAt  time.Time
}

// Metadata is read from storage after the browser finishes uploading.
type Metadata struct {
	Key                 string
	URL                 string
	ETag                string
	ContentType         string
	Size                uint64
	DeclaredContentType string
	DeclaredSize        uint64
	LastModified        time.Time
}

// ObjectStorage is the provider-neutral upload contract.
type ObjectStorage interface {
	PresignUpload(ctx context.Context, input PresignUploadInput) (*UploadTicket, error)
	CompleteUpload(ctx context.Context, key string) (*Metadata, error)
	ReadMetadata(ctx context.Context, key string) (*Metadata, error)
	DeleteIncomplete(ctx context.Context, key string) error
}

func validatePresignInput(input PresignUploadInput) (string, error) {
	if _, err := ParseObjectKey(input.Key); err != nil {
		return "", err
	}
	if input.Size == 0 || input.Size > MaxUploadSize {
		return "", fmt.Errorf("%w: size must be between one and %d bytes", ErrInvalidInput, MaxUploadSize)
	}
	contentType, err := normalizeContentType(input.ContentType)
	if err != nil {
		return "", err
	}
	if input.ExpiresIn <= 0 || input.ExpiresIn > 24*time.Hour {
		return "", fmt.Errorf("%w: upload expiry must be between zero and 24 hours", ErrInvalidInput)
	}
	return contentType, nil
}

func validateCompletedMetadata(metadata *Metadata) error {
	if metadata.Size == 0 || metadata.DeclaredSize == 0 || metadata.Size != metadata.DeclaredSize {
		return fmt.Errorf("%w: object size differs from its signed declaration", ErrObjectIntegrity)
	}
	actualType, err := normalizeContentType(metadata.ContentType)
	if err != nil {
		return fmt.Errorf("%w: object content type is invalid", ErrObjectIntegrity)
	}
	declaredType, err := normalizeContentType(metadata.DeclaredContentType)
	if err != nil || actualType != declaredType {
		return fmt.Errorf("%w: object content type differs from its signed declaration", ErrObjectIntegrity)
	}
	metadata.ContentType = actualType
	metadata.DeclaredContentType = declaredType
	return nil
}

func normalizeContentType(value string) (string, error) {
	if strings.TrimSpace(value) != value || value == "" || strings.ContainsAny(value, "\r\n") {
		return "", fmt.Errorf("%w: content type is invalid", ErrInvalidInput)
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil || !strings.Contains(mediaType, "/") {
		return "", fmt.Errorf("%w: content type is invalid", ErrInvalidInput)
	}
	return strings.ToLower(mediaType), nil
}

const (
	declaredSizeMetadata        = "kirby-declared-size"
	declaredContentTypeMetadata = "kirby-declared-content-type"
	declaredSizeHeader          = "X-Amz-Meta-Kirby-Declared-Size"
	declaredContentTypeHeader   = "X-Amz-Meta-Kirby-Declared-Content-Type"
)

var safeProviderCode = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

type s3PresignAPI interface {
	PresignedPostPolicy(ctx context.Context, policy *minio.PostPolicy) (*url.URL, map[string]string, error)
}

type s3InternalAPI interface {
	StatObject(ctx context.Context, bucket string, key string, options minio.StatObjectOptions) (minio.ObjectInfo, error)
	OpenObject(ctx context.Context, bucket string, key string, etag string) (io.ReadCloser, error)
	PutObjectIfAbsent(ctx context.Context, input objectWriteInput) (minio.UploadInfo, error)
	RemoveObject(ctx context.Context, bucket string, key string, options minio.RemoveObjectOptions) error
	BucketExists(ctx context.Context, bucket string) (bool, error)
}

type minioInternalClient struct {
	*minio.Client
}

// OpenObject binds the content read to the ETag that was already validated.
//
// Parameters: ctx controls the read; bucket and key identify the object; etag identifies its validated version.
// Returns: a closeable reader for that object version.
// Throws: a conditional-read or provider error.
func (client *minioInternalClient) OpenObject(ctx context.Context, bucket, key, etag string) (io.ReadCloser, error) {
	options := minio.GetObjectOptions{}
	if err := options.SetMatchETag(etag); err != nil {
		return nil, err
	}
	return client.GetObject(ctx, bucket, key, options)
}

type objectWriteInput struct {
	Bucket      string
	Key         string
	Source      io.Reader
	Size        int64
	ContentType string
	Metadata    map[string]string
}

// PutObjectIfAbsent prevents upload completion from overwriting a published asset.
//
// Parameters: ctx controls the write; input contains the destination, reader, and metadata.
// Returns: the new object metadata.
// Throws: a conflict or provider write error.
func (client *minioInternalClient) PutObjectIfAbsent(ctx context.Context, input objectWriteInput) (minio.UploadInfo, error) {
	options := minio.PutObjectOptions{
		ContentType:      input.ContentType,
		UserMetadata:     input.Metadata,
		DisableMultipart: true,
	}
	options.SetMatchETagExcept("*")
	return client.PutObject(ctx, input.Bucket, input.Key, input.Source, input.Size, options)
}

// S3Storage implements ObjectStorage against an S3-compatible provider.
type S3Storage struct {
	internalClient s3InternalAPI
	presignClient  s3PresignAPI
	bucket         string
	publicBaseURL  url.URL
}

// NewS3Storage constructs S3 clients for storage operations and direct browser uploads.
// Parameters: ctx controls startup; config supplies S3 endpoints and an optional CDN URL.
// Returns: the S3 storage adapter.
// Throws: an error when provider configuration or client construction fails.
func NewS3Storage(ctx context.Context, config *conf.ObjectStorageConfig) (*S3Storage, error) {
	cfg := config.S3
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	// Path-style URLs keep uploads on the configured origin allowed by the page CSP.
	sharedCredentials := credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:        sharedCredentials,
		BucketLookup: minio.BucketLookupPath,
		Secure:       cfg.UseSSL,
		Region:       cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("create S3 client: invalid configuration")
	}
	exists, err := client.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, safeS3Error("check S3 bucket", err)
	}
	if !exists {
		return nil, safeS3Error("check S3 bucket", fmt.Errorf("bucket %s does not exist", cfg.Bucket))
	}
	presignClient := client
	if cfg.UploadEndpoint != "" {
		presignClient, err = newUploadClient(cfg, sharedCredentials)
		if err != nil {
			return nil, err
		}
	}
	publicBaseURL, err := url.Parse(cfg.PublicBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse S3 public base URL: invalid configuration")
	}
	return newS3(&minioInternalClient{Client: client}, presignClient, cfg.Bucket, publicBaseURL), nil
}

func newS3(
	internalClient s3InternalAPI,
	presignClient s3PresignAPI,
	bucket string,
	publicBaseURL *url.URL,
) *S3Storage {
	return &S3Storage{
		internalClient: internalClient,
		presignClient:  presignClient,
		bucket:         bucket,
		publicBaseURL:  *publicBaseURL,
	}
}

// PresignUpload creates a POST policy whose content-length-range is enforced
// by S3 while it receives the request body. Management credentials never
// cross the object storage boundary.
// Parameters: ctx controls policy signing; input supplies the object scope and limits.
// Returns: a signed POST ticket targeting the browser-accessible S3 endpoint.
// Throws: an error for invalid upload inputs or provider signing failure.
func (s *S3Storage) PresignUpload(ctx context.Context, input PresignUploadInput) (*UploadTicket, error) {
	contentType, err := validatePresignInput(input)
	if err != nil {
		return nil, err
	}
	scope, err := ParseObjectKey(input.Key)
	if err != nil || scope.Temporary {
		return nil, fmt.Errorf("%w: S3 presign requires a final scoped key", ErrInvalidInput)
	}
	uploadKey, err := BuildUploadObjectKey(scope.EnvironmentID, scope.ProjectID, scope.ObjectID, scope.Extension)
	if err != nil {
		return nil, err
	}
	expiresAt := time.Now().UTC().Add(input.ExpiresIn)
	policy := minio.NewPostPolicy()
	if err := policy.SetBucket(s.bucket); err != nil {
		return nil, fmt.Errorf("%w: build S3 upload policy", ErrInvalidInput)
	}
	if err := policy.SetKey(uploadKey); err != nil {
		return nil, fmt.Errorf("%w: build S3 upload policy", ErrInvalidInput)
	}
	if err := policy.SetExpires(expiresAt); err != nil {
		return nil, fmt.Errorf("%w: build S3 upload policy", ErrInvalidInput)
	}
	if err := policy.SetContentType(contentType); err != nil {
		return nil, fmt.Errorf("%w: build S3 upload policy", ErrInvalidInput)
	}
	if err := policy.SetContentLengthRange(1, int64(MaxUploadSize)); err != nil {
		return nil, fmt.Errorf("%w: build S3 upload policy", ErrInvalidInput)
	}
	if err := policy.SetUserMetadata(declaredSizeMetadata, strconv.FormatUint(input.Size, 10)); err != nil {
		return nil, fmt.Errorf("%w: build S3 upload policy", ErrInvalidInput)
	}
	if err := policy.SetUserMetadata(declaredContentTypeMetadata, contentType); err != nil {
		return nil, fmt.Errorf("%w: build S3 upload policy", ErrInvalidInput)
	}
	uploadURL, formFields, err := s.presignClient.PresignedPostPolicy(ctx, policy)
	if err != nil {
		return nil, safeS3Error("presign S3 upload", err)
	}
	return &UploadTicket{
		Key:        uploadKey,
		URL:        uploadURL.String(),
		Method:     UploadMethodPost,
		Headers:    map[string]string{},
		FormFields: cloneStringMap(formFields),
		ExpiresAt:  expiresAt,
	}, nil
}

// CompleteUpload verifies a private temporary object, streams that exact ETag
// into a conditionally created public object, and deletes the temporary source.
// Reusing an upload ticket can therefore never change a published URL.
//
// Parameters: ctx controls the operation; key identifies the uploaded object.
// Returns: validated metadata for the completed object.
// Throws: an invalid-key, missing-object, integrity, or provider error.
func (s *S3Storage) CompleteUpload(ctx context.Context, key string) (*Metadata, error) {
	scope, err := ParseObjectKey(key)
	if err != nil {
		return nil, err
	}
	if !scope.Temporary {
		return nil, fmt.Errorf("%w: only temporary S3 upload keys can be completed", ErrInvalidInput)
	}
	metadata, err := s.ReadMetadata(ctx, key)
	if err != nil {
		return nil, err
	}
	if err := validateCompletedMetadata(metadata); err != nil {
		return nil, err
	}
	finalKey, err := BuildObjectKey(scope.EnvironmentID, scope.ProjectID, scope.ObjectID, scope.Extension)
	if err != nil {
		return nil, fmt.Errorf("generate final S3 object key: %w", ErrStorageUnavailable)
	}
	source, err := s.internalClient.OpenObject(ctx, s.bucket, key, metadata.ETag)
	if err != nil {
		return nil, safeS3Error("open validated S3 upload", err)
	}
	defer source.Close()
	if metadata.Size > math.MaxInt64 {
		return nil, fmt.Errorf("%w: object size exceeds supported range", ErrObjectIntegrity)
	}
	publishSize := int64(metadata.Size)
	publishInfo, err := s.internalClient.PutObjectIfAbsent(ctx, objectWriteInput{
		Bucket:      s.bucket,
		Key:         finalKey,
		Source:      source,
		Size:        publishSize,
		ContentType: metadata.ContentType,
		Metadata: map[string]string{
			declaredSizeMetadata:        strconv.FormatUint(metadata.DeclaredSize, 10),
			declaredContentTypeMetadata: metadata.DeclaredContentType,
		},
	})
	if err != nil {
		return nil, safeS3Error("publish S3 object", err)
	}
	// Publishing is the commit point. A failed temporary-object cleanup must
	// not delete or hide the immutable final object. The required uploads/
	// lifecycle rule removes this bounded residue asynchronously.
	_ = s.internalClient.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
	published := *metadata
	published.Key = finalKey
	published.URL = s.publicURL(finalKey)
	published.ETag = publishInfo.ETag
	if !publishInfo.LastModified.IsZero() {
		published.LastModified = publishInfo.LastModified.UTC()
	}
	return &published, nil
}

// ReadMetadata calls HEAD/Stat on the object provider.
//
// Parameters: ctx controls the read; key identifies the scoped object.
// Returns: the actual metadata and original upload declaration.
// Throws: an invalid-key, missing-object, integrity, or provider error.
func (s *S3Storage) ReadMetadata(ctx context.Context, key string) (*Metadata, error) {
	scope, err := ParseObjectKey(key)
	if err != nil {
		return nil, err
	}
	info, err := s.internalClient.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return nil, safeS3Error("read S3 object metadata", err)
	}
	if info.Size < 0 {
		return nil, fmt.Errorf("%w: S3 object size is invalid", ErrObjectIntegrity)
	}
	if strings.TrimSpace(info.ETag) == "" {
		return nil, fmt.Errorf("%w: S3 object ETag is missing", ErrObjectIntegrity)
	}
	declaredSizeValue := metadataValue(info.UserMetadata, declaredSizeHeader)
	declaredSize, err := strconv.ParseUint(declaredSizeValue, 10, 64)
	if err != nil || declaredSize == 0 {
		return nil, fmt.Errorf("%w: S3 object size declaration is invalid", ErrObjectIntegrity)
	}
	declaredContentType := metadataValue(info.UserMetadata, declaredContentTypeHeader)
	if declaredContentType == "" {
		return nil, fmt.Errorf("%w: S3 content type declaration is missing", ErrObjectIntegrity)
	}
	objectURL := ""
	if !scope.Temporary {
		objectURL = s.publicURL(key)
	}
	objectSize := uint64(info.Size)
	return &Metadata{
		Key:                 key,
		URL:                 objectURL,
		ETag:                info.ETag,
		ContentType:         info.ContentType,
		Size:                objectSize,
		DeclaredContentType: declaredContentType,
		DeclaredSize:        declaredSize,
		LastModified:        info.LastModified.UTC(),
	}, nil
}

// DeleteIncomplete deletes an object that failed final validation.
//
// Parameters: ctx controls deletion; key identifies the scoped object.
// Returns: nil when deletion succeeds.
// Throws: an invalid-key, context, or provider deletion error.
func (s *S3Storage) DeleteIncomplete(ctx context.Context, key string) error {
	if _, err := ParseObjectKey(key); err != nil {
		return err
	}
	if err := s.internalClient.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return safeS3Error("remove incomplete S3 object", err)
	}
	return nil
}

// Close is present for uniform provider shutdown. minio.Client owns no
// closeable background connection pool.
//
// Parameters: none.
// Returns: nil after cleanup.
// Throws: none.
func (*S3Storage) Close() error { return nil }

func (s *S3Storage) publicURL(key string) string {
	publicURL := s.publicBaseURL
	if publicURL.Host == "" {
		publicURL.Path = path.Join("/", s.bucket, key)
		return publicURL.String()
	}
	publicURL.Path = path.Join(publicURL.Path, key)
	return publicURL.String()
}

func metadataValue(metadata map[string]string, name string) string {
	wanted := strings.ToLower(strings.TrimPrefix(name, "X-Amz-Meta-"))
	for key, value := range metadata {
		normalized := strings.ToLower(strings.TrimPrefix(strings.ToLower(key), "x-amz-meta-"))
		if normalized == wanted {
			return value
		}
	}
	return ""
}

func cloneStringMap(input map[string]string) map[string]string {
	result := make(map[string]string, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func safeS3Error(operation string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	response := minio.ToErrorResponse(err)
	if response.Code == "NoSuchKey" || response.Code == "NoSuchObject" || response.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%s: %w", operation, ErrObjectNotFound)
	}
	if response.Code == "PreconditionFailed" || response.Code == "ConditionNotMet" || response.StatusCode == http.StatusPreconditionFailed {
		return fmt.Errorf("%s: %w", operation, ErrObjectConflict)
	}
	if safeProviderCode.MatchString(response.Code) {
		return fmt.Errorf("%s: %w (provider code %s)", operation, ErrStorageUnavailable, response.Code)
	}
	return fmt.Errorf("%s: %w", operation, ErrStorageUnavailable)
}

func newUploadClient(cfg conf.S3Config, creds *credentials.Credentials) (*minio.Client, error) {
	endpoint, err := url.Parse(cfg.UploadEndpoint)
	if err != nil {
		return nil, fmt.Errorf("parse S3 upload endpoint: %w", err)
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds:        creds,
		BucketLookup: minio.BucketLookupPath,
		Secure:       endpoint.Scheme == "https",
		Region:       cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("create S3 upload client: %w", err)
	}
	return client, nil
}

// ObjectScope is encoded in every object key.
type ObjectScope struct {
	EnvironmentID int64
	ProjectID     int64
	ObjectID      string
	Extension     string
	Temporary     bool
}

// BuildObjectKey creates a key whose ownership can be verified without using
// the user-provided filename as a path.
//
// Parameters: environmentID and projectID identify scope; objectID identifies the asset; extension selects its suffix.
// Returns: the canonical public object key.
// Throws: an error for invalid scope, identifier, or extension.
func BuildObjectKey(environmentID, projectID int64, objectID, extension string) (string, error) {
	return buildObjectKey(environmentID, projectID, objectID, extension, false)
}

// BuildUploadObjectKey creates a private temporary key. Only the server may
// promote it to a separately named public object.
//
// Parameters: environmentID and projectID identify scope; objectID identifies the upload; extension selects its suffix.
// Returns: the canonical temporary object key.
// Throws: an error for invalid scope, identifier, or extension.
func BuildUploadObjectKey(environmentID, projectID int64, objectID, extension string) (string, error) {
	return buildObjectKey(environmentID, projectID, objectID, extension, true)
}

func buildObjectKey(environmentID, projectID int64, objectID, extension string, temporary bool) (string, error) {
	if environmentID <= 0 || projectID <= 0 {
		return "", fmt.Errorf("%w: environment and project IDs must be positive", ErrInvalidInput)
	}
	parsedID, err := uuid.Parse(objectID)
	if err != nil || parsedID.String() != objectID {
		return "", fmt.Errorf("%w: object ID must be a canonical UUID", ErrInvalidInput)
	}
	if len(extension) < 2 || extension[0] != '.' || extension != strings.ToLower(extension) {
		return "", fmt.Errorf("%w: extension must be lowercase and start with a dot", ErrInvalidInput)
	}
	for _, character := range extension[1:] {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') {
			return "", fmt.Errorf("%w: extension contains unsupported characters", ErrInvalidInput)
		}
	}
	prefix := ""
	if temporary {
		prefix = "uploads/"
	}
	return fmt.Sprintf("%senvironments/%d/projects/%d/assets/%s%s", prefix, environmentID, projectID, objectID, extension), nil
}

// ParseObjectKey validates the exact canonical key shape.
//
// Parameters: key is the supplied object identifier.
// Returns: its environment, project, object ID, extension, and temporary status.
// Throws: ErrInvalidInput for a malformed or out-of-scope key.
func ParseObjectKey(key string) (ObjectScope, error) {
	if key == "" || len(key) > 512 || strings.ContainsAny(key, "\\\x00\r\n") || path.Clean(key) != key || strings.HasPrefix(key, "/") {
		return ObjectScope{}, fmt.Errorf("%w: object key is not canonical", ErrInvalidInput)
	}
	parts := strings.Split(key, "/")
	temporary := len(parts) == 7 && parts[0] == "uploads"
	if temporary {
		parts = parts[1:]
	}
	if len(parts) != 6 || parts[0] != "environments" || parts[2] != "projects" || parts[4] != "assets" {
		return ObjectScope{}, fmt.Errorf("%w: object key has an invalid scope", ErrInvalidInput)
	}
	environmentID, err := parseCanonicalPositiveID(parts[1])
	if err != nil {
		return ObjectScope{}, err
	}
	projectID, err := parseCanonicalPositiveID(parts[3])
	if err != nil {
		return ObjectScope{}, err
	}
	extension := path.Ext(parts[5])
	objectID := strings.TrimSuffix(parts[5], extension)
	parsedID, err := uuid.Parse(objectID)
	if err != nil || parsedID.String() != objectID || extension == "" || extension != strings.ToLower(extension) {
		return ObjectScope{}, fmt.Errorf("%w: object filename is invalid", ErrInvalidInput)
	}
	for _, character := range extension[1:] {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') {
			return ObjectScope{}, fmt.Errorf("%w: object extension is invalid", ErrInvalidInput)
		}
	}
	return ObjectScope{
		EnvironmentID: environmentID,
		ProjectID:     projectID,
		ObjectID:      objectID,
		Extension:     extension,
		Temporary:     temporary,
	}, nil
}

func parseCanonicalPositiveID(value string) (int64, error) {
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 || strconv.FormatInt(parsed, 10) != value {
		return 0, fmt.Errorf("%w: object scope ID is invalid", ErrInvalidInput)
	}
	return parsed, nil
}
