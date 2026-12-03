package services

import (
	"context"
	"fmt"
	"time"

	"picoservice/internal/dao"
	"picoservice/internal/entities"
)

// MediaObjectStore is the object storage behavior required by media services.
// Implementations live outside the service layer so AWS types never leak here.
type MediaObjectStore interface {
	PresignUpload(ctx context.Context, objectKey, contentType string, size int64, ttl time.Duration, contentDisposition string) (url string, headers map[string]string, expiresAt time.Time, err error)
	CopyObjectMetadata(ctx context.Context, objectKey, contentType, contentDisposition string) error
	Head(ctx context.Context, objectKey string) (size int64, contentType string, lastModified time.Time, found bool, err error)
	DeleteAllVersions(ctx context.Context, objectKey string) error
	DeleteCurrentVersion(ctx context.Context, objectKey string) error
}

// MediaCachePurger removes a public media URL from the CDN cache.
type MediaCachePurger interface {
	Purge(ctx context.Context, target string) error
}

// MediaDeleter removes a media object, purges its CDN URL, and hard-deletes
// the metadata record. It is shared by explicit deletes and the cleanup job.
type MediaDeleter struct {
	store      dao.MediaDAO
	objects    MediaObjectStore
	purger     MediaCachePurger
	cdnBaseURL string
}

// NewMediaDeleter returns a deleter for media objects.
func NewMediaDeleter(store dao.MediaDAO, objects MediaObjectStore, purger MediaCachePurger, cdnBaseURL string) *MediaDeleter {
	return &MediaDeleter{
		store:      store,
		objects:    objects,
		purger:     purger,
		cdnBaseURL: cdnBaseURL,
	}
}

// Delete removes every object version, purges the public URL, and deletes the
// record. The record must already be in the deleting state.
func (d *MediaDeleter) Delete(ctx context.Context, media entities.Media) error {
	if err := d.objects.DeleteAllVersions(ctx, media.ObjectKey); err != nil {
		return fmt.Errorf("%w: delete media object: %v", entities.ErrMediaStorage, err)
	}
	if d.purger != nil && d.cdnBaseURL != "" {
		if err := d.purger.Purge(ctx, mediaPublicURL(d.cdnBaseURL, media.ObjectKey)); err != nil {
			return fmt.Errorf("%w: purge media cache: %v", entities.ErrMediaStorage, err)
		}
	}
	if err := d.store.Delete(ctx, media.ID); err != nil {
		return fmt.Errorf("delete media record: %w", err)
	}
	return nil
}
