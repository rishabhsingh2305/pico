package entities

import "time"

// MediaStatus is the lifecycle state of a media record.
type MediaStatus string

const (
	// MediaStatusPending is an upload that has not been completed.
	MediaStatusPending MediaStatus = "pending"
	// MediaStatusReady is a published media object.
	MediaStatusReady MediaStatus = "ready"
	// MediaStatusDeleting is hidden from reads and awaiting object cleanup.
	MediaStatusDeleting MediaStatus = "deleting"
)

// MediaDisposition controls how browsers handle the public media URL.
type MediaDisposition string

const (
	// MediaDispositionAuto lets the browser decide from the content type.
	MediaDispositionAuto MediaDisposition = "auto"
	// MediaDispositionInline asks the browser to display the file.
	MediaDispositionInline MediaDisposition = "inline"
	// MediaDispositionAttachment asks the browser to download the file.
	MediaDispositionAttachment MediaDisposition = "attachment"
)

// Media is an organization-owned object stored in the media bucket. The object
// key is opaque and stable across replacements.
type Media struct {
	ID              string
	OrgID           string
	UserID          string
	Name            string
	ObjectKey       string
	ContentType     string
	Size            int64
	Status          MediaStatus
	Disposition     MediaDisposition
	ExpiresAt       *time.Time
	UploadStartedAt time.Time
	PendingSize     *int64
	Tags            []string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Permanent reports whether the media has no expiry.
func (m Media) Permanent() bool {
	return m.ExpiresAt == nil
}

// Replacing reports whether a replacement upload is in progress.
func (m Media) Replacing() bool {
	return m.PendingSize != nil
}
