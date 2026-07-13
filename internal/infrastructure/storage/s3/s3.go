// Package s3 implements storage.Client using AWS SDK v2 (S3-compatible endpoints, e.g. MinIO).
package s3

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/oklog/ulid/v2"

	"github.com/etkan/server/internal/infrastructure/storage/keygen"
	"github.com/etkan/server/internal/platform/app/config"
	"github.com/etkan/server/internal/shared/contracts/storage"
)

// Monotonic entropy must be reused for correct ordering; guard concurrent ID generation.
var (
	ulidEntropyMu sync.Mutex
	ulidEntropy   = ulid.Monotonic(rand.Reader, 0)
)

// Client implements storage.Client for S3 and S3-compatible APIs.
type Client struct {
	api        *s3.Client
	presign    *s3.PresignClient
	buckets    map[storage.Purpose]string
	presignTTL time.Duration
	cdnBase    string
	logger     *slog.Logger
}

var _ storage.Client = (*Client)(nil)

// New builds an S3-backed storage client from application configuration.
func New(cfg *config.StorageConfig, logger *slog.Logger) (*Client, error) {
	if cfg == nil {
		return nil, fmt.Errorf("storage config is nil")
	}
	s3cfg := cfg.S3Settings()
	if s3cfg.Region == "" {
		return nil, fmt.Errorf("storage s3: AWS_S3_REGION is required")
	}
	if s3cfg.AccessKeyID == "" || s3cfg.SecretAccessKey == "" {
		return nil, fmt.Errorf("storage s3: AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are required")
	}
	if s3cfg.BucketMedia == "" || s3cfg.BucketDocuments == "" || s3cfg.BucketImports == "" || s3cfg.BucketExports == "" {
		return nil, fmt.Errorf("storage s3: STORAGE_S3_BUCKET_MEDIA, STORAGE_S3_BUCKET_DOCUMENTS, STORAGE_S3_BUCKET_IMPORTS, and STORAGE_S3_BUCKET_EXPORTS are required")
	}

	ctx := context.Background()
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(s3cfg.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			s3cfg.AccessKeyID,
			s3cfg.SecretAccessKey,
			"",
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("storage s3: loading aws config: %w", err)
	}

	endpoint := s3cfg.Endpoint
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = s3cfg.ForcePathStyle
	})

	presignTTL := cfg.PresignTTL
	if presignTTL <= 0 {
		presignTTL = 15 * time.Minute
	}

	return &Client{
		api:     client,
		presign: s3.NewPresignClient(client),
		buckets: map[storage.Purpose]string{
			storage.PurposeMedia:     s3cfg.BucketMedia,
			storage.PurposeDocuments: s3cfg.BucketDocuments,
			storage.PurposeImports:   s3cfg.BucketImports,
			storage.PurposeExports:   s3cfg.BucketExports,
		},
		presignTTL: presignTTL,
		cdnBase:    strings.TrimRight(strings.TrimSpace(cfg.CDNBaseURL), "/"),
		logger:     logger.With("component", "storage.s3"),
	}, nil
}

func (c *Client) bucket(purpose storage.Purpose) (string, error) {
	b, ok := c.buckets[purpose]
	if !ok || b == "" {
		return "", fmt.Errorf("storage s3: unknown or unset bucket for purpose %q", purpose)
	}
	return b, nil
}

func newULID() (string, error) {
	ulidEntropyMu.Lock()
	defer ulidEntropyMu.Unlock()
	id, err := ulid.New(ulid.Timestamp(time.Now()), ulidEntropy)
	if err != nil {
		return "", err
	}
	return strings.ToLower(id.String()), nil
}

// Upload implements storage.Client.
func (c *Client) Upload(ctx context.Context, input storage.UploadInput) (storage.UploadResult, error) {
	if err := keygen.ValidateKeyParams(input.Key); err != nil {
		return storage.UploadResult{}, err
	}
	uid, err := newULID()
	if err != nil {
		return storage.UploadResult{}, fmt.Errorf("storage s3: generating object id: %w", err)
	}
	objectKey := keygen.ObjectKey(uid, input.Key)

	bucket, err := c.bucket(input.Purpose)
	if err != nil {
		return storage.UploadResult{}, err
	}

	put := &s3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(objectKey),
		Body:        input.Body,
		ContentType: aws.String(strings.TrimSpace(input.ContentType)),
	}
	if input.Size > 0 {
		put.ContentLength = aws.Int64(input.Size)
	}

	if _, err := c.api.PutObject(ctx, put); err != nil {
		return storage.UploadResult{}, fmt.Errorf("storage s3: put object: %w", err)
	}

	return storage.UploadResult{
		Key: objectKey,
		URL: c.PublicURL(input.Purpose, objectKey),
	}, nil
}

