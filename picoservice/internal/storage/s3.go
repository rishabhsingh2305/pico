// Package storage implements the S3-compatible object storage used for media.
// It is the only package that imports the AWS SDK.
package storage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const (
	defaultHTTPTimeout = 15 * time.Second
	deleteBatchSize    = 1000
	maxDeletePasses    = 100
)

// Config contains the S3-compatible object storage settings.
type Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	HTTPClient      *http.Client
}

// MediaStore stores media objects in an S3-compatible bucket. It is designed
// for Backblaze B2's S3-compatible API.
type MediaStore struct {
	client    *s3.Client
	presigner *s3.PresignClient
	bucket    string
}

// NewMediaStore returns a media object store backed by cfg.
func NewMediaStore(cfg Config) (*MediaStore, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("storage: media endpoint must be an absolute http or https URL")
	}
	if strings.TrimSpace(cfg.Region) == "" {
		return nil, fmt.Errorf("storage: media region is required")
	}
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, fmt.Errorf("storage: media bucket is required")
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return nil, fmt.Errorf("storage: media access key and secret are required")
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}

	client := s3.New(s3.Options{
		Region:       cfg.Region,
		BaseEndpoint: aws.String(endpoint),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		HTTPClient:   httpClient,
	})

	return &MediaStore{
		client:    client,
		presigner: s3.NewPresignClient(client),
		bucket:    cfg.Bucket,
	}, nil
}

// PresignUpload returns a presigned PUT URL for one media object. Content type,
// content length, and the optional Content-Disposition are signed, so the
// storage provider rejects a body that differs from the intent.
func (s *MediaStore) PresignUpload(ctx context.Context, objectKey, contentType string, size int64, ttl time.Duration, contentDisposition string) (string, map[string]string, time.Time, error) {
	if strings.TrimSpace(objectKey) == "" {
		return "", nil, time.Time{}, fmt.Errorf("storage: object key is required")
	}
	if strings.TrimSpace(contentType) == "" {
		return "", nil, time.Time{}, fmt.Errorf("storage: content type is required")
	}
	if size <= 0 {
		return "", nil, time.Time{}, fmt.Errorf("storage: size must be positive")
	}
	if ttl <= 0 {
		return "", nil, time.Time{}, fmt.Errorf("storage: presign ttl must be positive")
	}

	input := &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(objectKey),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}
	if strings.TrimSpace(contentDisposition) != "" {
		input.ContentDisposition = aws.String(contentDisposition)
	}

	request, err := s.presigner.PresignPutObject(ctx, input, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", nil, time.Time{}, fmt.Errorf("storage: presign upload: %w", err)
	}

	headers := make(map[string]string, len(request.SignedHeader))
	for name, values := range request.SignedHeader {
		if strings.EqualFold(name, "host") || len(values) == 0 {
			continue
		}
		headers[name] = values[0]
	}

	return request.URL, headers, time.Now().UTC().Add(ttl), nil
}

// CopyObjectMetadata rewrites the object's response metadata without moving
// bytes through the application. It is used to change Content-Disposition after
// a file has already been uploaded.
func (s *MediaStore) CopyObjectMetadata(ctx context.Context, objectKey, contentType, contentDisposition string) error {
	if strings.TrimSpace(objectKey) == "" {
		return fmt.Errorf("storage: object key is required")
	}
	if strings.TrimSpace(contentType) == "" {
		return fmt.Errorf("storage: content type is required")
	}

	input := &s3.CopyObjectInput{
		Bucket:            aws.String(s.bucket),
		Key:               aws.String(objectKey),
		CopySource:        aws.String(s.bucket + "/" + objectKey),
		MetadataDirective: types.MetadataDirectiveReplace,
		ContentType:       aws.String(contentType),
	}
	if strings.TrimSpace(contentDisposition) != "" {
		input.ContentDisposition = aws.String(contentDisposition)
	}

	if _, err := s.client.CopyObject(ctx, input); err != nil {
		return fmt.Errorf("storage: copy object metadata: %w", err)
	}
	return nil
}

// Head returns the current object metadata. A missing object is reported with
// found=false and a nil error.
func (s *MediaStore) Head(ctx context.Context, objectKey string) (int64, string, time.Time, bool, error) {
	if strings.TrimSpace(objectKey) == "" {
		return 0, "", time.Time{}, false, fmt.Errorf("storage: object key is required")
	}

	output, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		var notFound *types.NotFound
		var responseErr *smithyhttp.ResponseError
		if errors.As(err, &notFound) ||
			(errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == http.StatusNotFound) {
			return 0, "", time.Time{}, false, nil
		}
		return 0, "", time.Time{}, false, fmt.Errorf("storage: head object: %w", err)
	}

	var size int64
	if output.ContentLength != nil {
		size = *output.ContentLength
	}
	var contentType string
	if output.ContentType != nil {
		contentType = *output.ContentType
	}
	var lastModified time.Time
	if output.LastModified != nil {
		lastModified = output.LastModified.UTC()
	}
	return size, contentType, lastModified, true, nil
}

