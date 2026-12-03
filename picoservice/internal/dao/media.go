package dao

import (
	"context"
	"time"

	"picoservice/internal/entities"
)

// MediaFilter contains the media list filters. Tags use any-match semantics.
type MediaFilter struct {
	OrgID  string
	Tags   []string
	Limit  int
	Offset int
}

// MediaUpdate contains optional media fields. UpdatedAt is always set by the
// store. ClearExpiry removes expiresAt; ClearPending removes pendingSize.
type MediaUpdate struct {
	Name            *string
	Tags            *[]string
	Disposition     *entities.MediaDisposition
	ExpiresAt       *time.Time
	ClearExpiry     bool
	UploadStartedAt *time.Time
	Size            *int64
	ContentType     *string
	PendingSize     *int64
	ClearPending    bool
	Status          *entities.MediaStatus
	UpdatedAt       time.Time
}

// MediaDAO persists media metadata. Records in the deleting state are hidden
// from all reads and are removed after their object is cleaned up.
type MediaDAO interface {
	Insert(ctx context.Context, media entities.Media) (entities.Media, error)
	FindByID(ctx context.Context, orgID, id string) (entities.Media, error)
	List(ctx context.Context, filter MediaFilter) ([]entities.Media, error)
	Update(ctx context.Context, orgID, id string, update MediaUpdate) (entities.Media, error)
	SetDeleting(ctx context.Context, orgID, id string, at time.Time) (entities.Media, error)
	ListExpired(ctx context.Context, now time.Time, limit int) ([]entities.Media, error)
	ListStalePending(ctx context.Context, before time.Time, limit int) ([]entities.Media, error)
	ListDeleting(ctx context.Context, limit int) ([]entities.Media, error)
	Delete(ctx context.Context, id string) error
}
