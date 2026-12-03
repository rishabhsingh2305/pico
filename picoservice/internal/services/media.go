package services

import (
	"context"
	"fmt"
	"time"

	"picoservice/internal/dao"
	"picoservice/internal/entities"
	"picoservice/internal/validation"
)

// CreateMediaInput contains the fields needed to create a media record and
// issue an upload URL.
type CreateMediaInput struct {
	OrgID       string
	UserID      string
	Name        string
	ContentType string
	Size        int64
	Tags        []string
	Disposition entities.MediaDisposition
	ExpiresAt   *time.Time
}

// UploadMediaInput starts a new upload for an existing media record. It is used
// both to retry an initial upload and to replace a ready file.
type UploadMediaInput struct {
	OrgID       string
	ID          string
	ContentType string
	Size        int64
}

// UpdateMediaInput contains optional metadata changes.
type UpdateMediaInput struct {
	OrgID       string
	ID          string
	Name        *string
	Tags        *[]string
	Disposition *entities.MediaDisposition
	ExpiresAt   *time.Time
	ClearExpiry bool
}

// ListMediaInput contains the media list filters.
type ListMediaInput struct {
	OrgID  string
	Tags   []string
	Limit  int
	Offset int
}

// MediaList contains one page of media.
type MediaList struct {
	Items      []entities.Media
	NextOffset *int
}

// MediaUploadTarget is the presigned PUT returned to a client.
type MediaUploadTarget struct {
	URL       string
	Headers   map[string]string
	ExpiresAt time.Time
}

// MediaUploadResult groups a media record with its upload target.
type MediaUploadResult struct {
	Media  entities.Media
	Upload MediaUploadTarget
}

// MediaService applies media validation and upload rules.
type MediaService struct {
	store      dao.MediaDAO
	objects    MediaObjectStore
	deleter    *MediaDeleter
	cdnBaseURL string
}

// NewMediaService returns a media service.
func NewMediaService(store dao.MediaDAO, objects MediaObjectStore, deleter *MediaDeleter, cdnBaseURL string) *MediaService {
	return &MediaService{
		store:      store,
		objects:    objects,
		deleter:    deleter,
		cdnBaseURL: cdnBaseURL,
	}
}