// PresignUpload implements storage.Client.
func (c *Client) PresignUpload(ctx context.Context, input storage.PresignUploadInput) (storage.PresignUploadResult, error) {
	if err := keygen.ValidateKeyParams(input.Key); err != nil {
		return storage.PresignUploadResult{}, err
	}
	uid, err := newULID()
	if err != nil {
		return storage.PresignUploadResult{}, fmt.Errorf("storage s3: generating object id: %w", err)
	}
	objectKey := keygen.ObjectKey(uid, input.Key)

	bucket, err := c.bucket(input.Purpose)
	if err != nil {
		return storage.PresignUploadResult{}, err
	}

	put := &s3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(objectKey),
		ContentType: aws.String(strings.TrimSpace(input.ContentType)),
	}

	out, err := c.presign.PresignPutObject(ctx, put, func(po *s3.PresignOptions) {
		po.Expires = c.presignTTL
	})
	if err != nil {
		return storage.PresignUploadResult{}, fmt.Errorf("storage s3: presign put: %w", err)
	}

	expiresAt := time.Now().Add(c.presignTTL)
	c.logger.DebugContext(ctx, "storage s3: presigned put issued", "purpose", input.Purpose)

	return storage.PresignUploadResult{
		URL:       out.URL,
		Key:       objectKey,
		ExpiresAt: expiresAt,
	}, nil
}

// PresignDownload implements storage.Client.
func (c *Client) PresignDownload(ctx context.Context, input storage.PresignDownloadInput) (string, error) {
	key := strings.TrimSpace(input.Key)
	if key == "" {
		return "", fmt.Errorf("storage s3: key is required")
	}
	bucket, err := c.bucket(input.Purpose)
	if err != nil {
		return "", err
	}

	out, err := c.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}, func(po *s3.PresignOptions) {
		po.Expires = c.presignTTL
	})
	if err != nil {
		return "", fmt.Errorf("storage s3: presign get: %w", err)
	}
	return out.URL, nil
}

// PublicURL implements storage.Client.
func (c *Client) PublicURL(purpose storage.Purpose, key string) string {
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if c.cdnBase != "" && key != "" {
		return c.cdnBase + "/" + key
	}
	// Without CDN, return an s3-style path hint (not fetchable without presign).
	bucket, err := c.bucket(purpose)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("s3://%s/%s", bucket, key)
}

// Delete implements storage.Client.
func (c *Client) Delete(ctx context.Context, purpose storage.Purpose, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("storage s3: key is required")
	}
	bucket, err := c.bucket(purpose)
	if err != nil {
		return err
	}
	_, err = c.api.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("storage s3: delete object: %w", err)
	}
	return nil
}

// DeleteByPrefix implements storage.Client.
func (c *Client) DeleteByPrefix(ctx context.Context, purpose storage.Purpose, prefix string) error {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return fmt.Errorf("storage s3: prefix is required")
	}
	bucket, err := c.bucket(purpose)
	if err != nil {
		return err
	}

	paginator := s3.NewListObjectsV2Paginator(c.api, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	})

	const batchSize = 1000
	var batch []s3types.ObjectIdentifier

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, derr := c.api.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(bucket),
			Delete: &s3types.Delete{Objects: batch, Quiet: aws.Bool(true)},
		})
		batch = batch[:0]
		if derr != nil {
			return fmt.Errorf("storage s3: delete objects batch: %w", derr)
		}
		return nil
	}

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("storage s3: list objects: %w", err)
		}
		for _, obj := range page.Contents {
			if obj.Key == nil {
				continue
			}
			batch = append(batch, s3types.ObjectIdentifier{Key: obj.Key})
			if len(batch) >= batchSize {
				if err := flush(); err != nil {
					return err
				}
			}
		}
	}
	return flush()
}