// DeleteAllVersions permanently removes every version and delete marker for
// objectKey. Backblaze B2 keeps versions for every upload, so a plain
// DeleteObject only hides the current version.
func (s *MediaStore) DeleteAllVersions(ctx context.Context, objectKey string) error {
	if strings.TrimSpace(objectKey) == "" {
		return fmt.Errorf("storage: object key is required")
	}

	for pass := 0; pass < maxDeletePasses; pass++ {
		identifiers, err := s.listVersionIdentifiers(ctx, objectKey, false)
		if err != nil {
			return err
		}
		if len(identifiers) == 0 {
			return nil
		}
		if err := s.deleteIdentifiers(ctx, identifiers); err != nil {
			return err
		}
	}
	return fmt.Errorf("storage: delete object versions did not converge for %q", objectKey)
}

// DeleteCurrentVersion permanently removes the latest object version. The
// previous version, if any, becomes current again. This restores the prior
// media after a corrupt or wrong-sized replacement.
func (s *MediaStore) DeleteCurrentVersion(ctx context.Context, objectKey string) error {
	if strings.TrimSpace(objectKey) == "" {
		return fmt.Errorf("storage: object key is required")
	}

	identifiers, err := s.listVersionIdentifiers(ctx, objectKey, true)
	if err != nil {
		return err
	}
	if len(identifiers) == 0 {
		return nil
	}
	return s.deleteIdentifiers(ctx, identifiers)
}

func (s *MediaStore) listVersionIdentifiers(ctx context.Context, objectKey string, currentOnly bool) ([]types.ObjectIdentifier, error) {
	var identifiers []types.ObjectIdentifier
	var keyMarker, versionMarker *string

	for {
		output, err := s.client.ListObjectVersions(ctx, &s3.ListObjectVersionsInput{
			Bucket:          aws.String(s.bucket),
			Prefix:          aws.String(objectKey),
			KeyMarker:       keyMarker,
			VersionIdMarker: versionMarker,
		})
		if err != nil {
			return nil, fmt.Errorf("storage: list object versions: %w", err)
		}

		for _, version := range output.Versions {
			if version.Key == nil || *version.Key != objectKey || version.VersionId == nil {
				continue
			}
			if currentOnly && (version.IsLatest == nil || !*version.IsLatest) {
				continue
			}
			identifiers = append(identifiers, types.ObjectIdentifier{
				Key:       aws.String(objectKey),
				VersionId: version.VersionId,
			})
			if currentOnly {
				return identifiers, nil
			}
		}
		if currentOnly {
			// A delete marker may be the latest version. It is not a data
			// version, so there is nothing to restore.
			return identifiers, nil
		}
		for _, marker := range output.DeleteMarkers {
			if marker.Key == nil || *marker.Key != objectKey || marker.VersionId == nil {
				continue
			}
			identifiers = append(identifiers, types.ObjectIdentifier{
				Key:       aws.String(objectKey),
				VersionId: marker.VersionId,
			})
		}

		if output.IsTruncated == nil || !*output.IsTruncated {
			break
		}
		if output.NextKeyMarker == nil {
			return nil, fmt.Errorf("storage: list object versions did not advance")
		}
		keyMarker = output.NextKeyMarker
		versionMarker = output.NextVersionIdMarker
	}

	return identifiers, nil
}

func (s *MediaStore) deleteIdentifiers(ctx context.Context, identifiers []types.ObjectIdentifier) error {
	for start := 0; start < len(identifiers); start += deleteBatchSize {
		end := start + deleteBatchSize
		if end > len(identifiers) {
			end = len(identifiers)
		}

		output, err := s.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(s.bucket),
			Delete: &types.Delete{
				Objects: identifiers[start:end],
				Quiet:   aws.Bool(true),
			},
		})
		if err != nil {
			return fmt.Errorf("storage: delete object versions: %w", err)
		}
		if len(output.Errors) > 0 {
			first := output.Errors[0]
			key := ""
			if first.Key != nil {
				key = *first.Key
			}
			code := ""
			if first.Code != nil {
				code = *first.Code
			}
			return fmt.Errorf("storage: delete object version %q: %s", key, code)
		}
	}
	return nil
}