// Create validates media metadata, reserves an object key, and returns a
// presigned upload target.
func (s *MediaService) Create(ctx context.Context, in CreateMediaInput) (MediaUploadResult, error) {
	if in.OrgID == "" {
		return MediaUploadResult{}, &validation.Error{Field: "orgId", Message: "orgId is required"}
	}
	if in.UserID == "" {
		return MediaUploadResult{}, &validation.Error{Field: "userId", Message: "userId is required"}
	}
	name, err := validation.Name(in.Name)
	if err != nil {
		return MediaUploadResult{}, err
	}
	contentType, err := validateMediaContentType(in.ContentType)
	if err != nil {
		return MediaUploadResult{}, err
	}
	if err := validateMediaSize(in.Size); err != nil {
		return MediaUploadResult{}, err
	}
	tags, err := normalizeMediaTags(in.Tags)
	if err != nil {
		return MediaUploadResult{}, err
	}
	disposition, err := normalizeMediaDisposition(in.Disposition)
	if err != nil {
		return MediaUploadResult{}, err
	}
	expiresAt, err := normalizeMediaExpiry(in.ExpiresAt)
	if err != nil {
		return MediaUploadResult{}, err
	}
	objectKey, err := newMediaObjectKey(in.OrgID)
	if err != nil {
		return MediaUploadResult{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	upload, err := s.presign(
		ctx,
		objectKey,
		contentType,
		in.Size,
		mediaContentDisposition(disposition, name),
	)
	if err != nil {
		return MediaUploadResult{}, fmt.Errorf("create media: %w", err)
	}

	now := time.Now().UTC()
	media := entities.Media{
		OrgID:           in.OrgID,
		UserID:          in.UserID,
		Name:            name,
		ObjectKey:       objectKey,
		ContentType:     contentType,
		Size:            in.Size,
		Status:          entities.MediaStatusPending,
		Disposition:     disposition,
		ExpiresAt:       expiresAt,
		UploadStartedAt: now,
		Tags:            tags,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	created, err := s.store.Insert(ctx, media)
	if err != nil {
		return MediaUploadResult{}, fmt.Errorf("create media: %w", err)
	}
	return MediaUploadResult{Media: created, Upload: upload}, nil
}

// StartUpload issues a new presigned PUT for an existing media record. A ready
// record keeps its current object and public URL until the replacement
// completes.
func (s *MediaService) StartUpload(ctx context.Context, in UploadMediaInput) (MediaUploadResult, error) {
	contentType, err := validateMediaContentType(in.ContentType)
	if err != nil {
		return MediaUploadResult{}, err
	}
	if err := validateMediaSize(in.Size); err != nil {
		return MediaUploadResult{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	media, err := s.store.FindByID(ctx, in.OrgID, in.ID)
	if err != nil {
		return MediaUploadResult{}, fmt.Errorf("start media upload: %w", err)
	}

	upload, err := s.presign(
		ctx,
		media.ObjectKey,
		contentType,
		in.Size,
		mediaContentDisposition(media.Disposition, media.Name),
	)
	if err != nil {
		return MediaUploadResult{}, fmt.Errorf("start media upload: %w", err)
	}

	now := time.Now().UTC()
	update := dao.MediaUpdate{
		UploadStartedAt: &now,
		UpdatedAt:       now,
	}
	switch media.Status {
	case entities.MediaStatusPending:
		update.Size = &in.Size
		update.ContentType = &contentType
	case entities.MediaStatusReady:
		update.PendingSize = &in.Size
	default:
		return MediaUploadResult{}, entities.ErrMediaNotFound
	}

	updated, err := s.store.Update(ctx, in.OrgID, in.ID, update)
	if err != nil {
		return MediaUploadResult{}, fmt.Errorf("start media upload: %w", err)
	}
	return MediaUploadResult{Media: updated, Upload: upload}, nil
}

// Complete verifies the uploaded object and publishes it. It is idempotent
// when the media is already ready and no replacement is pending.
func (s *MediaService) Complete(ctx context.Context, orgID, id string) (entities.Media, error) {
	ctx, cancel := context.WithTimeout(ctx, mediaCompleteTimeout)
	defer cancel()

	media, err := s.store.FindByID(ctx, orgID, id)
	if err != nil {
		return entities.Media{}, fmt.Errorf("complete media upload: %w", err)
	}
	if media.Status == entities.MediaStatusReady && media.PendingSize == nil {
		return media, nil
	}

	expectedSize := media.Size
	replacement := media.PendingSize != nil
	if replacement {
		expectedSize = *media.PendingSize
	}

	size, contentType, lastModified, found, err := s.objects.Head(ctx, media.ObjectKey)
	if err != nil {
		return entities.Media{}, fmt.Errorf("%w: head media object: %v", entities.ErrMediaStorage, err)
	}
	if !found {
		return entities.Media{}, entities.ErrMediaUploadIncomplete
	}
	startedAt := media.UploadStartedAt.Add(-mediaUploadClockSkew).Truncate(time.Second)
	if size != expectedSize {
		if lastModified.Before(startedAt) {
			return entities.Media{}, entities.ErrMediaUploadIncomplete
		}
		if err := s.discardBadUpload(ctx, media, replacement); err != nil {
			return entities.Media{}, err
		}
		if replacement && s.purgerConfigured() {
			if err := s.deleter.purger.Purge(ctx, mediaPublicURL(s.cdnBaseURL, media.ObjectKey)); err != nil {
				return entities.Media{}, fmt.Errorf("%w: purge discarded media cache: %v", entities.ErrMediaStorage, err)
			}
		}
		return entities.Media{}, &validation.Error{Field: "size", Message: "uploaded size does not match"}
	}
	if lastModified.Before(startedAt) {
		return entities.Media{}, entities.ErrMediaUploadIncomplete
	}
	if contentType == "" {
		contentType = media.ContentType
	}

	if replacement && s.purgerConfigured() {
		if err := s.deleter.purger.Purge(ctx, mediaPublicURL(s.cdnBaseURL, media.ObjectKey)); err != nil {
			return entities.Media{}, fmt.Errorf("%w: purge media cache: %v", entities.ErrMediaStorage, err)
		}
	}

	now := time.Now().UTC()
	status := entities.MediaStatusReady
	updated, err := s.store.Update(ctx, orgID, id, dao.MediaUpdate{
		Status:       &status,
		Size:         &expectedSize,
		ContentType:  &contentType,
		ClearPending: true,
		UpdatedAt:    now,
	})
	if err != nil {
		return entities.Media{}, fmt.Errorf("complete media upload: %w", err)
	}
	return updated, nil
}

// Get returns media scoped to orgID.
func (s *MediaService) Get(ctx context.Context, orgID, id string) (entities.Media, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	media, err := s.store.FindByID(ctx, orgID, id)
	if err != nil {
		return entities.Media{}, fmt.Errorf("get media: %w", err)
	}
	return media, nil
}

// List returns one page of media scoped to orgID. Tags use any-match semantics.
func (s *MediaService) List(ctx context.Context, in ListMediaInput) (MediaList, error) {
	limit, offset, err := validation.Pagination(in.Limit, in.Offset)
	if err != nil {
		return MediaList{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	items, err := s.store.List(ctx, dao.MediaFilter{
		OrgID:  in.OrgID,
		Tags:   normalizeMediaTagFilter(in.Tags),
		Limit:  limit + 1,
		Offset: offset,
	})
	if err != nil {
		return MediaList{}, fmt.Errorf("list media: %w", err)
	}

	var nextOffset *int
	if len(items) > limit {
		items = items[:limit]
		next := offset + limit
		nextOffset = &next
	}
	return MediaList{Items: items, NextOffset: nextOffset}, nil
}

// Update applies optional metadata changes to media. Changing the display name
// or disposition of a ready file also rewrites the object's Content-Disposition
// header without re-uploading the bytes.
func (s *MediaService) Update(ctx context.Context, in UpdateMediaInput) (entities.Media, error) {
	if in.Name == nil && in.Tags == nil && in.Disposition == nil && in.ExpiresAt == nil && !in.ClearExpiry {
		return entities.Media{}, &validation.Error{Field: "body", Message: "at least one field is required"}
	}

	update := dao.MediaUpdate{UpdatedAt: time.Now().UTC()}
	if in.Name != nil {
		name, err := validation.Name(*in.Name)
		if err != nil {
			return entities.Media{}, err
		}
		update.Name = &name
	}
	if in.Tags != nil {
		tags, err := normalizeMediaTags(*in.Tags)
		if err != nil {
			return entities.Media{}, err
		}
		update.Tags = &tags
	}
	if in.Disposition != nil {
		disposition, err := normalizeMediaDisposition(*in.Disposition)
		if err != nil {
			return entities.Media{}, err
		}
		update.Disposition = &disposition
	}
	if in.ClearExpiry {
		update.ClearExpiry = true
	} else if in.ExpiresAt != nil {
		expiresAt, err := normalizeMediaExpiry(in.ExpiresAt)
		if err != nil {
			return entities.Media{}, err
		}
		update.ExpiresAt = expiresAt
	}

	ctx, cancel := context.WithTimeout(ctx, mediaUpdateTimeout)
	defer cancel()

	current, err := s.store.FindByID(ctx, in.OrgID, in.ID)
	if err != nil {
		return entities.Media{}, fmt.Errorf("update media: %w", err)
	}

	effectiveName := current.Name
	if update.Name != nil {
		effectiveName = *update.Name
	}
	currentDisposition := current.Disposition
	if currentDisposition == "" {
		currentDisposition = entities.MediaDispositionAuto
	}
	effectiveDisposition := currentDisposition
	if update.Disposition != nil {
		effectiveDisposition = *update.Disposition
	}

	dispositionChanged := effectiveDisposition != currentDisposition
	nameChanged := effectiveName != current.Name
	headerNeedsUpdate := dispositionChanged ||
		(nameChanged && effectiveDisposition != entities.MediaDispositionAuto)

	if current.Status == entities.MediaStatusReady && headerNeedsUpdate {
		contentDisposition := mediaContentDisposition(effectiveDisposition, effectiveName)
		if err := s.objects.CopyObjectMetadata(
			ctx,
			current.ObjectKey,
			current.ContentType,
			contentDisposition,
		); err != nil {
			return entities.Media{}, fmt.Errorf("%w: update media metadata: %v", entities.ErrMediaStorage, err)
		}
		if s.purgerConfigured() {
			if err := s.deleter.purger.Purge(ctx, mediaPublicURL(s.cdnBaseURL, current.ObjectKey)); err != nil {
				return entities.Media{}, fmt.Errorf("%w: purge media cache: %v", entities.ErrMediaStorage, err)
			}
		}
	}

	updated, err := s.store.Update(ctx, in.OrgID, in.ID, update)
	if err != nil {
		return entities.Media{}, fmt.Errorf("update media: %w", err)
	}
	return updated, nil
}

// Delete hides a media record and attempts immediate cleanup. A failed cleanup
// leaves the record deleting for the cleanup job to retry.
func (s *MediaService) Delete(ctx context.Context, orgID, id string) error {
	claimCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	media, err := s.store.SetDeleting(claimCtx, orgID, id, time.Now().UTC())
	cancel()
	if err != nil {
		return fmt.Errorf("delete media: %w", err)
	}

	deleteCtx, cancel := context.WithTimeout(ctx, mediaDeleteTimeout)
	defer cancel()
	if err := s.deleter.Delete(deleteCtx, media); err != nil {
		return fmt.Errorf("delete media: %w", err)
	}
	return nil
}

func (s *MediaService) presign(ctx context.Context, objectKey, contentType string, size int64, contentDisposition string) (MediaUploadTarget, error) {
	url, headers, expiresAt, err := s.objects.PresignUpload(
		ctx,
		objectKey,
		contentType,
		size,
		mediaUploadURLTTL,
		contentDisposition,
	)
	if err != nil {
		return MediaUploadTarget{}, fmt.Errorf("presign media upload: %w", err)
	}
	return MediaUploadTarget{URL: url, Headers: headers, ExpiresAt: expiresAt}, nil
}

func (s *MediaService) discardBadUpload(ctx context.Context, media entities.Media, replacement bool) error {
	var err error
	if replacement {
		err = s.objects.DeleteCurrentVersion(ctx, media.ObjectKey)
	} else {
		err = s.objects.DeleteAllVersions(ctx, media.ObjectKey)
	}
	if err != nil {
		return fmt.Errorf("%w: discard bad upload: %v", entities.ErrMediaStorage, err)
	}
	return nil
}

func (s *MediaService) purgerConfigured() bool {
	return s.deleter != nil && s.deleter.purger != nil && s.cdnBaseURL != ""
}

// PublicURL returns the public CDN URL for a ready media record.
func (s *MediaService) PublicURL(media entities.Media) string {
	if media.Status != entities.MediaStatusReady || s.cdnBaseURL == "" {
		return ""
	}
	return mediaPublicURL(s.cdnBaseURL, media.ObjectKey)
}
